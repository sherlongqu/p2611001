package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"mytodo/internal/model"
	"mytodo/internal/repo"
)

type CreateTaskInput struct {
	Title    string          `json:"title"`
	Note     string          `json:"note"`
	Subtasks []model.Subtask `json:"subtasks"`
	GroupID  *string         `json:"group_id"`
}

type UpdateTaskInput struct {
	Title    *string          `json:"title"`
	Note     *string          `json:"note"`
	Subtasks *[]model.Subtask `json:"subtasks"`
}

type MoveTaskInput struct {
	FromGroupID string `json:"from_group_id"`
	ToGroupID   string `json:"to_group_id"`
}

type GroupTasksResult struct {
	Group *GroupView `json:"group"`
	Tasks []TaskView `json:"tasks"`
}

func (s *Service) ListTasks(q string) ([]TaskView, error) {
	groups, groupMap, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	var tasks []model.Task
	dbq := s.repo.DB().Order("updated_at DESC").Limit(500)
	if strings.TrimSpace(q) != "" {
		like := "%" + strings.ToLower(strings.TrimSpace(q)) + "%"
		dbq = dbq.Where("LOWER(title) LIKE ? OR LOWER(note) LIKE ? OR LOWER(subtasks) LIKE ?", like, like, like)
	}
	if err := dbq.Find(&tasks).Error; err != nil {
		return nil, err
	}
	return s.buildTaskViews(tasks, groups, groupMap, taskViewOpts{})
}

func (s *Service) descendantIDs(groups []model.TaskGroup, root string) []string {
	children := map[string][]string{}
	for _, g := range groups {
		if g.ParentID != nil {
			children[*g.ParentID] = append(children[*g.ParentID], g.ID)
		}
	}
	out := []string{root}
	queue := []string{root}
	seen := map[string]bool{root: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, id := range children[cur] {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
				queue = append(queue, id)
			}
		}
	}
	return out
}

func (s *Service) GroupTasks(groupID string, includeChildren bool) (*GroupTasksResult, error) {
	groups, groupMap, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	group, ok := groupMap[groupID]
	if !ok {
		return nil, errNotFound("Group not found")
	}
	cfg := parseConfig(group.Config)
	if cfg.ResetCron != "" {
		_ = s.repo.Transaction(func(tx *gorm.DB) error {
			_, err := s.purgeResetGroup(tx, group)
			return err
		})
	}
	if cfg.Role == "completed" {
		return s.completedTasksView(group, groups, groupMap)
	}
	ids := []string{groupID}
	if includeChildren {
		ids = s.descendantIDs(groups, groupID)
	}
	idSet := map[string]bool{}
	for _, id := range ids {
		idSet[id] = true
	}
	var members []model.TaskGroupMembership
	if err := s.repo.DB().Where("group_id IN ?", ids).Find(&members).Error; err != nil {
		return nil, err
	}
	cutoff := s.resetCutoff(group)
	order := map[string]string{}
	joined := map[string]time.Time{}
	taskIDs := []string{}
	seen := map[string]bool{}
	for _, m := range members {
		if cutoff != nil && m.GroupID == groupID && m.JoinedAt.Before(*cutoff) {
			continue
		}
		if !seen[m.TaskID] {
			seen[m.TaskID] = true
			taskIDs = append(taskIDs, m.TaskID)
			order[m.TaskID] = m.SortOrder
			joined[m.TaskID] = m.JoinedAt
		} else if m.SortOrder < order[m.TaskID] {
			order[m.TaskID] = m.SortOrder
		}
	}
	tasks := []model.Task{}
	if len(taskIDs) > 0 {
		if err := s.repo.DB().Where("id IN ?", taskIDs).Find(&tasks).Error; err != nil {
			return nil, err
		}
	}
	byID := map[string]model.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	ordered := make([]model.Task, 0, len(tasks))
	for _, id := range taskIDs {
		if t, ok := byID[id]; ok {
			ordered = append(ordered, t)
		}
	}
	if cfg.Role == "completed" {
		sort.SliceStable(ordered, func(i, j int) bool {
			return joined[ordered[i].ID].After(joined[ordered[j].ID])
		})
	} else if cfg.Role == "planned" {
		// Planned view is ordered by due date; the client groups by day.
		sort.SliceStable(ordered, func(i, j int) bool {
			return order[ordered[i].ID] < order[ordered[j].ID]
		})
	} else {
		sort.SliceStable(ordered, func(i, j int) bool {
			return order[ordered[i].ID] < order[ordered[j].ID]
		})
	}
	views, err := s.buildTaskViews(ordered, groups, groupMap, taskViewOpts{sortOrders: order})
	if err != nil {
		return nil, err
	}
	gv, err := s.GetGroup(groupID)
	if err != nil {
		return nil, err
	}
	return &GroupTasksResult{Group: gv, Tasks: views}, nil
}

func (s *Service) completedTasksView(group model.TaskGroup, groups []model.TaskGroup, groupMap map[string]model.TaskGroup) (*GroupTasksResult, error) {
	var allMems []model.TaskGroupMembership
	if err := s.repo.DB().Find(&allMems).Error; err != nil {
		return nil, err
	}
	completed := completedTaskInfo(groups, allMems)
	joined := map[string]time.Time{}
	ids := []string{}
	for taskID, at := range completed {
		ids = append(ids, taskID)
		joined[taskID] = at
	}
	sort.Slice(ids, func(i, j int) bool { return joined[ids[i]].After(joined[ids[j]]) })
	tasks := []model.Task{}
	if len(ids) > 0 {
		if err := s.repo.DB().Where("id IN ?", ids).Find(&tasks).Error; err != nil {
			return nil, err
		}
	}
	byID := map[string]model.Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	ordered := make([]model.Task, 0, len(ids))
	for _, id := range ids {
		if t, ok := byID[id]; ok {
			ordered = append(ordered, t)
		}
	}
	views, err := s.buildTaskViews(ordered, groups, groupMap, taskViewOpts{})
	if err != nil {
		return nil, err
	}
	gv, err := s.GetGroup(group.ID)
	if err != nil {
		return nil, err
	}
	return &GroupTasksResult{Group: gv, Tasks: views}, nil
}

func (s *Service) GetTask(id string) (*TaskView, error) {
	t, err := s.repo.GetTask(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Task not found")
		}
		return nil, err
	}
	groups, groupMap, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	flow := s.flowIndex(groups)
	mems, err := s.repo.TaskMemberships(t.ID)
	if err != nil {
		return nil, err
	}
	atts, err := s.repo.Attachments(t.ID)
	if err != nil {
		return nil, err
	}
	completed := completedTaskInfo(groups, mems)
	var completedAt *time.Time
	if at, ok := completed[t.ID]; ok {
		v := at
		completedAt = &v
	}
	return s.buildTaskView(t, groups, groupMap, flow, mems, atts, completedAt, taskViewOpts{withLogs: true})
}

func normalizeSubtasks(in []model.Subtask) ([]model.Subtask, *AppError) {
	if len(in) > 500 {
		return nil, errBad("INVALID_SUBTASK", "Cannot have more than 500 subtasks")
	}
	out := make([]model.Subtask, 0, len(in))
	for _, item := range in {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			return nil, errBad("INVALID_SUBTASK", "Subtask title cannot be empty")
		}
		if len([]rune(title)) > 1000 {
			return nil, errBad("INVALID_SUBTASK", "Subtask title must be at most 1000 characters")
		}
		out = append(out, model.Subtask{Title: title, Done: item.Done})
	}
	return out, nil
}

func (s *Service) CreateTask(in CreateTaskInput) (*TaskView, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, errBad("INVALID_TITLE", "Task title cannot be empty")
	}
	if len([]rune(title)) > 500 {
		return nil, errBad("INVALID_TITLE", "Task title must be at most 500 characters")
	}
	subtasks, appErr := normalizeSubtasks(in.Subtasks)
	if appErr != nil {
		return nil, appErr
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	targets := []string{}
	seen := map[string]bool{}
	addTarget := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		targets = append(targets, id)
	}
	flow := s.flowIndex(groups)
	targetIsFlowNode := in.GroupID != nil && *in.GroupID != "" && flow.hasGroup(*in.GroupID)
	// New tasks enter the default state only when they are not explicitly
	// created inside a configured flow node.
	if !targetIsFlowNode {
		for _, g := range groups {
			c := parseConfig(g.Config)
			if c.IsDefault && c.Role != "completed" && flow.hasGroup(g.ID) {
				addTarget(g.ID)
			}
		}
	}
	if in.GroupID != nil && *in.GroupID != "" {
		if _, ok := s.groupMap(groups)[*in.GroupID]; !ok {
			return nil, errBad("INVALID_GROUP", "Target group not found")
		}
		addTarget(*in.GroupID)
	}
	now := s.now()
	t := &model.Task{
		ID:        newID(),
		Title:     title,
		Note:      in.Note,
		Subtasks:  subtasksJSON(subtasks),
		CreatedAt: now,
		UpdatedAt: now,
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(t).Error; err != nil {
			return err
		}
		if err := s.repo.AddLog(tx, t.ID, "created", payload(map[string]interface{}{"title": t.Title})); err != nil {
			return err
		}
		for _, gid := range targets {
			order := groupMembershipSort(tx, gid)
			m := model.TaskGroupMembership{TaskID: t.ID, GroupID: gid, SortOrder: order, JoinedAt: now}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
			g := groupByID(groups, gid)
			name := ""
			if g != nil {
				name = g.Name
			}
			if err := s.repo.AddLog(tx, t.ID, "group_added", payload(map[string]interface{}{
				"group_id": gid, "group_name": name,
			})); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(t.ID)
}

func (s *Service) groupMap(groups []model.TaskGroup) map[string]model.TaskGroup {
	m := make(map[string]model.TaskGroup, len(groups))
	for _, g := range groups {
		m[g.ID] = g
	}
	return m
}

func groupByID(groups []model.TaskGroup, id string) *model.TaskGroup {
	for i := range groups {
		if groups[i].ID == id {
			return &groups[i]
		}
	}
	return nil
}

func (s *Service) UpdateTask(id string, in UpdateTaskInput) (*TaskView, error) {
	t, err := s.repo.GetTask(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Task not found")
		}
		return nil, err
	}
	changed := []string{}
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, errBad("INVALID_TITLE", "Task title cannot be empty")
		}
		if title != t.Title {
			t.Title = title
			changed = append(changed, "title")
		}
	}
	if in.Note != nil && *in.Note != t.Note {
		t.Note = *in.Note
		changed = append(changed, "note")
	}
	if in.Subtasks != nil {
		subtasks, appErr := normalizeSubtasks(*in.Subtasks)
		if appErr != nil {
			return nil, appErr
		}
		raw := subtasksJSON(subtasks)
		if raw != t.Subtasks {
			t.Subtasks = raw
			changed = append(changed, "subtasks")
		}
	}
	if len(changed) == 0 {
		return s.GetTask(id)
	}
	t.UpdatedAt = s.now()
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(t).Error; err != nil {
			return err
		}
		return s.debouncedUpdateLog(tx, t.ID, changed)
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(id)
}

func (s *Service) debouncedUpdateLog(tx *gorm.DB, taskID string, changed []string) error {
	now := s.now()
	var last model.TaskChangeLog
	err := tx.Where("task_id = ? AND event_type = ?", taskID, "updated").Order("occurred_at DESC").First(&last).Error
	if err == nil && now.Sub(last.OccurredAt) < time.Minute {
		p := map[string]interface{}{}
		_ = json.Unmarshal([]byte(last.Payload), &p)
		fields := []string{}
		if arr, ok := p["fields"].([]interface{}); ok {
			for _, x := range arr {
				if str, ok := x.(string); ok {
					fields = append(fields, str)
				}
			}
		}
		set := map[string]bool{}
		for _, f := range fields {
			set[f] = true
		}
		for _, f := range changed {
			if !set[f] {
				fields = append(fields, f)
				set[f] = true
			}
		}
		count := 1
		if n, ok := p["count"].(float64); ok {
			count = int(n) + 1
		} else if c, ok := p["count"].(int); ok {
			count = c + 1
		}
		p["fields"] = fields
		p["count"] = count
		return tx.Model(&last).Updates(map[string]interface{}{
			"payload": payload(p), "occurred_at": now,
		}).Error
	}
	return s.repo.AddLog(tx, taskID, "updated", payload(map[string]interface{}{
		"fields": changed, "count": 1,
	}))
}

func (s *Service) DeleteTask(id string) (*map[string]interface{}, error) {
	t, err := s.repo.GetTask(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Task not found")
		}
		return nil, err
	}
	atts, err := s.repo.Attachments(id)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, a := range atts {
		if disk, pathErr := s.attachmentDiskPath(&a); pathErr == nil {
			paths = append(paths, disk)
		}
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("task_id = ?", id).Delete(&model.TaskAttachment{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.TaskGroupMembership{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.TaskChangeLog{}).Error; err != nil {
			return err
		}
		if err := tx.Where("task_id = ?", id).Delete(&model.Notification{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Task{}, "id = ?", t.ID).Error
	})
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		_ = os.Remove(p)
	}
	return &map[string]interface{}{"deleted": true, "id": id}, nil
}

func (s *Service) AdvanceTask(id string, nextGroupID ...string) (*TaskView, error) {
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetTask(id); err != nil {
		return nil, errNotFound("Task not found")
	}
	mems, err := s.repo.TaskMemberships(id)
	if err != nil {
		return nil, err
	}
	flow := s.flowIndex(groups)
	current, node := flow.selectMembership(mems)
	if current == nil || node == nil {
		def := s.defaultStateGroup(groups)
		if def == nil || !flow.hasGroup(def.ID) {
			return nil, errFlow("Task is not in any flow and no default starting group is available")
		}
		return s.AddTaskGroup(id, def.ID)
	}
	if len(node.Next) == 0 {
		return nil, errFlow("Task is already at the final stage of the flow")
	}
	requested := ""
	if len(nextGroupID) > 0 {
		requested = nextGroupID[0]
	}
	if requested == "" {
		if len(node.Next) > 1 {
			opts := flowOptions(flow, node.Next)
			return nil, &AppError{Status: 409, Code: "NEXT_GROUP_REQUIRED", Message: "Please select the next stage", Options: opts}
		}
		requested = node.Next[0]
	}
	valid := false
	for _, n := range node.Next {
		if n == requested {
			valid = true
			break
		}
	}
	if !valid {
		return nil, errBad("INVALID_NEXT_GROUP", "Selected group is not a valid next stage")
	}
	targetNode, ok := flow.Nodes[requested]
	if !ok {
		return nil, errFlow("Next stage has been deleted")
	}
	from := node.Group
	to := targetNode.Group
	now := s.now()
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("task_id = ? AND group_id = ?", id, from.ID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
			return err
		}
		var exists int64
		if err := tx.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", id, to.ID).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			m := model.TaskGroupMembership{TaskID: id, GroupID: to.ID, SortOrder: groupMembershipSort(tx, to.ID), JoinedAt: now}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
		}
		return s.repo.AddLog(tx, id, "group_moved", payload(map[string]interface{}{
			"from_group_id": from.ID, "from_group_name": from.Name,
			"to_group_id": to.ID, "to_group_name": to.Name,
			"flow_id": node.FlowID, "flow_name": node.FlowName,
		}))
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(id)
}

func (s *Service) RevertTask(id string, previousGroupID ...string) (*TaskView, error) {
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.GetTask(id); err != nil {
		return nil, errNotFound("Task not found")
	}
	mems, err := s.repo.TaskMemberships(id)
	if err != nil {
		return nil, err
	}
	flow := s.flowIndex(groups)
	completed := completedMemberships(mems, groups)
	if len(completed) > 0 {
		return s.uncompleteTask(id, mems, completed, flow, groups, previousGroupID...)
	}
	current, node := flow.selectMembership(mems)
	if current == nil || node == nil {
		return nil, errFlow("Task is not in any flow")
	}
	if len(node.Prev) == 0 {
		return nil, errFlow("Task is already at the first stage of the flow")
	}
	requested := ""
	if len(previousGroupID) > 0 {
		requested = previousGroupID[0]
	}
	if requested == "" {
		if len(node.Prev) > 1 {
			opts := flowOptions(flow, node.Prev)
			return nil, &AppError{Status: 409, Code: "PREVIOUS_GROUP_REQUIRED", Message: "Please select the previous stage", Options: opts}
		}
		requested = node.Prev[0]
	}
	valid := false
	for _, p := range node.Prev {
		if p == requested {
			valid = true
			break
		}
	}
	if !valid {
		return nil, errBad("INVALID_PREVIOUS_GROUP", "Selected group is not a valid previous stage")
	}
	targetNode, ok := flow.Nodes[requested]
	if !ok {
		return nil, errFlow("Previous stage has been deleted")
	}
	from := node.Group
	to := targetNode.Group
	now := s.now()
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("task_id = ? AND group_id = ?", id, from.ID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
			return err
		}
		var exists int64
		if err := tx.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", id, to.ID).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			m := model.TaskGroupMembership{TaskID: id, GroupID: to.ID, SortOrder: groupMembershipSort(tx, to.ID), JoinedAt: now}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
		}
		return s.repo.AddLog(tx, id, "group_moved", payload(map[string]interface{}{
			"from_group_id": from.ID, "from_group_name": from.Name,
			"to_group_id": to.ID, "to_group_name": to.Name,
			"direction": "revert", "flow_id": node.FlowID, "flow_name": node.FlowName,
		}))
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(id)
}

// uncompleteTask removes membership in role=completed groups. If the task has
// no remaining active flow node and the completion group itself was a flow
// node, it moves back to the selected predecessor.
func (s *Service) uncompleteTask(id string, mems []model.TaskGroupMembership, completed []model.TaskGroupMembership, flow *flowIndex, groups []model.TaskGroup, previousGroupID ...string) (*TaskView, error) {
	_, activeNode := flow.selectMembership(mems)
	if activeNode != nil && parseConfig(activeNode.Group.Config).Role == "completed" {
		activeNode = nil
	}
	var previous *flowNodeInfo
	requested := ""
	if len(previousGroupID) > 0 {
		requested = previousGroupID[0]
	}
	if activeNode == nil {
		// The completion group itself may be the current flow node.
		_, completionNode := flow.selectMembership(completed)
		if completionNode != nil {
			if len(completionNode.Prev) > 0 {
				if requested == "" {
					if len(completionNode.Prev) > 1 {
						opts := flowOptions(flow, completionNode.Prev)
						return nil, &AppError{Status: 409, Code: "PREVIOUS_GROUP_REQUIRED", Message: "Please select the previous stage", Options: opts}
					}
					requested = completionNode.Prev[0]
				}
				valid := false
				for _, p := range completionNode.Prev {
					if p == requested {
						valid = true
						break
					}
				}
				if !valid {
					return nil, errBad("INVALID_PREVIOUS_GROUP", "Selected group is not a valid previous stage")
				}
				previous = flow.Nodes[requested]
			}
		}
	}
	now := s.now()
	err := s.repo.Transaction(func(tx *gorm.DB) error {
		for _, m := range completed {
			if err := tx.Where("task_id = ? AND group_id = ?", id, m.GroupID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
				return err
			}
			name := ""
			if g := groupByID(groups, m.GroupID); g != nil {
				name = g.Name
			}
			if err := s.repo.AddLog(tx, id, "group_removed", payload(map[string]interface{}{
				"group_id": m.GroupID, "group_name": name, "reason": "reopened",
			})); err != nil {
				return err
			}
		}
		if previous != nil {
			var exists int64
			if err := tx.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", id, previous.Group.ID).Count(&exists).Error; err != nil {
				return err
			}
			if exists == 0 {
				m := model.TaskGroupMembership{TaskID: id, GroupID: previous.Group.ID, SortOrder: groupMembershipSort(tx, previous.Group.ID), JoinedAt: now}
				if err := tx.Create(&m).Error; err != nil {
					return err
				}
			}
			if err := s.repo.AddLog(tx, id, "group_moved", payload(map[string]interface{}{
				"from_group_id": "", "from_group_name": "",
				"to_group_id": previous.Group.ID, "to_group_name": previous.Group.Name,
				"direction": "revert", "flow_id": previous.FlowID, "flow_name": previous.FlowName,
			})); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(id)
}

func flowOptions(flow *flowIndex, ids []string) []flowOption {
	out := make([]flowOption, 0, len(ids))
	for _, id := range ids {
		if n, ok := flow.Nodes[id]; ok {
			out = append(out, flowOption{ID: id, Name: n.Group.Name, Role: parseConfig(n.Group.Config).Role})
		}
	}
	return out
}

func (s *Service) AddTaskGroup(taskID, groupID string) (*TaskView, error) {
	if _, err := s.repo.GetTask(taskID); err != nil {
		return nil, errNotFound("Task not found")
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	group, ok := s.groupMap(groups)[groupID]
	if !ok {
		return nil, errBad("INVALID_GROUP", "Group not found")
	}
	cfg := parseConfig(group.Config)
	flow := s.flowIndex(groups)
	now := s.now()
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		// Joining a flow node replaces any other flow-node membership. A task
		// has exactly one active flow state, while normal lists remain M:N.
		if flow.hasGroup(groupID) {
			targetCompleted := cfg.Role == "completed"
			var flowMems []model.TaskGroupMembership
			if err := tx.Where("task_id = ?", taskID).Find(&flowMems).Error; err != nil {
				return err
			}
			for _, m := range flowMems {
				if m.GroupID == groupID {
					continue
				}
				old, ok := flow.Nodes[m.GroupID]
				if !ok {
					continue
				}
				sameKind := (parseConfig(old.Group.Config).Role == "completed") == targetCompleted
				if !sameKind {
					continue
				}
				if err := tx.Where("task_id = ? AND group_id = ?", taskID, m.GroupID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
					return err
				}
				if err := s.repo.AddLog(tx, taskID, "group_removed", payload(map[string]interface{}{
					"group_id": m.GroupID, "group_name": old.Group.Name, "reason": "flow_replaced",
				})); err != nil {
					return err
				}
			}
		}
		// A task has at most one date group and one reminder group. Joining a
		// new one silently replaces the sibling rule, like MS To Do.
		if cfg.DeadlineAt != "" || cfg.NotifyAt != "" || cfg.NotifyCron != "" {
			var siblingIDs []string
			for _, g := range groups {
				if !sameParent(g.ParentID, group.ParentID) || g.ID == group.ID {
					continue
				}
				sc := parseConfig(g.Config)
				if cfg.DeadlineAt != "" && sc.DeadlineAt != "" {
					siblingIDs = append(siblingIDs, g.ID)
				} else if (cfg.NotifyAt != "" || cfg.NotifyCron != "") && (sc.NotifyAt != "" || sc.NotifyCron != "") {
					siblingIDs = append(siblingIDs, g.ID)
				}
			}
			if len(siblingIDs) > 0 {
				var old []model.TaskGroupMembership
				if err := tx.Where("task_id = ? AND group_id IN ?", taskID, siblingIDs).Find(&old).Error; err != nil {
					return err
				}
				for _, m := range old {
					og := groupByID(groups, m.GroupID)
					if err := tx.Where("task_id = ? AND group_id = ?", taskID, m.GroupID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
						return err
					}
					name := ""
					if og != nil {
						name = og.Name
					}
					if err := s.repo.AddLog(tx, taskID, "group_removed", payload(map[string]interface{}{
						"group_id": m.GroupID, "group_name": name,
					})); err != nil {
						return err
					}
				}
			}
		}
		var exists int64
		if err := tx.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", taskID, groupID).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			m := model.TaskGroupMembership{TaskID: taskID, GroupID: groupID, SortOrder: groupMembershipSort(tx, groupID), JoinedAt: now}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
			if err := s.repo.AddLog(tx, taskID, "group_added", payload(map[string]interface{}{
				"group_id": group.ID, "group_name": group.Name,
			})); err != nil {
				return err
			}
		}
		if cfg.Role == "myday" {
			// Rejoining My Day refreshes its lazy-reset clock.
			tx.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", taskID, groupID).Update("joined_at", now)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(taskID)
}

func (s *Service) RemoveTaskGroup(taskID, groupID string) (*TaskView, error) {
	if _, err := s.repo.GetTask(taskID); err != nil {
		return nil, errNotFound("Task not found")
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	group, ok := s.groupMap(groups)[groupID]
	if !ok {
		return nil, errBad("INVALID_GROUP", "Group not found")
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("task_id = ? AND group_id = ?", taskID, groupID).Delete(&model.TaskGroupMembership{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected > 0 {
			return s.repo.AddLog(tx, taskID, "group_removed", payload(map[string]interface{}{
				"group_id": group.ID, "group_name": group.Name,
			}))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(taskID)
}

func (s *Service) MoveTask(taskID string, in MoveTaskInput) (*TaskView, error) {
	if in.FromGroupID == "" || in.ToGroupID == "" {
		return nil, errBad("INVALID_MOVE", "Both from_group_id and to_group_id are required")
	}
	if in.FromGroupID == in.ToGroupID {
		return s.GetTask(taskID)
	}
	if _, err := s.repo.Membership(taskID, in.FromGroupID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errBad("NOT_IN_GROUP", "Task is not in the source group")
		}
		return nil, err
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	from, ok1 := s.groupMap(groups)[in.FromGroupID]
	to, ok2 := s.groupMap(groups)[in.ToGroupID]
	if !ok1 || !ok2 {
		return nil, errBad("INVALID_GROUP", "Source or target group not found")
	}
	flow := s.flowIndex(groups)
	now := s.now()
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("task_id = ? AND group_id = ?", taskID, in.FromGroupID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
			return err
		}
		if flow.hasGroup(in.ToGroupID) {
			targetNode := flow.Nodes[in.ToGroupID]
			targetCompleted := targetNode != nil && parseConfig(targetNode.Group.Config).Role == "completed"
			var flowMems []model.TaskGroupMembership
			if err := tx.Where("task_id = ?", taskID).Find(&flowMems).Error; err != nil {
				return err
			}
			for _, m := range flowMems {
				old, ok := flow.Nodes[m.GroupID]
				if !ok || m.GroupID == in.ToGroupID {
					continue
				}
				if (parseConfig(old.Group.Config).Role == "completed") != targetCompleted {
					continue
				}
				if err := tx.Where("task_id = ? AND group_id = ?", taskID, m.GroupID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
					return err
				}
			}
		}
		var exists int64
		if err := tx.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", taskID, in.ToGroupID).Count(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			m := model.TaskGroupMembership{TaskID: taskID, GroupID: in.ToGroupID, SortOrder: groupMembershipSort(tx, in.ToGroupID), JoinedAt: now}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
		}
		return s.repo.AddLog(tx, taskID, "group_moved", payload(map[string]interface{}{
			"from_group_id": from.ID, "from_group_name": from.Name,
			"to_group_id": to.ID, "to_group_name": to.Name,
		}))
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(taskID)
}

func (s *Service) UpdateTaskSort(taskID, groupID, order string) (*TaskView, error) {
	if !ValidRank(order) {
		return nil, errBad("INVALID_SORT", "sort_order must be a 12-character base62 sort key")
	}
	_, err := s.repo.Membership(taskID, groupID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errBad("NOT_IN_GROUP", "Task is not in this group")
		}
		return nil, err
	}
	if err := s.repo.DB().Model(&model.TaskGroupMembership{}).
		Where("task_id = ? AND group_id = ?", taskID, groupID).
		Update("sort_order", order).Error; err != nil {
		return nil, err
	}
	return s.GetTask(taskID)
}

func (s *Service) Logs(taskID string) ([]LogView, error) {
	if _, err := s.repo.GetTask(taskID); err != nil {
		return nil, errNotFound("Task not found")
	}
	return s.logsFor(taskID)
}

var _ = fmt.Sprintf

type DropTaskGroupInput struct {
	SourceGroupID string `json:"source_group_id"`
	TargetGroupID string `json:"target_group_id"`
}

func taskGroupAcceptsDrop(role string) bool {
	switch role {
	case "", "list", "state", "completed", "myday", "important":
		return true
	default:
		return false
	}
}

// DropTaskGroup implements the sidebar drop semantics:
//   - a non-flow target is an additive membership;
//   - a flow target always switches the active flow node;
//   - a non-flow source is kept when switching to a flow node;
//   - a flow source is removed when targeting another flow node.
func (s *Service) DropTaskGroup(taskID string, in DropTaskGroupInput) (*TaskView, string, error) {
	if _, err := s.repo.GetTask(taskID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, "", errNotFound("Task not found")
		}
		return nil, "", err
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return nil, "", err
	}
	byID := s.groupMap(groups)
	target, ok := byID[in.TargetGroupID]
	if !ok {
		return nil, "", errBad("INVALID_GROUP", "Target group not found")
	}
	targetCfg := parseConfig(target.Config)
	if !taskGroupAcceptsDrop(targetCfg.Role) {
		return nil, "", errBad("INVALID_DROP_TARGET", "This group does not accept dropped tasks")
	}
	if in.SourceGroupID != "" && in.SourceGroupID == in.TargetGroupID {
		task, err := s.GetTask(taskID)
		return task, "noop", err
	}

	flow := s.flowIndex(groups)
	if !flow.hasGroup(target.ID) {
		task, err := s.AddTaskGroup(taskID, target.ID)
		return task, "added", err
	}

	if source, ok := byID[in.SourceGroupID]; ok && flow.hasGroup(source.ID) {
		if _, err := s.repo.Membership(taskID, source.ID); err == nil {
			task, moveErr := s.MoveTask(taskID, MoveTaskInput{FromGroupID: source.ID, ToGroupID: target.ID})
			return task, "moved", moveErr
		} else if !errors.Is(err, repo.ErrNotFound) {
			return nil, "", err
		}
	}

	// A flow target replaces the active flow node. If the source is a normal
	// group, it remains attached, so this is a flow switch rather than a move.
	hadOtherFlow := false
	memberships, err := s.repo.TaskMemberships(taskID)
	if err != nil {
		return nil, "", err
	}
	for _, m := range memberships {
		if m.GroupID != target.ID && flow.hasGroup(m.GroupID) {
			hadOtherFlow = true
			break
		}
	}
	task, err := s.AddTaskGroup(taskID, target.ID)
	if err != nil {
		return nil, "", err
	}
	if hadOtherFlow {
		return task, "flow_switched", nil
	}
	return task, "added", nil
}

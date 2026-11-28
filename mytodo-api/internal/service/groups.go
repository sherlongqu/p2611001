package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"

	"mytodo/internal/model"
	"mytodo/internal/repo"
)

type CreateGroupInput struct {
	Name      string            `json:"name"`
	ParentID  *string           `json:"parent_id"`
	SortOrder string            `json:"sort_order"`
	Config    model.GroupConfig `json:"config"`
}

type UpdateGroupInput struct {
	Name      *string            `json:"name"`
	ParentID  *string            `json:"parent_id"`
	SortOrder *string            `json:"sort_order"`
	Config    *model.GroupConfig `json:"config"`
	Move      bool               `json:"move"`
}

type EnsureGroupInput struct {
	Name     string            `json:"name"`
	ParentID *string           `json:"parent_id"`
	Config   model.GroupConfig `json:"config"`
}

func (s *Service) ListGroups() ([]GroupView, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	return s.buildGroupViews(groups)
}

func (s *Service) GetGroup(id string) (*GroupView, error) {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Group not found")
		}
		return nil, err
	}
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	views, err := s.buildGroupViews(groups)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.ID == g.ID {
			vv := v
			return &vv, nil
		}
	}
	return nil, errNotFound("Group not found")
}

func validateCron(expr, field string) *AppError {
	if strings.TrimSpace(expr) == "" {
		return nil
	}
	if _, err := cron.ParseStandard(expr); err != nil {
		return errBad("INVALID_CRON", fmt.Sprintf("%s is not a valid 5-field cron expression", field))
	}
	return nil
}

func validateTimes(c model.GroupConfig) *AppError {
	if c.DeadlineAt != "" && parseTimePtr(c.DeadlineAt) == nil {
		return errBad("INVALID_TIME", "deadline_at must be an ISO8601 timestamp")
	}
	if c.NotifyAt != "" && parseTimePtr(c.NotifyAt) == nil {
		return errBad("INVALID_TIME", "notify_at must be an ISO8601 timestamp")
	}
	if e := validateCron(c.ResetCron, "reset_cron"); e != nil {
		return e
	}
	if e := validateCron(c.NotifyCron, "notify_cron"); e != nil {
		return e
	}
	if e := validateCron(c.SpawnCron, "spawn_cron"); e != nil {
		return e
	}
	return nil
}

func (s *Service) CreateGroup(in CreateGroupInput) (*GroupView, string, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, "", errBad("INVALID_NAME", "Group name cannot be empty")
	}
	if len([]rune(in.Name)) > 100 {
		return nil, "", errBad("INVALID_NAME", "Group name must be at most 100 characters")
	}
	if e := validateTimes(in.Config); e != nil {
		return nil, "", e
	}
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, "", err
	}
	var parent *model.TaskGroup
	if in.ParentID != nil && *in.ParentID != "" {
		parent, err = s.repo.GetGroup(*in.ParentID)
		if err != nil {
			return nil, "", errBad("INVALID_PARENT", "Parent group not found")
		}
	}
	if in.Config.NextGroupID != "" {
		if _, ok := s.groupConfigByID(groups, in.Config.NextGroupID); !ok {
			return nil, "", errBad("INVALID_FLOW", "Next flow group not found")
		}
	}
	if in.SortOrder == "" || !ValidRank(in.SortOrder) {
		in.SortOrder = s.nextSiblingSort(groups, in.ParentID)
	}
	cfg := in.Config
	if cfg.Role == "" {
		cfg.Role = "list"
	}
	g := model.TaskGroup{
		ID:        newID(),
		Name:      in.Name,
		ParentID:  in.ParentID,
		SortOrder: in.SortOrder,
		Config:    configJSON(cfg),
		CreatedAt: s.now(),
	}
	if g.ParentID != nil && *g.ParentID == "" {
		g.ParentID = nil
	}
	if parent == nil {
		g.ParentID = nil
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if cfg.Role == "state" && cfg.IsDefault {
			if err := s.clearDefaultStates(tx, ""); err != nil {
				return err
			}
		}
		return tx.Create(&g).Error
	})
	if err != nil {
		return nil, "", err
	}
	view, err := s.GetGroup(g.ID)
	return view, g.ID, err
}

func (s *Service) nextSiblingSort(groups []model.TaskGroup, parentID *string) string {
	last := ""
	for _, g := range groups {
		if (g.ParentID == nil && parentID == nil) || (g.ParentID != nil && parentID != nil && *g.ParentID == *parentID) {
			if g.SortOrder > last {
				last = g.SortOrder
			}
		}
	}
	return AppendRank(last)
}

func (s *Service) clearDefaultStates(tx *gorm.DB, exceptID string) error {
	var groups []model.TaskGroup
	if err := tx.Find(&groups).Error; err != nil {
		return err
	}
	for _, g := range groups {
		if g.ID == exceptID {
			continue
		}
		c := parseConfig(g.Config)
		if c.Role == "state" && c.IsDefault {
			c.IsDefault = false
			if err := tx.Model(&model.TaskGroup{}).Where("id = ?", g.ID).Update("config", configJSON(c)).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) EnsureGroup(in EnsureGroupInput) (*GroupView, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	var parentID *string
	if in.ParentID != nil && *in.ParentID != "" {
		p, err := s.repo.GetGroup(*in.ParentID)
		if err != nil {
			return nil, errBad("INVALID_PARENT", "Parent group not found")
		}
		parentID = &p.ID
	}
	for _, g := range groups {
		if !sameParent(g.ParentID, parentID) {
			continue
		}
		c := parseConfig(g.Config)
		match := false
		if in.Name != "" && g.Name == in.Name {
			match = true
		}
		if !match && in.Config.DeadlineAt != "" && c.DeadlineAt == in.Config.DeadlineAt {
			match = true
		}
		if !match && in.Config.NotifyAt != "" && c.NotifyAt == in.Config.NotifyAt {
			match = true
		}
		if !match && in.Config.NotifyCron != "" && c.NotifyCron == in.Config.NotifyCron && in.Name != "" {
			match = true
		}
		if !match {
			continue
		}
		// Refresh rule fields on an existing date/reminder group.
		if in.Config.DeadlineAt != "" {
			c.DeadlineAt = in.Config.DeadlineAt
		}
		if in.Config.NotifyAt != "" {
			c.NotifyAt = in.Config.NotifyAt
		}
		if in.Config.NotifyCron != "" {
			c.NotifyCron = in.Config.NotifyCron
		}
		if in.Config.Role != "" {
			c.Role = in.Config.Role
		}
		if err := s.repo.DB().Model(&model.TaskGroup{}).Where("id = ?", g.ID).Update("config", configJSON(c)).Error; err != nil {
			return nil, err
		}
		return s.GetGroup(g.ID)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Untitled"
	}
	view, _, err := s.CreateGroup(CreateGroupInput{Name: name, ParentID: parentID, Config: in.Config})
	return view, err
}

func sameParent(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func (s *Service) UpdateGroup(id string, in UpdateGroupInput) (*GroupView, error) {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Group not found")
		}
		return nil, err
	}
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	oldName := g.Name
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return nil, errBad("INVALID_NAME", "Group name cannot be empty")
		}
		g.Name = name
	}
	if in.Move || in.ParentID != nil {
		if err := s.validateParent(groups, id, in.ParentID); err != nil {
			return nil, err
		}
		g.ParentID = in.ParentID
		if g.ParentID != nil && *g.ParentID == "" {
			g.ParentID = nil
		}
		if in.SortOrder == nil {
			last := s.nextSiblingSort(groups, g.ParentID)
			g.SortOrder = last
		}
	}
	if in.SortOrder != nil {
		if !ValidRank(*in.SortOrder) {
			return nil, errBad("INVALID_SORT", "sort_order must be a 12-character base62 sort key")
		}
		g.SortOrder = *in.SortOrder
	}
	if in.Config != nil {
		if e := validateTimes(*in.Config); e != nil {
			return nil, e
		}
		if in.Config.NextGroupID != "" {
			if in.Config.NextGroupID == id {
				return nil, errConflict("FLOW_CYCLE", "Flow chain cannot point to itself")
			}
			if _, ok := s.groupConfigByID(groups, in.Config.NextGroupID); !ok {
				return nil, errBad("INVALID_FLOW", "Next flow group not found")
			}
			if err := s.validateFlowCycle(groups, id, in.Config.NextGroupID); err != nil {
				return nil, err
			}
		}
		c := *in.Config
		if c.Role == "" {
			c.Role = parseConfig(g.Config).Role
		}
		g.Config = configJSON(c)
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		cfg := parseConfig(g.Config)
		if cfg.Role == "state" && cfg.IsDefault {
			if err := s.clearDefaultStates(tx, id); err != nil {
				return err
			}
		}
		return tx.Save(g).Error
	})
	if err != nil {
		return nil, err
	}
	if oldName != g.Name {
		_ = s.renameMenuGroup(oldName, g.Name)
	}
	return s.GetGroup(id)
}

func (s *Service) validateParent(groups []model.TaskGroup, id string, parentID *string) *AppError {
	if parentID == nil || *parentID == "" {
		return nil
	}
	if *parentID == id {
		return errConflict("GROUP_CYCLE", "Cannot move a group under itself")
	}
	byID := map[string]model.TaskGroup{}
	for _, g := range groups {
		byID[g.ID] = g
	}
	cur := parentID
	for step := 0; cur != nil && step < 200; step++ {
		if *cur == id {
			return errConflict("GROUP_CYCLE", "Cannot move a group under its own descendant")
		}
		g, ok := byID[*cur]
		if !ok {
			return errBad("INVALID_PARENT", "Parent group not found")
		}
		cur = g.ParentID
	}
	return nil
}

func (s *Service) validateFlowCycle(groups []model.TaskGroup, id, next string) *AppError {
	byID := map[string]model.TaskGroup{}
	for _, g := range groups {
		byID[g.ID] = g
	}
	cur := next
	seen := map[string]bool{}
	for cur != "" && !seen[cur] {
		if cur == id {
			return errConflict("FLOW_CYCLE", "Flow chain forms a cycle")
		}
		seen[cur] = true
		g, ok := byID[cur]
		if !ok {
			break
		}
		cur = parseConfig(g.Config).NextGroupID
	}
	return nil
}

func (s *Service) DeleteGroup(id string, cascade bool) (map[string]interface{}, error) {
	g, err := s.repo.GetGroup(id)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, errNotFound("Group not found")
		}
		return nil, err
	}
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	childMap := map[string][]model.TaskGroup{}
	for _, x := range groups {
		if x.ParentID != nil {
			childMap[*x.ParentID] = append(childMap[*x.ParentID], x)
		}
	}
	ids := []string{id}
	if cascade {
		queue := []string{id}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, child := range childMap[cur] {
				ids = append(ids, child.ID)
				queue = append(queue, child.ID)
			}
		}
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if !cascade {
			for _, child := range childMap[id] {
				if err := tx.Model(&model.TaskGroup{}).Where("id = ?", child.ID).
					Update("parent_id", g.ParentID).Error; err != nil {
					return err
				}
			}
		}
		if err := tx.Where("group_id IN ?", ids).Delete(&model.TaskGroupMembership{}).Error; err != nil {
			return err
		}
		if err := tx.Where("group_id IN ?", ids).Delete(&model.SchedulerState{}).Error; err != nil {
			return err
		}
		if err := tx.Where("group_id IN ?", ids).Delete(&model.Notification{}).Error; err != nil {
			return err
		}
		// Never delete tasks: only the group and its memberships disappear.
		return tx.Where("id IN ?", ids).Delete(&model.TaskGroup{}).Error
	})
	if err != nil {
		return nil, err
	}
	_ = s.removeGroupsFromFlows(ids)
	for _, id := range ids {
		if g := groupByID(groups, id); g != nil {
			_ = s.removeGroupFromMenu(g.Name)
		}
	}
	return map[string]interface{}{"deleted_group_ids": ids, "tasks_deleted": 0, "reparented_children": len(childMap[id])}, nil
}

func (s *Service) SetFlow(groupIDs []string) ([]GroupView, error) {
	if len(groupIDs) == 0 {
		return nil, errBad("INVALID_FLOW", "At least one group is required")
	}
	seen := map[string]bool{}
	for _, id := range groupIDs {
		if seen[id] {
			return nil, errBad("INVALID_FLOW", "Duplicate group in flow chain")
		}
		seen[id] = true
	}
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	for _, id := range groupIDs {
		if groupByID(groups, id) == nil {
			return nil, errBad("INVALID_FLOW", "Flow group not found")
		}
	}
	cfg, err := s.GetFlowConfig()
	if err != nil {
		return nil, err
	}
	def := cfg.Definition
	if def == nil {
		def = &flowEditorDoc{Version: 1, Flows: []flowEditorFlow{}}
	}
	nodes := map[string]flowEditorNode{}
	for i, id := range groupIDs {
		n := flowEditorNode{Next: []string{}}
		if i < len(groupIDs)-1 {
			n.Next = []string{groupIDs[i+1]}
		}
		nodes[id] = n
	}
	found := false
	for i := range def.Flows {
		if def.Flows[i].ID == "default" {
			def.Flows[i] = flowEditorFlow{ID: "default", Name: "Default Flow", Nodes: nodes}
			found = true
			break
		}
	}
	if !found {
		def.Flows = append(def.Flows, flowEditorFlow{ID: "default", Name: "Default Flow", Nodes: nodes})
	}
	if _, err := s.SaveFlowConfig(def); err != nil {
		return nil, err
	}
	return s.ListGroups()
}

func (s *Service) resetCutoff(g model.TaskGroup) *time.Time {
	c := parseConfig(g.Config)
	if c.ResetCron == "" {
		return nil
	}
	prev, err := previousOccurrence(c.ResetCron, s.now(), s.loc)
	if err != nil {
		return nil
	}
	return &prev
}

func (s *Service) purgeResetGroup(tx *gorm.DB, g model.TaskGroup) (int64, error) {
	cutoff := s.resetCutoff(g)
	if cutoff == nil {
		return 0, nil
	}
	res := tx.Where("group_id = ? AND joined_at < ?", g.ID, *cutoff).Delete(&model.TaskGroupMembership{})
	return res.RowsAffected, res.Error
}

func (s *Service) Suggestions(myDayGroupID string) (map[string]interface{}, error) {
	groups, groupMap, err := s.allGroups()
	if err != nil {
		return nil, err
	}
	myDay, err := s.repo.GetGroup(myDayGroupID)
	if err != nil {
		return nil, errNotFound("Group not found")
	}
	myMembers, err := s.repo.GroupMemberships(myDay.ID)
	if err != nil {
		return nil, err
	}
	inMyDay := map[string]bool{}
	for _, m := range myMembers {
		inMyDay[m.TaskID] = true
	}
	var memberships []model.TaskGroupMembership
	if err := s.repo.DB().Find(&memberships).Error; err != nil {
		return nil, err
	}
	terminalTasks := completedTaskInfo(groups, memberships)

	yesterdayStart := s.startOfDay(s.now()).Add(-24 * time.Hour)
	todayStart := s.startOfDay(s.now())
	cutoff := todayStart
	candidateYesterday := map[string]bool{}
	var logs []model.TaskChangeLog
	if err := s.repo.DB().Where("occurred_at >= ? AND occurred_at < ?", yesterdayStart, cutoff).Find(&logs).Error; err != nil {
		return nil, err
	}
	myDayName := myDay.Name
	for _, l := range logs {
		if l.EventType != "group_added" {
			continue
		}
		p := map[string]interface{}{}
		_ = json.Unmarshal([]byte(l.Payload), &p)
		if gid, ok := p["group_id"].(string); ok && gid == myDay.ID {
			candidateYesterday[l.TaskID] = true
		}
	}

	dueTasks := map[string]bool{}
	dateGroups := map[string]*time.Time{}
	for _, g := range groups {
		c := parseConfig(g.Config)
		if c.DeadlineAt == "" {
			continue
		}
		at := parseTimePtr(c.DeadlineAt)
		if at == nil || at.After(s.endOfDay(s.now())) {
			continue
		}
		dateGroups[g.ID] = at
	}
	for _, m := range memberships {
		if _, ok := dateGroups[m.GroupID]; ok {
			dueTasks[m.TaskID] = true
		}
	}

	var yesterdayIDs, dueIDs []string
	for id := range candidateYesterday {
		if inMyDay[id] {
			continue
		}
		if _, done := terminalTasks[id]; done {
			continue
		}
		yesterdayIDs = append(yesterdayIDs, id)
	}
	for id := range dueTasks {
		if inMyDay[id] {
			continue
		}
		if _, done := terminalTasks[id]; done {
			continue
		}
		dueIDs = append(dueIDs, id)
	}
	load := func(ids []string) ([]TaskView, error) {
		if len(ids) == 0 {
			return []TaskView{}, nil
		}
		var tasks []model.Task
		if err := s.repo.DB().Where("id IN ?", ids).Find(&tasks).Error; err != nil {
			return nil, err
		}
		views, err := s.buildTaskViews(tasks, groups, groupMap, taskViewOpts{})
		if err != nil {
			return nil, err
		}
		sort.SliceStable(views, func(i, j int) bool {
			if views[i].DueAt != nil && views[j].DueAt != nil {
				return views[i].DueAt.Before(*views[j].DueAt)
			}
			return views[i].UpdatedAt.After(views[j].UpdatedAt)
		})
		return views, nil
	}
	y, err := load(yesterdayIDs)
	if err != nil {
		return nil, err
	}
	d, err := load(dueIDs)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"my_day_group": myDayName,
		"yesterday":    y,
		"due":          d,
		"generated_at": s.now(),
	}, nil
}

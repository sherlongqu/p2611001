package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"mytodo/internal/model"
)

const flowSettingKey = "flow_graph_v1"

// Canonical on-disk representation. Group IDs are used as node keys so that
// renaming a task group does not break the graph.
type flowNodeDef struct {
	Next []string `json:"next"`
}

type flowDef struct {
	ID    string                 `json:"id"`
	Name  string                 `json:"name"`
	Nodes map[string]flowNodeDef `json:"nodes"`
}

type flowDoc struct {
	Version int       `json:"version"`
	Flows   []flowDef `json:"flows"`
}

// Editor representation: node keys and next references may be group names or
// IDs. Names are emitted when unique, making the JSON practical to edit.
type flowEditorNode struct {
	Next []string `json:"next"`
}

func (n *flowEditorNode) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "[") {
		var next []string
		if err := json.Unmarshal(data, &next); err != nil {
			return err
		}
		n.Next = next
		return nil
	}
	type alias flowEditorNode
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*n = flowEditorNode(a)
	return nil
}

type flowEditorFlow struct {
	ID    string                    `json:"id,omitempty"`
	Name  string                    `json:"name"`
	Nodes map[string]flowEditorNode `json:"nodes"`
}

type flowEditorDoc struct {
	Version int              `json:"version"`
	Flows   []flowEditorFlow `json:"flows"`
}

type FlowGroupOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type flowOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type flowNodeInfo struct {
	Group    model.TaskGroup
	FlowID   string
	FlowName string
	Next     []string
	Prev     []string
}

type flowInfo struct {
	ID    string
	Name  string
	Nodes []string
}

type flowIndex struct {
	Nodes map[string]*flowNodeInfo
	Flows []flowInfo
}

func (f *flowIndex) hasGroup(id string) bool {
	if f == nil {
		return false
	}
	_, ok := f.Nodes[id]
	return ok
}

func (f *flowIndex) nodeIDs() []string {
	if f == nil {
		return nil
	}
	out := make([]string, 0, len(f.Nodes))
	for id := range f.Nodes {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (f *flowIndex) selectMembership(memberships []model.TaskGroupMembership) (*model.TaskGroupMembership, *flowNodeInfo) {
	if f == nil || len(memberships) == 0 {
		return nil, nil
	}
	var best *model.TaskGroupMembership
	var bestNode *flowNodeInfo
	for i := range memberships {
		m := &memberships[i]
		node, ok := f.Nodes[m.GroupID]
		if !ok {
			continue
		}
		if best == nil {
			best, bestNode = m, node
			continue
		}
		// Prefer an active flow node over a completed group, then a business
		// flow over the hidden default workflow, then the most recent join.
		bestCompleted := parseConfig(bestNode.Group.Config).Role == "completed"
		nodeCompleted := parseConfig(node.Group.Config).Role == "completed"
		if bestCompleted != nodeCompleted {
			if bestCompleted {
				best, bestNode = m, node
			}
			continue
		}
		if bestNode.FlowID == "default" && node.FlowID != "default" {
			best, bestNode = m, node
			continue
		}
		if bestNode.FlowID != "default" && node.FlowID == "default" {
			continue
		}
		if m.JoinedAt.After(best.JoinedAt) {
			best, bestNode = m, node
		}
	}
	return best, bestNode
}

func (f *flowIndex) stateView(memberships []model.TaskGroupMembership) *StateView {
	m, node := f.selectMembership(memberships)
	if m == nil || node == nil {
		return nil
	}
	next := make([]flowOption, 0, len(node.Next))
	for _, id := range node.Next {
		if n, ok := f.Nodes[id]; ok {
			next = append(next, flowOption{ID: id, Name: n.Group.Name, Role: parseConfig(n.Group.Config).Role})
		}
	}
	prev := make([]flowOption, 0, len(node.Prev))
	for _, id := range node.Prev {
		if n, ok := f.Nodes[id]; ok {
			prev = append(prev, flowOption{ID: id, Name: n.Group.Name, Role: parseConfig(n.Group.Config).Role})
		}
	}
	role := parseConfig(node.Group.Config).Role
	return &StateView{
		GroupID:        m.GroupID,
		Name:           node.Group.Name,
		Role:           role,
		FlowID:         node.FlowID,
		FlowName:       node.FlowName,
		NextGroups:     next,
		PreviousGroups: prev,
	}
}

// completedMemberships filters memberships that point at role=completed groups.
func completedMemberships(memberships []model.TaskGroupMembership, groups []model.TaskGroup) []model.TaskGroupMembership {
	completedGroups := map[string]bool{}
	for _, g := range groups {
		if parseConfig(g.Config).Role == "completed" {
			completedGroups[g.ID] = true
		}
	}
	out := make([]model.TaskGroupMembership, 0)
	for _, m := range memberships {
		if completedGroups[m.GroupID] {
			out = append(out, m)
		}
	}
	return out
}

// completedTaskInfo returns the latest completion-group join time for each
// task. Completion is represented only by membership in a role=completed task
// group; flow nodes carry no completion flag.
func completedTaskInfo(groups []model.TaskGroup, memberships []model.TaskGroupMembership) map[string]time.Time {
	out := map[string]time.Time{}
	for _, m := range completedMemberships(memberships, groups) {
		if prev, ok := out[m.TaskID]; !ok || m.JoinedAt.After(prev) {
			out[m.TaskID] = m.JoinedAt
		}
	}
	return out
}

func (s *Service) loadFlowDoc() (*flowDoc, bool, error) {
	var setting model.AppSetting
	res := s.repo.DB().Limit(1).Find(&setting, "key = ?", flowSettingKey)
	if res.Error != nil {
		return nil, false, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, false, nil
	}
	var doc flowDoc
	if err := json.Unmarshal([]byte(setting.Value), &doc); err != nil {
		return nil, false, err
	}
	return &doc, true, nil
}

func (s *Service) defaultFlowDoc(groups []model.TaskGroup) *flowDoc {
	nodes := map[string]flowNodeDef{}
	stateIDs := map[string]bool{}
	for _, g := range groups {
		c := parseConfig(g.Config)
		if c.Role == "state" || c.Role == "completed" {
			stateIDs[g.ID] = true
		}
	}
	if len(stateIDs) == 0 {
		return &flowDoc{Version: 1, Flows: []flowDef{}}
	}
	for _, g := range groups {
		if !stateIDs[g.ID] {
			continue
		}
		c := parseConfig(g.Config)
		next := ""
		if c.NextGroupID != "" && stateIDs[c.NextGroupID] {
			next = c.NextGroupID
		}
		node := flowNodeDef{}
		if next != "" {
			node.Next = []string{next}
		}
		nodes[g.ID] = node
	}
	return &flowDoc{Version: 1, Flows: []flowDef{{
		ID: "default", Name: "Default Flow", Nodes: nodes,
	}}}
}

func (s *Service) ensureFlowDoc(groups []model.TaskGroup) (*flowDoc, error) {
	doc, ok, err := s.loadFlowDoc()
	if err != nil {
		return nil, err
	}
	if ok && doc != nil {
		return doc, nil
	}
	doc = s.defaultFlowDoc(groups)
	b, _ := json.Marshal(doc)
	setting := model.AppSetting{Key: flowSettingKey, Value: string(b), UpdatedAt: s.now()}
	if err := s.repo.DB().Save(&setting).Error; err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *Service) EnsureFlows() error {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return err
	}
	var setting model.AppSetting
	res := s.repo.DB().Limit(1).Find(&setting, "key = ?", flowSettingKey)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 && strings.Contains(setting.Value, "\"done\"") {
		return s.migrateLegacyDone(groups, setting.Value)
	}
	_, err = s.ensureFlowDoc(groups)
	return err
}

type legacyFlowNode struct {
	Next []string `json:"next"`
	Done bool     `json:"done"`
}

type legacyFlowDoc struct {
	Flows []struct {
		ID    string                    `json:"id"`
		Name  string                    `json:"name"`
		Nodes map[string]legacyFlowNode `json:"nodes"`
	} `json:"flows"`
}

// migrateLegacyDone is a one-time bridge from the old per-node done flag to
// completion-group membership. It preserves tasks that were completed under
// the old model, then rewrites the flow JSON without any done fields.
func (s *Service) migrateLegacyDone(groups []model.TaskGroup, raw string) error {
	var legacy legacyFlowDoc
	_ = json.Unmarshal([]byte(raw), &legacy)
	var doc flowDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return err
	}
	doneIDs := map[string]bool{}
	for _, f := range legacy.Flows {
		for gid, n := range f.Nodes {
			if n.Done {
				doneIDs[gid] = true
			}
		}
	}
	var completedGroup *model.TaskGroup
	for i := range groups {
		if parseConfig(groups[i].Config).Role == "completed" {
			completedGroup = &groups[i]
			break
		}
	}
	now := s.now()
	return s.repo.Transaction(func(tx *gorm.DB) error {
		if completedGroup != nil && len(doneIDs) > 0 {
			ids := make([]string, 0, len(doneIDs))
			for id := range doneIDs {
				ids = append(ids, id)
			}
			var mems []model.TaskGroupMembership
			if err := tx.Where("group_id IN ?", ids).Find(&mems).Error; err != nil {
				return err
			}
			var all []model.TaskGroupMembership
			if err := tx.Find(&all).Error; err != nil {
				return err
			}
			alreadyCompleted := map[string]bool{}
			for _, m := range all {
				if g := groupByID(groups, m.GroupID); g != nil && parseConfig(g.Config).Role == "completed" {
					alreadyCompleted[m.TaskID] = true
				}
			}
			seen := map[string]bool{}
			for _, m := range mems {
				if seen[m.TaskID] || alreadyCompleted[m.TaskID] {
					continue
				}
				// If the old done node itself is a completion group, the task
				// is already complete and needs no extra membership.
				if nodeGroup := groupByID(groups, m.GroupID); nodeGroup != nil && parseConfig(nodeGroup.Config).Role == "completed" {
					seen[m.TaskID] = true
					continue
				}
				seen[m.TaskID] = true
				add := model.TaskGroupMembership{
					TaskID: m.TaskID, GroupID: completedGroup.ID,
					SortOrder: groupMembershipSort(tx, completedGroup.ID), JoinedAt: now,
				}
				if err := tx.Create(&add).Error; err != nil {
					return err
				}
			}
		}
		b, _ := json.Marshal(&doc)
		return tx.Save(&model.AppSetting{Key: flowSettingKey, Value: string(b), UpdatedAt: now}).Error
	})
}

func (s *Service) flowIndex(groups []model.TaskGroup) *flowIndex {
	doc, ok, err := s.loadFlowDoc()
	if err != nil || !ok {
		doc = s.defaultFlowDoc(groups)
	}
	return buildFlowIndex(doc, groups)
}

func buildFlowIndex(doc *flowDoc, groups []model.TaskGroup) *flowIndex {
	byID := map[string]model.TaskGroup{}
	for _, g := range groups {
		byID[g.ID] = g
	}
	idx := &flowIndex{Nodes: map[string]*flowNodeInfo{}}
	if doc == nil {
		return idx
	}
	for _, f := range doc.Flows {
		info := flowInfo{ID: f.ID, Name: f.Name}
		for gid, n := range f.Nodes {
			g, ok := byID[gid]
			if !ok {
				continue
			}
			node := &flowNodeInfo{Group: g, FlowID: f.ID, FlowName: f.Name}
			for _, next := range n.Next {
				if _, exists := f.Nodes[next]; exists {
					if _, groupExists := byID[next]; groupExists {
						node.Next = append(node.Next, next)
					}
				}
			}
			sort.Slice(node.Next, func(i, j int) bool {
				return byID[node.Next[i]].SortOrder < byID[node.Next[j]].SortOrder
			})
			idx.Nodes[gid] = node
			info.Nodes = append(info.Nodes, gid)
		}
		idx.Flows = append(idx.Flows, info)
	}
	for id, node := range idx.Nodes {
		for _, next := range node.Next {
			if child, ok := idx.Nodes[next]; ok {
				child.Prev = append(child.Prev, id)
			}
		}
	}
	for _, node := range idx.Nodes {
		sort.Slice(node.Prev, func(i, j int) bool {
			return byID[node.Prev[i]].SortOrder < byID[node.Prev[j]].SortOrder
		})
	}
	return idx
}

var flowSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugFlowID(s string, fallback string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = flowSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return fallback
	}
	return s
}

func (s *Service) flowEditorView(doc *flowDoc, groups []model.TaskGroup) *flowEditorDoc {
	nameCount := map[string]int{}
	for _, g := range groups {
		nameCount[g.Name]++
	}
	key := func(g model.TaskGroup) string {
		if nameCount[g.Name] == 1 {
			return g.Name
		}
		return g.ID
	}
	if doc == nil {
		return &flowEditorDoc{Version: 1, Flows: []flowEditorFlow{}}
	}
	out := &flowEditorDoc{Version: 1, Flows: []flowEditorFlow{}}
	byID := map[string]model.TaskGroup{}
	for _, g := range groups {
		byID[g.ID] = g
	}
	for _, f := range doc.Flows {
		ef := flowEditorFlow{ID: f.ID, Name: f.Name, Nodes: map[string]flowEditorNode{}}
		for gid, n := range f.Nodes {
			g, ok := byID[gid]
			if !ok {
				continue
			}
			en := flowEditorNode{}
			for _, next := range n.Next {
				if ng, ok := byID[next]; ok {
					en.Next = append(en.Next, key(ng))
				}
			}
			if en.Next == nil {
				en.Next = []string{}
			}
			ef.Nodes[key(g)] = en
		}
		out.Flows = append(out.Flows, ef)
	}
	return out
}

// FlowConfigView is the response of GET /flows.
type FlowConfigView struct {
	Definition *flowEditorDoc    `json:"definition"`
	Groups     []FlowGroupOption `json:"groups"`
	Validation string            `json:"validation,omitempty"`
}

type FlowConfigInput = flowEditorDoc

func (s *Service) GetFlowConfig() (*FlowConfigView, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	doc, err := s.ensureFlowDoc(groups)
	if err != nil {
		return nil, err
	}
	opts := make([]FlowGroupOption, 0, len(groups))
	for _, g := range groups {
		c := parseConfig(g.Config)
		opts = append(opts, FlowGroupOption{ID: g.ID, Name: g.Name, Role: c.Role})
	}
	sort.Slice(opts, func(i, j int) bool { return opts[i].Name < opts[j].Name })
	return &FlowConfigView{Definition: s.flowEditorView(doc, groups), Groups: opts}, nil
}

func (s *Service) resolveFlowRef(ref string, groups []model.TaskGroup) (*model.TaskGroup, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errBad("INVALID_FLOW", "Flow node cannot be empty")
	}
	for i := range groups {
		if groups[i].ID == ref {
			return &groups[i], nil
		}
	}
	var matches []model.TaskGroup
	for _, g := range groups {
		if g.Name == ref {
			matches = append(matches, g)
		}
	}
	if len(matches) == 1 {
		return &matches[0], nil
	}
	if len(matches) > 1 {
		return nil, errBad("AMBIGUOUS_GROUP", fmt.Sprintf("Group name %q is ambiguous; please use the group ID in JSON", ref))
	}
	return nil, errBad("UNKNOWN_GROUP", fmt.Sprintf("Group %q not found", ref))
}

func allowedFlowRole(role string) bool {
	return role == "list" || role == "state" || role == "completed"
}

func validateFlowGraph(def *flowDoc, groups []model.TaskGroup) *AppError {
	if len(def.Flows) == 0 {
		return errBad("EMPTY_FLOW", "At least one flow must be defined")
	}
	seenGroups := map[string]string{}
	flowIDs := map[string]bool{}
	for fi := range def.Flows {
		f := &def.Flows[fi]
		f.ID = strings.TrimSpace(f.ID)
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" || len([]rune(f.Name)) > 100 {
			return errBad("INVALID_FLOW", "Flow name cannot be empty and must be at most 100 characters")
		}
		if f.ID == "" {
			f.ID = fmt.Sprintf("flow-%d", fi+1)
		}
		if flowIDs[f.ID] {
			return errBad("INVALID_FLOW", fmt.Sprintf("Duplicate flow ID %q", f.ID))
		}
		flowIDs[f.ID] = true
		if len(f.Nodes) == 0 {
			return errBad("EMPTY_FLOW", fmt.Sprintf("Flow %q must have at least one node", f.Name))
		}
		for gid, n := range f.Nodes {
			if _, ok := seenGroups[gid]; ok {
				return errBad("DUPLICATE_FLOW_GROUP", "A group cannot appear in multiple flows")
			}
			seenGroups[gid] = f.ID
			for _, next := range n.Next {
				if _, ok := f.Nodes[next]; !ok {
					return errBad("INVALID_FLOW", fmt.Sprintf("Next node in flow %q must also be in the same flow's nodes", f.Name))
				}
			}
		}
		// Cycle detection.
		state := map[string]int{}
		var visit func(string) *AppError
		visit = func(id string) *AppError {
			if state[id] == 1 {
				return errBad("FLOW_CYCLE", fmt.Sprintf("Cycle detected in flow %q", f.Name))
			}
			if state[id] == 2 {
				return nil
			}
			state[id] = 1
			for _, next := range f.Nodes[id].Next {
				if e := visit(next); e != nil {
					return e
				}
			}
			state[id] = 2
			return nil
		}
		for id := range f.Nodes {
			if e := visit(id); e != nil {
				return e
			}
		}
	}
	return nil
}

func (s *Service) canonicalizeFlow(editor *flowEditorDoc, groups []model.TaskGroup) (*flowDoc, *AppError) {
	if editor == nil {
		return nil, errBad("INVALID_JSON", "Missing flow definition")
	}
	if editor.Version != 0 && editor.Version != 1 {
		return nil, errBad("INVALID_FLOW", "version must be 1")
	}
	if len(editor.Flows) == 0 {
		return nil, errBad("EMPTY_FLOW", "At least one flow must be defined")
	}
	def := &flowDoc{Version: 1}
	usedIDs := map[string]bool{}
	for fi, ef := range editor.Flows {
		name := strings.TrimSpace(ef.Name)
		if name == "" {
			return nil, errBad("INVALID_FLOW", "Flow name cannot be empty")
		}
		id := strings.TrimSpace(ef.ID)
		if id == "" {
			id = slugFlowID(name, fmt.Sprintf("flow-%d", fi+1))
		}
		base := id
		for n := 2; usedIDs[id]; n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		usedIDs[id] = true
		if len(ef.Nodes) == 0 {
			return nil, errBad("EMPTY_FLOW", fmt.Sprintf("Flow %q must have at least one node", name))
		}
		f := flowDef{ID: id, Name: name, Nodes: map[string]flowNodeDef{}}
		for ref, en := range ef.Nodes {
			g, err := s.resolveFlowRef(ref, groups)
			if err != nil {
				return nil, asAppError(err)
			}
			if !allowedFlowRole(parseConfig(g.Config).Role) {
				return nil, errBad("INVALID_FLOW_GROUP", fmt.Sprintf("%q is a system or container group and cannot be used as a flow node", g.Name))
			}
			next := []string{}
			seenNext := map[string]bool{}
			for _, nr := range en.Next {
				ng, err := s.resolveFlowRef(nr, groups)
				if err != nil {
					return nil, asAppError(err)
				}
				if !seenNext[ng.ID] {
					seenNext[ng.ID] = true
					next = append(next, ng.ID)
				}
			}
			f.Nodes[g.ID] = flowNodeDef{Next: next}
		}
		def.Flows = append(def.Flows, f)
	}
	if e := validateFlowGraph(def, groups); e != nil {
		return nil, e
	}
	return def, nil
}

func asAppError(err error) *AppError {
	var ae *AppError
	if errors.As(err, &ae) {
		return ae
	}
	return &AppError{Status: 500, Code: "INTERNAL_ERROR", Message: "Failed to save flows"}
}

func (s *Service) SaveFlowConfig(editor *flowEditorDoc) (*FlowConfigView, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, err
	}
	def, appErr := s.canonicalizeFlow(editor, groups)
	if appErr != nil {
		return nil, appErr
	}
	b, _ := json.Marshal(def)
	setting := model.AppSetting{Key: flowSettingKey, Value: string(b), UpdatedAt: s.now()}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&setting).Error; err != nil {
			return err
		}
		idx := buildFlowIndex(def, groups)
		return normalizeTaskFlowMemberships(tx, idx, s.now())
	})
	if err != nil {
		return nil, err
	}
	return s.GetFlowConfig()
}

// normalizeTaskFlowMemberships keeps at most one active flow node and one
// completion-group membership per task. Completion membership can coexist with
// an active flow node; this is what allows a hidden "completed" group to act as
// a status flag without stealing the task's current flow position.
func normalizeTaskFlowMemberships(tx *gorm.DB, idx *flowIndex, now time.Time) error {
	ids := idx.nodeIDs()
	if len(ids) == 0 {
		return nil
	}
	var mems []model.TaskGroupMembership
	if err := tx.Where("group_id IN ?", ids).Order("joined_at DESC").Find(&mems).Error; err != nil {
		return err
	}
	byTask := map[string][]model.TaskGroupMembership{}
	for _, m := range mems {
		byTask[m.TaskID] = append(byTask[m.TaskID], m)
	}
	for _, list := range byTask {
		if len(list) < 2 {
			continue
		}
		keepActive := ""
		keepCompleted := ""
		for _, m := range list {
			node, ok := idx.Nodes[m.GroupID]
			if !ok {
				continue
			}
			if parseConfig(node.Group.Config).Role == "completed" {
				if keepCompleted == "" {
					keepCompleted = m.GroupID
				}
			} else if keepActive == "" {
				keepActive = m.GroupID
			}
		}
		for _, m := range list {
			if m.GroupID == keepActive || m.GroupID == keepCompleted {
				continue
			}
			if err := tx.Where("task_id = ? AND group_id = ?", m.TaskID, m.GroupID).Delete(&model.TaskGroupMembership{}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) normalizeAfterFlowChange() error {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return err
	}
	doc, err := s.ensureFlowDoc(groups)
	if err != nil {
		return err
	}
	idx := buildFlowIndex(doc, groups)
	return s.repo.Transaction(func(tx *gorm.DB) error {
		return normalizeTaskFlowMemberships(tx, idx, s.now())
	})
}

func (s *Service) removeGroupsFromFlows(groupsToRemove []string) error {
	doc, ok, err := s.loadFlowDoc()
	if err != nil || !ok {
		return err
	}
	remove := map[string]bool{}
	for _, id := range groupsToRemove {
		remove[id] = true
	}
	changed := false
	out := flowDoc{Version: 1, Flows: []flowDef{}}
	for _, f := range doc.Flows {
		nodes := map[string]flowNodeDef{}
		for gid, n := range f.Nodes {
			if remove[gid] {
				changed = true
				continue
			}
			next := []string{}
			for _, id := range n.Next {
				if !remove[id] {
					next = append(next, id)
				} else {
					changed = true
				}
			}
			nodes[gid] = flowNodeDef{Next: next}
		}
		if len(nodes) > 0 {
			out.Flows = append(out.Flows, flowDef{ID: f.ID, Name: f.Name, Nodes: nodes})
		}
	}
	if !changed {
		return nil
	}
	b, _ := json.Marshal(&out)
	setting := model.AppSetting{Key: flowSettingKey, Value: string(b), UpdatedAt: s.now()}
	return s.repo.DB().Save(&setting).Error
}

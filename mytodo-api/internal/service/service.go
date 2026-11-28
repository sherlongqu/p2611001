package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"mytodo/internal/model"
	"mytodo/internal/repo"
)

type AppError struct {
	Status  int
	Code    string
	Message string
	Options interface{}
}

func (e *AppError) Error() string { return e.Message }

func errBad(code, message string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: code, Message: message}
}

func errNotFound(message string) *AppError {
	return &AppError{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: message}
}

func errConflict(code, message string) *AppError {
	return &AppError{Status: http.StatusConflict, Code: code, Message: message}
}

func errFlow(message string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: "FLOW_TERMINAL", Message: message}
}

type Service struct {
	repo      *repo.Repository
	uploadDir string
	loc       *time.Location
	webhook   string
}

func New(r *repo.Repository, uploadDir string, loc *time.Location, webhook string) *Service {
	if loc == nil {
		loc = time.Local
	}
	return &Service{repo: r, uploadDir: uploadDir, loc: loc, webhook: webhook}
}

func (s *Service) Repo() *repo.Repository   { return s.repo }
func (s *Service) Location() *time.Location { return s.loc }
func (s *Service) UploadDir() string        { return s.uploadDir }
func (s *Service) WebhookURL() string       { return s.webhook }

func newID() string { return uuid.NewString() }

func (s *Service) now() time.Time { return time.Now().In(s.loc) }

func parseConfig(raw string) model.GroupConfig {
	var c model.GroupConfig
	if strings.TrimSpace(raw) == "" {
		return c
	}
	_ = json.Unmarshal([]byte(raw), &c)
	return c
}

func configJSON(c model.GroupConfig) string {
	b, _ := json.Marshal(c)
	return string(b)
}

func parseSubtasks(raw string) []model.Subtask {
	out := []model.Subtask{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		out = []model.Subtask{}
	}
	return out
}

func subtasksJSON(st []model.Subtask) string {
	if st == nil {
		st = []model.Subtask{}
	}
	b, _ := json.Marshal(st)
	return string(b)
}

func parseTimePtr(raw string) *time.Time {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t
		}
	}
	return nil
}

func (s *Service) startOfDay(t time.Time) time.Time {
	t = t.In(s.loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.loc)
}

func (s *Service) endOfDay(t time.Time) time.Time {
	return s.startOfDay(t).Add(24*time.Hour - time.Nanosecond)
}

// GroupView is the public shape of a task group, with counts attached.
type GroupView struct {
	ID         string            `json:"id"`
	ParentID   *string           `json:"parent_id"`
	Name       string            `json:"name"`
	SortOrder  string            `json:"sort_order"`
	Config     model.GroupConfig `json:"config"`
	CreatedAt  time.Time         `json:"created_at"`
	TaskCount  int64             `json:"task_count"`
	TotalCount int64             `json:"total_count"`
	Depth      int               `json:"depth"`
}

type GroupRef struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	ParentID  *string           `json:"parent_id,omitempty"`
	SortOrder string            `json:"sort_order"`
	Config    model.GroupConfig `json:"config"`
}

type StateView struct {
	GroupID        string       `json:"group_id"`
	Name           string       `json:"name"`
	Role           string       `json:"role"`
	FlowID         string       `json:"flow_id"`
	FlowName       string       `json:"flow_name"`
	NextGroups     []flowOption `json:"next_groups"`
	PreviousGroups []flowOption `json:"previous_groups"`
}

type AttachmentView struct {
	ID         string    `json:"id"`
	FileName   string    `json:"file_name"`
	MimeType   string    `json:"mime_type"`
	FileSize   int64     `json:"file_size"`
	UploadedAt time.Time `json:"uploaded_at"`
	URL        string    `json:"url"`
}

type TaskView struct {
	ID              string           `json:"id"`
	Title           string           `json:"title"`
	Subtasks        []model.Subtask  `json:"subtasks"`
	Note            string           `json:"note"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	Groups          []GroupRef       `json:"groups"`
	State           *StateView       `json:"state"`
	Completed       bool             `json:"completed"`
	CompletedAt     *time.Time       `json:"completed_at"`
	DueAt           *time.Time       `json:"due_at"`
	DueGroupID      string           `json:"due_group_id"`
	DueGroupName    string           `json:"due_group_name"`
	ReminderAt      *time.Time       `json:"reminder_at"`
	ReminderCron    string           `json:"reminder_cron"`
	NotifyGroupID   string           `json:"notify_group_id"`
	RepeatCron      string           `json:"repeat_cron"`
	RepeatGroupID   string           `json:"repeat_group_id"`
	Important       bool             `json:"important"`
	MyDay           bool             `json:"my_day"`
	AttachmentCount int              `json:"attachment_count"`
	Attachments     []AttachmentView `json:"attachments"`
	SortOrder       string           `json:"sort_order"`
	Logs            []LogView        `json:"logs"`
}

type LogView struct {
	ID         string                 `json:"id"`
	EventType  string                 `json:"event_type"`
	Payload    map[string]interface{} `json:"payload"`
	OccurredAt time.Time              `json:"occurred_at"`
}

func (s *Service) allGroups() ([]model.TaskGroup, map[string]model.TaskGroup, error) {
	groups, err := s.repo.ListGroups()
	if err != nil {
		return nil, nil, err
	}
	m := make(map[string]model.TaskGroup, len(groups))
	for _, g := range groups {
		m[g.ID] = g
	}
	return groups, m, nil
}

func (s *Service) buildGroupViews(groups []model.TaskGroup) ([]GroupView, error) {
	type counts struct{ active, total int64 }
	countMap := map[string]*counts{}
	for _, g := range groups {
		countMap[g.ID] = &counts{}
	}
	// Completion is membership in a role=completed group. Count direct
	// memberships, but never count a task as active after it has joined a
	// completion group.
	var memberships []model.TaskGroupMembership
	if err := s.repo.DB().Find(&memberships).Error; err != nil {
		return nil, err
	}
	completedInfo := completedTaskInfo(groups, memberships)
	for _, m := range memberships {
		if c, ok := countMap[m.GroupID]; ok {
			c.total++
			if _, done := completedInfo[m.TaskID]; !done {
				c.active++
			}
		}
	}
	completedCount := int64(len(completedInfo))
	groupMap := map[string]model.TaskGroup{}
	for _, g := range groups {
		groupMap[g.ID] = g
	}
	depth := func(g model.TaskGroup) int {
		d, cur := 0, g
		for cur.ParentID != nil && d < 50 {
			parent, ok := groupMap[*cur.ParentID]
			if !ok {
				break
			}
			d++
			cur = parent
		}
		return d
	}
	out := make([]GroupView, 0, len(groups))
	for _, g := range groups {
		c := countMap[g.ID]
		cfg := parseConfig(g.Config)
		if cfg.Role == "completed" {
			c.active = completedCount
			c.total = completedCount
		}
		if cfg.Hidden {
			// Hidden groups remain functional but are excluded from statistics.
			c.active = 0
			c.total = 0
		}
		out = append(out, GroupView{
			ID:         g.ID,
			ParentID:   g.ParentID,
			Name:       g.Name,
			SortOrder:  g.SortOrder,
			Config:     parseConfig(g.Config),
			CreatedAt:  g.CreatedAt,
			TaskCount:  c.active,
			TotalCount: c.total,
			Depth:      depth(g),
		})
	}
	return out, nil
}

func (s *Service) groupRef(g model.TaskGroup) GroupRef {
	return GroupRef{ID: g.ID, Name: g.Name, ParentID: g.ParentID, SortOrder: g.SortOrder, Config: parseConfig(g.Config)}
}

func (s *Service) buildTaskViews(tasks []model.Task, groups []model.TaskGroup, groupMap map[string]model.TaskGroup, opts taskViewOpts) ([]TaskView, error) {
	flow := s.flowIndex(groups)
	out := make([]TaskView, 0, len(tasks))
	if len(tasks) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(tasks))
	for i := range tasks {
		ids = append(ids, tasks[i].ID)
	}
	var memberships []model.TaskGroupMembership
	if err := s.repo.DB().Where("task_id IN ?", ids).Order("joined_at ASC").Find(&memberships).Error; err != nil {
		return nil, err
	}
	byTask := make(map[string][]model.TaskGroupMembership, len(tasks))
	for _, m := range memberships {
		byTask[m.TaskID] = append(byTask[m.TaskID], m)
	}
	var attachments []model.TaskAttachment
	if err := s.repo.DB().Where("task_id IN ?", ids).Order("uploaded_at ASC").Find(&attachments).Error; err != nil {
		return nil, err
	}
	attByTask := make(map[string][]model.TaskAttachment, len(tasks))
	for _, a := range attachments {
		attByTask[a.TaskID] = append(attByTask[a.TaskID], a)
	}
	completed := completedTaskInfo(groups, memberships)
	for i := range tasks {
		var completedAt *time.Time
		if at, ok := completed[tasks[i].ID]; ok {
			v := at
			completedAt = &v
		}
		v, err := s.buildTaskView(&tasks[i], groups, groupMap, flow, byTask[tasks[i].ID], attByTask[tasks[i].ID], completedAt, opts)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, nil
}

type taskViewOpts struct {
	sortOrders map[string]string
	withLogs   bool
}

func (s *Service) buildTaskView(t *model.Task, groups []model.TaskGroup, groupMap map[string]model.TaskGroup, flow *flowIndex, memberships []model.TaskGroupMembership, attachments []model.TaskAttachment, completedAt *time.Time, opts taskViewOpts) (*TaskView, error) {
	v := &TaskView{
		ID:          t.ID,
		Title:       t.Title,
		Subtasks:    parseSubtasks(t.Subtasks),
		Note:        t.Note,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
		Groups:      []GroupRef{},
		Attachments: []AttachmentView{},
	}
	if opts.sortOrders != nil {
		v.SortOrder = opts.sortOrders[t.ID]
	}
	var earliestDue *time.Time
	for _, m := range memberships {
		g, ok := groupMap[m.GroupID]
		if !ok {
			continue
		}
		ref := s.groupRef(g)
		v.Groups = append(v.Groups, ref)
		c := ref.Config
		switch c.Role {
		case "important":
			v.Important = true
		case "myday":
			v.MyDay = true
		}
		if c.DeadlineAt != "" {
			if due := parseTimePtr(c.DeadlineAt); due != nil {
				if earliestDue == nil || due.Before(*earliestDue) {
					earliestDue = due
					v.DueAt = due
					v.DueGroupID = g.ID
					v.DueGroupName = g.Name
				}
			}
		}
		if c.NotifyAt != "" || c.NotifyCron != "" {
			v.NotifyGroupID = g.ID
			v.ReminderCron = c.NotifyCron
			if at := parseTimePtr(c.NotifyAt); at != nil {
				v.ReminderAt = at
			}
		}
		if c.SpawnCron != "" {
			v.RepeatCron = c.SpawnCron
			v.RepeatGroupID = g.ID
		}
	}
	if st := flow.stateView(memberships); st != nil {
		v.State = st
	}
	if completedAt != nil {
		v.Completed = true
		v.CompletedAt = completedAt
	}
	for _, a := range attachments {
		v.Attachments = append(v.Attachments, AttachmentView{
			ID: a.ID, FileName: a.FileName, MimeType: a.MimeType, FileSize: a.FileSize,
			UploadedAt: a.UploadedAt, URL: "/api/v1/attachments/" + a.ID,
		})
	}
	v.AttachmentCount = len(v.Attachments)
	if opts.withLogs {
		logs, err := s.logsFor(t.ID)
		if err != nil {
			return nil, err
		}
		v.Logs = logs
	}
	return v, nil
}

func (s *Service) logsFor(taskID string) ([]LogView, error) {
	rows, err := s.repo.Logs(taskID, 100)
	if err != nil {
		return nil, err
	}
	out := make([]LogView, 0, len(rows))
	for _, l := range rows {
		payload := map[string]interface{}{}
		_ = json.Unmarshal([]byte(l.Payload), &payload)
		out = append(out, LogView{ID: l.ID, EventType: l.EventType, Payload: payload, OccurredAt: l.OccurredAt})
	}
	return out, nil
}

func payload(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func groupMembershipSort(tx *gorm.DB, groupID string) string {
	var last string
	_ = tx.Model(&model.TaskGroupMembership{}).Where("group_id = ?", groupID).Select("sort_order").Order("sort_order DESC").Limit(1).Scan(&last).Error
	return AppendRank(last)
}

func (s *Service) isTerminalGroup(groups []model.TaskGroup, groupID string) bool {
	for _, g := range groups {
		if g.ID == groupID {
			c := parseConfig(g.Config)
			return c.Role == "completed"
		}
	}
	return false
}

func (s *Service) groupConfigByID(groups []model.TaskGroup, id string) (model.GroupConfig, bool) {
	for _, g := range groups {
		if g.ID == id {
			return parseConfig(g.Config), true
		}
	}
	return model.GroupConfig{}, false
}

func (s *Service) defaultStateGroup(groups []model.TaskGroup) *model.TaskGroup {
	for i := range groups {
		c := parseConfig(groups[i].Config)
		if c.Role == "state" && c.IsDefault {
			return &groups[i]
		}
	}
	return nil
}

func (s *Service) completedGroup(groups []model.TaskGroup) *model.TaskGroup {
	for i := range groups {
		c := parseConfig(groups[i].Config)
		if c.Role == "completed" {
			return &groups[i]
		}
	}
	return nil
}

func sortTasksBy(tasks []model.Task, key func(model.Task) string) {
	sort.SliceStable(tasks, func(i, j int) bool { return key(tasks[i]) < key(tasks[j]) })
}

var errSortConflict = errors.New("sort order conflict")

func fmtSort(last string) string { return AppendRank(last) }

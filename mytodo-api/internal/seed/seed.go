package seed

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"mytodo/internal/model"
)

type seeder struct {
	db        *gorm.DB
	uploadDir string
	loc       *time.Location
	groups    map[string]*model.TaskGroup
}

func Run(db *gorm.DB, uploadDir string, loc *time.Location) error {
	var count int64
	if err := db.Model(&model.TaskGroup{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	s := &seeder{db: db, uploadDir: uploadDir, loc: loc, groups: map[string]*model.TaskGroup{}}
	if err := s.groupsSeed(); err != nil {
		return err
	}
	if err := s.tasksSeed(); err != nil {
		return err
	}
	return nil
}

func cfg(c model.GroupConfig) string {
	b, _ := json.Marshal(c)
	return string(b)
}

func rank(i int) string { return fmt.Sprintf("%012d", i*1000) }

func (s *seeder) group(name string, parent *model.TaskGroup, order int, config model.GroupConfig) *model.TaskGroup {
	var pid *string
	if parent != nil {
		pid = &parent.ID
	}
	g := &model.TaskGroup{
		ID: uuid.NewString(), Name: name, ParentID: pid, SortOrder: rank(order),
		Config: cfg(config), CreatedAt: time.Now().In(s.loc).AddDate(0, 0, -21),
	}
	if err := s.db.Create(g).Error; err != nil {
		panic(err)
	}
	s.groups[name] = g
	return g
}

func (s *seeder) groupsSeed() error {
	myDay := s.group("My Day", nil, 1, model.GroupConfig{Role: "myday", ResetCron: "0 0 * * *", Icon: "sun"})
	important := s.group("Important", nil, 2, model.GroupConfig{Role: "important", Icon: "star"})
	planned := s.group("Planned", nil, 3, model.GroupConfig{Role: "planned", Icon: "calendar"})
	work := s.group("Work", nil, 10, model.GroupConfig{Role: "folder", Color: "#5b6ee1", Icon: "briefcase"})
	personal := s.group("Personal", nil, 20, model.GroupConfig{Role: "folder", Color: "#db7c4c", Icon: "home"})
	s.group("Product Launch", work, 1, model.GroupConfig{Role: "list", Color: "#5b6ee1"})
	s.group("Customer Feedback", work, 2, model.GroupConfig{Role: "list", Color: "#7161c7"})
	s.group("Life", personal, 1, model.GroupConfig{Role: "list", Color: "#db7c4c"})
	s.group("Reading", personal, 2, model.GroupConfig{Role: "list", Color: "#3f8f76"})

	// Hidden but real task groups power the three-stage flow.
	s.group("To Do", nil, 100, model.GroupConfig{Role: "state", IsDefault: true, NextGroupID: "", Color: "#8b93a7"})
	todo := s.groups["To Do"]
	doing := s.group("In Progress", nil, 101, model.GroupConfig{Role: "state", NextGroupID: "", Color: "#3b6fe0"})
	done := s.group("Completed", nil, 102, model.GroupConfig{Role: "completed", Color: "#2f9e75"})
	todoCfg := model.GroupConfig{Role: "state", IsDefault: true, NextGroupID: doing.ID, Color: "#8b93a7"}
	doingCfg := model.GroupConfig{Role: "state", NextGroupID: done.ID, Color: "#3b6fe0"}
	s.db.Model(todo).Update("config", cfg(todoCfg))
	s.db.Model(doing).Update("config", cfg(doingCfg))

	// Internal system groups for scheduled rules.
	s.group("Weekly Review", nil, 200, model.GroupConfig{
		Role: "repeat", SpawnCron: "0 9 * * 1",
		SpawnTargetGroupIDs: []string{todo.ID, s.groups["Product Launch"].ID},
	})
	s.group("Morning Reminder", nil, 201, model.GroupConfig{Role: "notify", NotifyCron: "0 9 * * *"})

	today := s.locStart(time.Now())
	_ = myDay
	_ = important
	_ = planned
	dateSpecs := []struct {
		name   string
		offset int
	}{
		{"Yesterday", -1}, {"Today", 0}, {"Tomorrow", 1}, {"In 3 Days", 3}, {"In 1 Week", 7},
	}
	for i, d := range dateSpecs {
		name := d.name + " · " + today.AddDate(0, 0, d.offset).Format("Jan 2")
		s.group(name, planned, i+1, model.GroupConfig{
			Role: "date", DeadlineAt: today.AddDate(0, 0, d.offset).Add(12 * time.Hour).Format(time.RFC3339), Icon: "calendar",
		})
	}
	return nil
}

func (s *seeder) locStart(t time.Time) time.Time {
	t = t.In(s.loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, s.loc)
}

type taskSeed struct {
	title     string
	note      string
	list      string
	state     string
	myDay     bool
	important bool
	date      string // key of date group by suffix, e.g. "Today"
	subtasks  []model.Subtask
	created   time.Time
	completed bool
}

func (s *seeder) taskSeed(t taskSeed, index int) (*model.Task, error) {
	now := time.Now().In(s.loc)
	if t.created.IsZero() {
		t.created = now.Add(-time.Duration(index*37) * time.Minute)
	}
	task := &model.Task{ID: uuid.NewString(), Title: t.title, Note: t.note, Subtasks: "[]", CreatedAt: t.created, UpdatedAt: now.Add(-time.Duration(index) * time.Minute)}
	if len(t.subtasks) > 0 {
		b, _ := json.Marshal(t.subtasks)
		task.Subtasks = string(b)
	}
	if err := s.db.Create(task).Error; err != nil {
		return nil, err
	}
	_ = s.db.Create(&model.TaskChangeLog{ID: uuid.NewString(), TaskID: task.ID, EventType: "created", Payload: `{"title":` + quote(t.title) + `}`, OccurredAt: t.created}).Error

	added := func(g *model.TaskGroup, at time.Time) error {
		if g == nil {
			return nil
		}
		if err := s.db.Create(&model.TaskGroupMembership{TaskID: task.ID, GroupID: g.ID, SortOrder: rank(index + 1), JoinedAt: at}).Error; err != nil {
			return err
		}
		return s.db.Create(&model.TaskChangeLog{ID: uuid.NewString(), TaskID: task.ID, EventType: "group_added", Payload: `{"group_id":"` + g.ID + `","group_name":` + quote(g.Name) + `}`, OccurredAt: at}).Error
	}

	createdAt := t.created
	list := s.groups[t.list]
	if list == nil {
		return nil, fmt.Errorf("unknown list %q", t.list)
	}
	if err := added(list, createdAt); err != nil {
		return nil, err
	}
	state := s.groups[t.state]
	if state == nil {
		return nil, fmt.Errorf("unknown state %q", t.state)
	}
	joined := now.Add(-6 * time.Hour)
	if t.created.After(joined) {
		joined = t.created
	}
	if err := added(state, joined); err != nil {
		return nil, err
	}
	if t.myDay {
		if err := added(s.groups["My Day"], joined); err != nil {
			return nil, err
		}
	}
	if t.important {
		if err := added(s.groups["Important"], createdAt.Add(time.Hour)); err != nil {
			return nil, err
		}
	}
	if t.date != "" {
		var dateGroup *model.TaskGroup
		for key, g := range s.groups {
			c := model.GroupConfig{}
			_ = json.Unmarshal([]byte(g.Config), &c)
			if c.Role == "date" && strings.HasPrefix(key, t.date+" · ") {
				dateGroup = g
				break
			}
		}
		if dateGroup != nil {
			if err := added(dateGroup, createdAt.Add(30*time.Minute)); err != nil {
				return nil, err
			}
		}
	}
	return task, nil
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (s *seeder) tasksSeed() error {
	now := time.Now().In(s.loc)
	seeds := []taskSeed{
		{title: "Design information architecture for new launch page", note: "Reorganize content hierarchy across Home, Features, and Pricing.\n\nKey focus: can new users understand the product value above the fold?", list: "Product Launch", state: "In Progress", myDay: true, important: true, date: "Today", subtasks: []model.Subtask{{Title: "Audit existing page hierarchy", Done: true}, {Title: "Compare competitor IA", Done: true}, {Title: "Produce low-fidelity wireframes", Done: false}}, created: now.AddDate(0, 0, -4)},
		{title: "Review homepage motion concepts with design team", note: "Bring three motion directions and focus on scroll-triggered pacing.", list: "Product Launch", state: "To Do", myDay: true, date: "Today", subtasks: []model.Subtask{{Title: "Prepare motion demos", Done: false}, {Title: "Collect performance metrics", Done: false}}, created: now.AddDate(0, 0, -3)},
		{title: "Synthesize five key insights from user interviews", note: "Participants: 3 new users, 2 power users.\n\nInclude takeaways in the first section of next week's product sync.", list: "Customer Feedback", state: "In Progress", myDay: true, date: "Today", subtasks: []model.Subtask{{Title: "Tag key interview quotes", Done: true}, {Title: "Group recurring pain points", Done: false}, {Title: "Draft weekly sync slides", Done: false}}, created: now.AddDate(0, 0, -2)},
		{title: "Reply to customer email about bulk export", note: "Share current limitations first, then provide a temporary script workaround.", list: "Customer Feedback", state: "To Do", important: true, date: "Yesterday", created: now.AddDate(0, 0, -5)},
		{title: "Finish monthly project retrospective notes", note: "Structure into three sections: What went well / Bottlenecks / Next month's actions.", list: "Product Launch", state: "To Do", date: "Tomorrow", created: now.AddDate(0, 0, -1)},
		{title: "Evening 5K run", note: "Riverside route, keep pace around 6'30\"/km.", list: "Life", state: "To Do", myDay: true, created: now.Add(-3 * time.Hour)},
		{title: "Finish Chapter 3 of Designing Design", note: "Pay attention to the concept of \"emptiness\" and take two pages of notes.", list: "Reading", state: "To Do", date: "In 3 Days", completed: false, created: now.AddDate(0, 0, -6)},
		{title: "Book weekend dinner for parents", note: "Find a quiet restaurant with a private room and light regional cuisine.", list: "Life", state: "To Do", important: true, date: "In 3 Days", created: now.AddDate(0, 0, -2)},
		{title: "Update Q4 product roadmap", note: "Confirm engineering capacity with the eng lead before sharing with sales.", list: "Product Launch", state: "To Do", important: true, date: "In 1 Week", subtasks: []model.Subtask{{Title: "Confirm engineering schedule", Done: false}, {Title: "Add commercialization milestones", Done: false}}, created: now.AddDate(0, 0, -8)},
		{title: "Archive October project retrospective", note: "Synced to knowledge base; follow-up action items moved to this week's board.", list: "Product Launch", state: "Completed", myDay: true, date: "Yesterday", completed: true, created: now.AddDate(0, 0, -12)},
		{title: "Buy pour-over coffee beans", note: "Light roast, citrus notes.", list: "Life", state: "Completed", completed: true, created: now.AddDate(0, 0, -7)},
		{title: "Clean up Downloads folder and Desktop", note: "Keep only files from the past two weeks.", list: "Life", state: "In Progress", created: now.AddDate(0, 0, -1)},
		{title: "Schedule dentist follow-up", note: "Dentist recommended a checkup after three months.", list: "Life", state: "To Do", important: true, date: "In 1 Week", created: now.AddDate(0, 0, -10)},
		{title: "Prepare quarterly OKR alignment deck", note: "Distill Product, Growth, and Customer Success goals onto a single page.", list: "Product Launch", state: "To Do", date: "Today", important: true, created: now.AddDate(0, 0, -2)},
		{title: "Organize last week's user feedback", note: "Filtered 12 high-priority items awaiting further categorization.", list: "Customer Feedback", state: "To Do", created: now.AddDate(0, 0, -1)},
	}
	for i, t := range seeds {
		// Fix the "Yesterday" suffix lookup for tasks created earlier, and add a
		// yesterday My Day trace to the last task for suggestions.
		_, err := s.taskSeed(t, i)
		if err != nil {
			return err
		}
	}
	// Seed a "yesterday unfinished" suggestion: this task visited My Day
	// yesterday, then was removed without being completed.
	var last model.Task
	if err := s.db.Where("title = ?", "Organize last week's user feedback").First(&last).Error; err != nil {
		return err
	}
	myDay := s.groups["My Day"]
	if myDay != nil {
		s.db.Create(&model.TaskChangeLog{
			ID: uuid.NewString(), TaskID: last.ID, EventType: "group_added",
			Payload:    `{"group_id":"` + myDay.ID + `","group_name":"My Day"}`,
			OccurredAt: s.locStart(now).AddDate(0, 0, -1).Add(9 * time.Hour),
		})
		s.db.Create(&model.TaskChangeLog{
			ID: uuid.NewString(), TaskID: last.ID, EventType: "group_removed",
			Payload:    `{"group_id":"` + myDay.ID + `","group_name":"My Day"}`,
			OccurredAt: s.locStart(now).AddDate(0, 0, -1).Add(22 * time.Hour),
		})
	}
	// Attach a small design brief to the first task.
	var first model.Task
	if err := s.db.Where("title = ?", "Design information architecture for new launch page").First(&first).Error; err == nil {
		if err := os.MkdirAll(s.uploadDir, 0o755); err == nil {
			name := "ia-quick-notes.txt"
			path := filepath.Join(s.uploadDir, uuid.NewString()+".txt")
			body := "Launch Page IA Quick Notes\n\n1. Communicate a single value proposition above the fold\n2. Organize feature pages by use case rather than module\n3. Answer pricing questions upfront\n"
			if err := os.WriteFile(path, []byte(body), 0o644); err == nil {
				s.db.Create(&model.TaskAttachment{
					ID: uuid.NewString(), TaskID: first.ID, FileName: name, FilePath: filepath.Base(path),
					MimeType: "text/plain; charset=utf-8", FileSize: int64(len(body)), UploadedAt: now.Add(-90 * time.Minute),
				})
			}
		}
	}
	return nil
}

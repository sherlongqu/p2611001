package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"mytodo/internal/model"
)

// SchedulerTick is idempotent: reset jobs derive their cutoff from the cron
// expression, while spawn/notify jobs keep a cursor in scheduler_states.
func (s *Service) SchedulerTick() {
	groups, _, err := s.allGroups()
	if err != nil {
		log.Println("scheduler: list groups:", err)
		return
	}
	for _, g := range groups {
		cfg := parseConfig(g.Config)
		if cfg.ResetCron != "" {
			if err := s.repo.Transaction(func(tx *gorm.DB) error {
				_, err := s.purgeResetGroup(tx, g)
				return err
			}); err != nil {
				log.Println("scheduler: reset:", g.Name, err)
			}
		}
		if cfg.SpawnCron != "" {
			if err := s.runSpawn(g, cfg); err != nil {
				log.Println("scheduler: spawn:", g.Name, err)
			}
		}
		if cfg.NotifyAt != "" || cfg.NotifyCron != "" {
			if err := s.runNotify(g, cfg); err != nil {
				log.Println("scheduler: notify:", g.Name, err)
			}
		}
	}
}

func (s *Service) schedulePrev(expr string, now time.Time) (time.Time, error) {
	return previousOccurrence(expr, now, s.loc)
}

func (s *Service) shouldFire(groupID, job string, createdAt time.Time, expr string, now time.Time) (bool, time.Time) {
	last, ok, err := s.repo.SchedulerFire(groupID, job)
	if err != nil {
		return false, time.Time{}
	}
	prev, err := s.schedulePrev(expr, now)
	if err != nil {
		return false, time.Time{}
	}
	base := createdAt
	if ok {
		base = last
	}
	if !prev.After(base) {
		return false, time.Time{}
	}
	return true, prev
}

func (s *Service) runSpawn(g model.TaskGroup, cfg model.GroupConfig) error {
	now := s.now()
	due, _ := s.shouldFire(g.ID, "spawn", g.CreatedAt, cfg.SpawnCron, now)
	if !due {
		return nil
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return err
	}
	groupMap := s.groupMap(groups)
	mems, err := s.repo.GroupMemberships(g.ID)
	if err != nil {
		return err
	}
	if len(mems) == 0 {
		// Still advance the cursor, so enabling a template later does not
		// immediately replay old cycles.
		return s.repo.DB().Transaction(func(tx *gorm.DB) error {
			return s.repo.SetSchedulerFire(tx, g.ID, "spawn", now)
		})
	}
	// Only real targets survive. Fall back to default groups if needed.
	targets := []string{}
	seen := map[string]bool{}
	for _, tid := range cfg.SpawnTargetGroupIDs {
		if _, ok := groupMap[tid]; ok && !seen[tid] {
			seen[tid] = true
			targets = append(targets, tid)
		}
	}
	if len(targets) == 0 {
		for _, x := range groups {
			c := parseConfig(x.Config)
			if c.IsDefault && !seen[x.ID] {
				seen[x.ID] = true
				targets = append(targets, x.ID)
			}
		}
	}
	created := 0
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		for _, m := range mems {
			t, err := s.repo.GetTask(m.TaskID)
			if err != nil {
				continue
			}
			subs := parseSubtasks(t.Subtasks)
			for i := range subs {
				subs[i].Done = false
			}
			clone := model.Task{
				ID: newID(), Title: t.Title, Note: t.Note, Subtasks: subtasksJSON(subs),
				CreatedAt: now, UpdatedAt: now,
			}
			if err := tx.Create(&clone).Error; err != nil {
				return err
			}
			if err := s.repo.AddLog(tx, clone.ID, "created", payload(map[string]interface{}{
				"title": clone.Title, "spawned_from": t.ID, "template_group_id": g.ID,
			})); err != nil {
				return err
			}
			for _, tid := range targets {
				order := groupMembershipSort(tx, tid)
				mm := model.TaskGroupMembership{TaskID: clone.ID, GroupID: tid, SortOrder: order, JoinedAt: now}
				if err := tx.Create(&mm).Error; err != nil {
					return err
				}
				if tg, ok := groupMap[tid]; ok {
					if err := s.repo.AddLog(tx, clone.ID, "group_added", payload(map[string]interface{}{
						"group_id": tg.ID, "group_name": tg.Name, "source": "spawn",
					})); err != nil {
						return err
					}
				}
			}
			created++
		}
		flow := s.flowIndex(groups)
		if err := normalizeTaskFlowMemberships(tx, flow, now); err != nil {
			return err
		}
		return s.repo.SetSchedulerFire(tx, g.ID, "spawn", now)
	})
	if err != nil {
		return err
	}
	log.Printf("scheduler: spawned %d task(s) from %q", created, g.Name)
	return nil
}

func (s *Service) runNotify(g model.TaskGroup, cfg model.GroupConfig) error {
	now := s.now()
	var due bool
	if cfg.NotifyCron != "" {
		due, _ = s.shouldFire(g.ID, "notify", g.CreatedAt, cfg.NotifyCron, now)
	} else if cfg.NotifyAt != "" {
		at := parseTimePtr(cfg.NotifyAt)
		if at == nil || at.After(now) {
			return nil
		}
		_, ok, err := s.repo.SchedulerFire(g.ID, "notify")
		if err != nil {
			return err
		}
		due = !ok
	}
	if !due {
		return nil
	}
	groups, _, err := s.allGroups()
	if err != nil {
		return err
	}
	mems, err := s.repo.GroupMemberships(g.ID)
	if err != nil {
		return err
	}
	var allMems []model.TaskGroupMembership
	if err := s.repo.DB().Find(&allMems).Error; err != nil {
		return err
	}
	terminal := completedTaskInfo(groups, allMems)
	notices := []reminderNotice{}
	for _, m := range mems {
		if _, done := terminal[m.TaskID]; done {
			continue
		}
		t, err := s.repo.GetTask(m.TaskID)
		if err != nil {
			continue
		}
		body := fmt.Sprintf("%q is waiting for your action", t.Title)
		if cfg.DeadlineAt != "" {
			if at := parseTimePtr(cfg.DeadlineAt); at != nil {
				body = fmt.Sprintf("%q is due at %s", t.Title, at.Format("Jan 2 15:04"))
			}
		}
		notices = append(notices, reminderNotice{TaskID: t.ID, Title: "Task Reminder", Body: body})
	}
	err = s.repo.Transaction(func(tx *gorm.DB) error {
		for _, n := range notices {
			notif := model.Notification{
				ID: newID(), GroupID: g.ID, TaskID: n.TaskID, Title: n.Title, Body: n.Body, CreatedAt: now,
			}
			if err := tx.Create(&notif).Error; err != nil {
				return err
			}
		}
		return s.repo.SetSchedulerFire(tx, g.ID, "notify", now)
	})
	if err != nil {
		return err
	}
	if len(notices) > 0 {
		log.Printf("scheduler: pushed %d reminder(s) for %q", len(notices), g.Name)
		s.postWebhook(g, notices)
	}
	return nil
}

func (s *Service) postWebhook(g model.TaskGroup, notices []reminderNotice) {
	if strings.TrimSpace(s.webhook) == "" {
		return
	}
	body := map[string]interface{}{
		"type": "task_reminder", "group_id": g.ID, "group_name": g.Name,
		"sent_at": s.now(), "notifications": notices,
	}
	b, _ := json.Marshal(body)
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Post(s.webhook, "application/json", bytes.NewReader(b))
	if err != nil {
		log.Println("scheduler: webhook:", err)
		return
	}
	defer resp.Body.Close()
}

type reminderNotice struct {
	TaskID string `json:"task_id"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

func (s *Service) ListNotifications() ([]model.Notification, error) {
	return s.repo.UnreadNotifications()
}

func (s *Service) MarkNotificationsRead(ids []string) error {
	now := s.now()
	q := s.repo.DB().Model(&model.Notification{}).Where("read_at IS NULL")
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	}
	return q.Update("read_at", now).Error
}

var _ = errors.Is

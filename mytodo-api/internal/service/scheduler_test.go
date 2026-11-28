package service

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"mytodo/internal/model"
	"mytodo/internal/repo"
)

func testService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/test.db"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Task{}, &model.TaskAttachment{}, &model.TaskChangeLog{}, &model.TaskGroup{}, &model.TaskGroupMembership{}, &model.SchedulerState{}, &model.Notification{}, &model.AppSetting{}); err != nil {
		t.Fatal(err)
	}
	svc := New(repo.New(db), t.TempDir(), time.Local, "")
	return svc, db
}

func mustGroup(t *testing.T, svc *Service, in CreateGroupInput) *GroupView {
	t.Helper()
	g, _, err := svc.CreateGroup(in)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestSchedulerSpawnResetNotify(t *testing.T) {
	svc, db := testService(t)
	todo := mustGroup(t, svc, CreateGroupInput{Name: "To Do", Config: model.GroupConfig{Role: "state", IsDefault: true}})
	done := mustGroup(t, svc, CreateGroupInput{Name: "Completed", Config: model.GroupConfig{Role: "completed"}})
	_ = done
	list := mustGroup(t, svc, CreateGroupInput{Name: "Work", Config: model.GroupConfig{Role: "list"}})
	svc.Repo().DB().Model(&model.TaskGroup{}).Where("id = ?", todo.ID).Update("config", configJSON(model.GroupConfig{Role: "state", IsDefault: true, NextGroupID: done.ID}))

	spawn := mustGroup(t, svc, CreateGroupInput{Name: "Weekly Repeat", Config: model.GroupConfig{
		Role: "repeat", SpawnCron: "* * * * *", SpawnTargetGroupIDs: []string{todo.ID, list.ID},
	}})
	notify := mustGroup(t, svc, CreateGroupInput{Name: "Reminders", Config: model.GroupConfig{
		Role: "notify", NotifyCron: "* * * * *",
	}})
	reset := mustGroup(t, svc, CreateGroupInput{Name: "My Day", Config: model.GroupConfig{
		Role: "myday", ResetCron: "* * * * *",
	}})
	// Make all schedules look overdue and due.
	old := time.Now().Add(-3 * time.Minute)
	db.Model(&model.TaskGroup{}).Where("id IN ?", []string{spawn.ID, notify.ID, reset.ID}).Update("created_at", old)

	tmpl, err := svc.CreateTask(CreateTaskInput{Title: "Template task", GroupID: &spawn.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTaskGroup(tmpl.ID, spawn.ID); err != nil {
		t.Fatal(err)
	}
	notifyTask, err := svc.CreateTask(CreateTaskInput{Title: "Task needing reminder", GroupID: &notify.ID})
	if err != nil {
		t.Fatal(err)
	}
	resetTask, err := svc.CreateTask(CreateTaskInput{Title: "Yesterday's My Day", GroupID: &reset.ID})
	if err != nil {
		t.Fatal(err)
	}
	// Terminal tasks must never produce reminders.
	terminal, err := svc.CreateTask(CreateTaskInput{Title: "Already completed task", GroupID: &notify.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdvanceTask(terminal.ID); err != nil {
		t.Fatal(err)
	}
	stale := time.Now().Add(-2 * time.Hour)
	db.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", resetTask.ID, reset.ID).Update("joined_at", stale)

	svc.SchedulerTick()

	var tasks []model.Task
	db.Find(&tasks)
	if len(tasks) != 5 { // 4 originals + 1 spawned clone
		t.Fatalf("expected 5 tasks after spawn, got %d", len(tasks))
	}
	var notifs []model.Notification
	db.Find(&notifs)
	if len(notifs) != 1 {
		t.Fatalf("expected 1 reminder (terminal skipped), got %d", len(notifs))
	}
	if notifs[0].TaskID != notifyTask.ID {
		t.Fatalf("unexpected notification for %s", notifs[0].TaskID)
	}
	var resetMembers int64
	db.Model(&model.TaskGroupMembership{}).Where("task_id = ? AND group_id = ?", resetTask.ID, reset.ID).Count(&resetMembers)
	if resetMembers != 0 {
		t.Fatal("reset job should clear stale My Day membership")
	}

	// A second tick must be idempotent.
	before := int64(len(tasks))
	var count int64
	db.Model(&model.Task{}).Count(&count)
	svc.SchedulerTick()
	var after int64
	db.Model(&model.Task{}).Count(&after)
	if after != before {
		t.Fatalf("scheduler not idempotent: %d -> %d", before, after)
	}
	var notifCount int64
	db.Model(&model.Notification{}).Count(&notifCount)
	if notifCount != 1 {
		t.Fatalf("notifications duplicated: %d", notifCount)
	}
}

func TestGroupCycleAndTaskDeletion(t *testing.T) {
	svc, db := testService(t)
	a := mustGroup(t, svc, CreateGroupInput{Name: "A", Config: model.GroupConfig{Role: "folder"}})
	b := mustGroup(t, svc, CreateGroupInput{Name: "B", ParentID: &a.ID, Config: model.GroupConfig{Role: "folder"}})
	c := mustGroup(t, svc, CreateGroupInput{Name: "C", ParentID: &b.ID, Config: model.GroupConfig{Role: "list"}})
	if _, err := svc.UpdateGroup(a.ID, UpdateGroupInput{ParentID: &c.ID, Move: true}); err == nil {
		t.Fatal("expected hierarchy cycle error")
	}
	task, err := svc.CreateTask(CreateTaskInput{Title: "keep me", GroupID: &c.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteGroup(a.ID, true); err != nil {
		t.Fatal(err)
	}
	var n int64
	db.Model(&model.Task{}).Where("id = ?", task.ID).Count(&n)
	if n != 1 {
		t.Fatal("cascade group delete must not delete tasks")
	}
}

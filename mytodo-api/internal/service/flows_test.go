package service

import (
	"testing"

	"mytodo/internal/model"
)

func TestFlowGraphBranchCompletionAndMembershipRemoval(t *testing.T) {
	svc, _ := testService(t)
	a := mustGroup(t, svc, CreateGroupInput{Name: "A", Config: model.GroupConfig{Role: "list"}})
	b := mustGroup(t, svc, CreateGroupInput{Name: "B", Config: model.GroupConfig{Role: "list"}})
	c := mustGroup(t, svc, CreateGroupInput{Name: "C", Config: model.GroupConfig{Role: "list"}})
	d := mustGroup(t, svc, CreateGroupInput{Name: "D", Config: model.GroupConfig{Role: "list"}})
	start := mustGroup(t, svc, CreateGroupInput{Name: "To Do", Config: model.GroupConfig{Role: "state", IsDefault: true}})
	doing := mustGroup(t, svc, CreateGroupInput{Name: "In Progress", Config: model.GroupConfig{Role: "state"}})
	done := mustGroup(t, svc, CreateGroupInput{Name: "Completed", Config: model.GroupConfig{Role: "completed"}})
	// Set legacy links so the generated default flow is coherent.
	svc.Repo().DB().Model(&model.TaskGroup{}).Where("id = ?", start.ID).Update("config", configJSON(model.GroupConfig{Role: "state", IsDefault: true, NextGroupID: doing.ID}))
	svc.Repo().DB().Model(&model.TaskGroup{}).Where("id = ?", doing.ID).Update("config", configJSON(model.GroupConfig{Role: "state", NextGroupID: done.ID}))
	if err := svc.EnsureFlows(); err != nil {
		t.Fatal(err)
	}

	// Keep the generated default flow and add a branched business flow.
	cfg, err := svc.GetFlowConfig()
	if err != nil {
		t.Fatal(err)
	}
	editor := *cfg.Definition
	editor.Flows = append(editor.Flows, flowEditorFlow{
		ID: "delivery", Name: "Delivery Flow",
		Nodes: map[string]flowEditorNode{
			"A":  {Next: []string{"B"}},
			"B":  {Next: []string{"C", "D"}},
			"C":  {Next: []string{}},
			d.ID: {Next: []string{}},
		},
	})
	if _, err := svc.SaveFlowConfig(&editor); err != nil {
		t.Fatal(err)
	}

	task, err := svc.CreateTask(CreateTaskInput{Title: "flow task", GroupID: &a.ID})
	if err != nil {
		t.Fatal(err)
	}
	if task.State == nil || task.State.FlowID != "delivery" || task.State.GroupID != a.ID {
		t.Fatalf("unexpected initial state: %#v", task.State)
	}
	if len(task.Groups) != 1 {
		t.Fatalf("flow task should not also join the default state, groups=%v", task.Groups)
	}
	// A -> B
	task, err = svc.AdvanceTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.State.Name != "B" || len(task.State.NextGroups) != 2 {
		t.Fatalf("unexpected B state: %#v", task.State)
	}
	// Branch requires an explicit choice.
	if _, err := svc.AdvanceTask(task.ID); err == nil {
		t.Fatal("branch advance should require next_group_id")
	} else if ae := asAppError(err); ae.Code != "NEXT_GROUP_REQUIRED" || ae.Options == nil {
		t.Fatalf("unexpected branch error: %#v", err)
	}
	// Choose C. Reaching a terminal flow node no longer completes a task.
	task, err = svc.AdvanceTask(task.ID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Completed || task.State.GroupID != c.ID {
		t.Fatalf("terminal node must not imply completion: %#v", task.State)
	}
	// Completion is explicit membership in the role=completed group.
	task, err = svc.AddTaskGroup(task.ID, done.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !task.Completed {
		t.Fatal("task should be completed after joining the completed group")
	}
	completedView, err := svc.GroupTasks(done.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range completedView.Tasks {
		if x.ID == task.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("completed smart view should include custom terminal task")
	}
	// Revert removes completion membership, leaving the active flow node.
	task, err = svc.RevertTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Completed || task.State == nil || task.State.Name != "C" {
		t.Fatalf("unexpected reopen: %#v", task.State)
	}
	// A second revert moves the active flow node C -> B.
	task, err = svc.RevertTask(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Completed || task.State.Name != "B" {
		t.Fatalf("unexpected flow revert: %#v", task.State)
	}
	// A hidden group is excluded from counts but still usable for completion.
	hiddenCfg := model.GroupConfig{Role: "completed", Hidden: true}
	svc.Repo().DB().Model(&model.TaskGroup{}).Where("id = ?", done.ID).Update("config", configJSON(hiddenCfg))
	groups, err := svc.ListGroups()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.ID == done.ID && (g.TaskCount != 0 || g.TotalCount != 0) {
			t.Fatalf("hidden group should not be counted: %#v", g)
		}
	}

	// Remove the flow membership from the task entirely.
	task, err = svc.RemoveTaskGroup(task.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.State != nil {
		t.Fatalf("state should be empty after removing the flow membership: %#v", task.State)
	}
}

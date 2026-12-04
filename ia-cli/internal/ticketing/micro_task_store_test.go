package ticketing

import (
	"errors"
	"testing"
)

func TestMicroTaskCRUDOrderingAndCascade(t *testing.T) {
	store := newTestStore(t)
	parent, err := store.Create(Ticket{Title: "Parent feature"})
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := store.CreateMicroTasksBatch(parent.ID, []MicroTask{
		{SequenceOrder: 2, Title: "Second", TargetFile: "second.go", DependencyContracts: []string{"type First struct{}"}, Skills: []string{"go"}},
		{SequenceOrder: 1, Title: "First", Status: StatusInProgress},
	})
	if err != nil {
		t.Fatalf("CreateMicroTasksBatch() error = %v", err)
	}
	if len(tasks) != 2 || tasks[0].ID == "" || tasks[0].TicketID != parent.ID {
		t.Fatalf("unexpected persisted micro-tasks: %+v", tasks)
	}

	loaded, err := store.GetMicroTasksByTicketID(parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 || loaded[0].Title != "First" || loaded[1].Title != "Second" ||
		loaded[1].DependencyContracts[0] != "type First struct{}" || loaded[1].Skills[0] != "go" {
		t.Fatalf("micro-tasks were not loaded in order: %+v", loaded)
	}
	parent, err = store.GetByID(parent.ID)
	if err != nil || len(parent.MicroTasks) != 2 || parent.MicroTasks[0].SequenceOrder != 1 {
		t.Fatalf("GetByID() micro-tasks = %+v, %v", parent.MicroTasks, err)
	}

	if err := store.UpdateMicroTaskStatus(loaded[0].ID, StatusDone); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHandoffSummary(loaded[0].ID, "Exported the public interface."); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.GetMicroTasksByTicketID(parent.ID)
	if err != nil || loaded[0].Status != StatusDone || loaded[0].HandoffSummary != "Exported the public interface." {
		t.Fatalf("updated micro-task = %+v, %v", loaded, err)
	}
	if err := store.Delete(parent.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.GetMicroTasksByTicketID(parent.ID)
	if err != nil || len(loaded) != 0 {
		t.Fatalf("cascade delete left micro-tasks: %+v, %v", loaded, err)
	}
}

func TestCreateMicroTasksBatchRejectsDuplicatesAtomically(t *testing.T) {
	store := newTestStore(t)
	parent, err := store.Create(Ticket{Title: "Parent"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateMicroTasksBatch(parent.ID, []MicroTask{
		{SequenceOrder: 1, Title: "First"},
		{SequenceOrder: 1, Title: "Duplicate order"},
	})
	if !errors.Is(err, ErrInvalidMicroTask) {
		t.Fatalf("duplicate sequence error = %v, want ErrInvalidMicroTask", err)
	}
	tasks, err := store.GetMicroTasksByTicketID(parent.ID)
	if err != nil || len(tasks) != 0 {
		t.Fatalf("failed batch persisted tasks: %+v, %v", tasks, err)
	}
}

func TestImportPlanPersistsTicketAndMicroTasksTogether(t *testing.T) {
	store := newTestStore(t)
	ticket, err := store.ImportPlan(Ticket{
		Title: "Feature plan", VerifyCmd: "go test ./...",
	}, []MicroTask{
		{SequenceOrder: 1, Title: "Add API", TargetFile: "api.go"},
		{SequenceOrder: 2, Title: "Add tests", TargetFile: "api_test.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetByID(ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.VerifyCmd != "go test ./..." || len(loaded.MicroTasks) != 2 ||
		loaded.MicroTasks[0].Title != "Add API" || loaded.MicroTasks[1].SequenceOrder != 2 {
		t.Fatalf("imported plan did not round-trip: %+v", loaded)
	}
}

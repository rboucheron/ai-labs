package ticketing

const MaxPlanMicroTasks = 100

// ExecutionPlan is the parent ticket and its persisted ordered micro-tasks.
type ExecutionPlan struct {
	Ticket     Ticket      `json:"ticket"`
	MicroTasks []MicroTask `json:"micro_tasks"`
}

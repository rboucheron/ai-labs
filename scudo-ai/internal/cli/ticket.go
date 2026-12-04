package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/agent"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
	ticketBatch "github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/batch"
	ticketRunner "github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/runner"
	ticketui "github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/tui"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	"github.com/spf13/cobra"
)

func newTicketCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ticket",
		Short: "Manage the local ticket backlog",
		Long:  "Initialize, edit, inspect, and execute tickets stored in the local .ticket-ai backlog.",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newTicketInitCommand(),
		newTicketCreateCommand(),
		newTicketImportCommand(),
		newTicketSubtaskCommand(),
		newTicketEditCommand(),
		newTicketListCommand(),
		newTicketRunCommand(),
		newTicketRunAllCommand(),
	)
	return cmd
}

func ticketSubcommand(usage, short string, args cobra.PositionalArgs, legacyPrefix ...string) *cobra.Command {
	return &cobra.Command{
		Use:   usage,
		Short: short,
		Args:  args,
		RunE: func(cmd *cobra.Command, _ []string) error {
			invocationArgs, err := legacyArgs(cmd)
			if err != nil {
				return err
			}
			return runTicket(cmd.Context(), append(legacyPrefix, invocationArgs...))
		},
	}
}

func newTicketInitCommand() *cobra.Command {
	return ticketSubcommand("init", "Initialize a local ticket backlog", cobra.NoArgs, "init")
}

func newTicketCreateCommand() *cobra.Command {
	return ticketSubcommand("create", "Create a ticket in the interactive editor", cobra.NoArgs, "create")
}

func newTicketImportCommand() *cobra.Command {
	return ticketSubcommand("import <plan.json>", "Import a ticket plan from JSON", cobra.ExactArgs(1), "import")
}

func newTicketSubtaskCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "subtask",
		Short: "Manage ticket subtasks",
		Args:  cobra.NoArgs,
	}
	add := ticketSubcommand(
		"add <ticket-id>",
		"Add a micro-task to a ticket (requires --title)",
		cobra.ExactArgs(1),
		"subtask", "add",
	)
	add.Flags().String("title", "", "Micro-task title")
	add.Flags().String("description", "", "Micro-task description")
	add.Flags().String("criteria", "", "Micro-task acceptance criteria")
	add.Flags().String("target-file", "", "Primary file to implement")
	add.Flags().Int("sequence", 0, "Execution order (defaults to the next position)")
	add.Flags().StringArray("dependency-contract", nil, "Dependency contract (repeatable)")
	add.Flags().StringArray("skill", nil, "Relevant skill name (repeatable)")
	cmd.AddCommand(add)
	return cmd
}

func newTicketEditCommand() *cobra.Command {
	return ticketSubcommand("edit <id>", "Edit a ticket in the interactive editor", cobra.ExactArgs(1), "edit")
}

func newTicketListCommand() *cobra.Command {
	cmd := ticketSubcommand("list", "Show the interactive ticket backlog", cobra.NoArgs, "list")
	cmd.Aliases = []string{"backlog"}
	return cmd
}

func newTicketRunCommand() *cobra.Command {
	cmd := ticketSubcommand(
		"run <ticket-id>",
		"Execute one ticket with the local agent",
		cobra.ExactArgs(1),
		"run",
	)
	cmd.Flags().String("model", "", "Ollama model name (defaults to ticket assignment, then scudo-ai config)")
	cmd.Flags().Duration("timeout", 30*time.Minute, "Maximum execution time (e.g. 45m, 2h)")
	cmd.Flags().String("on-success", "review", "Ticket status after success: review or done")
	return cmd
}

func newTicketRunAllCommand() *cobra.Command {
	cmd := ticketSubcommand(
		"run-all",
		"Execute TODO tickets in priority order",
		cobra.NoArgs,
		"run-all",
	)
	cmd.Aliases = []string{"night-shift"}
	cmd.Flags().String("priority", "", "Minimum priority: LOW, MEDIUM, HIGH or CRITICAL")
	cmd.Flags().Int("limit", 0, "Maximum number of TODO tickets to execute (0 = unlimited)")
	cmd.Flags().String("model", "", "Default Ollama model for tickets without an assignment")
	cmd.Flags().Bool("dry-run", false, "Show the execution order without starting the agent")
	cmd.Flags().Bool("git-branch-per-ticket", false, "Create an isolated Git branch and worktree for every ticket")
	return cmd
}

func runTicket(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: scudo-ai ticket <init|create|import <plan.json>|subtask add <id>|edit <id>|list|run|run-all>")
	}
	switch args[0] {
	case "init":
		if len(args) != 1 {
			return fmt.Errorf("usage: scudo-ai ticket init")
		}
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get working directory: %w", err)
		}
		if info, err := os.Stat(filepath.Join(cwd, ".ticket-ai")); err == nil && info.IsDir() {
			if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "Ticket backlog is already initialized in this directory.")); err != nil {
				return fmt.Errorf("write ticket initialization status: %w", err)
			}
			return fmt.Errorf("ticketing is already initialized")
		} else if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("inspect ticketing directory: %w", err)
		}
		if err := ticketing.InitProject(cwd); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓"), ui.Accent(os.Stdout, "Local ticket backlog initialized in .ticket-ai/")); err != nil {
			return fmt.Errorf("write ticket initialization completion: %w", err)
		}
		return nil
	case "create":
		if len(args) != 1 {
			return fmt.Errorf("usage: scudo-ai ticket create")
		}
		return createTicket()
	case "import":
		if len(args) != 2 {
			return fmt.Errorf("usage: scudo-ai ticket import <plan.json>")
		}
		return importTicketPlan(args[1])
	case "subtask":
		return runTicketSubtask(args[1:])
	case "edit":
		if len(args) != 2 {
			return fmt.Errorf("usage: scudo-ai ticket edit <id>")
		}
		return editTicket(args[1])
	case "list", "backlog":
		if len(args) != 1 {
			return fmt.Errorf("usage: scudo-ai ticket list")
		}
		return listTickets()
	case "run":
		return runTicketTask(ctx, args[1:])
	case "run-all", "night-shift":
		return runTicketBatch(ctx, args[1:])
	default:
		return fmt.Errorf("unknown ticket command %q (expected init, create, import, subtask, edit, list, run, run-all)", args[0])
	}
}

type ticketPlan struct {
	Ticket     ticketPlanTicket      `json:"ticket"`
	MicroTasks []ticketing.MicroTask `json:"micro_tasks"`
}

type ticketPlanTicket struct {
	ID                      string             `json:"id"`
	Title                   string             `json:"title"`
	Description             string             `json:"description"`
	AcceptanceCriteria      string             `json:"acceptanceCriteria"`
	AcceptanceCriteriaSnake string             `json:"acceptance_criteria"`
	Status                  ticketing.Status   `json:"status"`
	Priority                ticketing.Priority `json:"priority"`
	AssignedModel           string             `json:"assignedModel"`
	AssignedModelSnake      string             `json:"assigned_model"`
	ExecutionLog            string             `json:"executionLog"`
	ExecutionLogSnake       string             `json:"execution_log"`
	VerifyCmd               string             `json:"verifyCmd"`
	VerifyCmdSnake          string             `json:"verify_cmd"`
}

func (t ticketPlanTicket) ticket() ticketing.Ticket {
	return ticketing.Ticket{
		ID:                 t.ID,
		Title:              t.Title,
		Description:        t.Description,
		AcceptanceCriteria: firstValue(t.AcceptanceCriteriaSnake, t.AcceptanceCriteria),
		Status:             t.Status,
		Priority:           t.Priority,
		AssignedModel:      firstValue(t.AssignedModelSnake, t.AssignedModel),
		ExecutionLog:       firstValue(t.ExecutionLogSnake, t.ExecutionLog),
		VerifyCmd:          firstValue(t.VerifyCmdSnake, t.VerifyCmd),
	}
}

func firstValue(preferred, fallback string) string {
	if preferred != "" {
		return preferred
	}
	return fallback
}

func importTicketPlan(path string) (retErr error) {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open ticket plan: %w", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket plan: %w", err))
		}
	}()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var plan ticketPlan
	if err := decoder.Decode(&plan); err != nil {
		return fmt.Errorf("decode ticket plan: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("decode ticket plan: multiple JSON values")
		}
		return fmt.Errorf("decode ticket plan: %w", err)
	}

	_, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()
	ticket, err := store.ImportPlan(plan.Ticket.ticket(), plan.MicroTasks)
	if err != nil {
		return fmt.Errorf("import ticket plan: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s (%s) · %d micro-task(s)\n",
		ui.Success(os.Stdout, "✓ Plan imported:"), ticket.Title, ticket.ID, len(ticket.MicroTasks)); err != nil {
		return fmt.Errorf("write ticket import result: %w", err)
	}
	return nil
}

func runTicketSubtask(args []string) (retErr error) {
	if len(args) == 0 || args[0] != "add" {
		return fmt.Errorf("usage: scudo-ai ticket subtask add <ticket-id> --title TITLE [--sequence N] [--description TEXT] [--criteria TEXT] [--target-file PATH] [--dependency-contract TEXT] [--skill NAME]")
	}
	flags := flag.NewFlagSet("ticket subtask add", flag.ContinueOnError)
	title := flags.String("title", "", "Micro-task title")
	description := flags.String("description", "", "Micro-task description")
	criteria := flags.String("criteria", "", "Micro-task acceptance criteria")
	targetFile := flags.String("target-file", "", "Primary file to implement")
	sequence := flags.Int("sequence", 0, "Execution order (defaults to the next position)")
	var dependencyContracts stringFlags
	var taskSkills stringFlags
	flags.Var(&dependencyContracts, "dependency-contract", "Dependency contract (repeatable)")
	flags.Var(&taskSkills, "skill", "Relevant skill name (repeatable)")
	if err := flags.Parse(reorderTicketRunArgs(args[1:])); err != nil {
		return err
	}
	if flags.NArg() != 1 || strings.TrimSpace(*title) == "" {
		return fmt.Errorf("usage: scudo-ai ticket subtask add <ticket-id> --title TITLE [--sequence N] [--description TEXT] [--criteria TEXT] [--target-file PATH] [--dependency-contract TEXT] [--skill NAME]")
	}
	if *sequence < 0 {
		return fmt.Errorf("--sequence cannot be negative")
	}
	_, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()
	parent, err := store.GetByID(flags.Arg(0))
	if err != nil {
		return err
	}
	if *sequence == 0 {
		maxSequence := 0
		for _, task := range parent.MicroTasks {
			if task.SequenceOrder > maxSequence {
				maxSequence = task.SequenceOrder
			}
		}
		*sequence = maxSequence + 1
	}
	tasks, err := store.CreateMicroTasksBatch(parent.ID, []ticketing.MicroTask{{
		SequenceOrder:       *sequence,
		Title:               *title,
		Description:         *description,
		AcceptanceCriteria:  *criteria,
		TargetFile:          *targetFile,
		DependencyContracts: dependencyContracts,
		Skills:              taskSkills,
	}})
	if err != nil {
		return fmt.Errorf("create subtask: %w", err)
	}
	task := tasks[0]
	if _, err := fmt.Fprintf(os.Stdout, "%s %s (#%d · %s)\n",
		ui.Success(os.Stdout, "✓ Subtask added:"), task.Title, task.SequenceOrder, task.ID); err != nil {
		return fmt.Errorf("write subtask creation result: %w", err)
	}
	return nil
}

type stringFlags []string

func (f *stringFlags) String() string { return strings.Join(*f, ", ") }
func (f *stringFlags) Set(value string) error {
	*f = append(*f, strings.TrimSpace(value))
	return nil
}

func openTicketStore() (string, *ticketing.Store, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", nil, fmt.Errorf("get working directory: %w", err)
	}
	root, err := ticketing.FindProjectRoot(cwd)
	if err != nil {
		return "", nil, fmt.Errorf("no local backlog found; run 'scudo-ai ticket init' first")
	}
	store, err := ticketing.Open(root)
	if err != nil {
		return "", nil, err
	}
	return root, store, nil
}

func createTicket() (retErr error) {
	_, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()
	model := ticketui.NewEditor(ticketing.Ticket{})
	final, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("ticket editor: %w", err)
	}
	editor, ok := final.(ticketui.EditorModel)
	if !ok || editor.Cancelled() {
		if _, err := fmt.Fprintln(os.Stdout, ui.Muted(os.Stdout, "Ticket creation cancelled.")); err != nil {
			return fmt.Errorf("write ticket cancellation message: %w", err)
		}
		return nil
	}
	if !editor.Saved() {
		return nil
	}
	ticket, err := store.Create(editor.Ticket())
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s (%s)\n", ui.Success(os.Stdout, "✓ Ticket created:"), ticket.Title, ticket.ID); err != nil {
		return fmt.Errorf("write ticket creation result: %w", err)
	}
	return nil
}

func editTicket(id string) (retErr error) {
	_, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()
	existing, err := store.GetByID(id)
	if err != nil {
		return err
	}
	final, err := tea.NewProgram(ticketui.NewEditor(existing), tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("ticket editor: %w", err)
	}
	editor, ok := final.(ticketui.EditorModel)
	if !ok || editor.Cancelled() {
		if _, err := fmt.Fprintln(os.Stdout, ui.Muted(os.Stdout, "Ticket editing cancelled.")); err != nil {
			return fmt.Errorf("write ticket cancellation message: %w", err)
		}
		return nil
	}
	if !editor.Saved() {
		return nil
	}
	updated := editor.Ticket()
	updated.ID = existing.ID
	updated.VerifyCmd = existing.VerifyCmd
	if _, err := store.Update(updated); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Ticket updated:"), updated.Title); err != nil {
		return fmt.Errorf("write ticket update result: %w", err)
	}
	return nil
}

func listTickets() (retErr error) {
	_, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()
	tickets, err := store.List("")
	if err != nil {
		return err
	}
	final, err := tea.NewProgram(ticketui.NewBacklog(tickets), tea.WithAltScreen()).Run()
	if err != nil {
		return fmt.Errorf("ticket backlog: %w", err)
	}
	backlog, ok := final.(ticketui.BacklogModel)
	if !ok {
		return nil
	}
	action, selected := backlog.Action()
	if action == "edit" {
		final, err := tea.NewProgram(ticketui.NewEditor(selected), tea.WithAltScreen()).Run()
		if err != nil {
			return fmt.Errorf("ticket editor: %w", err)
		}
		editor, ok := final.(ticketui.EditorModel)
		if !ok || editor.Cancelled() {
			return nil
		}
		if editor.Saved() {
			updated := editor.Ticket()
			updated.ID = selected.ID
			updated.VerifyCmd = selected.VerifyCmd
			if _, err := store.Update(updated); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Ticket updated:"), updated.Title); err != nil {
				return fmt.Errorf("write ticket update result: %w", err)
			}
		}
	}
	return nil
}

// runTicketTask executes a ticket headlessly through the guarded local agent.
func runTicketTask(ctx context.Context, args []string) (retErr error) {
	flags := flag.NewFlagSet("ticket run", flag.ContinueOnError)
	modelFlag := flags.String("model", "", "Ollama model name (defaults to ticket assignment, then scudo-ai config)")
	timeout := flags.Duration("timeout", 30*time.Minute, "Maximum execution time (e.g. 45m, 2h)")
	success := flags.String("on-success", "review", "Ticket status after success: review or done")
	if err := flags.Parse(reorderTicketRunArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: scudo-ai ticket run <ticket-id> [--model NAME] [--timeout 30m] [--on-success review|done]")
	}
	if *timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}

	root, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()
	id := flags.Arg(0)
	ticket, err := store.GetByID(id)
	if err != nil {
		return err
	}

	model := strings.TrimSpace(*modelFlag)
	if model == "" {
		model = strings.TrimSpace(ticket.AssignedModel)
	}
	if model == "" {
		model = config.Load().Model
	}
	var status ticketing.Status
	switch strings.ToLower(strings.TrimSpace(*success)) {
	case "review":
		status = ticketing.StatusReview
	case "done":
		status = ticketing.StatusDone
	default:
		return fmt.Errorf("invalid --on-success value %q: expected review or done", *success)
	}

	client := ollama.New(config.Load().Host)
	executor := agent.NewTicketExecutor(client)
	runner, err := ticketRunner.New(store, executor, *timeout, status)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s · model %s · timeout %s\n",
		ui.Accent(os.Stdout, "▶ Running ticket"), ticket.Title, model, timeout.String()); err != nil {
		return fmt.Errorf("write ticket execution status: %w", err)
	}
	updated, runErr := runner.Run(ctx, id, model, root)
	if runErr != nil {
		if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Error(os.Stdout, "Ticket failed:"), runErr); err != nil {
			return fmt.Errorf("write ticket execution error: %w", err)
		}
		if _, err := fmt.Fprintf(os.Stdout, "  Status: %s\n  Execution log: .ticket-ai/tickets.db\n", updated.Status); err != nil {
			return fmt.Errorf("write ticket execution details: %w", err)
		}
		return runErr
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s · status %s\n", ui.Success(os.Stdout, "✓ Ticket execution completed:"), updated.Title, updated.Status); err != nil {
		return fmt.Errorf("write ticket completion status: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, updated.ExecutionLog)); err != nil {
		return fmt.Errorf("write ticket execution log: %w", err)
	}
	return nil
}

func reorderTicketRunArgs(args []string) []string {
	var options, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			options = append(options, arg)
			if !strings.Contains(arg, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				options = append(options, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(options, positional...)
}

// runTicketBatch processes the TODO backlog sequentially and always writes a
// Markdown report after a completed (non dry-run) batch.
func runTicketBatch(ctx context.Context, args []string) (retErr error) {
	flags := flag.NewFlagSet("ticket run-all", flag.ContinueOnError)
	priority := flags.String("priority", "", "Minimum priority: LOW, MEDIUM, HIGH or CRITICAL")
	limit := flags.Int("limit", 0, "Maximum number of TODO tickets to execute (0 = unlimited)")
	model := flags.String("model", "", "Default Ollama model for tickets without an assignment")
	dryRun := flags.Bool("dry-run", false, "Show the execution order without starting the agent")
	branchPerTicket := flags.Bool("git-branch-per-ticket", false, "Create an isolated Git branch and worktree for every ticket")
	if err := flags.Parse(reorderTicketRunArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: scudo-ai ticket run-all [--priority LOW|MEDIUM|HIGH|CRITICAL] [--limit N] [--model NAME] [--dry-run] [--git-branch-per-ticket]")
	}
	if *limit < 0 {
		return fmt.Errorf("--limit cannot be negative")
	}
	minPriority := ticketing.Priority(strings.ToUpper(strings.TrimSpace(*priority)))
	if minPriority != "" && minPriority != ticketing.PriorityLow && minPriority != ticketing.PriorityMedium && minPriority != ticketing.PriorityHigh && minPriority != ticketing.PriorityCritical {
		return fmt.Errorf("invalid --priority %q: expected LOW, MEDIUM, HIGH or CRITICAL", *priority)
	}
	root, store, err := openTicketStore()
	if err != nil {
		return err
	}
	defer func() {
		if err := store.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket store: %w", err))
		}
	}()

	client := ollama.New(config.Load().Host)
	executor := agent.NewTicketExecutor(client)
	runner, err := ticketRunner.New(store, executor, 30*time.Minute, ticketing.StatusReview)
	if err != nil {
		return err
	}
	orchestrator, err := ticketBatch.New(store, runner)
	if err != nil {
		return err
	}
	options := ticketBatch.Options{
		MinPriority: minPriority,
		Limit:       *limit,
		Model:       strings.TrimSpace(*model),
		DryRun:      *dryRun,
		Workspace:   root,
	}
	if options.Model == "" {
		options.Model = config.Load().Model
	}
	if *branchPerTicket {
		options.WorkspaceHook = ticketBatch.GitWorktreeHook{}
	}
	if *dryRun {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Accent(os.Stdout, "▶ Planned ticket batch")); err != nil {
			return fmt.Errorf("write ticket batch header: %w", err)
		}
	} else {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Accent(os.Stdout, "▶ Starting ticket batch")); err != nil {
			return fmt.Errorf("write ticket batch header: %w", err)
		}
	}
	var outputErr error
	summary, err := orchestrator.Run(ctx, options, func(outcome ticketBatch.Outcome) {
		if outputErr != nil {
			return
		}
		switch outcome.Status {
		case "SUCCESS":
			_, outputErr = fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓"), outcome.Ticket.Title)
		case "FAILED":
			_, outputErr = fmt.Fprintf(os.Stdout, "%s %s — %s\n", ui.Error(os.Stdout, "✗"), outcome.Ticket.Title, outcome.Reason)
		case "PLANNED":
			_, outputErr = fmt.Fprintf(os.Stdout, "%s %s · %s\n", ui.Muted(os.Stdout, "→"), outcome.Ticket.Title, outcome.Ticket.Priority)
		}
	})
	if err != nil {
		return err
	}
	if outputErr != nil {
		return fmt.Errorf("write ticket batch progress: %w", outputErr)
	}
	if _, err := fmt.Fprintf(os.Stdout, "\nProcessed: %d · Success: %d · Failed: %d · Skipped: %d\n", summary.Processed, summary.Succeeded, summary.Failed, summary.Skipped); err != nil {
		return fmt.Errorf("write ticket batch summary: %w", err)
	}
	if summary.ReportPath != "" {
		if _, err := fmt.Fprintf(os.Stdout, "Report: %s\n", summary.ReportPath); err != nil {
			return fmt.Errorf("write ticket batch report path: %w", err)
		}
	}
	if summary.Failed > 0 {
		return fmt.Errorf("ticket batch completed with %d failure(s); see report", summary.Failed)
	}
	return nil
}

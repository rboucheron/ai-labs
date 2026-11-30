package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/agent"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/memoryguard"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
	ticketRunner "github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/runner"
	ticketui "github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/tui"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
)

func runTicket(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: scudo-ai ticket <init|create|edit <id>|list|run>")
	}
	switch args[0] {
	case "init":
		if len(args) != 1 { return fmt.Errorf("usage: scudo-ai ticket init") }
		cwd, err := os.Getwd()
		if err != nil { return fmt.Errorf("get working directory: %w", err) }
		if info, err := os.Stat(filepath.Join(cwd, ".ticket-ai")); err == nil && info.IsDir() {
			fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "Ticket backlog is already initialized in this directory."))
			return fmt.Errorf("ticketing is already initialized")
		} else if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("inspect ticketing directory: %w", err)
		}
		if err := ticketing.InitProject(cwd); err != nil { return err }
		fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓"), ui.Accent(os.Stdout, "Local ticket backlog initialized in .ticket-ai/"))
		return nil
	case "create":
		if len(args) != 1 { return fmt.Errorf("usage: scudo-ai ticket create") }
		return createTicket()
	case "edit":
		if len(args) != 2 { return fmt.Errorf("usage: scudo-ai ticket edit <id>") }
		return editTicket(args[1])
	case "list", "backlog":
		if len(args) != 1 { return fmt.Errorf("usage: scudo-ai ticket list") }
		return listTickets()
	case "run":
		return runTicketTask(ctx, args[1:])
	default:
		return fmt.Errorf("unknown ticket command %q (expected init, create, edit, list, run)", args[0])
	}
}

func openTicketStore() (string, *ticketing.Store, error) {
	cwd, err := os.Getwd()
	if err != nil { return "", nil, fmt.Errorf("get working directory: %w", err) }
	root, err := ticketing.FindProjectRoot(cwd)
	if err != nil { return "", nil, fmt.Errorf("no local backlog found; run 'scudo-ai ticket init' first") }
	store, err := ticketing.Open(root)
	if err != nil { return "", nil, err }
	return root, store, nil
}

func createTicket() error {
	_, store, err := openTicketStore()
	if err != nil { return err }
	defer store.Close()
	model := ticketui.NewEditor(ticketing.Ticket{})
	final, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if err != nil { return fmt.Errorf("ticket editor: %w", err) }
	editor, ok := final.(ticketui.EditorModel)
	if !ok || editor.Cancelled() { fmt.Fprintln(os.Stdout, ui.Muted(os.Stdout, "Ticket creation cancelled.")); return nil }
	if !editor.Saved() { return nil }
	ticket, err := store.Create(editor.Ticket())
	if err != nil { return err }
	fmt.Fprintf(os.Stdout, "%s %s (%s)\n", ui.Success(os.Stdout, "✓ Ticket created:"), ticket.Title, ticket.ID)
	return nil
}

func editTicket(id string) error {
	_, store, err := openTicketStore()
	if err != nil { return err }
	defer store.Close()
	existing, err := store.GetByID(id)
	if err != nil { return err }
	final, err := tea.NewProgram(ticketui.NewEditor(existing), tea.WithAltScreen()).Run()
	if err != nil { return fmt.Errorf("ticket editor: %w", err) }
	editor, ok := final.(ticketui.EditorModel)
	if !ok || editor.Cancelled() { fmt.Fprintln(os.Stdout, ui.Muted(os.Stdout, "Ticket editing cancelled.")); return nil }
	if !editor.Saved() { return nil }
	updated := editor.Ticket()
	updated.ID = existing.ID
	if _, err := store.Update(updated); err != nil { return err }
	fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Ticket updated:"), updated.Title)
	return nil
}

func listTickets() error {
	_, store, err := openTicketStore()
	if err != nil { return err }
	defer store.Close()
	tickets, err := store.List("")
	if err != nil { return err }
	final, err := tea.NewProgram(ticketui.NewBacklog(tickets), tea.WithAltScreen()).Run()
	if err != nil { return fmt.Errorf("ticket backlog: %w", err) }
	backlog, ok := final.(ticketui.BacklogModel)
	if !ok { return nil }
	action, selected := backlog.Action()
	if action == "edit" {
		final, err := tea.NewProgram(ticketui.NewEditor(selected), tea.WithAltScreen()).Run()
		if err != nil { return fmt.Errorf("ticket editor: %w", err) }
		editor, ok := final.(ticketui.EditorModel)
		if !ok || editor.Cancelled() { return nil }
		if editor.Saved() {
			updated := editor.Ticket()
			updated.ID = selected.ID
			if _, err := store.Update(updated); err != nil { return err }
			fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Ticket updated:"), updated.Title)
		}
	}
	return nil
}


// runTicketTask executes a ticket headlessly through the guarded local agent.
func runTicketTask(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("ticket run", flag.ContinueOnError)
	modelFlag := flags.String("model", "", "Ollama model name (defaults to ticket assignment, then scudo-ai config)")
	timeout := flags.Duration("timeout", 30*time.Minute, "Maximum execution time (e.g. 45m, 2h)")
	success := flags.String("on-success", "review", "Ticket status after success: review or done")
	if err := flags.Parse(reorderTicketRunArgs(args)); err != nil { return err }
	if flags.NArg() != 1 { return fmt.Errorf("usage: scudo-ai ticket run <ticket-id> [--model NAME] [--timeout 30m] [--on-success review|done]") }
	if *timeout <= 0 { return fmt.Errorf("timeout must be positive") }

	root, store, err := openTicketStore()
	if err != nil { return err }
	defer store.Close()
	id := flags.Arg(0)
	ticket, err := store.GetByID(id)
	if err != nil { return err }

	model := strings.TrimSpace(*modelFlag)
	if model == "" { model = strings.TrimSpace(ticket.AssignedModel) }
	if model == "" { model = config.Load().Model }
	status := ticketing.StatusReview
	switch strings.ToLower(strings.TrimSpace(*success)) {
	case "review": status = ticketing.StatusReview
	case "done": status = ticketing.StatusDone
	default: return fmt.Errorf("invalid --on-success value %q: expected review or done", *success)
	}

	client := ollama.New(config.Load().Host)
	if err := client.Available(ctx); err != nil {
		return fmt.Errorf("%w. Start Ollama with 'ollama serve'.", err)
	}
	modelInfo, err := ensureModel(ctx, client, model)
	if err != nil { return err }
	memory, supported, err := memoryguard.Check(ctx, modelInfo.Size)
	if err != nil { return err }
	if supported && memory.FreePercent < memory.RequiredPercent {
		return fmt.Errorf("model launch blocked: only %d%% free memory; %s requires at least %d%%", memory.FreePercent, modelInfo.Name, memory.RequiredPercent)
	}

	executor := agent.NewTicketExecutor(client)
	runner, err := ticketRunner.New(store, executor, *timeout, status)
	if err != nil { return err }
	fmt.Fprintf(os.Stdout, "%s %s · model %s · timeout %s\n",
		ui.Accent(os.Stdout, "▶ Running ticket"), ticket.Title, model, timeout.String())
	updated, runErr := runner.Run(ctx, id, model, root)
	if runErr != nil {
		fmt.Fprintf(os.Stdout, "%s %s\n", ui.Error(os.Stdout, "Ticket failed:"), runErr)
		fmt.Fprintf(os.Stdout, "  Status: %s\n  Execution log: .ticket-ai/tickets.db\n", updated.Status)
		return runErr
	}
	fmt.Fprintf(os.Stdout, "%s %s · status %s\n", ui.Success(os.Stdout, "✓ Ticket execution completed:"), updated.Title, updated.Status)
	fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, updated.ExecutionLog))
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

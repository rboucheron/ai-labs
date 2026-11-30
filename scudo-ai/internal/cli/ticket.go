package cli

import (
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
	ticketui "github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing/tui"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
)

func runTicket(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: scudo-ai ticket <init|create|edit <id>|list>")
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
	default:
		return fmt.Errorf("unknown ticket command %q (expected init, create, edit, list)", args[0])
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

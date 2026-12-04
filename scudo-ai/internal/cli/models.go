package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/catalog"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/config"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/modelselector"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ollama"
	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ui"
	"github.com/spf13/cobra"
)

func newModelsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "models",
		Short: "Choose, download, or list Ollama models",
		Long:  "Interactively select or import a chat model, or use --list to print available models without selecting one.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args, err := legacyArgs(cmd)
			if err != nil {
				return err
			}
			return runModels(cmd.Context(), args)
		},
	}
	cmd.Flags().Bool("list", false, "List available models without selecting one")
	return cmd
}

func runModels(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("models", flag.ContinueOnError)
	listOnly := flags.Bool("list", false, "List available models without selecting one")
	if err := flags.Parse(args); err != nil {
		return err
	}

	cfg := config.Load()
	client := ollama.New(cfg.Host)
	var installed []ollama.Model
	if err := client.Available(ctx); err != nil {
		if !*listOnly {
			return fmt.Errorf("%w: start Ollama with 'ollama serve' to select or download a model", err)
		}
		if _, writeErr := fmt.Fprintf(os.Stdout, "%s %v\n\n", ui.Warning(os.Stdout, "Ollama unavailable:"), err); writeErr != nil {
			return fmt.Errorf("write Ollama warning: %w", writeErr)
		}
	} else {
		var err error
		installed, err = client.ListModels(ctx)
		if err != nil {
			return err
		}
	}

	entries := appendInstalledModels(catalog.ChatModels(), installed)
	if *listOnly {
		if err := ui.Banner(os.Stdout, version); err != nil {
			return fmt.Errorf("write model banner: %w", err)
		}
		return printModelCatalogue(entries, installed, cfg.Model)
	}

	index, customURL, selectedOK, err := modelselector.Select(entries, installed, cfg.Model)
	if err != nil {
		return err
	}
	if !selectedOK {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Selection cancelled.")); err != nil {
			return fmt.Errorf("write selection cancellation: %w", err)
		}
		return nil
	}

	isCustom := index == len(entries)
	var selected catalog.Model
	if isCustom {
		customURL = strings.TrimSpace(customURL)
		modelName, err := client.ValidateModelURL(ctx, customURL)
		if err != nil {
			return fmt.Errorf("invalid model URL: %w", err)
		}
		if isInstalled(installed, modelName) {
			return fmt.Errorf("model %q is already installed; select it from the model list", modelName)
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Accent(os.Stdout, "Importing "+modelName)); err != nil {
			return fmt.Errorf("write model import status: %w", err)
		}
		err = modelselector.ShowProgress("Import model from URL", func(update func(string, int64, int64)) error {
			return client.CreateModelFromURL(ctx, modelName, customURL, func(progress ollama.PullProgress) {
				update(progress.Status, progress.Completed, progress.Total)
			})
		})
		if err != nil {
			return err
		}
		installed, err = client.ListModels(ctx)
		if err != nil {
			return fmt.Errorf("model import completed but Ollama model list could not be refreshed: %w", err)
		}
		if !isInstalled(installed, modelName) {
			return fmt.Errorf("ollama reported a completed import but %q is not present in its model list", modelName)
		}
		selected = catalog.Model{Name: modelName, Publisher: "Custom URL", Description: "Imported from a remote GGUF file.", Capabilities: "Text · GGUF", ChatCompatible: true, SupportsTools: false}
		if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Success(os.Stdout, "Model imported and added to the selection list.")); err != nil {
			return fmt.Errorf("write model import completion: %w", err)
		}
	} else {
		selected = entries[index]
	}

	if !isCustom && !isInstalled(installed, selected.Name) {
		reader := bufio.NewReader(os.Stdin)
		if err := ui.Prompt(os.Stdout, fmt.Sprintf("%s is not installed. Download it? [Y/n] ›", selected.Name)); err != nil {
			return fmt.Errorf("write download prompt: %w", err)
		}
		answer, readErr := reader.ReadString('\n')
		if readErr != nil && answer == "" {
			return fmt.Errorf("read download confirmation: %w", readErr)
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "" && answer != "y" && answer != "yes" {
			if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Muted(os.Stdout, "Download cancelled. Default model unchanged.")); err != nil {
				return fmt.Errorf("write download cancellation: %w", err)
			}
			return nil
		}
		if err := modelselector.ShowProgress("Download "+selected.Name, func(update func(string, int64, int64)) error {
			return client.PullModel(ctx, selected.Name, func(progress ollama.PullProgress) {
				update(progress.Status, progress.Completed, progress.Total)
			})
		}); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Success(os.Stdout, "Download completed.")); err != nil {
			return fmt.Errorf("write download completion: %w", err)
		}
	}

	if err := config.SaveModel(selected.Name); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s %s\n", ui.Success(os.Stdout, "✓ Default model set to"), ui.Accent(os.Stdout, selected.Name)); err != nil {
		return fmt.Errorf("write selected model: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "  Run %s to start chatting.\n", ui.Strong(os.Stdout, "scudo-ai chat")); err != nil {
		return fmt.Errorf("write chat instruction: %w", err)
	}
	if !selected.SupportsTools {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "This model does not advertise tool calling; chat-only mode will be used.")); err != nil {
			return fmt.Errorf("write model capability warning: %w", err)
		}
	}
	if config.ModelEnvironmentValue() != "" {
		if _, err := fmt.Fprintf(os.Stdout, "%s\n", ui.Warning(os.Stdout, "SCUDO_AI_MODEL (or legacy QCODE_MODEL) overrides the saved default until unset.")); err != nil {
			return fmt.Errorf("write model override warning: %w", err)
		}
	}
	return nil
}

func printModelCatalogue(entries []catalog.Model, installed []ollama.Model, current string) error {
	if err := ui.Section(os.Stdout, "Ollama model library · chat models"); err != nil {
		return fmt.Errorf("write model-library heading: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "  %s\n\n", ui.Muted(os.Stdout, "Choose a model to make it your local default.")); err != nil {
		return fmt.Errorf("write model-selection instruction: %w", err)
	}
	for index, model := range entries {
		status := ui.Warning(os.Stdout, "not installed")
		if isInstalled(installed, model.Name) {
			status = ui.Success(os.Stdout, "● installed")
		}
		marker := " "
		if current == model.Name {
			marker = ui.Accent(os.Stdout, "◆")
		}
		if _, err := fmt.Fprintf(os.Stdout, " %s %s %-23s %s\n", marker, ui.Muted(os.Stdout, fmt.Sprintf("%2d.", index+1)), ui.Strong(os.Stdout, model.Name), status); err != nil {
			return fmt.Errorf("write model entry: %w", err)
		}
		if _, err := fmt.Fprintf(os.Stdout, "      %s · %s\n", model.Publisher, ui.Muted(os.Stdout, model.Description)); err != nil {
			return fmt.Errorf("write model description: %w", err)
		}
		if _, err := fmt.Fprintf(os.Stdout, "      %s %s\n\n", ui.Muted(os.Stdout, "Capabilities:"), model.Capabilities); err != nil {
			return fmt.Errorf("write model capabilities: %w", err)
		}
	}
	if _, err := fmt.Fprintf(os.Stdout, "  %s\n", ui.Muted(os.Stdout, "◆ Current default  ·  ● Installed")); err != nil {
		return fmt.Errorf("write model legend: %w", err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "\n%s\n", ui.Muted(os.Stdout, "Specialized 4B models (not conversational):")); err != nil {
		return fmt.Errorf("write specialized model heading: %w", err)
	}
	for _, model := range catalog.SpecializedModels() {
		if _, err := fmt.Fprintf(os.Stdout, "  %s %-26s %s\n", ui.Muted(os.Stdout, "–"), model.Name, ui.Muted(os.Stdout, model.Description)); err != nil {
			return fmt.Errorf("write specialized model: %w", err)
		}
	}
	return nil
}

func appendInstalledModels(entries []catalog.Model, installed []ollama.Model) []catalog.Model {
	for _, model := range installed {
		if _, exists := catalog.Find(model.Name); exists {
			continue
		}
		if strings.HasSuffix(model.Name, ":latest") {
			if _, exists := catalog.Find(strings.TrimSuffix(model.Name, ":latest")); exists {
				continue
			}
		}
		name := model.Name
		for _, entry := range entries {
			if entry.Name == name {
				name = ""
				break
			}
		}
		if name == "" {
			continue
		}
		entries = append(entries, catalog.Model{
			Name: name, Publisher: "Local Ollama", Description: "Installed local model.",
			Capabilities: "Capabilities not declared", ChatCompatible: true, SupportsTools: false,
		})
	}
	return entries
}

func isInstalled(installed []ollama.Model, name string) bool {
	for _, model := range installed {
		if model.Name == name || model.Name == name+":latest" {
			return true
		}
	}
	return false
}

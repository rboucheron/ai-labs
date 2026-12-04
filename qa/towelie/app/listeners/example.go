package listeners

import (
	"context"
	"log/slog"

	"github.com/rboucheron/ai-labs/qa/towelie/app/events"
)

func HandleExample(ctx context.Context, e events.ExampleEvent) error {
	slog.InfoContext(ctx, "Example event received", "id", e.ID)

	return nil
}

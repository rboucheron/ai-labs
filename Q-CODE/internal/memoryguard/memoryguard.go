// Package memoryguard checks whether macOS has enough available memory
// before Q-CODE starts a local model.
package memoryguard

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const (
	// BaseFreePercent is the minimum free-memory percentage for compact models.
	BaseFreePercent = 40
	modelSizeStep   = int64(4 * 1024 * 1024 * 1024)
	thresholdStep   = 5
	maxFreePercent  = 95
)

var freePercentPattern = regexp.MustCompile(`(?i)System-wide memory free percentage:\s*(\d{1,3})\s*%`)

// Result describes the memory check performed before a model is launched.
type Result struct {
	FreePercent     int
	RequiredPercent int
}

// RequiredFreePercent increases the safety margin by five percentage points
// for each additional 4 GiB of model weights above the 4 GiB baseline.
func RequiredFreePercent(modelSize int64) int {
	required := BaseFreePercent
	if modelSize > modelSizeStep {
		extra := modelSize - modelSizeStep
		steps := int((extra + modelSizeStep - 1) / modelSizeStep)
		required += steps * thresholdStep
	}
	if required > maxFreePercent {
		return maxFreePercent
	}
	return required
}

// Check reads the system-wide free-memory percentage on macOS.
// On other operating systems the guard is not applicable and returns supported=false.
func Check(ctx context.Context, modelSize int64) (result Result, supported bool, err error) {
	if runtime.GOOS != "darwin" {
		return Result{}, false, nil
	}
	if modelSize <= 0 {
		return Result{}, false, fmt.Errorf("cannot apply memory guard: Ollama returned an invalid model size")
	}

	command, err := exec.LookPath("memory_pressure")
	if err != nil {
		return Result{}, false, fmt.Errorf("cannot run macOS memory guard: memory_pressure was not found in PATH: %w", err)
	}

	output, err := exec.CommandContext(ctx, command, "-Q").CombinedOutput()
	if err != nil {
		return Result{}, false, fmt.Errorf("memory_pressure failed: %w: %s", err, strings.TrimSpace(string(output)))
	}

	freePercent, err := ParseFreePercent(string(output))
	if err != nil {
		return Result{}, false, err
	}

	return Result{
		FreePercent:     freePercent,
		RequiredPercent: RequiredFreePercent(modelSize),
	}, true, nil
}

// ParseFreePercent extracts the free-memory percentage printed by memory_pressure.
func ParseFreePercent(output string) (int, error) {
	matches := freePercentPattern.FindStringSubmatch(output)
	if len(matches) != 2 {
		return 0, fmt.Errorf("could not parse the system-wide free-memory percentage from memory_pressure output")
	}
	percent, err := strconv.Atoi(matches[1])
	if err != nil || percent < 0 || percent > 100 {
		return 0, fmt.Errorf("memory_pressure returned an invalid free-memory percentage %q", matches[1])
	}
	return percent, nil
}

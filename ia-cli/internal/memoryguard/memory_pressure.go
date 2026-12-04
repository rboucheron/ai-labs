// Package memoryguard checks whether macOS has enough available memory
// before ia-cli starts a local model.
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

var freePercentPattern = regexp.MustCompile(`(?i)System-wide memory free percentage:\s*(\d{1,3})\s*%`)

// CheckMinimumFreePercent applies the macOS memory guard using an explicit
// minimum free-memory percentage for workloads with known runtime requirements.
func CheckMinimumFreePercent(ctx context.Context, requiredPercent int) (result Result, supported bool, err error) {
	if requiredPercent < 0 || requiredPercent > 100 {
		return Result{}, false, fmt.Errorf("required free-memory percentage %d is outside 0-100", requiredPercent)
	}
	if runtime.GOOS != "darwin" {
		return Result{}, false, nil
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
	return Result{FreePercent: freePercent, RequiredPercent: requiredPercent}, true, nil
}

// Check reads the system-wide free-memory percentage on macOS.
// On other operating systems the guard is not applicable and returns supported=false.
func Check(ctx context.Context, modelSize int64) (result Result, supported bool, err error) {
	if modelSize <= 0 {
		return Result{}, false, fmt.Errorf("cannot apply memory guard: Ollama returned an invalid model size")
	}
	if runtime.GOOS != "darwin" {
		return Result{}, false, nil
	}
	return CheckMinimumFreePercent(ctx, RequiredFreePercent(modelSize))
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

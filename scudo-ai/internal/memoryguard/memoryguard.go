package memoryguard

const (
	// BaseFreePercent is the minimum free-memory percentage for compact models.
	BaseFreePercent = 40
	modelSizeStep   = int64(4 * 1024 * 1024 * 1024)
	thresholdStep   = 5
	maxFreePercent  = 95
)

type Result struct {
	FreePercent     int
	RequiredPercent int
}

// RequiredFreePercent adds five percentage points for each 4 GiB above the baseline.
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

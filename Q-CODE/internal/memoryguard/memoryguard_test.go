package memoryguard

import "testing"

func TestParseFreePercent(t *testing.T) {
	output := "The system has 17179869184 (4194304 pages with a page size of 4096).\nSystem-wide memory free percentage: 47%\n"
	got, err := ParseFreePercent(output)
	if err != nil {
		t.Fatalf("ParseFreePercent() error = %v", err)
	}
	if got != 47 {
		t.Fatalf("ParseFreePercent() = %d, want 47", got)
	}
}

func TestParseFreePercentRejectsInvalidOutput(t *testing.T) {
	for _, output := range []string{
		"",
		"System-wide memory free percentage: unavailable",
		"System-wide memory free percentage: 101%",
	} {
		if _, err := ParseFreePercent(output); err == nil {
			t.Errorf("ParseFreePercent(%q) expected an error", output)
		}
	}
}

func TestRequiredFreePercentScalesWithModelSize(t *testing.T) {
	tests := []struct {
		name string
		size int64
		want int
	}{
		{name: "compact model", size: 2 * 1024 * 1024 * 1024, want: 40},
		{name: "4 GiB model", size: 4 * 1024 * 1024 * 1024, want: 40},
		{name: "slightly above 4 GiB", size: 4*1024*1024*1024 + 1, want: 45},
		{name: "8 GiB model", size: 8 * 1024 * 1024 * 1024, want: 45},
		{name: "12 GiB model", size: 12 * 1024 * 1024 * 1024, want: 50},
		{name: "very large model is capped", size: 100 * 1024 * 1024 * 1024, want: 95},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := RequiredFreePercent(test.size); got != test.want {
				t.Fatalf("RequiredFreePercent() = %d, want %d", got, test.want)
			}
		})
	}
}

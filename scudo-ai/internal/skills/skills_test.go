package skills

import "testing"

func TestLoadKnownSkills(t *testing.T) {
	for _, name := range Names() {
		content, err := Load(name)
		if err != nil {
			t.Fatalf("Load(%q): %v", name, err)
		}
		if content == "" {
			t.Fatalf("Load(%q) returned empty content", name)
		}
	}
}

func TestLoadUnknownSkill(t *testing.T) {
	if _, err := Load("unknown"); err == nil {
		t.Fatal("expected unknown skill to return an error")
	}
}

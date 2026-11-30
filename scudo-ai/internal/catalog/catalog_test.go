package catalog

import "testing"

func TestAllContainsOnly4BModelTags(t *testing.T) {
	for _, model := range All() {
		if model.Name == "" {
			t.Fatal("model name must not be empty")
		}
		if len(model.Name) < 3 || model.Name[len(model.Name)-3:] != ":4b" {
			t.Errorf("model %q does not use an exact :4b tag", model.Name)
		}
	}
}

func TestChatModelsExcludeDecisionOnlyModels(t *testing.T) {
	for _, model := range ChatModels() {
		if !model.ChatCompatible {
			t.Errorf("model %q must be chat compatible", model.Name)
		}
	}
	for _, model := range SpecializedModels() {
		if model.ChatCompatible {
			t.Errorf("specialized model %q must not be chat compatible", model.Name)
		}
	}
}

func TestFind(t *testing.T) {
	model, ok := Find("qwen3.5:4b")
	if !ok {
		t.Fatal("expected qwen3.5:4b to be in the catalogue")
	}
	if !model.SupportsTools {
		t.Fatal("qwen3.5:4b should advertise tool support")
	}
	if model, ok := Find("d3:4b"); !ok || model.ChatCompatible {
		t.Fatal("d3:4b should be listed as a non-chat decision model")
	}
	if _, ok := Find("qwen3:8b"); ok {
		t.Fatal("unexpected non-4B model in the catalogue")
	}
}

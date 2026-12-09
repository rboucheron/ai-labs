package catalog

// Model describes a model in the curated Ollama Library catalogue.
type Model struct {
	Name           string
	Publisher      string
	Description    string
	Capabilities   string
	ChatCompatible bool
	SupportsTools  bool
}

var models = []Model{
	{Name: "qwen2.5-coder:7b", Publisher: "Alibaba", Description: "Code-specific model for code generation, reasoning, and bug fixing.", Capabilities: "Text, tools", ChatCompatible: true, SupportsTools: true},
	{Name: "qwen3.5:4b", Publisher: "Alibaba", Description: "Multilingual reasoning and coding with image input.", Capabilities: "Text, vision, tools, thinking", ChatCompatible: true, SupportsTools: true},
	{Name: "qwen3:4b", Publisher: "Alibaba", Description: "Compact reasoning, coding, and multilingual chat.", Capabilities: "Text, tools, thinking", ChatCompatible: true, SupportsTools: true},
	{Name: "qwen3-vl:4b", Publisher: "Alibaba", Description: "Vision-language model for screenshots, images, and agent workflows.", Capabilities: "Text, vision, tools, thinking", ChatCompatible: true, SupportsTools: true},
	{Name: "gemma3:4b", Publisher: "Google", Description: "Compact instruction-following model for chat and multimodal tasks.", Capabilities: "Text, vision", ChatCompatible: true},
	{Name: "d3:4b", Description: "Specialized model for non-chat decision tasks.", Capabilities: "Reasoning", ChatCompatible: false},
	{Name: "translategemma:4b", Publisher: "Google", Description: "Specialized translation model covering 55 languages.", Capabilities: "Text, vision (translation)", ChatCompatible: true, SupportsTools: false},
	{Name: "qwen:4b", Publisher: "Alibaba", Description: "Legacy Qwen 1.5 model; kept for compatibility with existing Ollama installs.", Capabilities: "Text", ChatCompatible: true, SupportsTools: false},
}

func All() []Model {
	result := make([]Model, len(models))
	copy(result, models)
	return result
}

func ChatModels() []Model {
	var result []Model
	for _, model := range models {
		if model.ChatCompatible {
			result = append(result, model)
		}
	}
	return result
}

func SpecializedModels() []Model {
	var result []Model
	for _, model := range models {
		if !model.ChatCompatible {
			result = append(result, model)
		}
	}
	return result
}

func Find(name string) (Model, bool) {
	for _, model := range models {
		if model.Name == name {
			return model, true
		}
	}
	return Model{}, false
}

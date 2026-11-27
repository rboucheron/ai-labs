package catalog

// Model describes a model in the curated Ollama Library catalogue.
// The catalogue intentionally contains chat-capable models with an exact 4B tag.
type Model struct {
	Name         string
	Publisher    string
	Description  string
	Capabilities string
	SupportsTools bool
}

var models = []Model{
	{Name:"qwen3.5:4b", Publisher:"Alibaba", Description:"Multilingual reasoning and coding with image input.", Capabilities:"Text, vision, tools, thinking", SupportsTools:true},
	{Name:"qwen3:4b", Publisher:"Alibaba", Description:"Compact reasoning, coding, and multilingual chat.", Capabilities:"Text, tools, thinking", SupportsTools:true},
	{Name:"qwen3-vl:4b", Publisher:"Alibaba", Description:"Vision-language model for screenshots, images, and agent workflows.", Capabilities:"Text, vision, tools, thinking", SupportsTools:true},
	{Name:"nemotron-3-nano:4b", Publisher:"NVIDIA", Description:"Efficient reasoning model with agent and tool-use support.", Capabilities:"Text, tools, thinking", SupportsTools:true},
	{Name:"bonsai-2:4b", Publisher:"Prism ML", Description:"Ternary-weight multimodal model designed for efficient inference.", Capabilities:"Text, vision, tools, thinking", SupportsTools:true},
	{Name:"gemma3:4b", Publisher:"Google", Description:"General-purpose multilingual chat and image understanding.", Capabilities:"Text, vision", SupportsTools:false},
	{Name:"medgemma1.5:4b", Publisher:"Google", Description:"Specialized model for medical text and medical-image understanding.", Capabilities:"Text, vision (medical)", SupportsTools:false},
	{Name:"translategemma:4b", Publisher:"Google", Description:"Specialized translation model covering 55 languages.", Capabilities:"Text, vision (translation)", SupportsTools:false},
	{Name:"qwen:4b", Publisher:"Alibaba", Description:"Legacy Qwen 1.5 model; kept for compatibility with existing Ollama installs.", Capabilities:"Text", SupportsTools:false},
}

// All returns a copy so callers cannot mutate the shared catalogue.
func All() []Model {
	result := make([]Model, len(models))
	copy(result, models)
	return result
}

// Find returns a catalogue entry by its exact Ollama model name.
func Find(name string) (Model, bool) {
	for _, model := range models {
		if model.Name == name {
			return model, true
		}
	}
	return Model{}, false
}

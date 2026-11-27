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
	{Name:"qwen3.5:4b", Publisher:"Alibaba", Description:"Multilingual reasoning and coding with image input.", Capabilities:"Text, vision, tools, thinking", ChatCompatible:true, SupportsTools:true},
	{Name:"qwen3:4b", Publisher:"Alibaba", Description:"Compact reasoning, coding, and multilingual chat.", Capabilities:"Text, tools, thinking", ChatCompatible:true, SupportsTools:true},
	{Name:"qwen3-vl:4b", Publisher:"Alibaba", Description:"Vision-language model for screenshots, images, and agent workflows.", Capabilities:"Text, vision, tools, thinking", ChatCompatible:true, SupportsTools:true},
	{Name:"nemotron-3-nano:4b", Publisher:"NVIDIA", Description:"3.5B active parameters in a 30B MoE model; efficient reasoning and agent workflows.", Capabilities:"Text, tools, thinking", ChatCompatible:true, SupportsTools:true},
	{Name:"bonsai-2:4b", Publisher:"Prism ML", Description:"Ternary-weight multimodal model designed for efficient inference.", Capabilities:"Text, vision, tools, thinking", ChatCompatible:true, SupportsTools:true},
	{Name:"gemma3:4b", Publisher:"Google", Description:"General-purpose multilingual chat and image understanding.", Capabilities:"Text, vision", ChatCompatible:true, SupportsTools:false},
	{Name:"medgemma1.5:4b", Publisher:"Google", Description:"Specialized model for medical text and medical-image understanding.", Capabilities:"Text, vision (medical)", ChatCompatible:true, SupportsTools:false},
	{Name:"translategemma:4b", Publisher:"Google", Description:"Specialized translation model covering 55 languages.", Capabilities:"Text, vision (translation)", ChatCompatible:true, SupportsTools:false},
	{Name:"qwen:4b", Publisher:"Alibaba", Description:"Legacy Qwen 1.5 model; kept for compatibility with existing Ollama installs.", Capabilities:"Text", ChatCompatible:true, SupportsTools:false},
	{Name:"d3:4b", Publisher:"vLLM Semantic Router", Description:"Decision model for classification and scoring; does not generate conversational answers.", Capabilities:"Decision, vision", ChatCompatible:false},
	{Name:"tev1:4b", Publisher:"Together AI", Description:"Decision model for choice, true/false, and rubric scoring.", Capabilities:"Decision, thinking", ChatCompatible:false},
	{Name:"pplx-decider-flash:4b", Publisher:"Perplexity", Description:"Decision model that returns calibrated probabilities instead of conversational text.", Capabilities:"Decision, vision", ChatCompatible:false},
}

// All returns a copy of every curated official-library 4B model.
func All() []Model {
	result := make([]Model, len(models))
	copy(result, models)
	return result
}

// ChatModels returns models compatible with the Q-CODE conversational interface.
func ChatModels() []Model {
	var result []Model
	for _, model := range models {
		if model.ChatCompatible {
			result = append(result, model)
		}
	}
	return result
}

// SpecializedModels returns 4B models that are not conversational chat models.
func SpecializedModels() []Model {
	var result []Model
	for _, model := range models {
		if !model.ChatCompatible {
			result = append(result, model)
		}
	}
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

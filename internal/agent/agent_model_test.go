package agent

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestOpenAIModelOptions(t *testing.T) {
	want := []string{openAIModelTerra, openAIModelSol, openAIModelLuna}

	if got := GetProviderModels("openai"); !reflect.DeepEqual(got, want) {
		t.Fatalf("GetProviderModels(openai) = %v, want %v", got, want)
	}
	if got := GetDefaultModel("openai"); got != openAIModelTerra {
		t.Fatalf("GetDefaultModel(openai) = %q, want %q", got, openAIModelTerra)
	}
}

func TestResolveProviderModel(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		model    string
		want     string
	}{
		{name: "openai default", provider: "openai", want: openAIModelTerra},
		{name: "current openai selection", provider: "openai", model: openAIModelSol, want: openAIModelSol},
		{name: "unknown openai selection", provider: "openai", model: "unknown", want: openAIModelTerra},
		{name: "other provider selection", provider: "ollama", model: "custom", want: "custom"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ResolveProviderModel(test.provider, test.model); got != test.want {
				t.Fatalf("ResolveProviderModel(%q, %q) = %q, want %q", test.provider, test.model, got, test.want)
			}
		})
	}
}

func TestReasoningEffortForOpenAIModels(t *testing.T) {
	for _, model := range []string{openAIModelTerra, openAIModelSol, openAIModelLuna} {
		t.Run(model, func(t *testing.T) {
			if got := reasoningEffortForModel(model); got != reasoningEffortNone {
				t.Fatalf("reasoningEffortForModel(%q) = %q, want %q", model, got, reasoningEffortNone)
			}
		})
	}
}

func TestReasoningEffortForCompatibleProviderModel(t *testing.T) {
	if got := reasoningEffortForModel("gemini-2.5-flash"); got != "" {
		t.Fatalf("reasoningEffortForModel(gemini-2.5-flash) = %q, want empty", got)
	}
}

func TestOpenAIRequestIncludesDisabledReasoning(t *testing.T) {
	request := buildOpenAIRequest(openAIModelTerra, nil, []openAITool{{Type: "function"}})
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(payload), `"reasoning_effort":"none"`) {
		t.Fatalf("request payload does not disable reasoning: %s", payload)
	}
}

func TestOpenAIRequestOmitsDisplayContent(t *testing.T) {
	messages := []Message{{Role: "user", Content: "expanded prompt", DisplayContent: "/who"}}
	request := buildOpenAIRequest(openAIModelTerra, messages, nil)
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(payload), "display_content") || strings.Contains(string(payload), "/who") {
		t.Fatalf("request payload includes UI-only content: %s", payload)
	}
}

func TestOpenAIRequestOmitsUsage(t *testing.T) {
	messages := []Message{{
		Role:    "assistant",
		Content: "done",
		Usage:   &TokenUsage{InputTokens: 1200, CachedTokens: 800, OutputTokens: 50, TotalTokens: 1250, Calls: 2},
	}}
	request := buildOpenAIRequest(openAIModelTerra, messages, nil)
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(payload), `"usage"`) || strings.Contains(string(payload), "input_tokens") {
		t.Fatalf("request payload includes usage metadata: %s", payload)
	}
}

func TestTokenUsageAccumulationAndExtraction(t *testing.T) {
	openAI := tokenUsageFromOpenAI(&openAIUsage{
		PromptTokens:     1000,
		CompletionTokens: 150,
		PromptTokensDetails: &openAIPromptTokensDetails{
			CachedTokens: 600,
		},
	})
	if openAI == nil || openAI.InputTokens != 1000 || openAI.CachedTokens != 600 || openAI.OutputTokens != 150 || openAI.TotalTokens != 1150 || openAI.Calls != 1 {
		t.Fatalf("unexpected openAI usage: %+v", openAI)
	}

	converted := convertAnthropicResponse(anthropicResponse{
		Content: []anthropicContent{{Type: "text", Text: "ok"}},
		Usage: &anthropicUsage{
			InputTokens:              200,
			CacheReadInputTokens:     500,
			CacheCreationInputTokens: 100,
			OutputTokens:             80,
		},
	})
	if converted.TokenUsage == nil || converted.TokenUsage.InputTokens != 800 || converted.TokenUsage.CachedTokens != 500 || converted.TokenUsage.CacheWriteTokens != 100 || converted.TokenUsage.OutputTokens != 80 || converted.TokenUsage.TotalTokens != 880 || converted.TokenUsage.Calls != 1 {
		t.Fatalf("unexpected anthropic usage: %+v", converted.TokenUsage)
	}

	var total TokenUsage
	if total.nonZero() != nil {
		t.Fatalf("expected zero TokenUsage.nonZero() to return nil")
	}
	total.add(*openAI)
	total.add(*converted.TokenUsage)
	if total.InputTokens != 1800 || total.CachedTokens != 1100 || total.CacheWriteTokens != 100 || total.OutputTokens != 230 || total.TotalTokens != 2030 || total.Calls != 2 {
		t.Fatalf("unexpected accumulated usage: %+v", total)
	}
}

package agent

import (
	"clustta/internal/agent/planning"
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

func TestOpenAIProviderUsesResponsesEndpoint(t *testing.T) {
	if got := providers["openai"].URL; got != "https://api.openai.com/v1/responses" {
		t.Fatalf("providers[openai].URL = %q, want %q", got, "https://api.openai.com/v1/responses")
	}
}

func TestOpenAIResponsesRequestFormat(t *testing.T) {
	rawReasoning := json.RawMessage(`{"id":"rs_1","type":"reasoning","summary":[]}`)
	rawCall := json.RawMessage(`{"id":"fc_1","type":"function_call","call_id":"call_1","name":"list_assets","arguments":"{}"}`)
	messages := []Message{
		{Role: "system", Content: "system rule 1"},
		{Role: "system", Content: "system rule 2"},
		{Role: "user", Content: "find assets"},
		{
			Role:           "assistant",
			Content:        nil,
			ToolCalls:      []ToolCall{{ID: "call_1", Type: "function", Function: FunctionCall{Name: "list_assets", Arguments: "{}"}}},
			ResponseOutput: []json.RawMessage{rawReasoning, rawCall},
		},
		{Role: "tool", ToolCallID: "call_1", Content: `{"ok":true}`},
		{
			Role:      "assistant",
			Content:   "checking more",
			ToolCalls: []ToolCall{{ID: "call_legacy", Type: "function", Function: FunctionCall{Name: "get_asset", Arguments: `{"id":"a1"}`}}},
		},
	}
	tools := []openAITool{{
		Type: "function",
		Function: openAIToolFunction{
			Name:        "list_assets",
			Description: "List assets",
			Parameters:  map[string]interface{}{"type": "object"},
		},
	}}

	request := buildOpenAIResponsesRequest(openAIModelSol, messages, tools)
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded["model"] != openAIModelSol {
		t.Fatalf("model = %v, want %q", decoded["model"], openAIModelSol)
	}
	if decoded["instructions"] != "system rule 1\n\nsystem rule 2" {
		t.Fatalf("instructions = %v", decoded["instructions"])
	}
	reasoning, _ := decoded["reasoning"].(map[string]interface{})
	if reasoning["effort"] != reasoningEffortMedium {
		t.Fatalf("reasoning = %v, want effort %q", decoded["reasoning"], reasoningEffortMedium)
	}

	rawTools, _ := decoded["tools"].([]interface{})
	if len(rawTools) != 1 {
		t.Fatalf("len(tools) = %d, want 1", len(rawTools))
	}
	tool, _ := rawTools[0].(map[string]interface{})
	if tool["type"] != "function" || tool["name"] != "list_assets" || tool["description"] != "List assets" {
		t.Fatalf("unexpected flattened tool: %v", tool)
	}
	if _, nested := tool["function"]; nested {
		t.Fatalf("tool should be flattened without function wrapper: %v", tool)
	}

	input, _ := decoded["input"].([]interface{})
	if len(input) != 6 {
		t.Fatalf("len(input) = %d, want 6: %s", len(input), payload)
	}
	if item, _ := input[1].(map[string]interface{}); item["type"] != "reasoning" || item["id"] != "rs_1" {
		t.Fatalf("input[1] = %v, want raw reasoning item", input[1])
	}
	if item, _ := input[2].(map[string]interface{}); item["type"] != "function_call" || item["call_id"] != "call_1" {
		t.Fatalf("input[2] = %v, want raw function_call item", input[2])
	}
	if item, _ := input[3].(map[string]interface{}); item["type"] != "function_call_output" || item["call_id"] != "call_1" || item["output"] != `{"ok":true}` {
		t.Fatalf("input[3] = %v, want function_call_output", input[3])
	}
	if item, _ := input[4].(map[string]interface{}); item["role"] != "assistant" || item["content"] != "checking more" {
		t.Fatalf("input[4] = %v, want legacy assistant text", input[4])
	}
	if item, _ := input[5].(map[string]interface{}); item["type"] != "function_call" || item["call_id"] != "call_legacy" || item["name"] != "get_asset" {
		t.Fatalf("input[5] = %v, want legacy function_call", input[5])
	}
}

func TestConvertOpenAIResponsesResponse(t *testing.T) {
	rawOutput := []json.RawMessage{
		json.RawMessage(`{"id":"rs_1","type":"reasoning","summary":[]}`),
		json.RawMessage(`{"id":"fc_1","type":"function_call","call_id":"call_1","name":"list_assets","arguments":"{\"limit\":5}"}`),
		json.RawMessage(`{"id":"msg_1","type":"message","role":"assistant","content":[{"type":"output_text","text":"Working "},{"type":"output_text","text":"on it"}]}`),
	}
	resp, err := convertOpenAIResponsesResponse(openAIResponsesResponse{
		Output: rawOutput,
		Usage: &openAIResponsesUsage{
			InputTokens:  1200,
			OutputTokens: 200,
			InputTokensDetails: &openAIResponsesInputTokensDetails{
				CachedTokens: 900,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("len(Choices) = %d, want 1", len(resp.Choices))
	}
	msg := resp.Choices[0].Message
	if msg.Content != "Working on it" {
		t.Fatalf("Content = %v, want %q", msg.Content, "Working on it")
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_1" || msg.ToolCalls[0].Function.Name != "list_assets" {
		t.Fatalf("unexpected ToolCalls: %+v", msg.ToolCalls)
	}
	if len(msg.ResponseOutput) != 3 {
		t.Fatalf("len(ResponseOutput) = %d, want 3", len(msg.ResponseOutput))
	}
	if resp.TokenUsage == nil || resp.TokenUsage.InputTokens != 1200 || resp.TokenUsage.CachedTokens != 900 || resp.TokenUsage.OutputTokens != 200 || resp.TokenUsage.TotalTokens != 1400 || resp.TokenUsage.Calls != 1 {
		t.Fatalf("unexpected TokenUsage: %+v", resp.TokenUsage)
	}
}

func TestOpenAICompatRequestOmitsReasoningEffortAndInternalFields(t *testing.T) {
	messages := []Message{{
		Role:           "assistant",
		Content:        "done",
		DisplayContent: "/who",
		ResponseOutput: []json.RawMessage{json.RawMessage(`{"id":"rs_1","type":"reasoning"}`)},
		Usage:          &TokenUsage{InputTokens: 100, TotalTokens: 100, Calls: 1},
	}}
	request := buildOpenAIRequest("gemini-2.5-flash", messages, []openAITool{{Type: "function"}})
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	text := string(payload)
	for _, forbidden := range []string{"reasoning_effort", "response_output", "display_content", `"usage"`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("compat request payload contains %q: %s", forbidden, payload)
		}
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

func TestCollectBlockedPlanNotesDeduplicatesErrorsBeforeWarnings(t *testing.T) {
	changes := []planning.Change{
		{Warnings: []string{"dependency already exists", "  "}},
		{Warnings: []string{"dependency already exists"}, Errors: []string{"target asset missing"}},
		{Errors: []string{"target asset missing", "permission denied"}},
	}

	got := collectBlockedPlanNotes(changes)
	want := []string{"target asset missing", "permission denied", "dependency already exists"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collectBlockedPlanNotes() = %#v, want %#v", got, want)
	}
}

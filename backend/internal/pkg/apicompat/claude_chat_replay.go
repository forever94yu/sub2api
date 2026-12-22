package apicompat

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

// Chat has no standard signed-thinking field. This replay extension retains
// the original block order, including empty thinking and interleaved tool calls.
type ChatProviderSpecificFields struct {
	AnthropicOutput []ResponsesOutput `json:"anthropic_output,omitempty"`
}

func anthropicChatReplayFields(output []ResponsesOutput) *ChatProviderSpecificFields {
	for _, item := range output {
		if item.Type == "reasoning" && strings.HasPrefix(item.EncryptedContent, anthropicThinkingEnvelopePrefix) {
			return &ChatProviderSpecificFields{AnthropicOutput: output}
		}
	}
	return nil
}

func replayAnthropicChatMessage(message ChatMessage) ([]ResponsesInputItem, error) {
	output := message.ProviderSpecificFields.AnthropicOutput
	if anthropicChatReplayFields(output) == nil {
		return nil, fmt.Errorf("invalid Anthropic signed history replay")
	}
	for _, item := range output {
		if item.Type != "reasoning" && item.Type != "message" && item.Type != "function_call" {
			return nil, fmt.Errorf("unsupported Anthropic history item %q", item.Type)
		}
	}
	visible := ResponsesToChatCompletions(&ResponsesResponse{Output: output}, "").Choices[0].Message
	wantText, err := parseAssistantContent(visible.Content)
	if err != nil {
		return nil, err
	}
	gotText, err := parseAssistantContent(message.Content)
	if err != nil {
		return nil, err
	}
	if wantText != gotText || !reflect.DeepEqual(visible.ToolCalls, message.ToolCalls) {
		return nil, fmt.Errorf("signed Anthropic history must be replayed with unchanged text and tool calls")
	}
	encoded, err := json.Marshal(output)
	if err != nil {
		return nil, err
	}
	var items []ResponsesInputItem
	if err := json.Unmarshal(encoded, &items); err != nil {
		return nil, err
	}
	return items, nil
}

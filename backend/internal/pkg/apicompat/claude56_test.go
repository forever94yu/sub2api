package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaude56ResponsesAdaptiveEffort(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, effort := range []string{"", "low", "medium", "high", "xhigh", "max"} {
			var req ResponsesRequest
			require.NoError(t, json.Unmarshal([]byte(`{"model":"`+model+`","input":"hi","reasoning":{"effort":"`+effort+`"}}`), &req))
			out, err := ResponsesToAnthropicRequest(&req)
			require.NoError(t, err)
			require.NotNil(t, out.Thinking)
			require.Equal(t, "adaptive", out.Thinking.Type)
			want := effort
			if want == "" {
				want = "medium"
			}
			require.Equal(t, want, out.OutputConfig.Effort)
		}
		for _, field := range []string{`"reasoning":{"effort":"none"}`, `"reasoning":{"effort":"minimal"}`, `"tool_choice":"required"`, `"temperature":0.5`, `"top_p":0.5`} {
			var req ResponsesRequest
			require.NoError(t, json.Unmarshal([]byte(`{"model":"`+model+`","input":"hi",`+field+`}`), &req))
			_, err := ResponsesToAnthropicRequest(&req)
			require.Error(t, err, field)
		}
	}
}

func TestClaude56SchemaFailureIsNotSuccessful(t *testing.T) {
	resp := &AnthropicResponse{ID: "msg_schema", Model: "claude-sonnet-5-6", StopReason: AnthropicStopReasonPtr("schema_enforcement_failed"), Content: []AnthropicContentBlock{{Type: "tool_use", ID: "tool1", Name: "lookup", Input: json.RawMessage(`{}`)}}, Usage: AnthropicUsage{InputTokens: 17, OutputTokens: 23}}
	out := AnthropicToResponsesResponse(resp)
	require.Equal(t, "failed", out.Status)
	require.NotNil(t, out.Error)
	require.Equal(t, "schema_enforcement_failed", out.Error.Code)
	require.Empty(t, out.Output, "invalid strict tool output must not be executable")
	require.Equal(t, 23, out.Usage.OutputTokens, "schema failure remains billable")
	state := NewAnthropicEventToResponsesState()
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_start", Message: resp}, state)
	AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_delta", Delta: &AnthropicDelta{StopReason: "schema_enforcement_failed"}, Usage: &AnthropicUsage{OutputTokens: 23}}, state)
	events := AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_stop"}, state)
	require.NotEmpty(t, events)
	terminal := events[len(events)-1]
	require.Equal(t, "response.failed", terminal.Type)
	require.Equal(t, "failed", terminal.Response.Status)
	require.Equal(t, "schema_enforcement_failed", terminal.Response.Error.Code)
	require.Equal(t, 23, terminal.Response.Usage.OutputTokens)
}

func TestClaude56DefersToolCompletionUntilSuccessfulStop(t *testing.T) {
	for _, stop := range []string{"tool_use", "schema_enforcement_failed"} {
		for _, closed := range []bool{false, true} {
			state := NewAnthropicEventToResponsesState()
			AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_start", Message: &AnthropicResponse{Model: "claude-opus-5-6"}}, state)
			AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_start", ContentBlock: &AnthropicContentBlock{Type: "tool_use", ID: "tool1", Name: "lookup"}}, state)
			AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_delta", Delta: &AnthropicDelta{Type: "input_json_delta", PartialJSON: `{"value":"test"}`}}, state)
			if closed {
				require.Empty(t, AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "content_block_stop"}, state), "tool completion must wait for the stop reason")
			}
			AnthropicEventToResponsesEvents(&AnthropicStreamEvent{Type: "message_delta", Delta: &AnthropicDelta{StopReason: stop}, Usage: &AnthropicUsage{OutputTokens: 23}}, state)
			events := FinalizeAnthropicResponsesStream(state)
			terminal := events[len(events)-1]
			if stop == "schema_enforcement_failed" {
				require.Len(t, events, 1)
				require.Equal(t, "response.failed", terminal.Type)
				require.Empty(t, terminal.Response.Output)
			} else {
				require.Equal(t, "response.completed", terminal.Type)
				require.Len(t, terminal.Response.Output, 1)
				require.Equal(t, `{"value":"test"}`, terminal.Response.Output[0].Arguments)
			}
			for i := 1; i < len(events); i++ {
				require.Greater(t, events[i].SequenceNumber, events[i-1].SequenceNumber)
			}
			require.Equal(t, 23, terminal.Response.Usage.OutputTokens)
		}
	}
}

func TestClaude56StructuredOutputRequest(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		var req ResponsesRequest
		require.NoError(t, json.Unmarshal([]byte(`{"model":"`+model+`","input":"hi","text":{"format":{"type":"json_schema","name":"answer","strict":true,"schema":{"type":"object","properties":{"answer":{"type":"string"}},"required":["answer"],"additionalProperties":false}}},"tools":[{"type":"function","name":"lookup","strict":true,"parameters":{"type":"object","properties":{}}}]}`), &req))
		out, err := ResponsesToAnthropicRequest(&req)
		require.NoError(t, err)
		encoded, err := json.Marshal(out)
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(encoded, &body))
		config, ok := body["output_config"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "medium", config["effort"])
		require.NotNil(t, config["format"])
		tools, ok := body["tools"].([]any)
		require.True(t, ok)
		require.Len(t, tools, 1)
		tool, ok := tools[0].(map[string]any)
		require.True(t, ok)
		require.Equal(t, true, tool["strict"])
	}
}

func TestClaude56ChatSignedToolRoundTrip(t *testing.T) {
	original := &AnthropicResponse{Model: "claude-opus-5-6", Content: []AnthropicContentBlock{
		{Type: "text", Text: "before"}, {Type: "thinking", Thinking: "", Signature: "signed-empty"},
		{Type: "redacted_thinking", Data: "opaque"}, {Type: "text", Text: "after"},
		{Type: "tool_use", ID: "toolu_lookup", Name: "lookup", Input: json.RawMessage(`{"value":"ok"}`)},
	}, StopReason: AnthropicStopReasonPtr("tool_use")}
	response := AnthropicToResponsesResponse(original)
	chat := ResponsesToChatCompletions(response, original.Model)
	req := &ChatCompletionsRequest{Model: original.Model, Messages: []ChatMessage{
		{Role: "user", Content: json.RawMessage(`"hi"`)}, chat.Choices[0].Message,
		{Role: "tool", ToolCallID: chat.Choices[0].Message.ToolCalls[0].ID, Content: json.RawMessage(`"result"`)},
	}}
	converted, err := ChatCompletionsToResponses(req)
	require.NoError(t, err)
	ant, err := ResponsesToAnthropicRequest(converted)
	require.NoError(t, err)
	var content []AnthropicContentBlock
	require.NoError(t, json.Unmarshal(ant.Messages[1].Content, &content))
	require.Equal(t, original.Content, content)
	message := chat.Choices[0].Message
	message.Content = json.RawMessage(`"edited"`)
	_, err = chatAssistantToResponses(message)
	require.Error(t, err, "edited text must not silently reuse the signed history")
	state := NewResponsesEventToChatState()
	chunks := ResponsesEventToChatChunks(&ResponsesStreamEvent{Type: "response.completed", Response: response}, state)
	require.NotEmpty(t, chunks)
	require.NotNil(t, chunks[0].Choices[0].Delta.ProviderSpecificFields)
	require.Equal(t, chat.Choices[0].Message.ProviderSpecificFields, chunks[0].Choices[0].Delta.ProviderSpecificFields)
}

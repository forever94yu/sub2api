package service

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
)

const gpt63DeadlineUsageResponse = `{
	"id":"resp_gpt63_deadline","model":"gpt-6.3-astra","status":"incomplete",
	"incomplete_details":{"reason":"reasoning_deadline_exceeded"},"output":[],
	"usage":{"input_tokens":12000,"output_tokens":1186,"total_tokens":13186,
		"input_tokens_details":{"cached_tokens":4000,"cache_write_tokens":7000,
			"cache_write_tokens_details":{"ttl_30m_tokens":3000,"ttl_12h_tokens":4000}},
		"output_tokens_details":{"reasoning_tokens":1024}}
}`

func gpt63DeadlineExpectedUsage() OpenAIUsage {
	return OpenAIUsage{
		InputTokens: 12000, OutputTokens: 1186, CacheReadInputTokens: 4000,
		CacheCreationInputTokens: 7000, CacheCreation30mTokens: 3000, CacheCreation12hTokens: 4000,
	}
}

func TestGPT63UsageDeadlineAcrossHTTPAndStreams(t *testing.T) {
	want := gpt63DeadlineExpectedUsage()
	httpUsage, ok := extractOpenAIUsageFromJSONBytes([]byte(gpt63DeadlineUsageResponse))
	require.True(t, ok)
	require.Equal(t, want, httpUsage)
	require.Equal(t, 1000, httpUsage.InputTokens-httpUsage.CacheReadInputTokens-httpUsage.CacheCreationInputTokens)

	terminal := []byte(`{"type":"response.incomplete","response":` + gpt63DeadlineUsageResponse + `}`)
	streamUsage := OpenAIUsage{}
	svc := &OpenAIGatewayService{}
	svc.parseSSEUsageBytes([]byte(`{"type":"response.in_progress","response":{"id":"resp_gpt63_deadline","model":"gpt-6.3-astra","usage":null}}`), &streamUsage)
	require.Equal(t, OpenAIUsage{}, streamUsage)
	svc.parseSSEUsageBytes(terminal, &streamUsage)
	svc.parseSSEUsageBytes(terminal, &streamUsage)
	require.Equal(t, want, streamUsage, "terminal usage is a snapshot, and reasoning is already in output")

	websocketUsage := OpenAIUsage{}
	parseOpenAIWSResponseUsageFromCompletedEvent(terminal, &websocketUsage)
	require.Equal(t, want, websocketUsage, "managed WebSocket also accounts for an incomplete response")
}

func TestGPT63UsageDeadlineSurvivesChatAndMessagesConversion(t *testing.T) {
	var response apicompat.ResponsesResponse
	require.NoError(t, json.Unmarshal([]byte(gpt63DeadlineUsageResponse), &response))
	want := gpt63DeadlineExpectedUsage()
	require.Equal(t, want, copyOpenAIUsageFromResponsesUsage(response.Usage))

	chat := apicompat.ResponsesToChatCompletions(&response, response.Model)
	require.NotNil(t, chat.Usage)
	require.Equal(t, 1186, chat.Usage.CompletionTokens)
	require.Equal(t, 13186, chat.Usage.TotalTokens)
	require.NotNil(t, chat.Usage.CompletionTokensDetails)
	require.Equal(t, 1024, chat.Usage.CompletionTokensDetails.ReasoningTokens)
	chatBody, err := json.Marshal(chat)
	require.NoError(t, err)
	require.Equal(t, &want, extractCCStreamUsage(string(chatBody)), "native Chat usage aliases preserve both cache-write lifetimes")
	require.Equal(t, want, copyOpenAIUsageFromResponsesUsage(apicompat.ChatUsageToResponsesUsage(chat.Usage)))

	messages := apicompat.ResponsesToAnthropic(&response, response.Model)
	require.Equal(t, 1000, messages.Usage.InputTokens, "Messages input excludes reads and writes")
	require.Equal(t, 1186, messages.Usage.OutputTokens)
	require.Equal(t, want, copyOpenAIUsageFromResponsesUsage(apicompat.AnthropicToResponsesResponse(messages).Usage))

	created := &apicompat.ResponsesStreamEvent{Type: "response.created", Response: &apicompat.ResponsesResponse{ID: response.ID, Model: response.Model}}
	terminal := &apicompat.ResponsesStreamEvent{Type: "response.incomplete", Response: &response}
	chatState := apicompat.NewResponsesEventToChatState()
	chatState.IncludeUsage = true
	apicompat.ResponsesEventToChatChunks(created, chatState)
	chatChunks := apicompat.ResponsesEventToChatChunks(terminal, chatState)
	chatUsageCount := 0
	for _, chunk := range chatChunks {
		if chunk.Usage != nil {
			chatUsageCount++
			require.Equal(t, want, copyOpenAIUsageFromResponsesUsage(apicompat.ChatUsageToResponsesUsage(chunk.Usage)))
		}
	}
	require.Equal(t, 1, chatUsageCount)
	require.Empty(t, apicompat.FinalizeResponsesChatStream(chatState), "EOF must not emit a second usage snapshot")

	messagesState := apicompat.NewResponsesEventToAnthropicState()
	apicompat.ResponsesEventToAnthropicEvents(created, messagesState)
	messageEvents := apicompat.ResponsesEventToAnthropicEvents(terminal, messagesState)
	messageUsageCount := 0
	for _, event := range messageEvents {
		if event.Type == "message_delta" && event.Usage != nil {
			messageUsageCount++
			require.Equal(t, messages.Usage, *event.Usage)
		}
	}
	require.Equal(t, 1, messageUsageCount)
	require.Empty(t, apicompat.FinalizeResponsesAnthropicStream(messagesState))
}

package openai_ws_v2

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGPT63UsageDeadlineTerminalPreservesTurnAccounting(t *testing.T) {
	state := &relayState{requestModel: "gpt-6.3-astra"}
	startAt := time.Unix(0, 0)
	nowFn := func() time.Time { return startAt.Add(time.Second) }
	observe := func(body string) observedUpstreamEvent {
		return observeUpstreamMessage(state, []byte(body), startAt, nowFn, nil)
	}
	created := observe(`{"type":"response.created","response":{"id":"resp_deadline","model":"gpt-6.3-astra","usage":null}}`)
	require.False(t, created.terminal)
	require.Equal(t, Usage{}, state.usage)
	deadline := observe(`{"type":"response.incomplete","response":{"id":"resp_deadline","model":"gpt-6.3-astra","status":"incomplete","incomplete_details":{"reason":"reasoning_deadline_exceeded"},"usage":{"input_tokens":12000,"output_tokens":1186,"total_tokens":13186,"input_tokens_details":{"cached_tokens":4000,"cache_write_tokens":7000,"cache_write_tokens_details":{"ttl_30m_tokens":3000,"ttl_12h_tokens":4000}},"output_tokens_details":{"reasoning_tokens":1024}}}}`)
	want := Usage{
		InputTokens: 12000, OutputTokens: 1186, CacheReadInputTokens: 4000,
		CacheCreationInputTokens: 7000, CacheCreation30mTokens: 3000, CacheCreation12hTokens: 4000,
	}
	require.True(t, deadline.terminal)
	require.Equal(t, want, deadline.usage)
	var turns []RelayTurnResult
	emit := func(turn RelayTurnResult) { turns = append(turns, turn) }
	emitTurnComplete(emit, state, deadline)
	require.Len(t, turns, 1)
	require.Equal(t, "resp_deadline", turns[0].RequestID)
	require.Equal(t, "response.incomplete", turns[0].TerminalEventType)
	require.Equal(t, want, turns[0].Usage)

	observe(`{"type":"response.created","response":{"id":"resp_next","model":"gpt-6.3-astra","usage":null}}`)
	next := observe(`{"type":"response.completed","response":{"id":"resp_next","model":"gpt-6.3-astra","usage":{"input_tokens":100,"output_tokens":10,"input_tokens_details":{"cached_tokens":0,"cache_write_tokens":0},"output_tokens_details":{"reasoning_tokens":8}}}}`)
	emitTurnComplete(emit, state, next)
	require.Len(t, turns, 2)
	require.Equal(t, "resp_next", turns[1].RequestID)
	require.Equal(t, Usage{InputTokens: 100, OutputTokens: 10}, turns[1].Usage, "a later response must not inherit the expired turn's cache buckets")
	want.InputTokens += 100
	want.OutputTokens += 10
	require.Equal(t, want, state.usage, "session totals include each response's output once, including reasoning")
}

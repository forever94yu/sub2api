package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestClaude56RejectsInvalidSettingsBeforeForward(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, endpoint := range []string{"messages", "messages/count_tokens"} {
			for _, field := range []string{
				`"thinking":{"type":"disabled"}`, `"thinking":{"type":"enabled","budget_tokens":1024}`,
				`"thinking":{"type":"between_tools"}`, `"thinking":{"type":"adaptive","budget_tokens":0}`,
				`"output_config":{"effort":"none"}`, `"output_config":{"effort":"minimal"}`,
				`"temperature":0.5`, `"top_p":0.5`, `"top_k":10`,
				`"tool_choice":{"type":"any"}`, `"tool_choice":{"type":"tool","name":"lookup"}`,
				`"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"prefill"}]`,
			} {
				t.Run(model+"/"+endpoint+"/"+field, func(t *testing.T) {
					fields := map[string]json.RawMessage{}
					require.NoError(t, json.Unmarshal([]byte(`{`+field+`}`), &fields))
					fields["model"] = json.RawMessage(`"custom-claude"`)
					if _, ok := fields["messages"]; !ok {
						fields["messages"] = json.RawMessage(`[{"role":"user","content":"hi"}]`)
					}
					body, err := json.Marshal(fields)
					require.NoError(t, err)
					parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
					require.NoError(t, err)
					account := newAnthropicAPIKeyAccountForTest()
					account.Credentials["model_mapping"] = map[string]any{"custom-claude": model}
					upstream := &anthropicHTTPUpstreamRecorder{err: fmt.Errorf("unexpected upstream call")}
					svc := newForwardPartialUsageServiceForTest(upstream)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, nil)
					if endpoint == "messages" {
						_, err = svc.Forward(context.Background(), c, account, parsed)
					} else {
						err = svc.ForwardCountTokens(context.Background(), c, account, parsed)
					}
					require.Error(t, err)
					require.Equal(t, http.StatusBadRequest, c.Writer.Status())
					require.Nil(t, upstream.lastReq)
				})
			}
		}
	}
}

func TestClaude56PreservesBoundThinkingHistory(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		body := []byte(`{"model":"` + model + `","messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"signed-empty"},{"type":"redacted_thinking","data":"opaque"},{"type":"text","text":"answer"}]},{"role":"user","content":"continue"}]}`)
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
		require.NoError(t, err)
		require.True(t, parsed.ThinkingEnabled)
		for name, filter := range map[string]func([]byte, string) []byte{"initial": FilterThinkingBlocks, "retry": FilterThinkingBlocksForRetry, "signature": FilterSignatureSensitiveBlocksForRetry} {
			require.Equal(t, body, filter(body, model), name)
		}
		out, _ := normalizeClaudeOAuthRequestBody(body, model, claudeOAuthNormalizeOptions{})
		require.False(t, gjson.GetBytes(out, "temperature").Exists())
		require.Equal(t, gjson.GetBytes(body, "messages").Raw, gjson.GetBytes(out, "messages").Raw)
	}
}

func TestClaude56BedrockUsesGlobalRuntimeProfile(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		account := &Account{Platform: PlatformAnthropic, Type: AccountTypeBedrock, Credentials: map[string]any{"aws_region": "us-east-1"}}
		resolved, ok := ResolveBedrockModelID(account, model)
		require.True(t, ok)
		require.Equal(t, "global.anthropic."+model, resolved)
		require.False(t, isBedrockMantleModelID(resolved))
	}
}

func TestClaude56BedrockPreservesEffortAndBoundHistory(t *testing.T) {
	for _, model := range []string{"global.anthropic.claude-opus-5-6", "global.anthropic.claude-sonnet-5-6"} {
		body := []byte(`{"model":"alias","stream":true,"output_config":{"effort":"max","format":{"type":"json_schema","schema":{"type":"object"}}},"thinking":{"type":"adaptive"},"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"signed"},{"type":"tool_use","id":"tool-1","name":"lookup","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool-1","content":"ok","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`)
		out, err := PrepareBedrockRequestBodyWithTokens(body, model, nil, true)
		require.NoError(t, err)
		require.Equal(t, gjson.GetBytes(body, "output_config").Raw, gjson.GetBytes(out, "output_config").Raw)
		require.Equal(t, gjson.GetBytes(body, "messages").Raw, gjson.GetBytes(out, "messages").Raw)
		require.Equal(t, "adaptive", gjson.GetBytes(out, "thinking.type").String())
		require.False(t, gjson.GetBytes(out, "model").Exists())
		require.False(t, gjson.GetBytes(out, "stream").Exists())
	}
}

func claude56StreamFixture(model, stop string, bedrock bool) []byte {
	events := []string{
		`{"type":"message_start","message":{"id":"msg56","model":"` + model + `","usage":{"input_tokens":9,"cache_read_input_tokens":11,"cache_creation_input_tokens":5,"cache_creation":{"ephemeral_5m_input_tokens":2,"ephemeral_1h_input_tokens":3}}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"signed"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tool-1","name":"lookup","input":{}}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"value\":\"ok\"}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"message_delta","delta":{"stop_reason":"` + stop + `"},"usage":{"output_tokens":23}}`,
		`{"type":"message_stop"}`,
	}
	var out bytes.Buffer
	for _, event := range events {
		if !bedrock {
			fmt.Fprintf(&out, "data: %s\n\n", event)
			continue
		}
		payload, _ := json.Marshal(map[string]string{"bytes": base64.StdEncoding.EncodeToString([]byte(event))})
		header := append([]byte{11}, []byte(":event-type")...)
		header = append(header, 7, 0, 5)
		header = append(header, []byte("chunk")...)
		frame := make([]byte, 12+len(header)+len(payload)+4)
		binary.BigEndian.PutUint32(frame, uint32(len(frame)))
		binary.BigEndian.PutUint32(frame[4:], uint32(len(header)))
		binary.BigEndian.PutUint32(frame[8:], crc32.ChecksumIEEE(frame[:8]))
		copy(frame[12:], header)
		copy(frame[12+len(header):], payload)
		binary.BigEndian.PutUint32(frame[len(frame)-4:], crc32.ChecksumIEEE(frame[:len(frame)-4]))
		_, _ = out.Write(frame)
	}
	return out.Bytes()
}

func TestClaude56CompatibilityRoutesAndSchemaFailure(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		for _, bedrock := range []bool{false, true} {
			for _, endpoint := range []string{"responses", "chat/completions"} {
				for _, stream := range []bool{false, true} {
					for _, stop := range []string{"tool_use", "schema_enforcement_failed"} {
						t.Run(fmt.Sprintf("%s/bedrock=%t/%s/stream=%t/%s", model, bedrock, endpoint, stream, stop), func(t *testing.T) {
							upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}, "X-Amzn-Requestid": {"aws56"}}, Body: io.NopCloser(bytes.NewReader(claude56StreamFixture(model, stop, bedrock)))}}
							svc := newForwardPartialUsageServiceForTest(upstream)
							account := newAnthropicAPIKeyAccountForTest()
							account.Extra = nil
							account.Credentials["model_mapping"] = map[string]any{"alias56": model}
							if bedrock {
								account.Type = AccountTypeBedrock
								account.Credentials["auth_mode"] = "apikey"
								account.Credentials["aws_region"] = "eu-west-1"
							}
							rec := httptest.NewRecorder()
							c, _ := gin.CreateTestContext(rec)
							c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, nil)
							body := []byte(fmt.Sprintf(`{"model":"alias56","stream":%t,"stream_options":{"include_usage":true},"input":"hi","messages":[{"role":"user","content":"hi"}]}`, stream))
							var result *ForwardResult
							var err error
							if endpoint == "responses" {
								result, err = svc.ForwardAsResponses(context.Background(), c, account, body, nil)
							} else {
								result, err = svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil)
							}
							require.NoError(t, err)
							require.NotNil(t, result)
							require.Equal(t, 9, result.Usage.InputTokens)
							require.Equal(t, 23, result.Usage.OutputTokens)
							require.Equal(t, 2, result.Usage.CacheCreation5mTokens)
							require.Equal(t, 3, result.Usage.CacheCreation1hTokens)
							require.Equal(t, "medium", gjson.GetBytes(upstream.lastBody, "output_config.effort").String())
							if bedrock {
								require.Equal(t, "bedrock-runtime.eu-west-1.amazonaws.com", upstream.lastReq.URL.Host)
								require.Contains(t, upstream.lastReq.URL.Path, "global.anthropic."+model)
								require.Contains(t, upstream.lastReq.URL.Path, "invoke-with-response-stream")
								require.Equal(t, "aws56", result.RequestID)
							}
							if stream {
								require.Contains(t, rec.Body.String(), ": ping\n\n")
							}
							if stop == "schema_enforcement_failed" {
								if endpoint == "chat/completions" {
									require.Contains(t, rec.Body.String(), `"completion_tokens":23`)
								}
								require.Contains(t, rec.Body.String(), "schema_enforcement_failed")
								require.NotContains(t, rec.Body.String(), "response.function_call_arguments.done")
								require.NotContains(t, rec.Body.String(), "response.completed")
								require.NotContains(t, rec.Body.String(), `"finish_reason":"tool_calls"`)
								if !stream && endpoint == "chat/completions" {
									require.Equal(t, 502, rec.Code)
								}
							} else {
								require.Equal(t, 200, rec.Code)
								require.Contains(t, rec.Body.String(), "lookup")
							}
						})
					}
				}
			}
		}
	}
}

func TestClaude56PartnerValidationAndFastMetadata(t *testing.T) {
	for _, kind := range []string{AccountTypeBedrock, AccountTypeServiceAccount} {
		account := &Account{Platform: PlatformAnthropic, Type: kind, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "claude-opus-5-6"}}}
		body := []byte(`{"model":"alias","thinking":{"type":"disabled"},"messages":[{"role":"user","content":"hi"}]}`)
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		svc := &GatewayService{}
		require.Equal(t, body, svc.ApplyBedrockCCCompat(c, body, "alias", account, nil))
		_, err = svc.Forward(context.Background(), c, account, parsed)
		require.Error(t, err)
		require.Equal(t, 400, rec.Code)
	}
	for _, model := range []string{"claude-opus-5-6", "projects/test/locations/global/publishers/anthropic/models/claude-opus-5-6"} {
		result := &ForwardResult{Model: model, UpstreamModel: model, Duration: time.Second}
		attachAnthropicBillingMetadata(nil, &Account{Platform: PlatformAnthropic, Type: AccountTypeServiceAccount}, result, "fast", "us")
		require.NotNil(t, result.ServiceTier)
		require.Equal(t, "fast", *result.ServiceTier)
		require.Empty(t, result.InferenceGeo)
		_, multiplier := claudeTokenPricingModifiers(model, *result.ServiceTier, "")
		require.Equal(t, 2.0, multiplier)
	}
	_, err := io.ReadAll(&bedrockCompatReader{body: io.NopCloser(strings.NewReader("bad")), decoder: newBedrockEventStreamDecoder(strings.NewReader("bad"))})
	require.Error(t, err)
}

func TestClaude56TruncatedBufferedUsage(t *testing.T) {
	for _, bedrock := range []bool{false, true} {
		for _, chat := range []bool{false, true} {
			payload := claude56StreamFixture("claude-opus-5-6", "schema_enforcement_failed", bedrock)
			if bedrock {
				payload = payload[:len(payload)-10]
			} else {
				payload = []byte(strings.TrimSuffix(string(payload), "data: {\"type\":\"message_stop\"}\n\n"))
			}
			resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(payload))}
			if bedrock {
				adaptBedrockResponseForAnthropicCompat(resp)
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			svc := &GatewayService{}
			var result *ForwardResult
			var err error
			if chat {
				result, err = svc.handleCCBufferedFromAnthropic(resp, c, "alias", "claude-opus-5-6", nil, time.Now())
			} else {
				result, err = svc.handleResponsesBufferedStreamingResponse(resp, c, "alias", "claude-opus-5-6", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
			}
			require.Error(t, err)
			require.NotNil(t, result)
			require.Equal(t, 23, result.Usage.OutputTokens)
			require.Equal(t, 9, result.Usage.InputTokens)
			require.Equal(t, 502, rec.Code)
			require.True(t, c.Writer.Written(), "a partial billable request must not be retried")
		}
	}
}

func TestClaude56BedrockNativeStreamRetainsModelAndUsage(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"X-Amzn-Requestid": {"aws-native56"}}, Body: io.NopCloser(bytes.NewReader(claude56StreamFixture(model, "tool_use", true)))}}
		svc := newForwardPartialUsageServiceForTest(upstream)
		account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeBedrock, Credentials: map[string]any{"auth_mode": "apikey", "api_key": "test-token"}}
		body := []byte(`{"model":"` + model + `","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
		parsed, err := ParseGatewayRequest(NewRequestBodyRef(body), PlatformAnthropic)
		require.NoError(t, err)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		result, err := svc.Forward(context.Background(), c, account, parsed)
		require.NoError(t, err)
		require.Equal(t, 23, result.Usage.OutputTokens)
		require.Equal(t, model, result.UpstreamResponseModel)
		require.Equal(t, "aws-native56", result.RequestID)
		require.Contains(t, rec.Body.String(), "signed")
	}
}

func TestClaude56BedrockInvocationMetrics(t *testing.T) {
	upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"X-Amzn-Requestid": {"aws-metrics56"}}, Body: io.NopCloser(strings.NewReader(`{"id":"msg56","model":"claude-opus-5-6","type":"message","content":[],"stop_reason":"end_turn","amazon-bedrock-invocationMetrics":{"inputTokenCount":13,"outputTokenCount":17}}`))}}
	svc := newForwardPartialUsageServiceForTest(upstream)
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeBedrock, Credentials: map[string]any{"auth_mode": "apikey", "api_key": "test-token"}}
	parsed, err := ParseGatewayRequest(NewRequestBodyRef([]byte(`{"model":"claude-opus-5-6","messages":[{"role":"user","content":"hi"}]}`)), PlatformAnthropic)
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	result, err := svc.Forward(context.Background(), c, account, parsed)
	require.NoError(t, err)
	require.Equal(t, 13, result.Usage.InputTokens)
	require.Equal(t, 17, result.Usage.OutputTokens)
	require.Equal(t, "claude-opus-5-6", result.UpstreamResponseModel)
	require.NotContains(t, rec.Body.String(), "amazon-bedrock-invocationMetrics")
}

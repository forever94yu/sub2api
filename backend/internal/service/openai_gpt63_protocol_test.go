//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT63ExactModelIdentity(t *testing.T) {
	const model = "gpt-6.3-astra"
	for _, input := range []string{model, strings.ToUpper(model), "openai/" + model} {
		got, ok := normalizeKnownCodexModel(input)
		require.True(t, ok, input)
		require.Equal(t, model, got, input)
		require.True(t, supportsOpenAIMaxReasoningEffort(input), input)
		require.True(t, shouldAutoInjectPromptCacheKeyForCompat(input), input)
	}
	for _, input := range []string{model + "-preview", model + "-2026-12-12", model + "-high", model + "-codex", strings.ReplaceAll(model, "-", "_"), "20261212-" + model} {
		_, ok := normalizeKnownCodexModel(input)
		require.False(t, ok, input)
		require.Empty(t, normalizeKnownOpenAICodexModel(input), input)
		require.Equal(t, []string{input}, usageBillingModelCandidates(input), input)
	}
}

func TestGPT63ReasoningPolicyPreservesPersistentOmission(t *testing.T) {
	account := rawChatCompletionsTestAccount()
	account.Credentials["model_mapping"] = map[string]any{"custom-gpt63": "gpt-6.3-astra"}
	mappings := []ReasoningEffortMapping{{From: "low", To: "high"}, {From: "high", To: "minimal"}}
	for _, tt := range []struct{ reasoning, effort, want string }{
		{`"reasoning":{"effort":"none"}`, "", "high"},
		{`"reasoning":{"effort":"minimal"}`, "", "high"},
		{`"reasoning":{"effort":"high"}`, "", "low"},
		{`"reasoning_effort":"ultra"`, "reasoning_effort", "max"},
		{`"reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}`, "", ""},
	} {
		body := []byte(fmt.Sprintf(`{"model":"custom-gpt63","instructions":"stable instructions","input":[{"role":"developer","content":"stable prefix"}],%s,"temperature":0.7,"top_p":0.9,"logprobs":true,"top_logprobs":2,"include":["reasoning.encrypted_content","message.output_text.logprobs"]}`, tt.reasoning))
		ctx := WithOpenAIReasoningEffortPolicy(context.Background(), "", mappings, body)
		first, _ := ApplyOpenAIReasoningEffortPolicyFromContext(ctx, body)
		for _, got := range [][]byte{
			normalizeAstraReasoningEffortForAccount(ctx, account, first, ""),
			normalizeAstraReasoningEffortForWS(first, "gpt-6.3-astra", &OpenAIWSIngressHooks{ReasoningEffortMappings: mappings}, captureOpenAIReasoningEffortInput(body)),
		} {
			path := tt.effort
			if path == "" {
				path = "reasoning.effort"
			}
			require.Equal(t, tt.want, gjson.GetBytes(got, path).String(), tt.reasoning)
			if tt.want == "" {
				require.False(t, gjson.GetBytes(got, "reasoning.effort").Exists())
				require.False(t, gjson.GetBytes(got, "reasoning_effort").Exists())
				require.Equal(t, "24h", gjson.GetBytes(got, "reasoning.experimental.persistent.deadline").String())
			}
			require.Equal(t, "stable instructions", gjson.GetBytes(got, "instructions").String())
			require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(got, "input").Raw)
			for _, field := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
				require.Equal(t, gjson.GetBytes(body, field).Raw, gjson.GetBytes(got, field).Raw, field)
			}
			require.JSONEq(t, gjson.GetBytes(body, "include").Raw, gjson.GetBytes(got, "include").Raw)
		}
	}
}

func TestGPT63PersistentNativePayloadAndReplay(t *testing.T) {
	const bodyJSON = `{
		"model":"gpt-6.3-astra","stream":false,"instructions":"stable instructions",
		"reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},
		"tools":[{"type":"clock"},{"type":"video_read","execution":"server"}],
		"input":[
			{"type":"reasoning_deadline","id":"rd_1","deadline":"2026-12-13T00:00:00Z","reason":"activated"},
			{"type":"current_time_reminder","id":"ctr_1","current_time":"2026-12-12T00:00:00Z"},
			{"type":"clock_call","id":"cc_1","call_id":"call_clock"},
			{"type":"clock_call_output","id":"cco_1","call_id":"call_clock","output":"2026-12-12T00:00:01Z"},
			{"type":"configuration_update","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}},
			{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/wav;base64,dGVzdA=="},{"type":"input_audio","file_id":"file-audio"}]}
		]
	}`
	for _, oauth := range []bool{false, true} {
		t.Run(fmt.Sprintf("oauth=%t", oauth), func(t *testing.T) {
			account := rawChatCompletionsTestAccount()
			if oauth {
				account.Type = AccountTypeOAuth
				account.Credentials = map[string]any{"access_token": "oauth-test", "chatgpt_account_id": "account-test"}
			}
			upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", false, false)}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(bodyJSON))
			body := []byte(bodyJSON)
			ctx := WithOpenAIReasoningEffortPolicy(context.Background(), "high", []ReasoningEffortMapping{{From: "medium", To: "low"}}, body)
			_, err := svc.Forward(ctx, c, account, body)
			require.NoError(t, err)
			require.JSONEq(t, gjson.Get(bodyJSON, "reasoning").Raw, gjson.GetBytes(upstream.lastBody, "reasoning").Raw)
			require.JSONEq(t, gjson.Get(bodyJSON, "tools").Raw, gjson.GetBytes(upstream.lastBody, "tools").Raw)
			require.JSONEq(t, gjson.Get(bodyJSON, "input").Raw, gjson.GetBytes(upstream.lastBody, "input").Raw)
		})
	}
}

func TestGPT63WSCreateKeepsPersistentPayload(t *testing.T) {
	var input map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"model":"gpt-6.3-astra","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},"tools":[{"type":"clock"},{"type":"video_read","execution":"server"}],"input":[{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/wav;base64,dGVzdA=="}]}]}`), &input))
	got := (&OpenAIGatewayService{}).buildOpenAIWSCreatePayload(input, rawChatCompletionsTestAccount())
	require.Equal(t, input["reasoning"], got["reasoning"])
	require.Equal(t, input["input"], got["input"])
	require.Equal(t, input["tools"], got["tools"])
	require.Equal(t, "response.create", got["type"])
}

func TestGPT63VideoReadReplay(t *testing.T) {
	const body = `{
		"model":"gpt-6.3-astra","instructions":"Inspect the footage",
		"tools":[{"type":"video_read","execution":"client"}],
		"input":[
			{"type":"video_read_call","id":"vrc_123","call_id":"call_123","execution":"client","status":"completed","video_id":"checkout","start_seconds":1,"end_seconds":2,"modalities":["frames","audio"],"frames":{"fps":1,"size":{"width":768,"height":432}},"compression":0.05},
			{"type":"video_read_call_output","call_id":"call_123","execution":"client","status":"completed","output":{"frames":[{"timestamp_seconds":1,"image_url":"data:image/jpeg;base64,dGVzdA=="}],"audio":{"start_seconds":1,"audio_url":"data:audio/wav;base64,dGVzdA=="}}}
		]
	}`
	var request map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &request))
	applyCodexOAuthTransform(request, false, false)
	got, err := json.Marshal(request["input"])
	require.NoError(t, err)
	require.JSONEq(t, gjson.Get(body, "input").Raw, string(got))
}

func TestGPT63APIKeyPreservesExistingHTTPContinuationBoundary(t *testing.T) {
	const body = `{"model":"gpt-6.3-astra","background":true,"store":true,"previous_response_id":"resp_prior","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},"tools":[{"type":"clock"}],"input":"Continue the same task"}`
	upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", false, false)}
	svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	_, err := svc.Forward(context.Background(), c, rawChatCompletionsTestAccount(), []byte(body))
	require.NoError(t, err)
	for _, field := range []string{"background", "store", "reasoning", "input", "tools"} {
		require.Equal(t, gjson.Get(body, field).Raw, gjson.GetBytes(upstream.lastBody, field).Raw, field)
	}
	// HTTP ingress rejects previous_response_id; service callers retain that boundary.
	require.False(t, gjson.GetBytes(upstream.lastBody, "previous_response_id").Exists())
}

func TestGPT63ExplicitCacheOptionsReachNativeResponses(t *testing.T) {
	for _, model := range []string{"gpt-6.3-astra", "gpt-6.2-astra"} {
		for _, oauth := range []bool{false, true} {
			for _, ttl := range []string{"30m", "12h"} {
				t.Run(fmt.Sprintf("%s/oauth=%t/ttl=%s", model, oauth, ttl), func(t *testing.T) {
					account := rawChatCompletionsTestAccount()
					if oauth {
						account.Type = AccountTypeOAuth
						account.Credentials = map[string]any{"access_token": "oauth-test", "chatgpt_account_id": "account-test"}
					}
					account.Credentials["model_mapping"] = map[string]any{"custom-cache-model": model}
					body := fmt.Sprintf(`{"model":"custom-cache-model","instructions":"stable instructions","input":"hello","prompt_cache_options":{"mode":"explicit","ttl":%q}}`, ttl)
					upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", false, false)}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
					require.False(t, svc.cfg.Gateway.ForceCodexCLI)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
					c.Request.Header.Set("User-Agent", "gpt63-cache-regression/1.0")
					_, err := svc.Forward(context.Background(), c, account, []byte(body))
					require.NoError(t, err)
					require.Equal(t, model, gjson.GetBytes(upstream.lastBody, "model").String())
					if model == "gpt-6.3-astra" {
						require.True(t, gjson.GetBytes(upstream.lastBody, "prompt_cache_options").Exists())
						require.JSONEq(t, gjson.Get(body, "prompt_cache_options").Raw, gjson.GetBytes(upstream.lastBody, "prompt_cache_options").Raw)
					} else {
						require.False(t, gjson.GetBytes(upstream.lastBody, "prompt_cache_options").Exists())
					}
				})
			}
		}
	}
}

func TestGPT63WSCreatePreservesExplicitCacheOptions(t *testing.T) {
	var input map[string]any
	require.NoError(t, json.Unmarshal([]byte(`{"model":"gpt-6.3-astra","prompt_cache_options":{"mode":"explicit","ttl":"12h"},"input":"hello"}`), &input))
	for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
		account := rawChatCompletionsTestAccount()
		account.Type = accountType
		got := (&OpenAIGatewayService{}).buildOpenAIWSCreatePayload(input, account)
		require.Equal(t, input["prompt_cache_options"], got["prompt_cache_options"])
	}
}

func TestGPT63MappedModelRestoresSamplingAcrossBridges(t *testing.T) {
	for _, route := range []struct {
		path         string
		chatUpstream bool
	}{{"/v1/chat/completions", false}, {"/v1/messages", false}, {"/v1/messages", true}} {
		for _, models := range [][2]string{{"gpt-6.2-astra", "gpt-6.3-astra"}, {"gpt-6.3-astra", "gpt-6.2-astra"}} {
			for _, effort := range []string{"", "high"} {
				t.Run(fmt.Sprintf("%s/chat=%t/%s-to-%s/effort=%s", route.path, route.chatUpstream, models[0], models[1], effort), func(t *testing.T) {
					account := rawChatCompletionsTestAccount()
					if route.chatUpstream {
						account = forceChatMessagesFallbackAccount()
					}
					account.Credentials["model_mapping"] = map[string]any{models[0]: models[1]}
					fields := ""
					if effort != "" {
						fields = fmt.Sprintf(`,"reasoning_effort":%q`, effort)
						if route.path == "/v1/messages" {
							fields = fmt.Sprintf(`,"output_config":{"effort":%q}`, effort)
						}
					}
					body := fmt.Sprintf(`{"model":%q,"max_tokens":128,"messages":[{"role":"user","content":"hello"}],"temperature":0.61,"top_p":0.83%s}`, models[0], fields)
					upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", route.chatUpstream, !route.chatUpstream)}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, route.path, strings.NewReader(body))
					var err error
					if route.path == "/v1/messages" {
						_, err = svc.ForwardAsAnthropic(context.Background(), c, account, []byte(body), "", "")
					} else {
						_, err = svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(body), "", "")
					}
					require.NoError(t, err)
					require.Equal(t, models[1], gjson.GetBytes(upstream.lastBody, "model").String())
					for _, field := range []string{"temperature", "top_p"} {
						if models[1] == "gpt-6.3-astra" {
							require.Equal(t, gjson.Get(body, field).Raw, gjson.GetBytes(upstream.lastBody, field).Raw, field)
						} else {
							require.False(t, gjson.GetBytes(upstream.lastBody, field).Exists(), field)
						}
					}
				})
			}
		}
	}
}

func TestGPT63MessagesPreservesUnspecifiedEffort(t *testing.T) {
	for _, chatUpstream := range []bool{false, true} {
		for _, models := range [][2]string{{"gpt-6.3-astra", "gpt-6.3-astra"}, {"gpt-6.2-astra", "gpt-6.3-astra"}, {"gpt-6.3-astra", "gpt-6.2-astra"}} {
			for _, input := range []struct {
				name, fields, effort string
			}{
				{name: "omitted"},
				{name: "empty_output_config", fields: `,"output_config":{}`},
				{name: "explicit_effort", fields: `,"output_config":{"effort":"high"}`, effort: "high"},
				{name: "explicit_thinking", fields: `,"thinking":{"type":"enabled","budget_tokens":1024}`, effort: "medium"},
				{name: "disabled_thinking", fields: `,"thinking":{"type":"disabled"}`, effort: "medium"},
			} {
				t.Run(fmt.Sprintf("chat=%t/%s-to-%s/%s", chatUpstream, models[0], models[1], input.name), func(t *testing.T) {
					account := rawChatCompletionsTestAccount()
					if chatUpstream {
						account = forceChatMessagesFallbackAccount()
					}
					account.Credentials["model_mapping"] = map[string]any{models[0]: models[1]}
					body := fmt.Sprintf(`{"model":%q,"stream":false,"max_tokens":2048,"messages":[{"role":"user","content":"hello"}],"temperature":0.7,"top_p":0.9%s}`, models[0], input.fields)
					upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", chatUpstream, !chatUpstream)}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
					result, err := svc.ForwardAsAnthropic(context.Background(), c, account, []byte(body), "", "")
					require.NoError(t, err)
					require.Equal(t, models[1], gjson.GetBytes(upstream.lastBody, "model").String())
					effortField := "reasoning.effort"
					if chatUpstream {
						effortField = "reasoning_effort"
					}
					want := input.effort
					if models[1] != "gpt-6.3-astra" && want == "" {
						want = "medium"
					}
					if want == "" {
						require.False(t, gjson.GetBytes(upstream.lastBody, effortField).Exists(), string(upstream.lastBody))
						require.Nil(t, result.ReasoningEffort)
						if !chatUpstream {
							require.Equal(t, "auto", gjson.GetBytes(upstream.lastBody, "reasoning.summary").String())
						}
					} else {
						require.Equal(t, want, gjson.GetBytes(upstream.lastBody, effortField).String())
					}
				})
			}
		}
	}
}

func TestGPT63ReasoningAcrossProtocols(t *testing.T) {
	for _, path := range []string{"/v1/responses", "/v1/chat/completions", "/v1/messages"} {
		for _, effort := range []string{"none", "minimal", "low", "max", "ultra"} {
			t.Run(path+"/"+effort, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				account.Credentials["model_mapping"] = map[string]any{"custom-gpt63": "gpt-6.3-astra"}
				upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", false, path != "/v1/responses")}
				svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
				result := forwardAstraReasoningTest(t, svc, account, path, "custom-gpt63", effort, context.Background())
				want := effort
				if effort == "none" || effort == "minimal" {
					want = "low"
				} else if effort == "ultra" {
					want = "max"
				}
				require.True(t, strings.HasSuffix(upstream.lastReq.URL.Path, "/responses"))
				require.Equal(t, "gpt-6.3-astra", gjson.GetBytes(upstream.lastBody, "model").String())
				require.Equal(t, want, gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())
				require.NotNil(t, result.ReasoningEffort)
				require.Equal(t, want, *result.ReasoningEffort)
			})
		}
	}
}

func TestGPT63UltrafastRespectsAdministrativePolicy(t *testing.T) {
	for _, action := range []string{BetaPolicyActionPass, BetaPolicyActionFilter, BetaPolicyActionBlock, OpenAIFastPolicyActionForcePriority} {
		t.Run(action, func(t *testing.T) {
			svc := newOpenAIGatewayServiceWithSettings(t, &OpenAIFastPolicySettings{Rules: []OpenAIFastPolicyRule{{ServiceTier: OpenAIFastTierAny, Action: action, Scope: BetaPolicyScopeAll}}})
			account := rawChatCompletionsTestAccount()
			body := []byte(`{"model":"gpt-6.3-astra","service_tier":"ultrafast"}`)
			out, err := svc.applyOpenAIFastPolicyToBody(context.Background(), account, "openai/GPT-6.3-ASTRA", body)
			frame := []byte(`{"type":"response.create","model":"gpt-6.3-astra","service_tier":"ultrafast"}`)
			wsOut, blocked, wsErr := svc.applyOpenAIFastPolicyToWSResponseCreate(context.Background(), account, "gpt-6.3-astra", frame)
			require.NoError(t, wsErr)
			switch action {
			case BetaPolicyActionFilter:
				require.NoError(t, err)
				require.Nil(t, blocked)
				require.False(t, gjson.GetBytes(out, "service_tier").Exists())
				require.False(t, gjson.GetBytes(wsOut, "service_tier").Exists())
			case OpenAIFastPolicyActionForcePriority:
				require.NoError(t, err)
				require.Nil(t, blocked)
				require.Equal(t, "priority", gjson.GetBytes(out, "service_tier").String())
				require.Equal(t, "priority", gjson.GetBytes(wsOut, "service_tier").String())
			default:
				var typed *OpenAIFastBlockedError
				require.ErrorAs(t, err, &typed)
				require.NotNil(t, blocked)
				if action == BetaPolicyActionPass {
					require.Contains(t, typed.Message, "does not support service_tier=ultrafast")
					require.Contains(t, blocked.Message, "does not support service_tier=ultrafast")
				}
			}
		})
	}
	svc := &OpenAIGatewayService{}
	for _, model := range []string{"gpt-6.2-astra", "gpt-6.2-sol"} {
		body := []byte(fmt.Sprintf(`{"model":%q,"service_tier":"ultrafast"}`, model))
		got, err := svc.applyOpenAIFastPolicyToBody(context.Background(), rawChatCompletionsTestAccount(), model, body)
		require.NoError(t, err)
		require.Equal(t, body, got)
	}
	for _, tier := range []string{"fast", "priority", "default", "auto"} {
		body := []byte(fmt.Sprintf(`{"model":"gpt-6.3-astra","service_tier":%q}`, tier))
		_, err := svc.applyOpenAIFastPolicyToBody(context.Background(), rawChatCompletionsTestAccount(), "gpt-6.3-astra", body)
		require.NoError(t, err)
	}
}

func TestGPT63UltrafastForwardingPolicy(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		for _, action := range []string{BetaPolicyActionPass, BetaPolicyActionFilter, OpenAIFastPolicyActionForcePriority} {
			t.Run(fmt.Sprintf("passthrough=%t/%s", passthrough, action), func(t *testing.T) {
				svc := newOpenAIGatewayServiceWithSettings(t, &OpenAIFastPolicySettings{Rules: []OpenAIFastPolicyRule{{ServiceTier: OpenAIFastTierAny, Action: action, Scope: BetaPolicyScopeAll}}})
				upstream := &httpUpstreamRecorder{resp: serviceTierTestResponse("default", false, false)}
				svc.cfg = rawChatCompletionsTestConfig()
				svc.httpUpstream = upstream
				account := rawChatCompletionsTestAccount()
				account.Extra = map[string]any{"openai_passthrough": passthrough}
				account.Credentials["model_mapping"] = map[string]any{"custom-gpt63": "gpt-6.3-astra"}
				requestModel := "custom-gpt63"
				if passthrough {
					requestModel = "gpt-6.3-astra"
				}
				body := fmt.Sprintf(`{"model":%q,"input":"hello","service_tier":"ultrafast"}`, requestModel)
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
				_, err := svc.Forward(context.Background(), c, account, []byte(body))
				if action == BetaPolicyActionPass {
					var blocked *OpenAIFastBlockedError
					require.ErrorAs(t, err, &blocked)
					require.Equal(t, http.StatusForbidden, recorder.Code)
					require.Nil(t, upstream.lastReq)
					require.Contains(t, recorder.Body.String(), "does not support service_tier=ultrafast")
					return
				}
				require.NoError(t, err)
				if action == BetaPolicyActionFilter {
					require.False(t, gjson.GetBytes(upstream.lastBody, "service_tier").Exists())
				} else {
					require.Equal(t, "priority", gjson.GetBytes(upstream.lastBody, "service_tier").String())
				}
			})
		}
	}
}

func TestGPT63CodexDiscoveryCapabilities(t *testing.T) {
	for _, standard := range []bool{false, true} {
		account := newCodexModelsAPIKeyTestAccount("https://upstream.example/v1")
		account.Credentials["model_mapping"] = map[string]any{"custom-gpt63": "openai/gpt-6.3-astra"}
		for _, fields := range []string{"", `,"context_window":500000,"input_modalities":["text"],"base_instructions":"Provider prompt"`} {
			body := []byte(fmt.Sprintf(`{"models":[{"slug":"custom-gpt63"%s}]}`, fields))
			if standard {
				body = convertOpenAIModelListToCodexManifestForAccount([]byte(fmt.Sprintf(`{"data":[{"id":"custom-gpt63"%s}]}`, fields)), account)
			}
			got, err := adjustCodexModelsManifestForAccount(body, true, account)
			require.NoError(t, err)
			entry := gjson.GetBytes(got, "models.0")
			require.Equal(t, "custom-gpt63", entry.Get("slug").String())
			require.Equal(t, "GPT-6.3 Astra", entry.Get("display_name").String())
			require.Equal(t, []string{"low", "medium", "high", "xhigh", "max"}, gpt6CatalogEfforts(entry))
			if fields == "" {
				require.Equal(t, int64(1050000), entry.Get("context_window").Int())
				require.JSONEq(t, `["text","image","audio"]`, entry.Get("input_modalities").Raw)
			} else {
				require.Equal(t, int64(500000), entry.Get("context_window").Int())
				require.JSONEq(t, `["text"]`, entry.Get("input_modalities").Raw)
				require.Equal(t, "Provider prompt", entry.Get("base_instructions").String())
			}
		}
	}
}

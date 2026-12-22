# Claude 5.6

Supported model IDs are `claude-opus-5-6` and `claude-sonnet-5-6`.
Messages, Chat Completions and Responses support JSON and streaming responses.
Bedrock uses the runtime API with the default `global.anthropic.` profile.
Explicit profiles remain unchanged unless the account forces global routing.

## Pricing

Default USD prices per million tokens:

| Model | Input | Output | Cache write, 5m | Cache write, 1h | Cache read |
| --- | ---: | ---: | ---: | ---: | ---: |
| Opus 5.6 | 4 | 20 | 5 | 8 | 0.20 |
| Sonnet 5.6 | 2 | 10 | 2.5 | 4 | 0.10 |

Neither model has a long-context surcharge. First-party US inference uses a
1.1 multiplier. Opus Fast uses a 2 multiplier on endpoints supporting that mode;
availability depends on the provider. Partner cloud regional prices and channel
price overrides remain separately configurable. Reported token usage is charged
even when generation ends with `schema_enforcement_failed`.

## Requests and Replay

Thinking is adaptive, with default effort `medium`. Supported efforts are
`low`, `medium`, `high`, `xhigh` and `max`. Disabled/manual/between-tools thinking,
manual token budgets, sampling controls, forced tool selection and assistant
prefill are rejected. Use tool choice `auto` or `none`.

Signed thinking and its preceding conversation must be replayed unchanged.
Messages retains the native content blocks. Responses retains their opaque
`reasoning.encrypted_content` envelopes and original output order.

Chat Completions returns `provider_specific_fields.anthropic_output` on the
assistant message, or in a streaming delta before the final chunk. Clients must
retain this field and send it back on the corresponding assistant message along
with its unchanged content and tool calls. It contains the original ordered
output, including opaque thinking signatures. Clients that discard provider
extensions should use Messages or Responses for signed multi-turn conversations.

Structured Chat `response_format` and Responses `text.format` accept
`json_schema`; strict function tools retain `strict`. A schema failure produces
a failed Responses response or a Chat error with usage. Discard its output and
do not execute its tool calls. Tool completion events are withheld until the
upstream confirms successful completion.

References: [Opus 5.6](https://platform.claude.com/docs/en/models/opus-5-6/overview),
[Sonnet 5.6](https://platform.claude.com/docs/en/models/sonnet-5-6/overview),
[pricing](https://platform.claude.com/docs/en/about-claude/pricing).

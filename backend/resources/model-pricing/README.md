# Model Pricing Data

This directory contains a local copy of the mirrored model pricing data as a fallback mechanism.

## Source
The original file is maintained by the LiteLLM project and mirrored into the `price-mirror` branch of this repository via GitHub Actions:
- Mirror branch (configurable via `PRICE_MIRROR_REPO`): https://raw.githubusercontent.com/<your-repo>/price-mirror/model_prices_and_context_window.json
- Upstream source: https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json

## Purpose
This local copy serves as a fallback when the remote file cannot be downloaded due to:
- Network restrictions
- Firewall rules
- DNS resolution issues
- GitHub being blocked in certain regions
- Docker container network limitations

## Update Process
The pricingService will:
1. First attempt to download the latest version from GitHub
2. If download fails, use this local copy as fallback
3. Log a warning when using the fallback file

## Manual Update
To manually update this file with the latest pricing data (if automation is unavailable):
```bash
curl -s https://raw.githubusercontent.com/BerriAI/litellm/main/model_prices_and_context_window.json -o model_prices_and_context_window.json
```

## File Format
The file contains JSON data with model pricing information including:
- Model names and identifiers
- Input/output token costs
- Context window sizes
- Model capabilities

Last updated: 2025-08-10

## Claude Pricing Verification (2026-09-24)

Claude entries and offline fallback rates were checked against
[Anthropic's official pricing](https://platform.claude.com/docs/en/about-claude/pricing)
and Wei-Shaw/sub2api commit `a3eb7ef302961cba716dc78b39b93b60c467db0e`.
The official prices take precedence over stale values in the reference mirror.

Prices below are USD per million tokens. Five-minute writes cost 1.25 times
input pricing; one-hour writes cost twice input pricing.

| Model | Input | Output | Cache Read |
| --- | ---: | ---: | ---: |
| Fable 5 | 10 | 50 | 1 |
| Fable 5.1 | 10 | 50 | 0.25 |
| Opus 5.5 | 4 | 20 | 0.20 |
| Opus 5 / 4.8 / 4.7 / 4.6 / 4.5 | 5 | 25 | 0.50 |
| Opus 4.1 / 4 / 3 | 15 | 75 | 1.50 |
| Sonnet 5.5 (verified 2026-09-29) | 2 | 10 | 0.20 |
| Sonnet 5 | 2 | 10 | 0.20 |
| Sonnet 4.6 / 4.5 / 4 / 3.7 / 3.5 | 3 | 15 | 0.30 |
| Haiku 4.5 | 1 | 5 | 0.10 |
| Haiku 3.5 | 0.80 | 4 | 0.08 |
| Haiku 3 | 0.25 | 1.25 | 0.025 |

Sonnet 4 and 4.5 use the existing documented >200k prompt tier (2x input/cache,
1.5x output). Claude 4.6 and newer retain standard rates across their context
window. First-party Fast costs 2x for Opus 4.8, Opus 5, and Opus 5.5; US-only
inference costs 1.1x for supported 4.6+ models. These modifiers stack, and
response declarations can lower a requested premium but cannot raise it.
Partner endpoint prices may be configured explicitly and are resolved before
native aliases. Unknown Claude versions require explicit pricing.

### Sonnet 5.5 (2026-09-29)

The [official model overview](https://platform.claude.com/docs/en/models/sonnet-5-5/overview)
and [pricing documentation](https://platform.claude.com/docs/en/about-claude/pricing)
confirm $2 input, $10 output, $2.50 five-minute cache writes, $4 one-hour cache
writes, and $0.20 cache reads per million tokens. The full 1M-token context
window uses these standard rates. US-only inference adds 10%; Fast pricing
does not apply to Sonnet 5.5.

The official model ID is `claude-sonnet-5-5`; Bedrock uses
`anthropic.claude-sonnet-5-5`, and Google Cloud uses `claude-sonnet-5-5`.
These IDs have no date or `-v1` suffix. Bundled pricing fills missing entries
in older remote or persisted snapshots. Explicit provider and administrator
prices retain precedence, and Sonnet 5 and 5.5 remain distinct model versions.

## GPT-6 Sol and Luna

The following entries were verified against the official OpenAI documentation on
2026-09-23. Adding them does not update any existing model's prices.

| Model | Input | Cached input | Cache writes | Output |
| --- | ---: | ---: | ---: | ---: |
| `gpt-6-sol` | $2.00 | $0.20 | $2.50 | $10.00 |
| `gpt-6-luna` | $0.10 | $0.01 | $0.125 | $0.50 |

Prices are USD per million tokens. Fast (`service_tier: priority` or `fast`)
uses twice the standard rates; Flex uses half. Billing uses the tier reported by
the upstream response, falling back to the forwarded request tier when absent.
Input includes both cache reads and cache writes for the long-context threshold.
Above 272,000 input tokens, the full request uses 2x input/cache rates and 1.5x
output rates, subject to the existing account and group long-context settings.
Reasoning tokens are already included in output usage and are not charged twice.

Both official IDs support a 1,050,000-token context window, up to 922,000 input
tokens and 128,000 output tokens. Their reasoning efforts are `none`, `low`,
`medium` (default), `high`, `xhigh`, and `max`. Use Responses for tool calls with
reasoning; native Chat Completions function calling requires `none`.

Sources: [Sol](https://developers.openai.com/api/docs/models/gpt-6-sol),
[Luna](https://developers.openai.com/api/docs/models/gpt-6-luna),
[pricing](https://developers.openai.com/api/docs/pricing), and
[GPT-6 API compatibility](https://developers.openai.com/api/docs/guides/latest-model).

## GPT-6.1 Sol

Verified against the official OpenAI documentation on 2026-09-30. This is a
separate price entry; GPT-6 Sol and all other existing prices are unchanged.

| Model | Input | Cached input | Cache writes | Output |
| --- | ---: | ---: | ---: | ---: |
| `gpt-6.1-sol` | $2.00 | $0.10 | $2.50 | $10.00 |

Prices are USD per million tokens. Fast (`priority` or `fast`) uses twice the
standard rates; Flex uses half. Billing uses the upstream response tier, with
the forwarded request tier as fallback. Above 272,000 total input tokens,
including cache reads and writes, the whole request uses 2x input/cache and
1.5x output rates, subject to existing account and group long-context options.
Reasoning tokens are included in output usage and are not billed separately.

Protocol conversion retains cache-read and cache-write usage from nested
details and root-level aliases. Explicit canonical zero values take precedence
over legacy aliases, so client usage and billing use the same cache buckets.

The context window is 1,050,000 tokens with a maximum output of 128,000 tokens.
Supported reasoning efforts are `low`, `medium` (default), `high`, `xhigh`, and
`max`. Unlike GPT-6 Sol, this model does not support `none` or `minimal`; the
gateway maps those legacy client settings to `low` as recommended by the
migration guide. Tool calls require a Responses-capable upstream. Native Chat
Completions supports requests without tools. Sampling and logprob parameters
are removed for this model.

OpenAI usage logs, quota caches, and notifications record the same eight-decimal
amount as the existing balance/subscription settlement. Base/component prices
and the original amount used for retry fingerprints remain unchanged.

Sources: [GPT-6.1 Sol](https://developers.openai.com/api/docs/models/gpt-6.1-sol),
[pricing](https://developers.openai.com/api/docs/pricing), and
[GPT-6 migration](https://developers.openai.com/api/docs/guides/latest-model).

## GPT-6.2 and GPT Image 2.6

Verified against OpenAI documentation on 2026-11-18. Only the four new model
cards were added; all existing model cards and their prices are unchanged.

Prices are USD per million tokens:

| Model | Input | Cached input | 30-minute write | 12-hour write | Output |
| --- | ---: | ---: | ---: | ---: | ---: |
| `gpt-6.2-astra` | 8 | 0.40 | 10 | 20 | 40 |
| `gpt-6.2-sol` | 2 | 0.10 | 2.50 | 5 | 10 |

Both models have a 1,050,000-token context window, 922,000 maximum input and
128,000 maximum output tokens. Above 272,000 total input tokens, including
cache reads and writes, all input/cache rates are 2x and output rates are 1.5x,
subject to the existing account and group long-context settings. Fast/priority
uses 2x rates. Ultrafast uses 3x through February 28, 2027 and 6x from March 1,
2027 in Pacific time, using the request's pricing timestamp. Response tier
takes precedence over the forwarded request tier. No Flex price is published
for GPT-6.2; a reported Flex tier does not inherit an older model's discount.

Cache-write lifetime details are read from
`input_tokens_details.cache_write_tokens_details.ttl_30m_tokens` and
`ttl_12h_tokens`, and preserved by protocol conversions. Reads, writes, and
ordinary input are mutually exclusive. The usage log retains aggregate cache
writes and their combined cost; reasoning is already included in output.
Explicit channel/group cache-write prices override both lifetimes.

GPT-6.2 tool calls use a Responses-capable upstream. Native Chat Completions
supports requests without tools. Legacy `none` and `minimal` reasoning map to
`low`; unsupported sampling/logprob parameters are removed. Only the two exact
official IDs are advertised, with no invented snapshots or effort aliases.

| Image model | Text input | Cached text | Image input | Cached image | Image output |
| --- | ---: | ---: | ---: | ---: | ---: |
| `gpt-image-2.6-sunburst` | 5 | 1.25 | 8 | 2 | 30 |
| `gpt-image-2.6-flare` | 5 | 1.25 | 8 | 2 | 30 |

Image 2.6 defaults to token billing; explicit per-image/per-request cards and
configured group image-size prices retain precedence, including explicit zero.
An explicit token model card still takes priority over group image-size prices.
Earlier image models keep their existing billing behavior. Native
Images JSON and multipart requests preserve complexity, markup, SVG and GIF
options. These options require an API-key account with the native Images API.
Under token billing, SVG `svg_usage` is priced separately using its declared
author model, then added to the image cost for one settlement. Custom per-image
and per-request prices cover the full generation. SVG object downloads use attachment
disposition. Cached image prices are documented, but unavailable upstream cache
counts are never inferred. Live access remains dependent on the upstream account.

Sources: [Astra](https://developers.openai.com/api/docs/models/gpt-6.2-astra),
[Sol](https://developers.openai.com/api/docs/models/gpt-6.2-sol),
[Sunburst](https://developers.openai.com/api/docs/models/gpt-image-2.6-sunburst),
[Flare](https://developers.openai.com/api/docs/models/gpt-image-2.6-flare),
[pricing](https://developers.openai.com/api/docs/pricing),
[prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching),
[Ultrafast](https://developers.openai.com/api/docs/guides/ultrafast-mode), and
[image generation](https://developers.openai.com/api/docs/guides/image-generation).

## GPT-6.3 Astra

Verified against OpenAI documentation on 2026-12-12. Only `gpt-6.3-astra` is
added; the 215 existing price entries remain unchanged.

Prices are USD per million tokens:

| Model | Input | Cached input | 30-minute write | 12-hour write | Output |
| --- | ---: | ---: | ---: | ---: | ---: |
| `gpt-6.3-astra` | 8 | 0.40 | 10 | 20 | 40 |

Fast (`priority` or `fast`) uses 2x rates. Above 272,000 total input tokens,
including cache reads and writes, the whole request uses 2x input/cache and
1.5x output rates, subject to the existing account and group long-context
settings. The upstream response tier takes precedence over the forwarded
request tier. Ultrafast is unsupported; requests retaining it after the
configured tier policy are rejected. No Flex rate is published. An unexpected
Flex or Ultrafast usage tier is billed at Standard, without inheriting older
models' discounts or surcharges. Explicit cache-write prices override both TTLs.
Native Responses preserves `prompt_cache_options`, including explicit caching
and the requested `30m` or `12h` lifetime.

The context window is 1,050,000 tokens, with 922,000 maximum input and 128,000
maximum output tokens. Supported reasoning efforts are `low`, `medium`, `high`,
`xhigh`, and `max`. Native requests preserve omitted effort for persistent
reasoning. Messages also preserves omission when neither thinking nor effort
is supplied. Reasoning tokens are already included in output usage. Terminal
incomplete responses use the same cache-read and dual-TTL cache-write accounting.

Native Responses requests retain timing state and paired clock/video-read
call IDs during input replay. HTTP continuations use full input replay;
`previous_response_id` remains a WebSocket v2 capability. Background job
retrieval and managed WebSocket steering are not added by this model update.

Audio input uses the same input/cache rates. OpenAI documents 600 context
tokens per minute and 1,200 billable tokens per minute, including the audio
multiplier, but does not publish a separate context-usage field or establish
how the multiplier appears in `usage.input_tokens`. Billing and the context
threshold therefore use reported upstream token counts; the gateway does not
estimate audio duration or apply an additional audio multiplier. `video_read`
has no separate tool-call fee; processed frames and audio contribute tokens.

Sources: [GPT-6.3 Astra](https://developers.openai.com/api/docs/models/gpt-6.3-astra),
[pricing](https://developers.openai.com/api/docs/pricing),
[prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching),
[reasoning](https://developers.openai.com/api/docs/guides/reasoning), and
[video understanding](https://developers.openai.com/api/docs/guides/video-understanding).

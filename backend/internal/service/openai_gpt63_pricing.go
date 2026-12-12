package service

var openAIGPT63FallbackPricing = &LiteLLMModelPricing{
	InputCostPerToken: 8e-6, InputCostPerTokenPriority: 16e-6,
	OutputCostPerToken: 40e-6, OutputCostPerTokenPriority: 80e-6,
	CacheReadInputTokenCost: .4e-6, CacheReadInputTokenCostPriority: .8e-6,
	CacheCreationInputTokenCost: 10e-6, CacheCreationInputTokenCostPriority: 20e-6,
	CacheCreationInputTokenCost12h: 20e-6,
	LongContextInputTokenThreshold: 272000, LongContextInputCostMultiplier: 2, LongContextOutputCostMultiplier: 1.5,
	SupportsServiceTier: true, SupportsPromptCaching: true, LiteLLMProvider: "openai", Mode: "chat",
}

func openAIGPT63BillingTier(model, tier string) string {
	if !isOpenAIGPT63Model(model) {
		return tier
	}
	switch normalizeBillingServiceTier(tier) {
	case "fast":
		return "priority"
	case "flex", "ultrafast":
		// Neither tier has a published GPT-6.3 rate. Do not infer older discounts or surcharges.
		return "default"
	default:
		return tier
	}
}

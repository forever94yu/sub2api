package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestClaude56OfficialPricingAndModifiers(t *testing.T) {
	for _, dynamic := range []*PricingService{nil, newClaudeCatalogPricingService(t)} {
		svc := NewBillingService(&config.Config{}, dynamic)
		for _, tt := range []struct {
			model                                 string
			input, output, write5m, write1h, read float64
		}{
			{"claude-opus-5-6", 4e-6, 20e-6, 5e-6, 8e-6, 0.2e-6},
			{"claude-sonnet-5-6", 2e-6, 10e-6, 2.5e-6, 4e-6, 0.1e-6},
		} {
			for _, alias := range []string{tt.model, "anthropic/" + tt.model, "global.anthropic." + tt.model, "projects/p/locations/global/publishers/anthropic/models/" + tt.model} {
				price, err := svc.GetModelPricing(alias)
				require.NoError(t, err, alias)
				require.Equal(t, tt.input, price.InputPricePerToken)
				require.Equal(t, tt.output, price.OutputPricePerToken)
				require.Equal(t, tt.write5m, price.CacheCreation5mPrice)
				require.Equal(t, tt.write1h, price.CacheCreation1hPrice)
				require.Equal(t, tt.read, price.CacheReadPricePerToken)
				require.Zero(t, price.LongContextInputThreshold)
			}
			for _, prompt := range []int{100000, 100001, 200000, 200001, 1000000} {
				for _, geo := range []string{"global", "us"} {
					tokens := UsageTokens{InputTokens: prompt - 3000, OutputTokens: 100, CacheReadTokens: 1000, CacheCreationTokens: 2000, CacheCreation5mTokens: 500, CacheCreation1hTokens: 1500}
					cost, err := svc.CalculateCostUnified(CostInput{Ctx: context.Background(), Model: tt.model, Tokens: tokens, RateMultiplier: 0.3333, InferenceGeo: geo, Resolver: NewModelPricingResolver(nil, svc)})
					require.NoError(t, err)
					want := float64(tokens.InputTokens)*tt.input + 100*tt.output + 1000*tt.read + 500*tt.write5m + 1500*tt.write1h
					if geo == "us" {
						want *= 1.1
					}
					require.InDelta(t, want, cost.TotalCost, 1e-12)
					require.InDelta(t, want*0.3333, cost.ActualCost, 1e-12)
				}
			}
		}
	}
}

func TestClaude56PartnerCustomPrices(t *testing.T) {
	for _, provider := range []string{"global.anthropic.", "projects/p/locations/global/publishers/anthropic/models/"} {
		for _, name := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
			model := provider + name
			dynamic := &PricingService{pricingData: map[string]*LiteLLMModelPricing{model: {InputCostPerToken: 3e-6, OutputCostPerToken: 13e-6, CacheCreationInputTokenCost: 4e-6, CacheCreationInputTokenCostAbove1hr: 7e-6, CacheReadInputTokenCost: .3e-6}}}
			svc := NewBillingService(&config.Config{}, dynamic)
			cost, err := svc.CalculateCostUnified(CostInput{Model: model, Tokens: UsageTokens{InputTokens: 1000000, OutputTokens: 100, CacheReadTokens: 1000, CacheCreationTokens: 500, CacheCreation5mTokens: 200, CacheCreation1hTokens: 300}, RateMultiplier: .3333, ServiceTier: "fast", InferenceGeo: "us"})
			require.NoError(t, err)
			want := 3.0 + .0013 + .0003 + .0008 + .0021
			if provider != "global.anthropic." && name == "claude-opus-5-6" {
				want *= 2
			}
			require.InDelta(t, want, cost.TotalCost, 1e-12)
			require.InDelta(t, want*.3333, cost.ActualCost, 1e-12)
		}
	}
}

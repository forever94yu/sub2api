package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestGPT63OfficialBillingAcrossPricingSources(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)
	data, err := (&PricingService{}).parsePricingData(body)
	require.NoError(t, err)
	for _, source := range []struct {
		name    string
		service *PricingService
	}{
		{"offline", nil},
		{"older remote catalog", &PricingService{pricingData: map[string]*LiteLLMModelPricing{}}},
		{"bundled", &PricingService{pricingData: data}},
	} {
		billing := NewBillingService(&config.Config{}, source.service)
		for _, resolver := range []*ModelPricingResolver{nil, NewModelPricingResolver(nil, billing)} {
			for _, tc := range []struct {
				input                                                 int
				wantInput, wantRead, wantWrite, wantOutput, wantTotal float64
				long                                                  bool
			}{
				{12000, .008, .0016, .11, .004, .1236, false},
				{271999, 2.087992, .0016, .11, .004, 2.203592, false},
				{272000, 2.088, .0016, .11, .004, 2.2036, false},
				{272001, 4.176016, .0032, .22, .006, 4.405216, true},
			} {
				for _, tier := range []struct {
					name   string
					factor float64
				}{{"default", 1}, {"priority", 2}, {"fast", 2}, {"flex", 1}, {"ultrafast", 1}} {
					t.Run(fmt.Sprintf("%s/resolver=%t/input=%d/%s", source.name, resolver != nil, tc.input, tier.name), func(t *testing.T) {
						require.True(t, billing.HasIdentifiedTokenPricing("gpt-6.3-astra"))
						cost, err := billing.CalculateCostUnified(CostInput{
							Ctx: context.Background(), Model: "gpt-6.3-astra", Resolver: resolver,
							ServiceTier: tier.name, PricingAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
							RateMultiplier: 1.3,
							Tokens: UsageTokens{InputTokens: tc.input - 11000, CacheReadTokens: 4000, CacheCreationTokens: 7000,
								CacheCreation30mTokens: 3000, CacheCreation12hTokens: 4000, OutputTokens: 100},
						})
						require.NoError(t, err)
						require.InDelta(t, tc.wantInput*tier.factor, cost.InputCost, 1e-12)
						require.InDelta(t, tc.wantRead*tier.factor, cost.CacheReadCost, 1e-12)
						require.InDelta(t, tc.wantWrite*tier.factor, cost.CacheCreationCost, 1e-12)
						require.InDelta(t, tc.wantOutput*tier.factor, cost.OutputCost, 1e-12)
						require.InDelta(t, tc.wantTotal*tier.factor, cost.TotalCost, 1e-12)
						require.InDelta(t, tc.wantTotal*tier.factor*1.3, cost.ActualCost, 1e-12)
						require.Equal(t, tc.long, cost.LongContextBillingApplied)
					})
				}
			}
		}
	}
}

func TestGPT63LongContextOptOutAndExplicitCachePrices(t *testing.T) {
	billing := NewBillingService(&config.Config{}, nil)
	for _, enabled := range []bool{false, true} {
		for _, groupEnabled := range []bool{false, true} {
			groupID := int64(1)
			cost, err := billing.CalculateCostUnified(CostInput{
				Ctx: context.Background(), Model: "gpt-6.3-astra", GroupID: &groupID,
				Group:    &Group{ID: groupID, LongContextPricingEnabled: groupEnabled},
				Resolver: NewModelPricingResolver(nil, billing), LongContextBillingEnabled: &enabled,
				Tokens: UsageTokens{InputTokens: 261001, CacheReadTokens: 4000, CacheCreationTokens: 7000,
					CacheCreation30mTokens: 3000, CacheCreation12hTokens: 4000, OutputTokens: 100}, RateMultiplier: 1,
			})
			require.NoError(t, err)
			want := 2.203608
			if enabled && groupEnabled {
				want = 4.405216
			}
			require.InDelta(t, want, cost.TotalCost, 1e-12)
			require.Equal(t, enabled && groupEnabled, cost.LongContextBillingApplied)
		}
	}
	for _, price := range []float64{0, 7e-6} {
		cost, err := billing.calculateCostInternal("gpt-6.3-astra", UsageTokens{
			CacheCreationTokens: 7000, CacheCreation30mTokens: 3000, CacheCreation12hTokens: 4000,
		}, 1, "priority", &ChannelModelPricing{CacheWritePrice: &price})
		require.NoError(t, err)
		require.InDelta(t, 7000*price, cost.CacheCreationCost, 1e-12)
	}
}

func TestGPT63DoesNotInheritGPT62UltrafastSchedule(t *testing.T) {
	billing := NewBillingService(&config.Config{}, nil)
	for _, at := range []time.Time{
		time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC),
	} {
		cost, err := billing.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "openai/GPT-6.3-ASTRA", Tokens: UsageTokens{InputTokens: 1000},
			ServiceTier: "ultrafast", PricingAt: at, RateMultiplier: 1,
		})
		require.NoError(t, err)
		require.InDelta(t, .008, cost.TotalCost, 1e-12)
	}
}

func TestGPT63AccountStatsIncludeCacheLifetimesAndFastTier(t *testing.T) {
	billing := NewBillingService(&config.Config{}, nil)
	for _, tc := range []struct {
		input int
		tier  string
		want  float64
	}{
		{1000, "default", .1236},
		{1000, "fast", .2472},
		{261001, "priority", 8.810432},
	} {
		cost := tryModelFilePricing(billing, "gpt-6.3-astra", UsageTokens{
			InputTokens: tc.input, CacheReadTokens: 4000, CacheCreationTokens: 7000,
			CacheCreation30mTokens: 3000, CacheCreation12hTokens: 4000, OutputTokens: 100,
		}, tc.tier)
		require.NotNil(t, cost)
		require.InDelta(t, tc.want, *cost, 1e-12)
	}
}

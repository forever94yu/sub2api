package openai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultModelsIncludeBareGPT56Alias(t *testing.T) {
	require.Contains(t, DefaultModelIDs(), "gpt-5.6")
}

func TestDefaultModelsIncludeGPT6Astra(t *testing.T) {
	require.Contains(t, DefaultModelIDs(), "gpt-6-astra")
}

func TestDefaultModelsIncludeExactGPT61Sol(t *testing.T) {
	ids := DefaultModelIDs()
	require.Contains(t, ids, "gpt-6.1-sol")
	require.NotContains(t, ids, "gpt-6.1")
	require.NotContains(t, ids, "gpt-6.1-sol-preview")
}

func TestDefaultModelsIncludeExactGPT62AndImage26(t *testing.T) {
	ids := DefaultModelIDs()
	for _, id := range []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-image-2.6-sunburst", "gpt-image-2.6-flare"} {
		require.Contains(t, ids, id)
		require.NotContains(t, ids, id+"-2026-11-18")
	}
	require.NotContains(t, ids, "gpt-6.2")
	require.NotContains(t, ids, "gpt-image-2.6")
}

func TestDefaultModelsIncludeExactGPT63Astra(t *testing.T) {
	ids := DefaultModelIDs()
	require.Contains(t, ids, "gpt-6.3-astra")
	for _, id := range []string{"gpt-6.3", "gpt-6.3-sol", "gpt-6.3-astra-2026-12-12"} {
		require.NotContains(t, ids, id)
	}
}

func TestDefaultModelsIncludeOfficialGPTImage25Variants(t *testing.T) {
	ids := DefaultModelIDs()
	for _, id := range []string{
		"gpt-image-2.5-sunburst",
		"gpt-image-2.5-sunburst-2026-09-08",
		"gpt-image-2.5-flare",
		"gpt-image-2.5-flare-2026-09-08",
	} {
		require.Contains(t, ids, id)
	}
	require.NotContains(t, ids, "gpt-image-2.5")
}

func TestDefaultModelsPreferConcreteGPT56SolForAccountTests(t *testing.T) {
	require.NotEmpty(t, DefaultModels)
	require.Equal(t, "gpt-5.6-sol", DefaultModels[0].ID)
}

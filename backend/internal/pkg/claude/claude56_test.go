package claude

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaude56CatalogAndAdaptiveDefaults(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		require.Contains(t, DefaultModelIDs(), model)
		for _, alias := range []string{model, "anthropic/" + model, "global.anthropic." + model, model + "-thinking", model + "@20261221"} {
			require.True(t, HasAdaptiveThinkingDefault(alias), alias)
			require.Equal(t, []string{"low", "medium", "high", "xhigh", "max"}, EffortLevelsForModel(alias))
		}
	}
	for _, model := range []string{"claude-opus-5-60", "claude-sonnet-5-60", "claude-opus-5-6-preview", "claude-haiku-5-6"} {
		require.False(t, HasAdaptiveThinkingDefault(model), model)
	}
}

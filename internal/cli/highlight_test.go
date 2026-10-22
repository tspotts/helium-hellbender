package cli

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/config"
	"github.com/tspotts/helium-hellbender/internal/picker"
)

func TestPickerHighlightMapsEveryConfigName(t *testing.T) {
	want := map[string]picker.HighlightStyle{
		"underline": picker.HighlightUnderline, "amber": picker.HighlightAmber, "pill": picker.HighlightPill,
		"orchid": picker.HighlightOrchid, "cyan": picker.HighlightCyan, "sunset": picker.HighlightSunset,
		"aurora": picker.HighlightAurora, "ocean": picker.HighlightOcean, "ember": picker.HighlightEmber,
		"shimmer": picker.HighlightShimmer, "rainbow": picker.HighlightRainbow, "tide": picker.HighlightTide,
		"borealis": picker.HighlightBorealis, "lava": picker.HighlightLava, "pulse": picker.HighlightPulse,
		"scanner": picker.HighlightScanner, "sparkle": picker.HighlightSparkle, "matrix": picker.HighlightMatrix,
		"fire": picker.HighlightFire, "disco": picker.HighlightDisco, "heartbeat": picker.HighlightHeartbeat,
		"glitch": picker.HighlightGlitch, "neon": picker.HighlightNeon, "comet": picker.HighlightComet,
		"frost": picker.HighlightFrost, "wave": picker.HighlightWave,
		"plasma":    picker.HighlightPlasma,
		"lightning": picker.HighlightLightning,
		"candle":    picker.HighlightCandle,
		"stardust":  picker.HighlightStardust,
		"ripple":    picker.HighlightRipple,
		"barber":    picker.HighlightBarber,
		"marquee":   picker.HighlightMarquee,
		"synthwave": picker.HighlightSynthwave,
		"toxic":     picker.HighlightToxic,
		"gilded":    picker.HighlightGilded,
		"cursor":    picker.HighlightCursor,
	}
	if len(want) != len(config.HighlightStyles) {
		t.Fatalf("%d names in test, %d in config", len(want), len(config.HighlightStyles))
	}
	for name, hs := range want {
		if got := pickerHighlight(name); got != hs {
			t.Errorf("%s: got %d, want %d", name, got, hs)
		}
	}
}

func TestPickerTileFlowMapsEachSetting(t *testing.T) {
	for setting, want := range map[string]picker.TileFlow{
		"strips":         picker.TileFlowStrips,
		"columns":        picker.TileFlowColumns,
		"packed-columns": picker.TileFlowPackedColumns,
	} {
		if got := pickerTileFlow(setting); got != want {
			t.Errorf("%s: got %v, want %v", setting, got, want)
		}
	}
}

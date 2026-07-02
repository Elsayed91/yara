package cost

import "testing"

// TestLookupPricingLongestPrefixMatch guards against the map-iteration
// nondeterminism bug: a dated/suffixed model ID that matches multiple
// builtin prefixes (e.g. "gpt-4o-mini-2024-07-18" matches "gpt-4", "gpt-4o",
// and "gpt-4o-mini") must always resolve to the most specific (longest)
// matching prefix, not whichever one Go's randomized map iteration hits first.
func TestLookupPricingLongestPrefixMatch(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  ModelPricing
	}{
		{"gpt-4o-mini dated", "gpt-4o-mini-2024-07-18", ModelPricing{0.15, 0.60}},
		{"gpt-4o dated", "gpt-4o-2024-08-06", ModelPricing{2.50, 10.00}},
		{"gpt-4-turbo dated", "gpt-4-turbo-2024-04-09", ModelPricing{10.00, 30.00}},
		{"gpt-4 plain dated", "gpt-4-0613", ModelPricing{30.00, 60.00}},
		{"claude-sonnet dated", "claude-sonnet-4-20250514", ModelPricing{3.00, 15.00}},
		{"claude-opus dated", "claude-opus-4-20250514", ModelPricing{15.00, 75.00}},
		{"o3-mini dated", "o3-mini-2025-01-31", ModelPricing{1.10, 4.40}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Run many times: with a buggy map-range implementation the
			// result varies run to run because Go randomizes map iteration
			// order, so a single pass could pass by chance.
			for i := 0; i < 200; i++ {
				got, ok := LookupPricing(tt.model)
				if !ok {
					t.Fatalf("LookupPricing(%q) not found", tt.model)
				}
				if got != tt.want {
					t.Fatalf("LookupPricing(%q) = %+v, want %+v (iteration %d)", tt.model, got, tt.want, i)
				}
			}
		})
	}
}

func TestLookupPricingCustomOverridesLongestPrefix(t *testing.T) {
	RegisterModel("gpt-4o-custom", 1, 2)
	defer delete(customPricing, "gpt-4o-custom")

	for i := 0; i < 200; i++ {
		got, ok := LookupPricing("gpt-4o-custom-2024-01-01")
		if !ok {
			t.Fatalf("LookupPricing not found")
		}
		if got != (ModelPricing{1, 2}) {
			t.Fatalf("LookupPricing = %+v, want custom pricing (iteration %d)", got, i)
		}
	}
}

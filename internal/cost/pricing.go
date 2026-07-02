package cost

import "strings"

// ModelPricing holds per-million-token prices for a model.
type ModelPricing struct {
	InputPerMillion  float64
	OutputPerMillion float64
}

// builtinPricing maps model name patterns to pricing.
// Prices are in USD per million tokens (as of 2025).
var builtinPricing = map[string]ModelPricing{
	// Claude
	"claude-opus":   {15.00, 75.00},
	"opus":          {15.00, 75.00},
	"claude-sonnet": {3.00, 15.00},
	"sonnet":        {3.00, 15.00},
	"claude-haiku":  {0.25, 1.25},
	"haiku":         {0.25, 1.25},
	// GPT-4
	"gpt-4o":      {2.50, 10.00},
	"gpt-4o-mini": {0.15, 0.60},
	"gpt-4-turbo": {10.00, 30.00},
	"gpt-4":       {30.00, 60.00},
	// Gemini
	"gemini-2.5-pro":   {1.25, 10.00},
	"gemini-2.5-flash": {0.15, 0.60},
	"gemini-pro":       {1.25, 5.00},
	"gemini-flash":     {0.075, 0.30},
	// o-series
	"o1":      {15.00, 60.00},
	"o1-mini": {3.00, 12.00},
	"o3":      {10.00, 40.00},
	"o3-mini": {1.10, 4.40},
	"o4-mini": {1.10, 4.40},
	// Qwen
	"qwen": {0.50, 2.00},
	// Codex
	"codex": {3.00, 15.00},
}

// customPricing holds user-registered pricing overrides.
var customPricing = map[string]ModelPricing{}

// RegisterModel adds or overrides pricing for a model name.
func RegisterModel(name string, inputPerMillion, outputPerMillion float64) {
	customPricing[strings.ToLower(name)] = ModelPricing{inputPerMillion, outputPerMillion}
}

// LookupPricing returns pricing for a model by trying exact match, then prefix match.
// Returns zero pricing and false if no match found.
func LookupPricing(model string) (ModelPricing, bool) {
	lower := strings.ToLower(model)

	// Custom pricing takes precedence (exact match).
	if p, ok := customPricing[lower]; ok {
		return p, true
	}

	// Exact match in builtins.
	if p, ok := builtinPricing[lower]; ok {
		return p, true
	}

	// Prefix match: "claude-sonnet-4-20250514" matches "claude-sonnet".
	// Map iteration order is randomized, so pick the longest (most specific)
	// matching prefix deterministically rather than the first one found.
	if p, ok := longestPrefixMatch(lower, customPricing); ok {
		return p, true
	}
	if p, ok := longestPrefixMatch(lower, builtinPricing); ok {
		return p, true
	}

	return ModelPricing{}, false
}

// longestPrefixMatch returns the pricing for the longest key in table that is
// a prefix of model, or false if none match.
func longestPrefixMatch(model string, table map[string]ModelPricing) (ModelPricing, bool) {
	var best string
	var bestPricing ModelPricing
	found := false
	for pattern, p := range table {
		if strings.HasPrefix(model, pattern) && len(pattern) > len(best) {
			best, bestPricing, found = pattern, p, true
		}
	}
	return bestPricing, found
}

// CalculateCost returns the estimated cost in USD for the given token counts.
// Returns 0 if the model is not in the pricing table.
func CalculateCost(model string, inputTokens, outputTokens int) float64 {
	p, ok := LookupPricing(model)
	if !ok {
		return 0
	}
	return float64(inputTokens)/1_000_000*p.InputPerMillion +
		float64(outputTokens)/1_000_000*p.OutputPerMillion
}

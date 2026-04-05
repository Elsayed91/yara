package cost

import (
	"sync"
	"testing"
)

func float64Ptr(f float64) *float64 { return &f }
func intPtr(i int) *int             { return &i }

func TestCalculateCost(t *testing.T) {
	tests := []struct {
		name         string
		model        string
		inputTokens  int
		outputTokens int
		wantApprox   float64
	}{
		{
			name:         "claude sonnet exact",
			model:        "sonnet",
			inputTokens:  1_000_000,
			outputTokens: 1_000_000,
			wantApprox:   18.00, // $3 + $15
		},
		{
			name:         "claude opus",
			model:        "opus",
			inputTokens:  100_000,
			outputTokens: 50_000,
			wantApprox:   5.25, // 0.1*15 + 0.05*75
		},
		{
			name:         "prefix match claude-sonnet-4",
			model:        "claude-sonnet-4-20250514",
			inputTokens:  500_000,
			outputTokens: 100_000,
			wantApprox:   3.00, // 0.5*3 + 0.1*15
		},
		{
			name:         "unknown model returns zero",
			model:        "unknown-model-xyz",
			inputTokens:  1_000_000,
			outputTokens: 1_000_000,
			wantApprox:   0,
		},
		{
			name:         "zero tokens",
			model:        "sonnet",
			inputTokens:  0,
			outputTokens: 0,
			wantApprox:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateCost(tt.model, tt.inputTokens, tt.outputTokens)
			if diff := got - tt.wantApprox; diff > 0.01 || diff < -0.01 {
				t.Errorf("CalculateCost(%q, %d, %d) = %f, want ~%f", tt.model, tt.inputTokens, tt.outputTokens, got, tt.wantApprox)
			}
		})
	}
}

func TestRegisterModel(t *testing.T) {
	RegisterModel("custom-llm", 5.0, 20.0)
	defer func() { delete(customPricing, "custom-llm") }()

	got := CalculateCost("custom-llm", 1_000_000, 1_000_000)
	want := 25.0
	if diff := got - want; diff > 0.01 || diff < -0.01 {
		t.Errorf("got %f, want %f", got, want)
	}
}

func TestTrackerRecordAndAccumulate(t *testing.T) {
	tr := NewTracker(CostLimits{}, "sonnet")

	r1 := tr.RecordTask(100_000, 50_000)
	// input: 0.1M * $3 = $0.30, output: 0.05M * $15 = $0.75 → $1.05
	if diff := r1.CostUSD - 1.05; diff > 0.01 || diff < -0.01 {
		t.Errorf("task1 cost = %f, want ~1.05", r1.CostUSD)
	}

	r2 := tr.RecordTask(200_000, 100_000)
	_ = r2

	if diff := tr.SessionCost() - 3.15; diff > 0.01 || diff < -0.01 {
		t.Errorf("session cost = %f, want ~3.15", tr.SessionCost())
	}
	if tr.SessionTokensIn() != 300_000 {
		t.Errorf("session tokens in = %d, want 300000", tr.SessionTokensIn())
	}
	if tr.SessionTokensOut() != 150_000 {
		t.Errorf("session tokens out = %d, want 150000", tr.SessionTokensOut())
	}
}

func TestTrackerCheckLimits_SessionCost(t *testing.T) {
	tr := NewTracker(CostLimits{
		MaxCostPerSession: float64Ptr(2.00),
	}, "sonnet")

	tr.RecordTask(100_000, 50_000) // ~$1.05
	if _, exceeded := tr.CheckLimits(); exceeded {
		t.Error("should not exceed after first task")
	}

	tr.RecordTask(100_000, 50_000) // ~$1.05 more → ~$2.10
	result, exceeded := tr.CheckLimits()
	if !exceeded {
		t.Error("should exceed session cost limit")
	}
	if result.Kind != LimitSessionCost {
		t.Errorf("kind = %s, want session_cost", result.Kind)
	}
}

func TestTrackerCheckLimits_TaskCost(t *testing.T) {
	tr := NewTracker(CostLimits{
		MaxCostPerTask: float64Ptr(0.50),
	}, "sonnet")

	tr.RecordTask(100_000, 50_000) // ~$1.05 — exceeds per-task limit
	result, exceeded := tr.CheckLimits()
	if !exceeded {
		t.Error("should exceed task cost limit")
	}
	if result.Kind != LimitTaskCost {
		t.Errorf("kind = %s, want task_cost", result.Kind)
	}
}

func TestTrackerCheckLimits_TokensIn(t *testing.T) {
	tr := NewTracker(CostLimits{
		MaxTokensIn: intPtr(150_000),
	}, "sonnet")

	tr.RecordTask(100_000, 0)
	if _, exceeded := tr.CheckLimits(); exceeded {
		t.Error("should not exceed")
	}

	tr.RecordTask(100_000, 0) // 200k total
	result, exceeded := tr.CheckLimits()
	if !exceeded {
		t.Error("should exceed tokens_in limit")
	}
	if result.Kind != LimitTokensIn {
		t.Errorf("kind = %s, want tokens_in", result.Kind)
	}
}

func TestTrackerCheckLimits_TokensOut(t *testing.T) {
	tr := NewTracker(CostLimits{
		MaxTokensOut: intPtr(100_000),
	}, "sonnet")

	tr.RecordTask(0, 50_000)
	if _, exceeded := tr.CheckLimits(); exceeded {
		t.Error("should not exceed")
	}

	tr.RecordTask(0, 60_000) // 110k total
	result, exceeded := tr.CheckLimits()
	if !exceeded {
		t.Error("should exceed tokens_out limit")
	}
	if result.Kind != LimitTokensOut {
		t.Errorf("kind = %s, want tokens_out", result.Kind)
	}
}

func TestTrackerNoLimits(t *testing.T) {
	tr := NewTracker(CostLimits{}, "sonnet")
	tr.RecordTask(10_000_000, 10_000_000) // huge usage
	if _, exceeded := tr.CheckLimits(); exceeded {
		t.Error("no limits configured, should never exceed")
	}
}

func TestTrackerConcurrentSafety(t *testing.T) {
	tr := NewTracker(CostLimits{}, "sonnet")
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tr.RecordTask(1000, 500)
			tr.CheckLimits()
			tr.SessionCost()
		}()
	}
	wg.Wait()

	if tr.SessionTokensIn() != 100_000 {
		t.Errorf("concurrent tokens in = %d, want 100000", tr.SessionTokensIn())
	}
}

func TestCostLimitsAction(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"", "stop"},
		{"stop", "stop"},
		{"pause", "pause"},
		{"notify", "notify"},
		{"invalid", "stop"},
	}
	for _, tt := range tests {
		cl := CostLimits{OnLimitReached: tt.input}
		if got := cl.Action(); got != tt.want {
			t.Errorf("Action(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestCostLimitsHasLimits(t *testing.T) {
	if (CostLimits{}).HasLimits() {
		t.Error("empty should not have limits")
	}
	if !(CostLimits{MaxCostPerSession: float64Ptr(1.0)}).HasLimits() {
		t.Error("should have limits")
	}
}

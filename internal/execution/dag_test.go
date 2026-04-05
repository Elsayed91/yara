package execution

import (
	"testing"

	"github.com/Elsayed91/yara/internal/dag"
)

func TestDAGGraphBuildAndValidate(t *testing.T) {
	nodes := []dag.Node{
		{ID: "setup"},
		{ID: "frontend", DependsOn: []string{"setup"}},
		{ID: "backend", DependsOn: []string{"setup"}},
		{ID: "integration", DependsOn: []string{"frontend", "backend"}},
	}

	g, err := dag.Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	// Initially only "setup" is ready.
	ready := g.ReadySet(nil, nil)
	if len(ready) != 1 || ready[0] != "setup" {
		t.Errorf("expected [setup] ready, got %v", ready)
	}

	// After setup completes, frontend and backend are ready.
	completed := map[string]bool{"setup": true}
	ready = g.ReadySet(completed, nil)
	if len(ready) != 2 {
		t.Errorf("expected 2 ready tasks after setup, got %d", len(ready))
	}

	// After all except integration, integration should be ready.
	completed["frontend"] = true
	completed["backend"] = true
	ready = g.ReadySet(completed, nil)
	if len(ready) != 1 || ready[0] != "integration" {
		t.Errorf("expected [integration] ready, got %v", ready)
	}
}

func TestDAGDescendantsForBlocking(t *testing.T) {
	nodes := []dag.Node{
		{ID: "a"},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"b"}},
		{ID: "d"},
	}

	g, err := dag.Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	// If "a" fails, b and c should be blocked (descendants), but not d.
	desc := g.Descendants("a")
	descMap := make(map[string]bool)
	for _, d := range desc {
		descMap[d] = true
	}
	if !descMap["b"] || !descMap["c"] {
		t.Errorf("expected b and c as descendants of a, got %v", desc)
	}
	if descMap["d"] {
		t.Errorf("d should not be a descendant of a")
	}
}

package dag

import (
	"strings"
	"testing"
)

func TestBuild_ValidDAG(t *testing.T) {
	nodes := []Node{
		{ID: "a", DependsOn: nil},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"a"}},
		{ID: "d", DependsOn: []string{"b", "c"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestBuild_Diamond(t *testing.T) {
	nodes := []Node{
		{ID: "top"},
		{ID: "left", DependsOn: []string{"top"}},
		{ID: "right", DependsOn: []string{"top"}},
		{ID: "bottom", DependsOn: []string{"left", "right"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	order, err := g.TopologicalOrder()
	if err != nil {
		t.Fatalf("TopologicalOrder: %v", err)
	}
	// top must come before left and right; bottom must come last
	idx := make(map[string]int)
	for i, id := range order {
		idx[id] = i
	}
	if idx["top"] >= idx["left"] || idx["top"] >= idx["right"] {
		t.Errorf("top should come before left and right, got %v", order)
	}
	if idx["bottom"] <= idx["left"] || idx["bottom"] <= idx["right"] {
		t.Errorf("bottom should come after left and right, got %v", order)
	}
}

func TestBuild_NoDeps(t *testing.T) {
	nodes := []Node{
		{ID: "a"},
		{ID: "b"},
		{ID: "c"},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	// All should be ready immediately
	ready := g.ReadySet(nil, nil)
	if len(ready) != 3 {
		t.Errorf("expected 3 ready tasks, got %d", len(ready))
	}
}

func TestValidate_CycleDetection(t *testing.T) {
	nodes := []Node{
		{ID: "a", DependsOn: []string{"c"}},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"b"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	err = g.Validate()
	if err == nil {
		t.Fatal("expected cycle detection error, got nil")
	}
	if !strings.Contains(err.Error(), "cycle detected") {
		t.Errorf("expected 'cycle detected' in error, got: %s", err)
	}
}

func TestValidate_SelfDependency(t *testing.T) {
	nodes := []Node{
		{ID: "a", DependsOn: []string{"a"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	err = g.Validate()
	if err == nil {
		t.Fatal("expected self-dependency error, got nil")
	}
	if !strings.Contains(err.Error(), "depends on itself") {
		t.Errorf("expected 'depends on itself' in error, got: %s", err)
	}
}

func TestValidate_MissingDep(t *testing.T) {
	nodes := []Node{
		{ID: "a", DependsOn: []string{"nonexistent"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	err = g.Validate()
	if err == nil {
		t.Fatal("expected missing dep error, got nil")
	}
	if !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("expected 'does not exist' in error, got: %s", err)
	}
}

func TestBuild_DuplicateIDs(t *testing.T) {
	nodes := []Node{
		{ID: "a"},
		{ID: "a"},
	}
	_, err := Build(nodes)
	if err == nil {
		t.Fatal("expected duplicate ID error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("expected 'duplicate' in error, got: %s", err)
	}
}

func TestReadySet_Progression(t *testing.T) {
	// a -> b -> d
	// a -> c -> d
	nodes := []Node{
		{ID: "a"},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"a"}},
		{ID: "d", DependsOn: []string{"b", "c"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	completed := make(map[string]bool)
	inFlight := make(map[string]bool)

	// Initially only "a" is ready
	ready := g.ReadySet(completed, inFlight)
	if len(ready) != 1 || ready[0] != "a" {
		t.Errorf("expected [a], got %v", ready)
	}

	// Start "a"
	inFlight["a"] = true
	ready = g.ReadySet(completed, inFlight)
	if len(ready) != 0 {
		t.Errorf("expected empty ready set while a is in-flight, got %v", ready)
	}

	// Complete "a"
	delete(inFlight, "a")
	completed["a"] = true
	ready = g.ReadySet(completed, inFlight)
	if len(ready) != 2 {
		t.Errorf("expected [b, c], got %v", ready)
	}

	// Complete "b" only
	completed["b"] = true
	ready = g.ReadySet(completed, inFlight)
	// c is ready, d is not (c not completed)
	if len(ready) != 1 || ready[0] != "c" {
		t.Errorf("expected [c], got %v", ready)
	}

	// Complete "c"
	completed["c"] = true
	ready = g.ReadySet(completed, inFlight)
	if len(ready) != 1 || ready[0] != "d" {
		t.Errorf("expected [d], got %v", ready)
	}

	// Complete "d"
	completed["d"] = true
	ready = g.ReadySet(completed, inFlight)
	if len(ready) != 0 {
		t.Errorf("expected empty ready set, got %v", ready)
	}
}

func TestDescendants_FailurePropagation(t *testing.T) {
	// a -> b -> d
	// a -> c -> d
	// e (independent)
	nodes := []Node{
		{ID: "a"},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"a"}},
		{ID: "d", DependsOn: []string{"b", "c"}},
		{ID: "e"},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	// If "a" fails, b, c, d should be descendants
	desc := g.Descendants("a")
	descSet := make(map[string]bool)
	for _, d := range desc {
		descSet[d] = true
	}
	if !descSet["b"] || !descSet["c"] || !descSet["d"] {
		t.Errorf("expected b, c, d as descendants of a, got %v", desc)
	}
	if descSet["e"] {
		t.Errorf("e should not be a descendant of a")
	}

	// If "b" fails, only "d" should be a descendant
	desc = g.Descendants("b")
	if len(desc) != 1 || desc[0] != "d" {
		t.Errorf("expected [d] as descendants of b, got %v", desc)
	}
}

func TestTopologicalOrder(t *testing.T) {
	nodes := []Node{
		{ID: "a"},
		{ID: "b", DependsOn: []string{"a"}},
		{ID: "c", DependsOn: []string{"b"}},
	}
	g, err := Build(nodes)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	order, err := g.TopologicalOrder()
	if err != nil {
		t.Fatalf("TopologicalOrder: %v", err)
	}
	expected := []string{"a", "b", "c"}
	for i, id := range expected {
		if order[i] != id {
			t.Errorf("expected order[%d]=%s, got %s", i, id, order[i])
		}
	}
}

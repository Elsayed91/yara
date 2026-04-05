package dag

import (
	"fmt"
	"slices"
	"strings"
)

// Node represents a single task in the DAG.
type Node struct {
	ID        string
	DependsOn []string
}

// Graph is a directed acyclic graph of task dependencies.
type Graph struct {
	// Nodes maps task ID to its node.
	Nodes map[string]*Node
	// Edges maps task ID to its predecessor (dependency) IDs.
	Edges map[string][]string
	// Reverse maps task ID to its successor (dependent) IDs.
	Reverse map[string][]string
	// Order preserves the original declaration order of node IDs.
	Order []string
}

// Build constructs a Graph from a list of nodes.
func Build(nodes []Node) (*Graph, error) {
	g := &Graph{
		Nodes:   make(map[string]*Node, len(nodes)),
		Edges:   make(map[string][]string, len(nodes)),
		Reverse: make(map[string][]string, len(nodes)),
		Order:   make([]string, 0, len(nodes)),
	}

	for i := range nodes {
		n := &nodes[i]
		if _, exists := g.Nodes[n.ID]; exists {
			return nil, fmt.Errorf("duplicate task ID: %q", n.ID)
		}
		g.Nodes[n.ID] = n
		g.Edges[n.ID] = n.DependsOn
		g.Order = append(g.Order, n.ID)
	}

	// Build reverse edges
	for id, deps := range g.Edges {
		for _, dep := range deps {
			g.Reverse[dep] = append(g.Reverse[dep], id)
		}
	}

	return g, nil
}

// Validate checks the graph for cycles, missing dependencies, and duplicate IDs.
// Returns an error describing the first problem found.
func (g *Graph) Validate() error {
	// Check for missing dependencies
	for id, deps := range g.Edges {
		for _, dep := range deps {
			if _, exists := g.Nodes[dep]; !exists {
				return fmt.Errorf("task %q depends on %q, which does not exist", id, dep)
			}
		}
	}

	// Check for self-dependencies
	for id, deps := range g.Edges {
		if slices.Contains(deps, id) {
			return fmt.Errorf("task %q depends on itself", id)
		}
	}

	// Cycle detection using DFS with 3-color marking (white/gray/black)
	const (
		white = 0 // unvisited
		gray  = 1 // in current DFS path
		black = 2 // fully processed
	)

	color := make(map[string]int, len(g.Nodes))
	parent := make(map[string]string, len(g.Nodes))

	var dfs func(id string) error
	dfs = func(id string) error {
		color[id] = gray
		for _, dep := range g.Edges[id] {
			if color[dep] == gray {
				// Found a cycle — reconstruct the path
				cycle := []string{dep, id}
				cur := id
				for cur != dep {
					cur = parent[cur]
					cycle = append(cycle, cur)
				}
				// Reverse to get the cycle in order
				for i, j := 0, len(cycle)-1; i < j; i, j = i+1, j-1 {
					cycle[i], cycle[j] = cycle[j], cycle[i]
				}
				return fmt.Errorf("cycle detected: %s", strings.Join(cycle, " -> "))
			}
			if color[dep] == white {
				parent[dep] = id
				if err := dfs(dep); err != nil {
					return err
				}
			}
		}
		color[id] = black
		return nil
	}

	for _, id := range g.Order {
		if color[id] == white {
			if err := dfs(id); err != nil {
				return err
			}
		}
	}

	return nil
}

// ReadySet returns task IDs that are ready to execute: all dependencies are in
// the completed set, and the task is not in-flight or already completed.
// Results are returned in declaration order.
func (g *Graph) ReadySet(completed, inFlight map[string]bool) []string {
	var ready []string
	for _, id := range g.Order {
		if completed[id] || inFlight[id] {
			continue
		}
		allDepsComplete := true
		for _, dep := range g.Edges[id] {
			if !completed[dep] {
				allDepsComplete = false
				break
			}
		}
		if allDepsComplete {
			ready = append(ready, id)
		}
	}
	return ready
}

// TopologicalOrder returns a topological ordering of the graph nodes.
// Tasks with no dependencies come first. Returns an error if the graph
// contains a cycle (detected via Kahn's algorithm node-count check).
func (g *Graph) TopologicalOrder() ([]string, error) {
	// In-degree = number of predecessors (Edges[id] lists predecessors of id).
	inDegree := make(map[string]int, len(g.Nodes))
	for _, id := range g.Order {
		inDegree[id] = len(g.Edges[id])
	}

	// Use Kahn's algorithm, preferring declaration order
	var result []string
	queue := make([]string, 0)

	for _, id := range g.Order {
		if inDegree[id] == 0 {
			queue = append(queue, id)
		}
	}

	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		result = append(result, id)

		// For each successor of id (tasks that depend on id)
		for _, succ := range g.Reverse[id] {
			inDegree[succ]--
			if inDegree[succ] == 0 {
				queue = append(queue, succ)
			}
		}
	}

	if len(result) != len(g.Nodes) {
		return nil, fmt.Errorf("cycle detected in graph")
	}

	return result, nil
}

// Descendants returns all transitive dependents of the given task ID
// (tasks that directly or indirectly depend on it).
func (g *Graph) Descendants(id string) []string {
	visited := make(map[string]bool)
	var result []string

	var visit func(cur string)
	visit = func(cur string) {
		for _, succ := range g.Reverse[cur] {
			if !visited[succ] {
				visited[succ] = true
				result = append(result, succ)
				visit(succ)
			}
		}
	}

	visit(id)
	return result
}

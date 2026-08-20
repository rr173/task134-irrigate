// Package canalnet builds the directed acyclic graph of canal reaches and
// answers path/cycle queries for scheduling. The reservoir is the sole source;
// water flows downstream from_node -> to_node. A turnout draws from a reach's
// downstream node.
package canalnet

import (
	"errors"
	"fmt"

	"task134-irrigate/internal/model"
)

// Network is an immutable view over the reaches.
type Network struct {
	// downstream maps a node to the reaches leaving it.
	downstream map[string][]model.Reach
	// reachByID for quick lookup.
	reachByID map[string]model.Reach
	// all reaches in insertion order.
	reaches []model.Reach
	// nodes present.
	nodes map[string]struct{}
}

// Build constructs a Network from reaches, rejecting cycles.
func Build(reaches []model.Reach) (*Network, error) {
	n := &Network{
		downstream: map[string][]model.Reach{},
		reachByID:  map[string]model.Reach{},
		nodes:      map[string]struct{}{},
	}
	for _, r := range reaches {
		if _, ok := n.reachByID[r.ID]; ok {
			return nil, fmt.Errorf("duplicate reach id %s", r.ID)
		}
		n.reachByID[r.ID] = r
		n.reaches = append(n.reaches, r)
		n.downstream[r.FromNode] = append(n.downstream[r.FromNode], r)
		n.nodes[r.FromNode] = struct{}{}
		n.nodes[r.ToNode] = struct{}{}
	}
	if err := n.detectCycle(); err != nil {
		return nil, err
	}
	return n, nil
}

// Rebuild is like Build but used when the caller already holds the latest slice.
func Rebuild(reaches []model.Reach) (*Network, error) { return Build(reaches) }

// detectCycle runs a DFS coloring; an edge to a grey node means a back edge.
func (n *Network) detectCycle() error {
	const (
		white = 0
		grey  = 1
		black = 2
	)
	color := map[string]int{}
	var dfs func(node string) error
	dfs = func(node string) error {
		color[node] = grey
		for _, r := range n.downstream[node] {
			switch color[r.ToNode] {
			case grey:
				return fmt.Errorf("cycle through %s -> %s", r.FromNode, r.ToNode)
			case white:
				if err := dfs(r.ToNode); err != nil {
					return err
				}
			}
		}
		color[node] = black
		return nil
	}
	for node := range n.nodes {
		if color[node] == white {
			if err := dfs(node); err != nil {
				return errors.Join(model.ErrCycle, err)
			}
		}
	}
	return nil
}

// FindPath returns the ordered reaches from sourceNode downstream to the reach
// whose ToNode is the turnout node (the turnout draws at reach.ToNode). It uses
// DFS and returns the first path found. Returns ErrNoPath if unreachable.
func (n *Network) FindPath(sourceNode, targetReachID string) ([]model.Reach, error) {
	target, ok := n.reachByID[targetReachID]
	if !ok {
		return nil, fmt.Errorf("%w: reach %s", model.ErrNotFound, targetReachID)
	}
	// Special case: the turnout's reach starts at the source node.
	if target.FromNode == sourceNode {
		return []model.Reach{target}, nil
	}
	var path []model.Reach
	visited := map[string]bool{}
	var dfs func(node string) bool
	dfs = func(node string) bool {
		if visited[node] {
			return false
		}
		visited[node] = true
		for _, r := range n.downstream[node] {
			if r.ID == targetReachID {
				path = append(path, r)
				return true
			}
			if dfs(r.ToNode) {
				path = append(path, r)
				return true
			}
		}
		return false
	}
	if !dfs(sourceNode) {
		return nil, fmt.Errorf("%w: reservoir %s -> reach %s", model.ErrNoPath, sourceNode, targetReachID)
	}
	// reverse to get source -> target order
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path, nil
}

// Reaches returns all reaches in insertion order.
func (n *Network) Reaches() []model.Reach { return n.reaches }

// Reach returns a reach by id.
func (n *Network) Reach(id string) (model.Reach, bool) {
	r, ok := n.reachByID[id]
	return r, ok
}

// DownstreamReaches returns reaches leaving a node.
func (n *Network) DownstreamReaches(node string) []model.Reach {
	return n.downstream[node]
}

// ReservoirOutletNode is the conventional key for the single reservoir's
// outlet; the service records the reservoir's outlet node under this key when
// building the network so scheduling can find a path from the source.
const ReservoirOutletNode = "RESERVOIR_OUTLET"

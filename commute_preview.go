package main

import (
	"math"
	"sort"
)

type CommuteChoice struct {
	SearchMode     string   `json:"searchMode"`
	Mode           string   `json:"mode"`
	Score          float64  `json:"score"`
	Minutes        float64  `json:"minutes"`
	Fare           int      `json:"fare"`
	WorkerCapacity int      `json:"workerCapacity"`
	Lines          []string `json:"lines"`
	Path           []int    `json:"path"`
	JobAccess      int      `json:"jobAccess"`
	PathTruncated  bool     `json:"pathTruncated,omitempty"`
	ForcedRide     bool     `json:"forcedRide,omitempty"`
}
type CommutePreview struct {
	OK               bool            `json:"ok"`
	Reason           string          `json:"reason"`
	Home             int             `json:"home"`
	Residents        int             `json:"residents"`
	Workers          int             `json:"workers"`
	Choices          []CommuteChoice `json:"choices"`
	WalkingPreferred bool            `json:"walkingPreferred"`
	Revision         uint64          `json:"revision"`
	Instance         string          `json:"instance"`
	Limitations      string          `json:"limitations"`
}

// PreviewCommute reads an immutable snapshot. It compares one household's best
// option per search mode before other households claim job or seat capacity.
func PreviewCommute(w *World, a *Analysis, home int) CommutePreview {
	result := CommutePreview{Home: home, Choices: []CommuteChoice{}, Limitations: "Live planning preview before other households claim shared jobs and seats. Completed-month employment can differ. Score = travel, walking and waiting minutes + 0.5 times the one-way fare."}
	if !w.validTile(home) || w.TileAt(home).Building != "home" {
		result.Reason = "Select a housing tile to compare commute choices."
		return result
	}
	result.Residents = w.TileAt(home).Pop
	result.Workers = (result.Residents + 1) / 2
	st := a.Status[home]
	if st == nil || !st.Active {
		result.Reason = "Housing is not operational."
		if st != nil {
			result.Reason += " " + st.Reason
		}
		return result
	}
	if a.Jobs == 0 {
		result.Reason = "No operational jobs are available. Connect and supply workplaces."
		return result
	}
	jobs := make([]int, len(a.Groups))
	for i, g := range a.Groups {
		jobs[i] = g.Jobs
	}
	lines := map[string]Line{}
	for _, line := range a.Lines {
		lines[line.ID] = line
	}
	network := newRouteNetwork(w, a)
	for _, mode := range []string{"walk", "bike", "car"} {
		tree := makeRouteTreeInNetwork(network, mode, jobs, routeTree{})
		if choice, ok := previewChoice(w, &tree, home, jobs, lines, mode); ok {
			if mode == "walk" && choice.Mode == "walk" {
				result.WalkingPreferred = true
			}
			result.Choices = append(result.Choices, choice)
		}
	}
	hasService := false
	for _, line := range a.Lines {
		if line.Fleet > 0 && len(line.Legs) > 0 {
			hasService = true
			break
		}
	}
	if result.WalkingPreferred && hasService {
		tree := requiredTransitTree(network, jobs)
		if choice, ok := previewChoice(w, &tree, home, jobs, lines, "transit"); ok {
			choice.ForcedRide = true
			result.Choices = append(result.Choices, choice)
		}
	}
	sort.SliceStable(result.Choices, func(i, j int) bool { return result.Choices[i].Score < result.Choices[j].Score })
	result.OK = len(result.Choices) > 0
	if !result.OK {
		result.Reason = "No operational jobs are reachable from this home. Check road access, ramps, supplied stations and continuous track."
	} else if result.Workers == 0 {
		result.Reason = "No residents yet; these are potential commute choices for future residents."
	} else {
		result.Reason = "Lowest score is preferred before citywide job and seat allocation."
	}
	return result
}

func previewChoice(w *World, tree *routeTree, home int, jobs []int, lines map[string]Line, searchMode string) (CommuteChoice, bool) {
	front := -1
	for _, f := range w.Adjacent(home) {
		if Front(w.TileAt(f).Road) {
			fn := tree.nodeOf(f)
			if fn >= 0 && finite(tree.distance[fn]) && (front < 0 || tree.distance[fn] < tree.distance[front]) {
				front = fn
			}
		}
	}
	if front < 0 {
		return CommuteChoice{}, false
	}
	destination := tree.destination[front]
	if destination < 0 || jobs[destination] <= 0 {
		return CommuteChoice{}, false
	}
	path, routeLines, boardings := traceJourney(tree, front)
	choice := CommuteChoice{SearchMode: searchMode, Mode: tree.mode, Score: tree.distance[front] + 1, WorkerCapacity: jobs[destination], Lines: routeLines, Path: path}
	if len(routeLines) > 0 {
		choice.Mode = "transit"
	}
	usage := map[string]int{}
	for _, id := range boardings {
		choice.Fare += lines[id].Fare
		usage[id]++
	}
	for id, count := range usage {
		choice.WorkerCapacity = minInt(choice.WorkerCapacity, lines[id].Capacity/count)
	}
	choice.Minutes = choice.Score - float64(choice.Fare)*.5
	if len(path) > 0 {
		choice.JobAccess = path[len(path)-1]
	}
	if len(choice.Path) > 2048 {
		choice.Path = choice.Path[:2048]
		choice.PathTruncated = true
	}
	return choice, true
}

// Two graph layers track whether an actual ride has occurred. Jobs are seeded
// only in the ridden layer, so boarding/alighting at one stop cannot qualify.
func requiredTransitTree(network *routeNetwork, jobs []int) routeTree {
	stride := network.transitNodes
	n := stride * 2
	tree := routeTree{tileCount: network.tileCount, mode: "transit", nodeStride: stride, tileToNode: network.tileToNode, nodeToTile: network.nodeToTile, distance: make([]float64, n), parent: make([]int, n), destination: make([]int, n), rides: make([]*ride, n), boarding: make([]string, n)}
	for i := range tree.distance {
		tree.distance[i] = math.Inf(1)
		tree.parent[i] = -1
		tree.destination[i] = -1
	}
	queue := routeHeap{}
	for _, e := range network.employers {
		if e.component >= 0 && jobs[e.component] > 0 && tree.distance[e.front+stride] > 1 {
			i := e.front + stride
			tree.distance[i] = 1
			tree.destination[i] = e.component
			queue.push(heapEntry{1, i})
		}
	}
	for queue.Len() > 0 {
		current := queue.pop()
		if current.cost != tree.distance[current.node] {
			continue
		}
		node, layer := current.node%stride, current.node/stride
		relax := func(to int, e routeEdge) {
			cost := current.cost + e.cost
			if cost < tree.distance[to] {
				tree.distance[to] = cost
				tree.parent[to] = current.node
				tree.destination[to] = tree.destination[current.node]
				tree.rides[to] = e.ride
				tree.boarding[to] = e.boarding
				queue.push(heapEntry{cost, to})
			}
		}
		if node < network.tileCount {
			for d, delta := range [4]int{-1, 1, -network.size, network.size} {
				if network.localLinks[node]&(1<<d) != 0 {
					var j int
					if network.sparse {
						j = int(network.localNeighbors[node][d])
					} else {
						j = node + delta
					}
					relax(j+layer*stride, routeEdge{cost: (network.walkCosts[node] + network.walkCosts[j] + network.waits[node] + network.waits[j]) / 2})
				}
			}
		}
		for _, e := range network.edges[node] {
			if e.ride != nil {
				if layer == 1 {
					relax(e.to, e)
					relax(e.to+stride, e)
				}
			} else {
				relax(e.to+layer*stride, e)
			}
		}
	}
	return tree
}

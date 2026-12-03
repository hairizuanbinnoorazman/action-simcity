package main

// RoadConnection defines vehicle access between neighboring road cells.
// Expressways meet streets only through ramps; frontage stays on local streets.
func RoadConnection(a, b Tile) bool {
	if !IsRoad(a.Road) || !IsRoad(b.Road) {
		return false
	}
	return !(a.Road == "highway" && Front(b.Road) || b.Road == "highway" && Front(a.Road))
}
func RoadComponents(w *World) ([]int, [][]int) {
	return componentsWithEdges(w, func(t *Tile) bool { return IsRoad(t.Road) }, func(a, b int) bool { return RoadConnection(w.Tiles[a], w.Tiles[b]) })
}

type HighwayTouch struct {
	Street  int `json:"street"`
	Highway int `json:"highway"`
}
type RampAnalysis struct {
	Tile      int    `json:"tile"`
	Connected bool   `json:"connected"`
	Reason    string `json:"reason"`
}
type HighwayAnalysis struct {
	Ramps          []RampAnalysis `json:"ramps"`
	BlockedTouches []HighwayTouch `json:"blockedTouches"`
	Links          map[int]uint8  `json:"links"`
}

func AnalyzeHighways(w *World) *HighwayAnalysis {
	out := &HighwayAnalysis{Ramps: []RampAnalysis{}, BlockedTouches: []HighwayTouch{}, Links: map[int]uint8{}}
	hasAccessRoad := false
	for _, t := range w.Tiles {
		if t.Road == "highway" || t.Road == "ramp" {
			hasAccessRoad = true
			break
		}
	}
	if !hasAccessRoad {
		return nil
	}
	rampLabels, rampGroups := Components(w, func(t *Tile) bool { return t.Road == "ramp" })
	highway, local := map[int]bool{}, map[int]bool{}
	for id, cells := range rampGroups {
		for _, i := range cells {
			for _, nb := range w.Adjacent(i) {
				if w.Tiles[nb].Road == "highway" {
					highway[id] = true
				}
				if Front(w.Tiles[nb].Road) {
					local[id] = true
				}
			}
		}
	}

	for i, t := range w.Tiles {
		if !IsRoad(t.Road) {
			continue
		}
		var links uint8
		// Stable NESW bits are also used by the renderer; no client road graph.
		for d, delta := range []int{-w.Size, 1, w.Size, -1} {
			nb := i + delta
			if !w.validTile(nb) || (d == 1 && i%w.Size == w.Size-1) || (d == 3 && i%w.Size == 0) {
				continue
			}
			if RoadConnection(t, w.Tiles[nb]) {
				links |= 1 << d
			}
			if t.Road == "highway" && Front(w.Tiles[nb].Road) {
				out.BlockedTouches = append(out.BlockedTouches, HighwayTouch{Street: nb, Highway: i})
			}
		}
		out.Links[i] = links
		if t.Road == "ramp" {
			component := rampLabels[i]
			r := RampAnalysis{Tile: i, Connected: highway[component] && local[component], Reason: "Expressway access connected; no walking, cycling or building frontage on ramp."}
			if !highway[component] && !local[component] {
				r.Reason = "Isolated ramp: connect this corridor to both a local street and an expressway."
			} else if !highway[component] {
				r.Reason = "Connect this ramp corridor to an expressway."
			} else if !local[component] {
				r.Reason = "Connect this ramp corridor to a local road, bike avenue or bus lane."
			}
			out.Ramps = append(out.Ramps, r)
		}
	}
	return out
}

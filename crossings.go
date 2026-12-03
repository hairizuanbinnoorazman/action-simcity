package main

const crossingBuildCost = 50.0
const crossingUpkeep = .4

// LevelCrossing is an abstract shared grid junction, not lane-level signalling.
func LevelCrossing(t Tile) bool {
	return t.Terrain == "land" && Front(t.Road) && (t.Track == "rail" || t.Track == "lrt")
}
func crossingExtraCost(t Tile, kind string) float64 {
	if LevelCrossing(t) {
		return 0
	}
	def := catalog.Tools[kind]
	if def.Kind == "road" {
		t.Road = Key(kind)
	} else if def.Kind == "track" {
		t.Track = Key(kind)
	}
	if LevelCrossing(t) {
		return crossingBuildCost
	}
	return 0
}
func roadCrossingWait(t Tile) float64 {
	if LevelCrossing(t) {
		return 1.5
	}
	return 0
}
func railLegMinutes(w *World, path []int, mode string) float64 {
	result := float64(maxInt(0, len(path)-1))*modes[mode].minutes + 1
	for _, i := range path {
		if mode == "tram" {
			result += trafficDelay(w, i, "public")
		}
		if LevelCrossing(w.TileAt(i)) {
			result += .75
		}
	}
	return result
}
func busLegMinutes(w *World, path []int) float64 {
	result := .8
	for _, i := range path[1:] {
		if w.TileAt(i).Road == "busLane" {
			result += modes["brt"].minutes
		} else {
			result += modes["bus"].minutes
		}
	}
	for _, i := range path {
		result += roadCrossingWait(w.TileAt(i)) + trafficDelay(w, i, "public")
	}
	return result
}
func freightRouteOpen(w *World, a *Analysis, o FreightOrder) bool {
	st := a.Status[o.To]
	if st == nil || !st.Active {
		return false
	}
	for _, i := range o.Path {
		if w.TileAt(i).Track != "rail" {
			return false
		}
	}
	return true
}

// Crossings consume extra travel budget; Remaining still counts physical edges.
func freightNextPosition(w *World, o FreightOrder) int {
	position := len(o.Path) - 1 - o.Remaining
	budget := freightSpeed
	for position < len(o.Path)-1 {
		cost := 1
		if LevelCrossing(w.TileAt(o.Path[position+1])) {
			cost += 4
		}
		if budget < cost {
			break
		}
		budget -= cost
		position++
	}
	return position
}

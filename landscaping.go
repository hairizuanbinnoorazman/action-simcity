package main

import (
	"fmt"
	"math"
)

const (
	MinElevation = -2
	MaxElevation = 6
)

type TerrainPreview struct {
	OK               bool     `json:"ok"`
	Reason           string   `json:"reason"`
	Cost             float64  `json:"cost"`
	CutVolume        int      `json:"cutVolume"`
	FillVolume       int      `json:"fillVolume"`
	AffectedTiles    int      `json:"affectedTiles"`
	UtilityConflicts int      `json:"utilityConflicts"`
	NetworkConflicts int      `json:"networkConflicts"`
	Warnings         []string `json:"warnings"`
}

func TileElevation(t Tile) int {
	if t.Terrain == "water" && t.Elevation == 0 {
		return -1
	}
	return t.Elevation
}

func maxSlopeAt(w *World, i int) int {
	e := TileElevation(w.TileAt(i))
	m := 0
	for _, j := range w.Adjacent(i) {
		nt := w.TileAt(j)
		if nt.Terrain == "water" {
			continue
		}
		d := TileElevation(nt) - e
		if d < 0 {
			d = -d
		}
		if d > m {
			m = d
		}
	}
	return m
}

func adjacentToNavigableWater(w *World, i int) bool {
	for _, j := range w.Adjacent(i) {
		if w.TileAt(j).Terrain == "water" {
			return true
		}
	}
	return false
}

func hasUtilityLayer(t Tile) bool {
	return t.U != 0
}

func terrainConflicts(w *World, i, newElev int, newTerrain string) (bool, string, bool, bool) {
	t := w.TileAt(i)
	if t.Building != "" || t.PartOf > 0 {
		return true, "Clear buildings before grading this tile.", false, true
	}
	if t.Road != "" || t.Track != "" {
		return true, "Remove road/track before grading this tile to avoid impossible grades.", false, true
	}
	oldElev := TileElevation(t)
	utilConflict := hasUtilityLayer(t) && (newTerrain == "water" || newElev < oldElev)
	// Prevent creating abrupt cliffs adjacent to existing roads/tracks/buildings (always checked, even when excavating water!).
	for _, j := range w.Adjacent(i) {
		n := w.TileAt(j)
		if n.Road != "" || n.Track != "" || n.Building != "" || n.PartOf > 0 {
			diff := TileElevation(n) - newElev
			if diff < 0 {
				diff = -diff
			}
			if diff > 1 && newTerrain != "water" {
				return true, "Grading would create a cliff (>1 level) beside an existing road, track or building.", utilConflict, true
			}
			if newTerrain == "water" && TileElevation(n) > 1 {
				return true, "Cannot excavate water directly beneath a high cliff beside an existing structure.", utilConflict, true
			}
		}
	}
	return false, "", utilConflict, false
}

type plannedTileEdit struct {
	idx         int
	newElev     int
	newTerrain  string
	newSurface  Key
	isLandscape bool
	isPond      bool
	cost        float64
	cut         int
	fill        int
	cutUtility  bool
	reclaimWarn bool
}

// planTerrainBrush computes all brush edits against the UNMODIFIED world snapshot so PreviewTerrain and ApplyTerrain match 100%.
func planTerrainBrush(w *World, x, y, radius int, tool string, targetElevation int) ([]plannedTileEdit, TerrainPreview) {
	if radius < 0 {
		radius = 0
	}
	if radius > 2 {
		radius = 2
	}
	if x < 0 || y < 0 || x >= w.Size || y >= w.Size {
		return nil, TerrainPreview{OK: false, Reason: "Coordinates out of bounds.", Warnings: []string{}}
	}
	def, ok := catalog.Tools[tool]
	if !ok || (def.Kind != "terrain" && def.Kind != "landscape") {
		return nil, TerrainPreview{OK: false, Reason: "Choose a valid terrain or landscaping tool.", Warnings: []string{}}
	}
	p := TerrainPreview{OK: true, Warnings: []string{}}
	edits := []plannedTileEdit{}
	reclaims := 0
	// For multi-tile canal strokes, propagate navigable water across connected eligible tiles in the brush
	// so digging a 3x3 or 5x5 canal off the river doesn't leave decorative ponds along the far edge!
	canalNavigable := map[int]bool{}
	if tool == "canal" {
		eligible := map[int]bool{}
		queue := []int{}
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				tx, ty := x+dx, y+dy
				if tx < 0 || ty < 0 || tx >= w.Size || ty >= w.Size {
					continue
				}
				idx := ty*w.Size + tx
				t := w.TileAt(idx)
				if t.Terrain == "water" || TileElevation(t) > 1 {
					continue
				}
				if blocked, _, _, _ := terrainConflicts(w, idx, -1, "water"); blocked {
					continue
				}
				eligible[idx] = true
				if adjacentToNavigableWater(w, idx) {
					canalNavigable[idx] = true
					queue = append(queue, idx)
				}
			}
		}
		for q := 0; q < len(queue); q++ {
			cur := queue[q]
			for _, nb := range w.Adjacent(cur) {
				if eligible[nb] && !canalNavigable[nb] {
					canalNavigable[nb] = true
					queue = append(queue, nb)
				}
			}
		}
	}
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			tx, ty := x+dx, y+dy
			if tx < 0 || ty < 0 || tx >= w.Size || ty >= w.Size {
				continue
			}
			idx := ty*w.Size + tx
			t := w.TileAt(idx)
			if def.Kind == "landscape" {
				if tool == "clearLandscape" {
					if t.Surface == "" {
						if p.Reason == "" {
							p.Reason = "No landscaping to clear."
						}
						continue
					}
					edits = append(edits, plannedTileEdit{idx: idx, newSurface: "", isLandscape: true, cost: def.Cost})
					p.Cost += def.Cost
					continue
				}
				if t.Terrain == "water" {
					if p.Reason == "" {
						p.Reason = "Landscaping requires dry land."
					}
					continue
				}
				if t.Building != "" || t.PartOf > 0 || t.Road != "" || (t.Track != "" && t.Track != "metro") {
					if p.Reason == "" {
						p.Reason = "Tile is occupied."
					}
					continue
				}
				if t.Surface == Key(tool) {
					if p.Reason == "" {
						p.Reason = "Already landscaped."
					}
					continue
				}
				edits = append(edits, plannedTileEdit{idx: idx, newSurface: Key(tool), isLandscape: true, cost: def.Cost})
				p.Cost += def.Cost
				continue
			}

			newElev, newTerrain, isPond, canChange, reason, utilConf, netConf := computeTerrainTarget(w, idx, tool, targetElevation, canalNavigable[idx])
			if utilConf {
				p.UtilityConflicts++
			}
			if netConf {
				p.NetworkConflicts++
			}
			if !canChange {
				if p.Reason == "" && reason != "" {
					p.Reason = reason
				}
				continue
			}
			oldElev := TileElevation(t)
			if isPond {
				if t.Surface == "pond" && oldElev == 0 {
					if p.Reason == "" {
						p.Reason = "Decorative pond already here."
					}
					continue
				}
				cut := maxInt(1, oldElev)
				cost := def.Cost * float64(cut)
				edits = append(edits, plannedTileEdit{idx: idx, newElev: 0, newTerrain: "land", newSurface: "pond", isPond: true, cost: cost, cut: cut, cutUtility: utilConf})
				p.CutVolume += cut
				p.Cost += cost
				continue
			}
			if newElev == oldElev && newTerrain == t.Terrain {
				if p.Reason == "" {
					p.Reason = "Terrain already at target height."
				}
				continue
			}
			diff := newElev - oldElev
			cut, fill := 0, 0
			if diff > 0 {
				fill = diff
			} else if diff < 0 {
				cut = -diff
			}
			reclaim := t.Terrain == "water" && newTerrain == "land"
			if reclaim {
				reclaims++
			}
			cost := def.Cost * math.Max(1, math.Abs(float64(diff)))
			edits = append(edits, plannedTileEdit{idx: idx, newElev: newElev, newTerrain: newTerrain, cost: cost, cut: cut, fill: fill, cutUtility: utilConf, reclaimWarn: reclaim})
			p.CutVolume += cut
			p.FillVolume += fill
			p.Cost += cost
		}
	}
	p.AffectedTiles = len(edits)
	if p.UtilityConflicts > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d tile(s) have underground utilities; excavation will cut conduits.", p.UtilityConflicts))
	}
	if p.NetworkConflicts > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d tile(s) blocked by adjacent roads, tracks or buildings.", p.NetworkConflicts))
	}
	if reclaims > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("Reclaiming %d water tile(s) narrows navigable channels and may break ferries or ports.", reclaims))
	}
	if len(edits) == 0 {
		p.OK = false
		if p.Reason == "" {
			p.Reason = "No eligible tiles to modify in brush area."
		}
		return nil, p
	}
	if w.Money < p.Cost {
		p.OK = false
		p.Reason = fmt.Sprintf("Earthworks cost $%.0f. Insufficient funds.", p.Cost)
		return edits, p
	}
	p.Reason = fmt.Sprintf("%d tile(s) ready · cost $%.0f (cut %d / fill %d)", len(edits), p.Cost, p.CutVolume, p.FillVolume)
	return edits, p
}

func PreviewTerrain(w *World, x, y, radius int, tool string, targetElevation int) TerrainPreview {
	_, p := planTerrainBrush(w, x, y, radius, tool, targetElevation)
	return p
}

func computeTerrainTarget(w *World, idx int, tool string, targetElevation int, canalConnected bool) (int, string, bool, bool, string, bool, bool) {
	t := w.TileAt(idx)
	cur := TileElevation(t)
	newElev := cur
	newTerrain := t.Terrain
	isPond := false
	switch tool {
	case "raise":
		if t.Terrain == "water" {
			// Guard against deleting river channels directly under waterfront terminals/ports.
			for _, j := range w.Adjacent(idx) {
				nb := w.TileAt(AnchorIndex(w, j)).Building
				if nb == "ferryTerminal" || nb == "marina" || nb == "cargoPort" || nb == "passengerPort" {
					return cur, t.Terrain, false, false, "Cannot reclaim water directly beside an active waterfront terminal or port.", false, true
				}
			}
			newElev = 0
			newTerrain = "land"
		} else {
			if cur >= MaxElevation {
				return cur, t.Terrain, false, false, "Maximum elevation reached.", false, false
			}
			newElev = cur + 1
		}
	case "lower":
		if t.Terrain == "water" {
			return cur, t.Terrain, false, false, "Already water.", false, false
		}
		if cur <= 0 {
			if adjacentToNavigableWater(w, idx) {
				newElev = -1
				newTerrain = "water"
			} else {
				return cur, t.Terrain, false, false, "Cannot lower inland below 0; use Canal / pond for water features.", false, false
			}
		} else {
			newElev = cur - 1
		}
	case "flatten":
		if targetElevation < 0 {
			targetElevation = 0
		}
		if targetElevation > MaxElevation {
			targetElevation = MaxElevation
		}
		if t.Terrain == "water" {
			return cur, t.Terrain, false, false, "Use Raise terrain to reclaim shoreline before flattening.", false, false
		}
		newElev = targetElevation
	case "smooth":
		if t.Terrain == "water" {
			return cur, t.Terrain, false, false, "Cannot smooth open water.", false, false
		}
		sum, cnt := cur, 1
		for _, j := range w.Adjacent(idx) {
			nt := w.TileAt(j)
			if nt.Terrain != "water" {
				sum += TileElevation(nt)
				cnt++
			}
		}
		newElev = int(math.Round(float64(sum) / float64(cnt)))
	case "canal":
		if t.Terrain == "water" {
			return cur, t.Terrain, false, false, "Tile is already water.", false, false
		}
		if cur > 1 {
			return cur, t.Terrain, false, false, "Lower high terrain to elevation 0–1 before digging a canal or pond.", false, false
		}
		if canalConnected || adjacentToNavigableWater(w, idx) {
			newElev = -1
			newTerrain = "water"
		} else {
			newElev = 0
			newTerrain = "land"
			isPond = true
		}
	default:
		return cur, t.Terrain, false, false, "Unknown terrain tool.", false, false
	}
	blocked, reason, utilConf, netConf := terrainConflicts(w, idx, newElev, newTerrain)
	if blocked {
		return cur, t.Terrain, false, false, reason, utilConf, netConf
	}
	return newElev, newTerrain, isPond, true, "", utilConf, netConf
}

func ApplyTerrain(w *World, x, y, radius int, tool string, targetElevation int) Result {
	edits, p := planTerrainBrush(w, x, y, radius, tool, targetElevation)
	if !p.OK {
		return failure(p.Reason)
	}
	def := catalog.Tools[tool]
	cutConduits := 0
	for _, e := range edits {
		t := w.MutTile(e.idx)
		if t.Zone != "" {
			if e.isLandscape || e.isPond || e.newTerrain == "water" {
				clearZone(w, e.idx, t)
			} else {
				t.ZoneBuild = 0
				t.ZoneTarget = 0
				t.ZoneHold = ""
				delete(w.ZoneBlockers, e.idx)
				t.ZoneChecked = 0
			}
		}
		if e.isLandscape {
			t.Surface = e.newSurface
		} else {
			t.Elevation = e.newElev
			t.Terrain = e.newTerrain
			if e.isPond {
				t.Surface = "pond"
			} else if e.newTerrain == "water" {
				t.Surface = ""
			}
			// Any excavation cut (water OR dry-land lowering/flattening) interrupts underground utilities!
			if e.cutUtility {
				t.U = 0
				cutConduits++
			}
		}
		w.Money -= e.cost
	}
	msg := fmt.Sprintf("%s: updated %d tile(s) for $%.0f.", def.Name, len(edits), p.Cost)
	if cutConduits > 0 {
		msg += fmt.Sprintf(" Interrupted underground utilities on %d excavated tile(s).", cutConduits)
	}
	return success(msg)
}

func gradeTooSteepForNetwork(w *World, x, y int, kind string) bool {
	idx := y*w.Size + x
	t := w.TileAt(idx)
	if t.Terrain == "water" || kind == "metro" {
		return false
	}
	elev := TileElevation(t)
	// Reject building roads/rail on steep cliff tiles (>1 level drop) or cliff-to-river (>1 above water)!
	if maxSlopeAt(w, idx) > 1 {
		return true
	}
	for _, j := range w.Adjacent(idx) {
		n := w.TileAt(j)
		if n.Terrain == "water" {
			if elev > 1 {
				return true
			}
			continue
		}
		if (kind == "rail" || kind == "lrt") && n.Track == Key(kind) && absInt(TileElevation(n)-elev) > 1 {
			return true
		}
		if (IsRoad(Key(kind)) || kind == "sharedPath") && (IsRoad(n.Road) || n.Road == "sharedPath") && absInt(TileElevation(n)-elev) > 1 {
			return true
		}
	}
	return false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

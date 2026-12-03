package main

import (
	"fmt"
	"math"
)

var zoneBuildings = map[Key]Key{"residential": "home", "commercial": "shop", "industrial": "factory"}

func BuildingLevel(t Tile) int          { return maxInt(1, t.Level) }
func BuildingJobs(w *World, t Tile) int { return JobCount(w, string(t.Building)) * BuildingLevel(t) }
func ShopDemand(t Tile) float64         { return 3 * float64(BuildingLevel(t)) }
func HomeCapacity(w *World, a *Analysis, i int) int {
	lvl := BuildingLevel(w.TileAt(i))
	capacity := 20 * lvl
	if s := a.Status[i]; s != nil && s.Component >= 0 {
		g := a.Groups[s.Component]
		if g.Park {
			capacity += 2 * lvl
		}
		if g.Clinic {
			capacity += 4 * lvl
		}
	}
	return capacity
}
func clearZone(w *World, i int, t *Tile) {
	delete(w.ZoneBlockers, i)
	t.Zone = ""
	t.Density = 0
	t.ZoneBuild = 0
	t.ZoneTarget = 0
	t.ZoneStress = 0
	t.ZoneAge = 0
	t.ZoneHold = ""
	t.ZoneChecked = 0
	t.Abandoned = false
}
func PaintZone(w *World, x, y int, kind string, density int) Result {
	if x < 0 || x >= w.Size || y < 0 || y >= w.Size {
		return failure("Choose a map tile.")
	}
	i := y*w.Size + x
	t := w.MutTile(i)
	if kind == "dezone" {
		if t.Zone == "" {
			return failure("No zoning here.")
		}
		if t.Abandoned {
			return failure("Restore or bulldoze the abandoned building before removing its zoning.")
		}
		clearZone(w, i, t)
		return success("Zoning removed; existing buildings and residents remain. Pending development cancelled.")
	}
	zone := Key(catalog.Tools[kind].Field)
	building, ok := zoneBuildings[zone]
	if !ok || density < 1 || density > 3 {
		return failure("Choose residential, commercial or industrial zoning and a density limit from 1 to 3.")
	}
	if t.Terrain != "land" || t.Road != "" || t.PartOf > 0 || (t.Track != "" && t.Track != "metro") || t.Surface != "" {
		return failure("Zone clear dry land; remove roads, surface rail or landscaping first.")
	}
	if t.Building != "" && t.Building != building {
		return failure("Existing land use differs. Bulldoze the building before rezoning.")
	}
	if t.Building != "" && BuildingLevel(*t) > density {
		return failure("Density limit is below the existing building. Clear it before lowering the limit.")
	}
	if t.Zone == zone && t.Density == density {
		return failure("Already zoned at this density limit.")
	}
	cost := catalog.Tools[kind].Cost
	if w.Money < cost {
		return failure(fmt.Sprintf("Zoning costs $%.0f per tile.", cost))
	}
	w.Money -= cost
	if t.Zone != zone {
		clearZone(w, i, t)
	}
	t.Zone = zone
	t.Density = density
	t.ZoneHold = ""
	t.ZoneChecked = 0
	delete(w.ZoneBlockers, i)
	if t.Building != "" && t.Level == 0 {
		t.Level = 1
	}
	if t.ZoneTarget > density {
		t.ZoneBuild = 0
		t.ZoneTarget = 0
	}

	message := fmt.Sprintf("%s zoning, density limit %d. Private construction needs demand, access and projected utilities; no building is created yet.", zone, density)
	frontage := false
	for _, j := range w.Adjacent(i) {
		if Front(w.TileAt(j).Road) {
			frontage = true
			break
		}
	}
	if !frontage {
		message += " No local road frontage: this parcel stays vacant until a local road is added."
	}
	return success(message)
}

type ZoneDemand struct {
	Residential int `json:"residential"`
	Commercial  int `json:"commercial"`
	Industrial  int `json:"industrial"`
}

func (d ZoneDemand) forUse(k Key) int {
	switch k {
	case "residential":
		return d.Residential
	case "commercial":
		return d.Commercial
	case "industrial":
		return d.Industrial
	}
	return 0
}

// A historical projected service shortfall at a building, not a pipe/cable min-cut.
type ZoneUtilityBlocker struct {
	Tile           int     `json:"tile"`
	Scope          string  `json:"scope"`
	PowerDelivered float64 `json:"powerDelivered"`
	PowerDemand    float64 `json:"powerDemand"`
	WaterDelivered float64 `json:"waterDelivered"`
	WaterDemand    float64 `json:"waterDemand"`
	SewageTreated  float64 `json:"sewageTreated"`
	SewageDemand   float64 `json:"sewageDemand"`
}

func zoneUtilityBlocker(i int, scope string, s *Status) *ZoneUtilityBlocker {
	b := &ZoneUtilityBlocker{Tile: i, Scope: scope}
	if s != nil {
		b.PowerDelivered = s.PowerDelivered
		b.PowerDemand = s.PowerDemand
		b.WaterDelivered = s.WaterDelivered
		b.WaterDemand = s.WaterDemand
		b.SewageTreated = s.SewageTreated
		b.SewageDemand = s.SewageDemand
	}
	return b
}

type ZoneParcel struct {
	RecheckReason string              `json:"recheckReason,omitempty"`
	Blocker       *ZoneUtilityBlocker `json:"blocker,omitempty"`
	Tile          int                 `json:"tile"`
	Reason        string              `json:"reason"`
	LandValue     float64             `json:"landValue"`
	LastCheck     string              `json:"lastCheck,omitempty"`
	CheckedMonth  int                 `json:"checkedMonth,omitempty"`
}
type ZoneAnalysis struct {
	Demand  ZoneDemand   `json:"demand"`
	Parcels []ZoneParcel `json:"parcels"`
	Counts  map[Key]int  `json:"counts"`
}
type ZoneEvent struct {
	Tile   int    `json:"tile"`
	Action string `json:"action"`
	Level  int    `json:"level"`
}
type ZoneReport struct {
	Started           int         `json:"started"`
	Completed         int         `json:"completed"`
	Upgraded          int         `json:"upgraded"`
	Abandoned         int         `json:"abandoned"`
	Recovered         int         `json:"recovered"`
	PrivateInvestment float64     `json:"privateInvestment"`
	Events            []ZoneEvent `json:"events"`
}

func zoneDemand(w *World, a *Analysis) ZoneDemand {
	homes, shops, factories, plannedJobs := 0, 0, 0, 0
	residentialParcels := 0
	w.ForEachActiveTile(func(_ int, t *Tile) {
		if t.Zone == "residential" {
			residentialParcels++
		}
		level := BuildingLevel(*t)
		if t.ZoneTarget > 0 {
			level = t.ZoneTarget
		}
		if t.Abandoned {
			return
		}
		kind := t.Building
		if t.ZoneTarget > 0 {
			kind = zoneBuildings[t.Zone]
			plannedJobs += JobCount(w, string(kind)) * (t.ZoneTarget - maxInt(0, t.Level))
		}
		switch kind {
		case "home":
			homes += 20 * level
		case "shop":
			shops += level
		case "factory":
			factories += level
		}
	})
	residential := maxInt(0, int(math.Ceil(float64(2*(a.Jobs+plannedJobs)+20-homes)/20)))
	desiredShops := int(math.Ceil(float64(a.Population) / 40))
	if residentialParcels > 0 || homes > 0 {
		desiredShops = maxInt(1, desiredShops)
	}
	desiredFactories := maxInt(1, int(math.Ceil(float64(shops)*3/10)))
	nonIndustry := maxInt(0, a.Jobs-factories*24)
	desiredFactories = maxInt(desiredFactories, int(math.Ceil(float64(a.Workforce+8-nonIndustry)/24)))
	return ZoneDemand{residential, maxInt(0, desiredShops-shops), maxInt(0, desiredFactories-factories)}
}
func zoneFront(w *World, a *Analysis, i int) int {
	for _, j := range w.Adjacent(i) {
		if Front(w.TileAt(j).Road) {
			return a.RoadLabel(j)
		}
	}
	return -1
}
func zoneLandValue(w *World, a *Analysis, i int) float64 {
	value := 50.0
	if c := zoneFront(w, a, i); c >= 0 {
		if a.Groups[c].Park {
			value += 15
		}
		if a.Groups[c].Clinic {
			value += 10
		}
	}
	if a.Pollution != nil {
		p := a.Pollution.Tiles[i]
		value -= math.Max(math.Max(p.Air, p.Water), math.Max(p.Noise, p.Soil)) * .5
	}
	return math.Max(0, math.Min(100, value))
}
func zoneBasicReason(w *World, a *Analysis, i, target int) string {
	t := w.TileAt(i)
	if t.Terrain != "land" || t.Road != "" || t.PartOf > 0 || (t.Track != "" && t.Track != "metro") || t.Surface != "" {
		return "Clear dry land is required."
	}
	if maxSlopeAt(w, i) > 1 {
		return "Foundation slope exceeds one level; grade the parcel."
	}
	component := zoneFront(w, a, i)
	if component < 0 {
		return "No local road frontage. Expressways and ramps do not provide property access."
	}
	if t.Zone == "residential" {
		if t.Abandoned && a.Jobs <= a.Workforce {
			return "No vacant jobs for returning residents; restore employment demand."
		}
		if w.Tax > 18 {
			return "Residential tax above 18% deters development."
		}
		if a.FoodSupply != nil && !a.FoodSupply.reachable(w, a, i) {
			return "No road route to available food. Connect a supplied farm or border reserve."
		}
		if w.Food < math.Max(1, float64(a.Population)*.12) {
			return "Food supply is too low for new housing."
		}
		if w.UnrestStage == "riot" || w.UnrestStage == "strike" {
			return "Civil unrest has paused private housing investment."
		}
		if zoneLandValue(w, a, i) < 25 {
			return "Pollution makes this housing site undesirable."
		}
	}
	if t.Zone == "industrial" && !a.Groups[component].External {
		hasBuyer := false
		for _, b := range a.Groups[component].Buildings {
			bb := w.TileAt(b).Building
			if bb == "shop" || bb == "cargoPort" || bb == "cargoAirport" {
				hasBuyer = true
				break
			}
		}
		if !hasBuyer {
			return "Industry needs an outside road or a connected shop/cargo gateway market."
		}
	}
	if target > 1 {
		if w.Population < 80 {
			return "Density 2 needs at least 80 city residents."
		}
		if t.ZoneAge < 6 {
			return "Building must operate for six months before upgrading."
		}
		if t.Zone == "residential" && t.Pop < int(math.Ceil(float64(HomeCapacity(w, a, i))*.8)) {
			return "Housing occupancy is below 80%; fill existing homes first."
		}
		if t.Zone != "industrial" && zoneLandValue(w, a, i) < 60 {
			return "Higher density needs land value 60: add parks/clinic access and reduce pollution."
		}
	}
	if target > 2 {
		if w.Population < 200 {
			return "Density 3 needs at least 200 city residents."
		}
		if t.Zone == "industrial" && !w.Tech {
			return "Density 3 industry needs advanced manufacturing research."
		}
		g := a.Groups[component]
		school := false
		for _, b := range g.Buildings {
			if w.TileAt(b).Building != "school" || !a.Status[b].Active || CivicFunding(w, "school") < 50 || w.Last.Civic == nil {
				continue
			}
			for _, f := range w.Last.Civic.Facilities {
				if f.I == b && f.Active && f.Staffing >= .5 && f.Load > 0 {
					school = true
					break
				}
			}
			if school {
				break
			}
		}
		if !school || !g.Clinic {
			return "Density 3 needs a clinic and a school on this road district with at least 50% funding/staffing and students in the completed month."
		}
	}
	return ""
}
func AnalyzeZones(w *World, a *Analysis) *ZoneAnalysis {
	hasZones := false
	w.ForEachActiveTile(func(_ int, t *Tile) {
		if t.Zone != "" {
			hasZones = true
		}
	})
	if !hasZones {
		return nil
	}
	out := &ZoneAnalysis{Demand: zoneDemand(w, a), Counts: map[Key]int{}, Parcels: []ZoneParcel{}}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Zone == "" {
			return
		}
		out.Counts[t.Zone]++
		target := maxInt(1, t.Level+1)
		if t.ZoneTarget > 0 {
			target = t.ZoneTarget
		}
		reason := zoneBasicReason(w, a, i, target)
		basicReason := reason
		switch {
		case t.Abandoned:
			reason = "Abandoned: restore services and reachable jobs/goods for two development checks to recover."
		case t.Building != "" && t.Level >= t.Density && t.ZoneBuild == 0:
			reason = "Developed at the permitted density limit."
		case reason != "":
		case t.ZoneHold != "":
			reason = fmt.Sprintf("Awaiting the next monthly approval check. Last check M%d: %s", t.ZoneChecked, t.ZoneHold)
		case t.ZoneBuild > 0:
			reason = fmt.Sprintf("Private construction to density %d: %d supported month(s) remaining. Capacity is rechecked monthly.", t.ZoneTarget, t.ZoneBuild)
		case out.Demand.forUse(t.Zone) <= 0:
			reason = "No additional building-level demand; existing and committed capacity already covers the market."
		default:
			reason = "Demand exists, but development is unapproved. Advance a month for the jobs/goods and projected utility-capacity check."
		}
		var blocker *ZoneUtilityBlocker
		if b, ok := w.ZoneBlockers[i]; ok {
			blocker = &b
		}
		recheckReason := ""
		if blocker != nil {
			switch {
			case t.Building != "" && !t.Abandoned && t.ZoneBuild == 0 && target > t.Density:
				recheckReason = "At the permitted density; no further development approval is currently due."
			case basicReason != "":
				recheckReason = "Current prerequisite: " + basicReason
			case t.ZoneBuild == 0 && !t.Abandoned && out.Demand.forUse(t.Zone) <= 0:
				recheckReason = fmt.Sprintf("No current %s demand; no new approval check while the market is covered.", t.Zone)
			default:
				recheckReason = "Waiting for the next eligible monthly check; limited checks rotate across parcels."
			}
		}
		out.Parcels = append(out.Parcels, ZoneParcel{Tile: i, Reason: reason, LandValue: zoneLandValue(w, a, i), LastCheck: t.ZoneHold, CheckedMonth: t.ZoneChecked, Blocker: blocker, RecheckReason: recheckReason})
	})
	if len(out.Parcels) == 0 {
		return nil
	}
	return out
}

// Projections include all committed construction and protect every currently
// operational building. They never reserve real jobs, residents or utility stock.
func zoneProjection(w *World, a *Analysis, at, target int) (*World, *Analysis, string, *ZoneUtilityBlocker) {
	probe := w.Clone()
	probe.ForEachActiveTile(func(i int, t *Tile) {
		next := t.ZoneTarget
		if i == at {
			next = target
		}
		if next == 0 {
			return
		}
		t.Building = zoneBuildings[t.Zone]
		t.Level = next
		t.Abandoned = false
		if t.Building == "home" {
			capacity := 20 * next
			if c := zoneFront(w, a, i); c >= 0 {
				if a.Groups[c].Park {
					capacity += 2 * next
				}
				if a.Groups[c].Clinic {
					capacity += 4 * next
				}
			}
			t.Pop = maxInt(t.Pop, capacity)
		}
	})
	p := analyzeInternal(probe, false)
	st := p.Status[at]
	if st == nil || !st.Active {
		if st != nil {
			return nil, nil, fmt.Sprintf("Projected utilities: %s Power %.2f/%.2f, water %.2f/%.2f, sewer %.2f/%.2f delivered/needed.", st.Reason, st.PowerDelivered, st.PowerDemand, st.WaterDelivered, st.WaterDemand, st.SewageTreated, st.SewageDemand), zoneUtilityBlocker(at, "parcel", st)
		}
		return nil, nil, "Projected building has no supplied road access.", zoneUtilityBlocker(at, "parcel", nil)
	}
	var failMsg string
	var blocker *ZoneUtilityBlocker
	w.ForEachActiveTile(func(i int, t *Tile) {
		if failMsg != "" || t.ZoneBuild == 0 {
			return
		}
		if status := p.Status[i]; status == nil || !status.Active {
			blocker = zoneUtilityBlocker(i, "committed", status)
			if status != nil {
				failMsg = fmt.Sprintf("Projected utilities cannot support committed construction at (%d, %d): power %.2f/%.2f, water %.2f/%.2f, sewer %.2f/%.2f delivered/needed. Upgrade supply/mains first.", i%w.Size, i/w.Size, status.PowerDelivered, status.PowerDemand, status.WaterDelivered, status.WaterDemand, status.SewageTreated, status.SewageDemand)
			} else {
				failMsg = fmt.Sprintf("Committed construction at (%d, %d) has no supplied road access.", i%w.Size, i/w.Size)
			}
		}
	})
	if failMsg != "" {
		return nil, nil, failMsg, blocker
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if failMsg != "" {
			return
		}
		old := a.Status[i]
		if old != nil && old.Active && !t.Abandoned {
			now := p.Status[i]
			if now == nil {
				blocker = zoneUtilityBlocker(i, "protected", nil)
				failMsg = fmt.Sprintf("Projected utilities would interrupt operational building (%d, %d).", i%w.Size, i/w.Size)
			} else if !now.Active {
				blocker = zoneUtilityBlocker(i, "protected", now)
				failMsg = fmt.Sprintf("Projected utilities would interrupt operational building (%d, %d): power %.2f/%.2f, water %.2f/%.2f, sewer %.2f/%.2f delivered/needed. Upgrade supply/mains first.", i%w.Size, i/w.Size, now.PowerDelivered, now.PowerDemand, now.WaterDelivered, now.WaterDemand, now.SewageTreated, now.SewageDemand)
			}
		}
	})
	if failMsg != "" {
		return nil, nil, failMsg, blocker
	}
	return probe, p, "", nil
}
func zoneAccessReason(probe *World, p *Analysis, i int) string {
	t := probe.TileAt(i)
	if t.Zone == "residential" {
		jobs := make([]int, len(p.Groups))
		for j, g := range p.Groups {
			jobs[j] = g.Jobs
		}
		for _, mode := range []string{"car", "walk"} {
			tree := makeRouteTree(probe, p, mode, jobs)
			for _, f := range probe.Adjacent(i) {
				if Front(probe.TileAt(f).Road) {
					if fn := tree.nodeOf(f); fn >= 0 && finite(tree.distance[fn]) {
						return ""
					}
				}
			}
		}
		return "No operational jobs reachable by roads or passenger transit."
	}
	if t.Zone == "commercial" {
		router := newGoodsRouter(probe)
		if origin, _, _ := router.nearest(p, i, "shop", -1); origin >= 0 {
			return ""
		}
		c := p.Status[i].Component
		for _, b := range p.Groups[c].Buildings {
			if probe.TileAt(b).Building == "factory" && p.Status[b].Active {
				return ""
			}
		}
		if probe.Goods > locatedGoods(probe)+1e-7 {
			return ""
		}
		return "No reachable factory or recorded goods stock to supply commerce."
	}
	return ""
}
func StepZones(w *World) *ZoneReport {
	zoned := []int{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Zone != "" {
			zoned = append(zoned, i)
		}
	})
	if len(zoned) == 0 {
		return nil
	}
	r := &ZoneReport{Events: []ZoneEvent{}}
	a := analyzeInternal(w, false)
	event := func(i int, action string) {
		if len(r.Events) < 120 {
			r.Events = append(r.Events, ZoneEvent{i, action, w.TileAt(i).Level})
		}
	}
	// Existing buildings lose support gradually; occupied housing is never erased.
	for _, i := range zoned {
		t := w.MutTile(i)
		if t.Zone == "" || t.Building == "" {
			continue
		}
		supported := a.Status[i] != nil && a.Status[i].Active
		if t.Abandoned {
			continue
		}
		if t.Building == "shop" && w.Last.Goods != nil && w.Last.Goods.UnmetBySite[i] > 0 {
			supported = false
		}
		if t.Building == "home" && t.Pop == 0 {
			supported = false
		}
		if supported {
			t.ZoneStress = 0
			t.ZoneAge++
		} else {
			t.ZoneStress = minInt(6, t.ZoneStress+1)
			t.ZoneAge = 0
		}
		if t.ZoneStress >= 6 && (t.Building != "home" || t.Pop == 0) {
			t.Abandoned = true
			t.ZoneBuild = 0
			t.ZoneTarget = 0
			t.ZoneAge = 0
			r.Abandoned++
			event(i, "abandoned")
		}
	}
	// Reanalyze only if abandonment changed actual jobs/service eligibility.
	if r.Abandoned > 0 {
		a = analyzeInternal(w, false)
	}
	demand := zoneDemand(w, a)
	checks, starts := 0, 0
	cursor := w.ZoneCursor
	// Start at the first zoned tile >= cursor, wrapping around to preserve exact cyclic order.
	startIdx := 0
	for startIdx < len(zoned) && zoned[startIdx] < cursor {
		startIdx++
	}
	for n := 0; n < len(zoned); n++ {
		i := zoned[(startIdx+n)%len(zoned)]
		t := w.MutTile(i)
		if t.Zone == "" {
			continue
		}
		target := 1
		if t.Building != "" {
			target = BuildingLevel(*t) + 1
		}
		if t.ZoneTarget > 0 {
			target = t.ZoneTarget
		}
		if t.Abandoned {
			target = BuildingLevel(*t)
		}
		if t.Building != "" && !t.Abandoned && t.ZoneBuild == 0 && target > t.Density {
			continue
		}
		if t.ZoneBuild == 0 && !t.Abandoned && (starts >= 4 || demand.forUse(t.Zone) <= 0) {
			continue
		}
		reason := zoneBasicReason(w, a, i, target)
		if t.Abandoned {
			reason = zoneBasicReason(w, a, i, 1)
		}
		if reason != "" {
			t.ZoneHold = reason
			delete(w.ZoneBlockers, i)
			t.ZoneChecked = w.Month
			if t.Abandoned {
				t.ZoneAge = 0
			}
			continue
		}
		if checks >= 12 {
			continue
		}
		checks++
		w.ZoneCursor = (i + 1) % w.CellCount()
		probe, p, reason, blocker := zoneProjection(w, a, i, target)
		if reason == "" {
			reason = zoneAccessReason(probe, p, i)
		}
		t.ZoneChecked = w.Month
		delete(w.ZoneBlockers, i)
		if blocker != nil {
			if w.ZoneBlockers == nil {
				w.ZoneBlockers = map[int]ZoneUtilityBlocker{}
			}
			w.ZoneBlockers[i] = *blocker
		}
		t.ZoneHold = reason
		if reason != "" {
			if t.Abandoned {
				t.ZoneAge = 0
			}
			continue
		}
		if t.Abandoned {
			t.ZoneAge++
			if t.ZoneAge >= 2 {
				t.Abandoned = false
				t.ZoneStress = 0
				t.ZoneAge = 0
				r.Recovered++
				event(i, "recovered")
				a = analyzeInternal(w, false)
				demand = zoneDemand(w, a)
			}
			continue
		}
		if t.ZoneBuild == 0 {
			t.ZoneTarget = target
			t.ZoneBuild = 2
			starts++
			r.Started++
			event(i, "started")
			demand = zoneDemand(w, a)
			continue
		}
		t.ZoneBuild--
		if t.ZoneBuild > 0 {
			continue
		}
		oldLevel := t.Level
		t.Building = zoneBuildings[t.Zone]
		t.Level = t.ZoneTarget
		t.ZoneTarget = 0
		t.ZoneAge = 0
		t.ZoneStress = 0
		r.PrivateInvestment += catalog.Tools[string(t.Building)].Cost * float64(t.Level-oldLevel)
		if oldLevel == 0 {
			r.Completed++
			event(i, "completed")
		} else {
			r.Upgraded++
			event(i, "upgraded")
		}
		a = analyzeInternal(w, false)
		demand = zoneDemand(w, a)
	}
	return r
}
func validateZoning(w *World) error {
	if len(w.ZoneBlockers) > w.CellCount() {
		return fmt.Errorf("too many development utility holds")
	}
	for i, b := range w.ZoneBlockers {
		if !w.validTile(i) || !w.validTile(b.Tile) {
			return fmt.Errorf("invalid development utility location")
		}
		t := w.TileAt(i)
		if t.Zone == "" || t.ZoneHold == "" || (b.Scope != "parcel" && b.Scope != "committed" && b.Scope != "protected") || (b.Scope == "parcel" && b.Tile != i) {
			return fmt.Errorf("invalid development utility hold")
		}
		for _, v := range []float64{b.PowerDelivered, b.PowerDemand, b.WaterDelivered, b.WaterDemand, b.SewageTreated, b.SewageDemand} {
			if !finite(v) || v < 0 || v > 1e12 {
				return fmt.Errorf("invalid projected utility amounts")
			}
		}
	}

	if r := w.Last.Zones; r != nil {
		if r.Started < 0 || r.Started > 4 || r.Completed < 0 || r.Completed > 12 || r.Upgraded < 0 || r.Upgraded > 12 || r.Abandoned < 0 || r.Abandoned > w.CellCount() || r.Recovered < 0 || r.Recovered > 12 || !finite(r.PrivateInvestment) || r.PrivateInvestment < 0 || r.PrivateInvestment > 1e12 || len(r.Events) > 120 {
			return fmt.Errorf("invalid zoning report")
		}
		for _, e := range r.Events {
			if !w.validTile(e.Tile) || e.Level < 0 || e.Level > 3 {
				return fmt.Errorf("invalid zoning event")
			}
			switch e.Action {
			case "started", "completed", "upgraded", "abandoned", "recovered":
			default:
				return fmt.Errorf("invalid zoning event action")
			}
		}
	}
	if w.ZoneCursor < 0 || w.ZoneCursor >= w.CellCount() {
		return fmt.Errorf("invalid zoning cursor")
	}
	var err error
	w.ForEachActiveTile(func(_ int, t *Tile) {
		if err != nil {
			return
		}
		if t.Level < 0 || t.Level > 3 || t.ZoneBuild < 0 || t.ZoneBuild > 2 || t.ZoneTarget < 0 || t.ZoneTarget > 3 || t.ZoneStress < 0 || t.ZoneStress > 6 || t.ZoneAge < 0 || t.ZoneAge > 100000001 || len(t.ZoneHold) > 700 || t.ZoneChecked < 0 || t.ZoneChecked > w.Month {
			err = fmt.Errorf("invalid parcel development")
			return
		}
		if t.Level > 0 && t.Building != "home" && t.Building != "shop" && t.Building != "factory" {
			err = fmt.Errorf("density on non-zoned building type")
			return
		}
		if t.Zone == "" {
			if t.Density != 0 || t.ZoneBuild != 0 || t.ZoneTarget != 0 || t.Abandoned || t.ZoneAge != 0 || t.ZoneStress != 0 || t.ZoneHold != "" || t.ZoneChecked != 0 {
				err = fmt.Errorf("development without zoning")
			}
			return
		}
		building, ok := zoneBuildings[t.Zone]
		if !ok || t.Density < 1 || t.Density > 3 || t.Level > t.Density || t.Terrain != "land" || t.Road != "" || t.PartOf > 0 || (t.Track != "" && t.Track != "metro") || t.Surface != "" || (t.Building != "" && t.Building != building) {
			err = fmt.Errorf("invalid zoned parcel")
			return
		}
		if t.Building != "" && t.Level == 0 || t.Building == "" && t.Level != 0 || t.Abandoned && (t.Building == "" || t.Pop > 0) || t.ZoneTarget > t.Density || (t.ZoneBuild == 0) != (t.ZoneTarget == 0) || t.ZoneTarget > 0 && t.ZoneTarget != t.Level+1 {
			err = fmt.Errorf("inconsistent parcel development")
			return
		}
	})
	return err
}

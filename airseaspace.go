package main

import (
	"fmt"
	"math"
)

// ==================== MARITIME & AVIATION ====================

type MaritimeReport struct {
	PassengerShips    int     `json:"passengerShips"`
	ImmigrantArrivals int     `json:"immigrantArrivals"`
	PassengerPorts    int     `json:"passengerPorts"`
	CargoImported     float64 `json:"cargoImported"`
	FerryLines        int     `json:"ferryLines"`
	CargoPorts        int     `json:"cargoPorts"`
	Marinas           int     `json:"marinas"`
	CargoExported     float64 `json:"cargoExported"`
	CargoRevenue      float64 `json:"cargoRevenue"`
	BottleneckedPort  int     `json:"bottleneckedPorts"`
}

type AviationReport struct {
	ImmigrationFlights  int     `json:"immigrationFlights"`
	ImmigrantArrivals   int     `json:"immigrantArrivals"`
	AirCargoImported    float64 `json:"airCargoImported"`
	CargoArrivalFlights int     `json:"cargoArrivalFlights"`
	PassengerAirports   int     `json:"passengerAirports"`
	CargoAirfields      int     `json:"cargoAirfields"`
	PrivateJetPads      int     `json:"privateJetPads"`
	RunwaySlots         int     `json:"runwaySlots"`
	FlightsHandled      int     `json:"flightsHandled"`
	AirCargoExported    float64 `json:"airCargoExported"`
	AviationRevenue     float64 `json:"aviationRevenue"`
}

func WaterComponents(w *World) ([]int, []bool) {
	labels, groups := Components(w, func(t *Tile) bool { return t.Terrain == "water" })
	external := make([]bool, len(groups))
	for id, cells := range groups {
		for _, i := range cells {
			x, y := i%w.Size, i/w.Size
			if x == 0 || x == w.Size-1 || y == 0 || y == w.Size-1 {
				external[id] = true
				break
			}
		}
	}
	return labels, external
}

func adjacentWaterComponent(w *World, waterLabels []int, waterExt []bool, anchor int) (int, bool) {
	for _, j := range BuildingAdjacent(w, anchor) {
		if w.TileAt(j).Terrain == "water" && j < len(waterLabels) && waterLabels[j] >= 0 {
			id := waterLabels[j]
			return id, waterExt[id]
		}
	}
	return -1, false
}

// Check all berths: a nearby enclosed water component must not hide an open one.
func hasExternalWaterAccess(w *World, labels []int, external []bool, anchor int) bool {
	for _, j := range BuildingAdjacent(w, anchor) {
		if w.TileAt(j).Terrain == "water" && j < len(labels) && labels[j] >= 0 && external[labels[j]] {
			return true
		}
	}
	return false
}

// WaterIndex provides O(1)/O(Active) water connectivity queries for both dense (<=512)
// and sparse (>=1024) maps without scanning millions of untouched river cells.
type WaterIndex struct {
	w              *World
	denseLabels    []int
	denseExternal  []bool
	sparseLabels   map[int]int
	sparseExternal map[int]bool
	nextID         int
}

func newWaterIndex(w *World) *WaterIndex {
	if !w.IsSparse() {
		labels, ext := WaterComponents(w)
		return &WaterIndex{w: w, denseLabels: labels, denseExternal: ext}
	}
	return &WaterIndex{
		w:              w,
		sparseLabels:   map[int]int{},
		sparseExternal: map[int]bool{0: true},
		nextID:         1,
	}
}

func (wi *WaterIndex) resolveSparse(start int) (int, bool) {
	if wi.w.TileAt(start).Terrain != "water" {
		return -1, false
	}
	if id, ok := wi.sparseLabels[start]; ok {
		return id, wi.sparseExternal[id]
	}
	// If start is itself in an untouched chunk, it is part of the continuous default river (external).
	if wi.w.TilePtr(start) == nil {
		wi.sparseLabels[start] = 0
		return 0, true
	}
	queue := []int{start}
	visited := map[int]bool{start: true}
	onBorder := false
	mergedID := -1
	for q := 0; q < len(queue); q++ {
		cur := queue[q]
		x, y := cur%wi.w.Size, cur/wi.w.Size
		if x == 0 || x == wi.w.Size-1 || y == 0 || y == wi.w.Size-1 {
			onBorder = true
		}
		for _, nb := range wi.w.Adjacent(cur) {
			if visited[nb] {
				continue
			}
			if wi.w.TileAt(nb).Terrain != "water" {
				continue
			}
			if existing, ok := wi.sparseLabels[nb]; ok {
				mergedID = existing
				break
			}
			// Stepping onto an untouched default river tile means we connect to the open river.
			if wi.w.TilePtr(nb) == nil {
				mergedID = 0
				break
			}
			visited[nb] = true
			queue = append(queue, nb)
		}
		if mergedID >= 0 {
			break
		}
	}
	id := mergedID
	if id < 0 {
		id = wi.nextID
		wi.nextID++
		wi.sparseExternal[id] = onBorder
	} else if onBorder {
		wi.sparseExternal[id] = true
	}
	for _, v := range queue {
		wi.sparseLabels[v] = id
	}
	return id, wi.sparseExternal[id]
}

func (wi *WaterIndex) adjacentComponent(anchor int) (int, bool) {
	if wi == nil {
		return -1, false
	}
	if !wi.w.IsSparse() {
		return adjacentWaterComponent(wi.w, wi.denseLabels, wi.denseExternal, anchor)
	}
	for _, j := range BuildingAdjacent(wi.w, anchor) {
		if wi.w.TileAt(j).Terrain == "water" {
			return wi.resolveSparse(j)
		}
	}
	return -1, false
}

func (wi *WaterIndex) hasExternalAccess(anchor int) bool {
	if wi == nil {
		return false
	}
	if !wi.w.IsSparse() {
		return hasExternalWaterAccess(wi.w, wi.denseLabels, wi.denseExternal, anchor)
	}
	for _, j := range BuildingAdjacent(wi.w, anchor) {
		if wi.w.TileAt(j).Terrain == "water" {
			if id, ext := wi.resolveSparse(j); id >= 0 && ext {
				return true
			}
		}
	}
	return false
}

func StepMaritimeAndAviation(w *World, a *Analysis, transport *TransportReport, goods *GoodsReport, food *FoodReport, immigration ...*ImmigrationReport) (*MaritimeReport, *AviationReport, float64) {
	mar := &MaritimeReport{}
	avi := &AviationReport{}
	totalRev := 0.0
	inbound := map[int]int{}
	if len(immigration) > 0 && immigration[0] != nil {
		for _, g := range immigration[0].Gateways {
			if g.Boarded == 0 {
				continue
			}
			inbound[g.Anchor] = g.Boarded
			if g.Kind == "airport" || g.Kind == "privateJet" {
				avi.ImmigrationFlights++
				avi.ImmigrantArrivals += g.Boarded
			} else if g.Kind == "passengerPort" || g.Kind == "ferryTerminal" {
				mar.PassengerShips++
				mar.ImmigrantArrivals += g.Boarded
			}
		}
	}

	for _, l := range a.Lines {
		if l.Mode == "ferry" && l.Fleet > 0 {
			mar.FerryLines++
		}
	}

	// Passenger demand uses population per road component. Cargo uses located stock and actual road routes.
	compPop := map[int]int{}
	hasPortsOrAir := false
	w.ForEachActiveTile(func(i int, t *Tile) {
		b := t.Building
		if b == "" {
			return
		}
		st := a.Status[i]
		if st == nil {
			return
		}
		switch b {
		case "home":
			if st.Component >= 0 {
				compPop[st.Component] += t.Pop
			}
		case "marina", "passengerPort", "cargoPort", "airport", "cargoAirport", "privateJet":
			hasPortsOrAir = true
		}
	})
	if !hasPortsOrAir && mar.FerryLines == 0 {
		return mar, avi, 0
	}

	staffShare := 1.0
	if transport != nil && a.Jobs > 0 {
		staffShare = math.Min(1.0, math.Max(0.25, float64(transport.Served)/float64(maxInt(1, a.Jobs))*1.25))
	}

	w.ForEachActiveTile(func(i int, t *Tile) {
		b := t.Building
		if b == "" {
			return
		}
		st := a.Status[i]
		if st == nil {
			return
		}
		switch b {
		case "marina":
			if st.Active {
				mar.Marinas++
			}
		case "passengerPort":
			if st.Active {
				mar.PassengerPorts++
			}
		case "cargoPort":
			if !st.Active {
				mar.BottleneckedPort++
				return
			}
			mar.CargoPorts++
			mar.CargoImported += goods.ImportsByGateway[i] + food.ImportsByGateway[i]
			if w.Goods > 15 {
				cap := deliverGoods(w, a, goods, i, math.Min(w.Goods-10, 18.0*staffShare), "port export", false, -1)
				if cap > 0 {
					mar.CargoExported += cap
					rev := cap * 10.5
					mar.CargoRevenue += rev
					totalRev += rev
				} else {
					mar.BottleneckedPort++
				}
			} else {
				mar.BottleneckedPort++
			}
		case "airport":
			if !st.Active {
				return
			}
			avi.PassengerAirports++
			avi.RunwaySlots += 8
			immigrationFlight := 0
			if inbound[i] > 0 {
				immigrationFlight = 1
				avi.FlightsHandled++
			}
			// Disconnected airport (no residents/transit/external connection on its road component) loses appeal!
			localPop := compPop[st.Component]
			localTransit := componentTransitLines(a, st.Component)
			localExt := st.Component >= 0 && a.Groups[st.Component].External
			effectivePop := float64(localPop)
			if localTransit > 0 {
				effectivePop = float64(a.Population)
			}
			demand := int(math.Round(math.Min(8, (effectivePop/35.0+1.5)*staffShare)))
			if localPop == 0 && localTransit == 0 {
				demand = 0 // Completely disconnected from the city -> 0 flights!
			} else if !localExt && localPop < 20 && localTransit == 0 {
				demand = minInt(demand, 1)
			}
			demand = minInt(demand, 8-immigrationFlight)
			avi.FlightsHandled += demand
			rev := float64(demand) * 26.0
			avi.AviationRevenue += rev
			totalRev += rev
		case "cargoAirport":
			if !st.Active {
				return
			}
			avi.CargoAirfields++
			avi.RunwaySlots += 6
			inbound := goods.ImportsByGateway[i] + food.ImportsByGateway[i]
			avi.AirCargoImported += inbound
			arrivalFlights := int(math.Ceil(inbound / 3))
			avi.CargoArrivalFlights += arrivalFlights
			avi.FlightsHandled += arrivalFlights
			if w.Goods > 12 {
				cap := deliverGoods(w, a, goods, i, math.Min(w.Goods-8, math.Min(12.0*staffShare, float64(6-arrivalFlights)*3)), "air export", false, -1)
				if cap > 0 {
					avi.AirCargoExported += cap
					flights := maxInt(1, int(math.Ceil(cap/3.0)))
					avi.FlightsHandled += flights
					rev := cap * 14.0
					avi.AviationRevenue += rev
					totalRev += rev
				}
			}
		case "privateJet":
			if !st.Active {
				return
			}
			avi.PrivateJetPads++
			avi.RunwaySlots += 3
			immigrationFlight := 0
			if inbound[i] > 0 {
				immigrationFlight = 1
				avi.FlightsHandled++
			}
			localPop := compPop[st.Component]
			localTransit := componentTransitLines(a, st.Component)
			connected := localPop >= 40 || localTransit > 0 || (st.Component >= 0 && a.Groups[st.Component].External && a.Population >= 60)
			hasDemand := connected && (a.Population >= 60 || (a.Tourism != nil && (a.Tourism.Landmarks > 0 || a.Tourism.Expos > 0 || a.Tourism.Concerts > 0)))
			if hasDemand {
				moves := minInt(3-immigrationFlight, maxInt(1, int(math.Round(3*staffShare))))
				avi.FlightsHandled += moves
				rev := float64(moves) * 34.0
				avi.AviationRevenue += rev
				totalRev += rev
			}
		}
	})

	mar.CargoExported = round1(mar.CargoExported)
	mar.CargoRevenue = round1(mar.CargoRevenue)
	avi.AirCargoExported = round1(avi.AirCargoExported)
	avi.AviationRevenue = round1(avi.AviationRevenue)
	return mar, avi, round1(totalRev)
}

// ==================== SPACE SECTOR & REUSABLE ROCKETS ====================

type SpaceStageSpec struct {
	Stage          int     `json:"stage"`
	Key            string  `json:"key"`
	Name           string  `json:"name"`
	AdoptionCost   float64 `json:"adoptionCost"`
	BuildCost      float64 `json:"buildCost"`
	GoodsCost      float64 `json:"goodsCost"`
	LaunchOpsCost  float64 `json:"launchOpsCost"`
	RefurbCost     float64 `json:"refurbCost"`
	RefurbMonths   int     `json:"refurbMonths"`
	MaxFlights     int     `json:"maxFlights"`
	PayloadUnits   int     `json:"payloadUnits"`
	Reliability    float64 `json:"reliability"`
	RecoveryChance float64 `json:"recoveryChance"`
	NeedsRecovery  bool    `json:"needsRecovery"`
}

var spaceStages = []SpaceStageSpec{
	{0, "none", "No launch capability", 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, false},
	{1, "expendable", "Basic expendable launch", 2500, 1400, 12, 350, 0, 0, 1, 10, 0.78, 0.0, false},
	{2, "orbital", "Reliable orbital service", 3800, 1300, 14, 320, 0, 0, 1, 16, 0.90, 0.0, false},
	{3, "recovery_demo", "Recovery demonstrations", 5200, 1450, 16, 300, 420, 2, 2, 20, 0.90, 0.65, true},
	{4, "partial_reuse", "Partial reuse", 6800, 1600, 18, 260, 280, 1, 5, 28, 0.94, 0.85, true},
	{5, "mature_reuse", "Mature reusable launch", 8500, 1800, 20, 200, 160, 1, 12, 40, 0.97, 0.95, true},
}

type SpaceVehicle struct {
	ID           int     `json:"id"`
	Stage        int     `json:"stage"`
	Name         string  `json:"name"`
	Status       string  `json:"status"` // ready, refurbishing, retired, lost
	Flights      int     `json:"flights"`
	MaxFlights   int     `json:"maxFlights"`
	RefurbMonths int     `json:"refurbMonths"`
	BuildCost    float64 `json:"buildCost"`
	TotalSpent   float64 `json:"totalSpent"`
}

type SpaceContract struct {
	ID             int     `json:"id"`
	Customer       string  `json:"customer"`
	Title          string  `json:"title"`
	PayloadUnits   int     `json:"payloadUnits"`
	Payout         float64 `json:"payout"`
	Penalty        float64 `json:"penalty"`
	MinReliability float64 `json:"minReliability"`
	DeadlineMonth  int     `json:"deadlineMonth"`
	Status         string  `json:"status"` // open, accepted, completed, failed, rival_won
	Winner         string  `json:"winner,omitempty"`
}

type SpaceState struct {
	UnlockedStage     int             `json:"unlockedStage"`
	AdoptedStage      int             `json:"adoptedStage"`
	Research          float64         `json:"research"`
	Budget            int             `json:"budget"`
	Vehicles          []SpaceVehicle  `json:"vehicles"`
	Contracts         []SpaceContract `json:"contracts"`
	LaunchesTotal     int             `json:"launchesTotal"`
	LaunchesSuccess   int             `json:"launchesSuccess"`
	LaunchesThisMonth int             `json:"launchesThisMonth,omitempty"`
	Recoveries        int             `json:"recoveries"`
	PayloadTotal      int             `json:"payloadDelivered"`
	TotalSpend        float64         `json:"totalSpend"`
	TotalRevenue      float64         `json:"totalRevenue"`
	PlayerWins        int             `json:"playerWins"`
	RivalWins         int             `json:"rivalWins"`
	NextVehicleID     int             `json:"nextVehicleId"`
	NextContractID    int             `json:"nextContractId"`
}

type SpaceAnalysis struct {
	HasCampus          bool    `json:"hasCampus"`
	HasLaunchComplex   bool    `json:"hasLaunchComplex"`
	HasRecoveryPad     bool    `json:"hasRecoveryPad"`
	ReadyVehicles      int     `json:"readyVehicles"`
	Refurbishing       int     `json:"refurbishing"`
	StageName          string  `json:"stageName"`
	NextStageName      string  `json:"nextStageName,omitempty"`
	CanAdoptNext       bool    `json:"canAdoptNext"`
	AdoptCost          float64 `json:"adoptCost,omitempty"`
	AdoptBlocker       string  `json:"adoptBlocker,omitempty"`
	BuildCost          float64 `json:"buildCost,omitempty"`
	BuildGoods         float64 `json:"buildGoods,omitempty"`
	StagePayload       int     `json:"stagePayload,omitempty"`
	StageMaxFlights    int     `json:"stageMaxFlights,omitempty"`
	StageReliability   float64 `json:"stageReliability,omitempty"`
	CostPerPayloadUnit float64 `json:"costPerPayloadUnit"`
	MarketShare        float64 `json:"marketShare"`
}

type SpaceReport struct {
	ResearchSpent      float64 `json:"researchSpent"`
	LaunchesThisMonth  int     `json:"launchesThisMonth"`
	CostPerPayloadUnit float64 `json:"costPerPayloadUnit"`
	MarketShare        float64 `json:"marketShare"`
}

func ensureSpace(w *World) *SpaceState {
	if w.Space == nil {
		w.Space = &SpaceState{
			Vehicles:       []SpaceVehicle{},
			Contracts:      []SpaceContract{},
			NextVehicleID:  1,
			NextContractID: 1,
		}
	}
	if w.Space.Vehicles == nil {
		w.Space.Vehicles = []SpaceVehicle{}
	}
	if w.Space.Contracts == nil {
		w.Space.Contracts = []SpaceContract{}
	}
	if w.Space.NextVehicleID < 1 {
		w.Space.NextVehicleID = 1
	}
	if w.Space.NextContractID < 1 {
		w.Space.NextContractID = 1
	}
	return w.Space
}

func AnalyzeSpace(w *World, a *Analysis) *SpaceAnalysis {
	sa := &SpaceAnalysis{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		b := t.Building
		if b != "spaceCampus" && b != "launchComplex" && b != "recoveryPad" {
			return
		}
		st := a.Status[i]
		if st == nil || !st.Active {
			return
		}
		switch b {
		case "spaceCampus":
			sa.HasCampus = true
		case "launchComplex":
			sa.HasLaunchComplex = true
		case "recoveryPad":
			sa.HasRecoveryPad = true
		}
	})
	if w.Space == nil {
		sa.StageName = spaceStages[0].Name
		sa.NextStageName = spaceStages[1].Name
		return sa
	}
	sp := w.Space
	curSpec := spaceStages[minInt(sp.AdoptedStage, len(spaceStages)-1)]
	sa.StageName = curSpec.Name
	sa.BuildCost = curSpec.BuildCost
	sa.BuildGoods = curSpec.GoodsCost
	sa.StagePayload = curSpec.PayloadUnits
	sa.StageMaxFlights = curSpec.MaxFlights
	sa.StageReliability = curSpec.Reliability
	if sp.UnlockedStage < len(spaceStages)-1 {
		sa.NextStageName = spaceStages[sp.UnlockedStage+1].Name
	}
	if sp.UnlockedStage > sp.AdoptedStage {
		nextSpec := spaceStages[sp.AdoptedStage+1]
		sa.AdoptCost = nextSpec.AdoptionCost
		if !sa.HasLaunchComplex {
			sa.AdoptBlocker = "Needs active Launch complex"
		} else if nextSpec.NeedsRecovery && !sa.HasRecoveryPad {
			sa.AdoptBlocker = "Needs active Recovery & refurb pad"
		} else {
			sa.CanAdoptNext = true
		}
	}
	for _, v := range sp.Vehicles {
		if v.Status == "ready" {
			sa.ReadyVehicles++
		} else if v.Status == "refurbishing" {
			sa.Refurbishing++
		}
	}
	if sp.PayloadTotal > 0 {
		sa.CostPerPayloadUnit = round1(sp.TotalSpend / float64(sp.PayloadTotal))
	}
	totalWins := sp.PlayerWins + sp.RivalWins
	if totalWins > 0 {
		sa.MarketShare = round1(float64(sp.PlayerWins) / float64(totalWins) * 100)
	}
	return sa
}

func pruneSpaceVehicles(sp *SpaceState) {
	if len(sp.Vehicles) < 180 {
		return
	}
	kept := make([]SpaceVehicle, 0, len(sp.Vehicles))
	dropped := 0
	for _, v := range sp.Vehicles {
		if (v.Status == "retired" || v.Status == "lost") && dropped < 40 {
			dropped++
			continue
		}
		kept = append(kept, v)
	}
	sp.Vehicles = kept
}

func SpaceCommand(w *World, a *Analysis, action string, value int) Result {
	sa := AnalyzeSpace(w, a)
	sp := ensureSpace(w)

	switch action {
	case "budget":
		if value < 0 || value > 1000 {
			return failure("Space R&D budget must be $0–$1,000/month.")
		}
		sp.Budget = value
		return success(fmt.Sprintf("Space R&D budget set to $%d/month.", value))

	case "adopt":
		if sp.AdoptedStage >= sp.UnlockedStage {
			return failure("No newly researched space stage waiting for adoption. Fund Space R&D first.")
		}
		nextStage := sp.AdoptedStage + 1
		spec := spaceStages[nextStage]
		if !sa.HasLaunchComplex {
			return failure("Build and connect an active Launch complex before adopting launch hardware.")
		}
		if spec.NeedsRecovery && !sa.HasRecoveryPad {
			return failure("Build and connect an active Recovery & refurb pad before adopting reusable rockets.")
		}
		if w.Money < spec.AdoptionCost {
			return failure(fmt.Sprintf("Adoption upgrade costs $%.0f. Insufficient funds.", spec.AdoptionCost))
		}
		w.Money -= spec.AdoptionCost
		sp.TotalSpend += spec.AdoptionCost
		sp.AdoptedStage = nextStage
		w.Message = fmt.Sprintf("Adopted %s! Launch facilities upgraded.", spec.Name)
		return success(w.Message)

	case "build_vehicle":
		if sp.AdoptedStage == 0 {
			return failure("Research and adopt Basic expendable launch first.")
		}
		if !sa.HasLaunchComplex {
			return failure("An active Launch complex with utilities and road access is required.")
		}
		pruneSpaceVehicles(sp)
		if len(sp.Vehicles) >= 200 {
			return failure("Vehicle hangar full (200 rockets). Launch existing rockets first.")
		}
		spec := spaceStages[sp.AdoptedStage]
		if w.Money < spec.BuildCost {
			return failure(fmt.Sprintf("Building a %s vehicle costs $%.0f.", spec.Name, spec.BuildCost))
		}
		if w.Goods < spec.GoodsCost {
			return failure(fmt.Sprintf("Requires %.0f manufactured goods in city stock.", spec.GoodsCost))
		}
		w.Money -= spec.BuildCost
		consumeGoods(w, spec.GoodsCost)
		sp.TotalSpend += spec.BuildCost
		v := SpaceVehicle{
			ID:         sp.NextVehicleID,
			Stage:      spec.Stage,
			Name:       fmt.Sprintf("%s #%d", spec.Name, sp.NextVehicleID),
			Status:     "ready",
			MaxFlights: spec.MaxFlights,
			BuildCost:  spec.BuildCost,
			TotalSpent: spec.BuildCost,
		}
		sp.NextVehicleID++
		sp.Vehicles = append(sp.Vehicles, v)
		w.Message = fmt.Sprintf("Manufactured %s (max %d flights, %d payload units).", v.Name, v.MaxFlights, spec.PayloadUnits)
		return success(w.Message)

	case "accept_contract":
		for idx := range sp.Contracts {
			c := &sp.Contracts[idx]
			if c.ID == value {
				if c.Status != "open" {
					return failure("Contract is no longer open.")
				}
				c.Status = "accepted"
				note := ""
				if sp.AdoptedStage == 0 || spaceStages[sp.AdoptedStage].PayloadUnits < c.PayloadUnits || spaceStages[sp.AdoptedStage].Reliability < c.MinReliability {
					note = " Note: upgrade launch stage before launching to meet payload/reliability."
				}
				return success(fmt.Sprintf("Accepted contract #%d: %s (due month %d).%s", c.ID, c.Title, c.DeadlineMonth, note))
			}
		}
		return failure("Choose an open space contract.")

	case "cancel_contract":
		for idx := range sp.Contracts {
			c := &sp.Contracts[idx]
			if c.ID == value {
				if c.Status != "accepted" {
					return failure("Only an accepted contract can be withdrawn.")
				}
				if w.Month < c.DeadlineMonth-2 {
					c.Status = "open"
				} else {
					c.Status = "cancelled"
				}
				return success(fmt.Sprintf("Withdrew from contract #%d: %s.", c.ID, c.Title))
			}
		}
		return failure("Choose an accepted space contract.")

	case "launch":
		if !sa.HasLaunchComplex {
			return failure("Launch complex is inactive or disconnected.")
		}
		// Limit launch cadence per launch complex per month (2 launches per active complex per month).
		activePads := 0
		w.ForEachActiveTile(func(i int, t *Tile) {
			if t.Building == "launchComplex" && a.Status[i] != nil && a.Status[i].Active {
				activePads++
			}
		})
		if sp.LaunchesThisMonth >= activePads*2 {
			return failure(fmt.Sprintf("Launch pad monthly cadence reached (%d/%d). Advance a month or build another Launch complex.", sp.LaunchesThisMonth, activePads*2))
		}
		var contract *SpaceContract
		for idx := range sp.Contracts {
			if sp.Contracts[idx].ID == value && sp.Contracts[idx].Status == "accepted" {
				contract = &sp.Contracts[idx]
				break
			}
		}
		if contract == nil {
			for idx := range sp.Contracts {
				if sp.Contracts[idx].Status == "accepted" {
					contract = &sp.Contracts[idx]
					break
				}
			}
		}
		if contract == nil {
			return failure("Accept an open space contract before launching.")
		}
		bestIdx := -1
		hasPayloadVehicle := false
		for idx, v := range sp.Vehicles {
			if v.Status != "ready" {
				continue
			}
			spec := spaceStages[v.Stage]
			if spec.PayloadUnits < contract.PayloadUnits {
				continue
			}
			hasPayloadVehicle = true
			if spec.Reliability < contract.MinReliability {
				continue
			}
			if bestIdx < 0 || v.Stage > sp.Vehicles[bestIdx].Stage {
				bestIdx = idx
			}
		}
		if bestIdx < 0 {
			if hasPayloadVehicle {
				return failure(fmt.Sprintf("Ready rockets do not meet this contract's %.0f%% minimum reliability. Research & adopt a higher stage.", contract.MinReliability*100))
			}
			return failure("No ready rocket with sufficient payload capacity. Build or upgrade vehicles first.")
		}
		v := &sp.Vehicles[bestIdx]
		spec := spaceStages[v.Stage]
		if w.Money < spec.LaunchOpsCost {
			return failure(fmt.Sprintf("Launch operations cost $%.0f. Insufficient funds.", spec.LaunchOpsCost))
		}
		w.Money -= spec.LaunchOpsCost
		sp.TotalSpend += spec.LaunchOpsCost
		v.TotalSpent += spec.LaunchOpsCost
		v.Flights++
		sp.LaunchesTotal++
		sp.LaunchesThisMonth++

		roll := float64(((w.Month+1)*37+sp.LaunchesTotal*17+v.ID*13)%100) / 100.0
		succeeded := roll < spec.Reliability

		if succeeded {
			sp.LaunchesSuccess++
			sp.PayloadTotal += contract.PayloadUnits
			sp.PlayerWins++
			w.Money += contract.Payout
			sp.TotalRevenue += contract.Payout
			contract.Status = "completed"
			contract.Winner = "Your city"
		} else {
			w.Money -= contract.Penalty
			sp.TotalSpend += contract.Penalty
			contract.Status = "failed"
		}

		recoveryMsg := "booster expended"
		if spec.MaxFlights > 1 && sa.HasRecoveryPad && succeeded {
			recRoll := float64(((w.Month+3)*29+sp.LaunchesTotal*23+v.Flights*11)%100) / 100.0
			if recRoll < spec.RecoveryChance {
				sp.Recoveries++
				if v.Flights >= v.MaxFlights {
					v.Status = "retired"
					recoveryMsg = "recovered and retired after full service life"
				} else {
					v.Status = "refurbishing"
					v.RefurbMonths = maxInt(1, spec.RefurbMonths)
					w.Money -= spec.RefurbCost
					sp.TotalSpend += spec.RefurbCost
					v.TotalSpent += spec.RefurbCost
					recoveryMsg = fmt.Sprintf("booster recovered! Refurbishing (%d mo, $%.0f)", v.RefurbMonths, spec.RefurbCost)
				}
			} else {
				v.Status = "lost"
				recoveryMsg = "recovery failed — booster lost"
			}
		} else if !succeeded {
			v.Status = "lost"
			recoveryMsg = "launch anomaly — vehicle lost"
		} else {
			v.Status = "retired"
		}

		if succeeded {
			w.Message = fmt.Sprintf("Launch SUCCESS (%s): delivered %d payload for $%.0f (%s).", v.Name, contract.PayloadUnits, contract.Payout, recoveryMsg)
		} else {
			w.Message = fmt.Sprintf("Launch FAILED (%s): penalty $%.0f (%s).", v.Name, contract.Penalty, recoveryMsg)
		}
		return success(w.Message)
	}
	return failure("Unknown space command action.")
}

func StepSpace(w *World, a *Analysis, civic *CivicReport, availableFunds float64) (*SpaceReport, float64) {
	sa := a.Space
	if sa == nil {
		sa = AnalyzeSpace(w, a)
	}
	if !sa.HasCampus && !sa.HasLaunchComplex && !sa.HasRecoveryPad && w.Space == nil {
		return nil, 0
	}
	sp := ensureSpace(w)
	rep := &SpaceReport{LaunchesThisMonth: sp.LaunchesThisMonth}
	sp.LaunchesThisMonth = 0

	for idx := range sp.Vehicles {
		v := &sp.Vehicles[idx]
		if v.Status == "refurbishing" {
			v.RefurbMonths--
			if v.RefurbMonths <= 0 {
				v.RefurbMonths = 0
				v.Status = "ready"
			}
		}
	}

	// Space R&D scales meaningfully with workforce education (0.25..1.0) and respects post-upkeep available funds.
	eduFactor := 0.25
	if civic != nil {
		eduFactor = 0.25 + 0.75*(civic.MeanEducation/100.0)
	}
	researchSpent := 0.0
	if sa.HasCampus && sp.Budget > 0 && sp.UnlockedStage < len(spaceStages)-1 {
		spend := math.Min(float64(sp.Budget), math.Max(0, availableFunds))
		if spend > 0 {
			researchSpent = spend
			sp.TotalSpend += spend
			difficulty := float64(sp.UnlockedStage+1) * 18.0
			gain := (spend / difficulty) * eduFactor
			sp.Research = math.Min(100, sp.Research+gain)
			if sp.Research >= 100 {
				sp.Research = 0
				sp.UnlockedStage++
				w.Message = fmt.Sprintf("Space blueprint unlocked: %s! Upgrade facilities to adopt.", spaceStages[sp.UnlockedStage].Name)
			}
		}
	}

	nextMonth := w.Month + 1
	openCount := 0
	penaltyExpense := 0.0
	for idx := range sp.Contracts {
		c := &sp.Contracts[idx]
		if c.Status == "open" && nextMonth > c.DeadlineMonth-2 {
			c.Status = "rival_won"
			if c.ID%2 == 0 {
				c.Winner = "Harbor Orbital"
			} else {
				c.Winner = "Highland Launch"
			}
			sp.RivalWins++
		} else if c.Status == "accepted" && nextMonth > c.DeadlineMonth {
			c.Status = "failed"
			penaltyExpense += c.Penalty
			sp.TotalSpend += c.Penalty
		}
		if c.Status == "open" {
			openCount++
		}
	}

	if (sa.HasCampus || sa.HasLaunchComplex) && openCount < 3 {
		templates := []struct {
			customer string
			title    string
			payload  int
			payout   float64
			penalty  float64
			minRel   float64
		}{
			{"Harbor Telecom", "Regional Comms Satellite", 10, 2400, 300, 0.75},
			{"Western Weather Bureau", "Earth Observation Probe", 14, 3100, 400, 0.80},
			{"Highland University", "Orbital Microgravity Lab", 20, 4200, 500, 0.85},
			{"Continental Grid", "Navigation Constellation", 28, 5600, 650, 0.90},
			{"Deep Space Consortium", "Heavy Orbital Cargo", 38, 7600, 800, 0.94},
		}
		for openCount < 3 {
			idx := (sp.NextContractID + w.Month) % len(templates)
			maxTier := minInt(len(templates)-1, maxInt(1, sp.UnlockedStage+1))
			tpl := templates[idx%(maxTier+1)]
			sp.Contracts = append(sp.Contracts, SpaceContract{
				ID:             sp.NextContractID,
				Customer:       tpl.customer,
				Title:          tpl.title,
				PayloadUnits:   tpl.payload,
				Payout:         tpl.payout,
				Penalty:        tpl.penalty,
				MinReliability: tpl.minRel,
				DeadlineMonth:  nextMonth + 8,
				Status:         "open",
			})
			sp.NextContractID++
			openCount++
		}
		if len(sp.Contracts) > 24 {
			sp.Contracts = sp.Contracts[len(sp.Contracts)-24:]
		}
	}

	rep.ResearchSpent = researchSpent
	if sp.PayloadTotal > 0 {
		rep.CostPerPayloadUnit = round1(sp.TotalSpend / float64(sp.PayloadTotal))
	}
	totalWins := sp.PlayerWins + sp.RivalWins
	if totalWins > 0 {
		rep.MarketShare = round1(float64(sp.PlayerWins) / float64(totalWins) * 100)
	}
	return rep, researchSpent + penaltyExpense
}

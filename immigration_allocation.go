package main

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
)

// A cohort is booked for a home, but is not part of the city population until
// processing and its complete inland road journey have both been reserved.
type ImmigrationCohort struct {
	Gateway int    `json:"gateway"`
	Kind    string `json:"kind"`
	Home    int    `json:"home"`
	Created int    `json:"created"`
	Outside int    `json:"outside"`
	Waiting int    `json:"waiting"`
}
type ImmigrationState struct {
	Queue []ImmigrationCohort `json:"queue"`
}
type ImmigrationHome struct {
	Service   string `json:"service,omitempty"`
	Requested int    `json:"requested"`
	Settled   int    `json:"settled"`
	Waiting   int    `json:"waiting"`
	Reason    string `json:"reason"`
}
type ImmigrationGateway struct {
	Anchor             int    `json:"anchor"`
	Kind               string `json:"kind"`
	Eligible           bool   `json:"eligible"`
	ArrivalCapacity    int    `json:"arrivalCapacity"`
	ProcessingCapacity int    `json:"processingCapacity"`
	Boarded            int    `json:"boarded"`
	Settled            int    `json:"settled"`
	Waiting            int    `json:"waiting"`
	Reason             string `json:"reason"`
}
type ImmigrationJourney struct {
	Stops     []int    `json:"stops,omitempty"`
	Mode      string   `json:"mode,omitempty"`
	Lines     []string `json:"lines,omitempty"`
	Boardings []string `json:"boardings,omitempty"`
	Gateway   int      `json:"gateway"`
	Home      int      `json:"home"`
	People    int      `json:"people"`
	Cars      float64  `json:"cars"`
	Path      []int    `json:"path"`
	Minutes   float64  `json:"minutes"`
}
type ImmigrationReport struct {
	TransitSettled   int                      `json:"transitSettled,omitempty"`
	TransitBoardings map[string]int           `json:"transitBoardings,omitempty"`
	TransitFares     float64                  `json:"transitFares,omitempty"`
	Before           int                      `json:"before"`
	BeforeOutside    int                      `json:"beforeOutside"`
	BeforeWaiting    int                      `json:"beforeWaiting"`
	Booked           int                      `json:"booked"`
	Boarded          int                      `json:"boarded"`
	Settled          int                      `json:"settled"`
	Cancelled        int                      `json:"cancelled"`
	CancelledOutside int                      `json:"cancelledOutside"`
	CancelledWaiting int                      `json:"cancelledWaiting"`
	After            int                      `json:"after"`
	Outside          int                      `json:"outside"`
	Waiting          int                      `json:"waiting"`
	Cancellations    map[string]int           `json:"cancellations"`
	Homes            map[int]*ImmigrationHome `json:"homes"`
	Gateways         []ImmigrationGateway     `json:"gateways"`
	Journeys         []ImmigrationJourney     `json:"journeys"`
	RoadPasses       map[int]float64          `json:"roadPasses"`
}

func passengerSchedule(kind string, month int) (int, int) {
	switch kind {
	case "roadCheckpoint":
		return 32, 32
	case "airport":
		return 24, 16
	case "privateJet":
		return 4, 4
	case "ferryTerminal":
		return 8, 8
	case "passengerPort":
		if month%2 == 0 {
			return 32, 16
		}
		return 0, 16
	}
	return 0, 0
}
func immigrationHome(r *ImmigrationReport, i int) *ImmigrationHome {
	h := r.Homes[i]
	if h == nil {
		h = &ImmigrationHome{}
		r.Homes[i] = h
	}
	return h
}
func AllocateImmigration(w *World, a *Analysis, wanted map[int]int, movement *MigrationReport, workerDemand ...*TransportReport) *ImmigrationReport {
	return allocateImmigration(w, a, wanted, movement, nil, workerDemand...)
}
func allocateImmigration(w *World, a *Analysis, wanted map[int]int, movement *MigrationReport, food *monthlyFoodPlan, workerDemand ...*TransportReport) *ImmigrationReport {
	if w.Immigration == nil {
		w.Immigration = &ImmigrationState{Queue: []ImmigrationCohort{}}
	}
	r := &ImmigrationReport{TransitBoardings: map[string]int{}, Cancellations: map[string]int{}, Homes: map[int]*ImmigrationHome{}, Gateways: []ImmigrationGateway{}, Journeys: []ImmigrationJourney{}, RoadPasses: map[int]float64{}}
	gateways := DiscoverPassengerGateways(w, a)
	byAnchor := map[int]int{}
	for _, g := range gateways {
		seats, processing := passengerSchedule(g.Kind, w.Month+1)
		if !g.Eligible {
			seats, processing = 0, 0
		}
		byAnchor[g.Anchor] = len(r.Gateways)
		r.Gateways = append(r.Gateways, ImmigrationGateway{Anchor: g.Anchor, Kind: g.Kind, Eligible: g.Eligible, ArrivalCapacity: seats, ProcessingCapacity: processing, Reason: g.Reason})
	}
	pending := map[int]int{}
	queue := []ImmigrationCohort{}
	for _, q := range w.Immigration.Queue {
		n := q.Outside + q.Waiting
		r.Before += n
		r.BeforeOutside += q.Outside
		r.BeforeWaiting += q.Waiting
		reason := ""
		k, exists := byAnchor[q.Gateway]
		if !exists || r.Gateways[k].Kind != q.Kind {
			reason = "Gateway removed"
		} else if w.TileAt(q.Home).Building != "home" {
			reason = "Home removed"
		} else if w.TileAt(q.Home).Pop >= HomeCapacity(w, a, q.Home) {
			reason = "Home full"
		}
		if reason != "" {
			r.Cancelled += n
			r.CancelledOutside += q.Outside
			r.CancelledWaiting += q.Waiting
			r.Cancellations[reason] += n
			continue
		}
		queue = append(queue, q)
		pending[q.Home] += n
	}
	if len(wanted) == 0 && len(queue) == 0 {
		w.Immigration.Queue = queue
		return r
	}
	router := newGoodsRouter(w)
	router.car = true
	router.ensureLabels(a)
	for _, g := range gateways {
		if g.Kind == "roadCheckpoint" {
			router.frontages[g.Anchor] = g.Cells
		}
	}
	transit := newImmigrationTransit(w, a, workerDemand)
	homes := make([]int, 0, len(wanted))
	for i := range wanted {
		homes = append(homes, i)
	}
	sort.Ints(homes)
	// When multiple homes/cohorts query the same gateway, precompute one road
	// shortest-path tree per eligible gateway in parallel over the compact road graph.
	useGatewayTrees := len(homes)+len(queue) >= 4
	var gwTrees []*gatewayTree
	if useGatewayTrees {
		gwTrees = make([]*gatewayTree, len(gateways))
		eligibleIdx := make([]int, 0, len(gateways))
		gwStarts := make([][]int, len(gateways))
		for k, g := range gateways {
			if g.Eligible {
				gwStarts[k] = router.frontage(g.Anchor)
				if len(gwStarts[k]) > 0 {
					eligibleIdx = append(eligibleIdx, k)
				}
			}
		}
		if len(eligibleIdx) > 0 {
			graph := router.compactGraph()
			workers := minInt(len(eligibleIdx), runtime.GOMAXPROCS(0))
			if workers <= 1 || graph.nodeCount < 256 {
				h := make(routeHeap, 0, minInt(graph.nodeCount, 1024))
				for _, k := range eligibleIdx {
					gwTrees[k] = graph.treeFromWithHeap(gwStarts[k], &h)
				}
			} else {
				var next uint32
				var wg sync.WaitGroup
				wg.Add(workers)
				for wi := 0; wi < workers; wi++ {
					go func() {
						defer wg.Done()
						h := make(routeHeap, 0, minInt(graph.nodeCount, 1024))
						for {
							idx := int(atomic.AddUint32(&next, 1) - 1)
							if idx >= len(eligibleIdx) {
								return
							}
							k := eligibleIdx[idx]
							gwTrees[k] = graph.treeFromWithHeap(gwStarts[k], &h)
						}
					}()
				}
				wg.Wait()
			}
		}
	}
	for _, i := range homes {
		h := immigrationHome(r, i)
		h.Requested = wanted[i]
		n := maxInt(0, wanted[i]-pending[i])
		if n == 0 {
			continue
		}
		best := -1
		bestCost := math.Inf(1)
		ends := router.frontage(i)
		for k, g := range gateways {
			if !g.Eligible {
				continue
			}
			var found bool
			var cost float64
			if useGatewayTrees {
				var end int
				end, cost = gwTrees[k].bestEnd(ends)
				found = end >= 0
			} else {
				var path []int
				path, cost = router.path(g.Anchor, i)
				found = len(path) > 0
			}
			if !found {
				if route, ok := transit.route(g, i); ok {
					found, cost = len(route.path) > 0, route.minutes
				}
			}
			if found && cost < bestCost {
				best = k
				bestCost = cost
			}
		}
		if best < 0 {
			h.Reason = "No available passenger gateway with an inland road or transit route"
			if reason, service := transit.suspendedCause(gateways, i); reason != "" {
				h.Reason = reason
				h.Service = service
			}
			continue
		}
		if len(queue) >= w.CellCount() {
			h.Reason = "Arrival booking queue full"
			continue
		}
		g := gateways[best]
		queue = append(queue, ImmigrationCohort{Gateway: g.Anchor, Kind: g.Kind, Home: i, Created: w.Month + 1, Outside: n})
		pending[i] += n
		r.Booked += n
	}
	remaining := map[int]int{}
	for _, i := range homes {
		remaining[i] = wanted[i]
	}
	population := Population(w)
	kept := []ImmigrationCohort{}
	for _, q := range queue {
		g := &r.Gateways[byAnchor[q.Gateway]]
		h := immigrationHome(r, q.Home)
		board := minInt(q.Outside, maxInt(0, g.ArrivalCapacity-g.Boarded))
		q.Outside -= board
		q.Waiting += board
		g.Boarded += board
		r.Boarded += board
		n := minInt(q.Waiting, minInt(remaining[q.Home], maxInt(0, g.ProcessingCapacity-g.Settled)))
		h.Reason = ""
		h.Service = ""
		var stops []int
		var path []int
		minutes := 0.0
		mode := "car"
		var lines, boardings []string
		var carCells []int
		cars := 0.0
		switch {
		case !g.Eligible:
			h.Reason = g.Reason
			n = 0
		case remaining[q.Home] <= 0:
			h.Reason = "Home waiting for housing, jobs, food or services"
			n = 0
		case q.Waiting == 0:
			h.Reason = "Waiting for scheduled passenger arrival"
		case n == 0:
			h.Reason = "Immigration processing capacity exhausted"
		}
		if n > 0 {
			n = minInt(n, maxInt(0, int(math.Floor(w.Food/.12+1e-9))-population))
			if n == 0 {
				h.Reason = "Food reserve exhausted"
			}
			if useGatewayTrees {
				path, minutes = gwTrees[byAnchor[q.Gateway]].pathTo(router.frontage(q.Home))
			} else {
				path, minutes = router.path(q.Gateway, q.Home)
			}
			carPeople := immigrationRoadAllowance(w, path, r.RoadPasses, n)
			if carPeople > 0 {
				n = carPeople
				carCells = path
				cars = math.Ceil(float64(n) / 2)
			} else {
				physical := gateways[byAnchor[q.Gateway]]
				if route, ok := transit.route(physical, q.Home); ok {
					n = transit.available(route, n, r.TransitBoardings)
					if n == 0 && h.Reason == "" {
						h.Reason = "Onward transit seats exhausted after existing commuters; increase fleet or restore a road route"
					}
					path, minutes, lines, boardings = route.path, route.minutes, route.lines, route.boardings
					mode = "transit"
					stops = route.stops
					if q.Kind == "roadCheckpoint" {
						carCells = []int{path[0]}
						n = immigrationRoadAllowance(w, carCells, r.RoadPasses, n)
						if n == 0 && h.Reason == "" {
							h.Reason = "Road border entry capacity exhausted"
						}
						cars = math.Ceil(float64(n) / 2)
					}
				} else {
					n = 0
					if h.Reason == "" {
						h.Reason = "Inland road capacity exhausted or route unavailable; no operating transit alternative"
						if reason, service := transit.suspendedCause([]PassengerGateway{physical}, q.Home); reason != "" {
							h.Reason = reason
							h.Service = service
						}
					}
				}
			}
			if n > 0 && food != nil {
				requested := n
				n = food.admit(q.Home, n)
				if n < requested {
					h.Reason = "Reachable food reserved for existing residents; remaining arrivals need more local supply"
				}
				if len(carCells) > 0 {
					cars = math.Ceil(float64(n) / 2)
				} else {
					cars = 0
				}
			}
			if n == 0 {
				if h.Reason == "" {
					h.Reason = "Inland road/transit capacity or food reserve exhausted"
				}
			} else {
				for _, cell := range carCells {
					r.RoadPasses[cell] += cars
				}
				if mode == "transit" {
					r.TransitSettled += n
					for _, id := range boardings {
						r.TransitBoardings[id] += n
						r.TransitFares += float64(n * transit.fares[id])
					}
				}
				w.MutTile(q.Home).Pop += n
				population += n
				RecordArrival(movement, q.Home, n)
				q.Waiting -= n
				g.Settled += n
				r.Settled += n
				h.Settled += n
				remaining[q.Home] -= n
				if len(r.Journeys) < 120 && len(path) <= 2048 {
					r.Journeys = append(r.Journeys, ImmigrationJourney{Gateway: q.Gateway, Home: q.Home, People: n, Cars: cars, Path: path, Minutes: minutes, Mode: mode, Lines: lines, Boardings: boardings, Stops: stops})
				}
			}
		}
		if q.Outside+q.Waiting > 0 {
			if h.Reason == "" {
				h.Reason = "Waiting for remaining processing or inland road capacity"
			}
			kept = append(kept, q)
			h.Waiting += q.Outside + q.Waiting
			g.Waiting += q.Outside + q.Waiting
			r.Outside += q.Outside
			r.Waiting += q.Waiting
		}
	}
	w.Immigration.Queue = kept
	r.After = r.Outside + r.Waiting
	return r
}
func validateImmigration(w *World) error {
	bad := fmt.Errorf("invalid immigration ledger")
	total, outside, waiting := 0, 0, 0
	pendingHomes := map[int]int{}
	if w.Immigration != nil {
		if len(w.Immigration.Queue) > w.CellCount() {
			return bad
		}
		for _, q := range w.Immigration.Queue {
			_, processing := passengerSchedule(q.Kind, 2)
			if !w.validTile(q.Gateway) || !w.validTile(q.Home) || processing == 0 || q.Created < 1 || q.Created > w.Month || q.Outside < 0 || q.Waiting < 0 || q.Outside+q.Waiting < 1 || q.Outside+q.Waiting > 4 {
				return bad
			}
			pendingHomes[q.Home] += q.Outside + q.Waiting
			if pendingHomes[q.Home] > 4 {
				return bad
			}
			total += q.Outside + q.Waiting
			outside += q.Outside
			waiting += q.Waiting
		}
	}
	r := w.Last.Immigration
	if r == nil {
		if total > 0 {
			return bad
		}
		return nil
	}
	for _, n := range []int{r.Before, r.BeforeOutside, r.BeforeWaiting, r.Booked, r.Boarded, r.Settled, r.Cancelled, r.CancelledOutside, r.CancelledWaiting, r.After, r.Outside, r.Waiting} {
		if n < 0 || n > w.CellCount()*4 {
			return bad
		}
	}
	if r.Before != r.BeforeOutside+r.BeforeWaiting || r.After != r.Outside+r.Waiting || r.Before+r.Booked != r.Settled+r.Cancelled+r.After || r.Cancelled != r.CancelledOutside+r.CancelledWaiting || r.BeforeOutside+r.Booked != r.Boarded+r.CancelledOutside+r.Outside || r.BeforeWaiting+r.Boarded != r.Settled+r.CancelledWaiting+r.Waiting || r.After != total || r.Outside != outside || r.Waiting != waiting || w.Last.Migration == nil || r.Settled != w.Last.Migration.Arrived {
		return bad
	}
	if len(r.Journeys) > 120 || len(r.Gateways) > w.CellCount() || len(r.Homes) > w.CellCount() || len(r.RoadPasses) > w.CellCount() || r.Homes == nil || r.Cancellations == nil {
		return bad
	}
	cancelled := 0
	for reason, n := range r.Cancellations {
		if (reason != "Gateway removed" && reason != "Home removed" && reason != "Home full") || n < 0 {
			return bad
		}
		cancelled += n
	}
	if cancelled != r.Cancelled {
		return bad
	}
	settled, queued := 0, 0
	for i, h := range r.Homes {
		if !w.validTile(i) || h == nil || h.Requested < 0 || h.Requested > 4 || h.Settled < 0 || h.Settled > h.Requested || h.Waiting < 0 || h.Waiting > 4 || len(h.Reason) > 200 || (h.Service != "" && !linePattern.MatchString(h.Service)) {
			return bad
		}
		settled += h.Settled
		queued += h.Waiting
	}
	if settled != r.Settled || queued != r.After {
		return bad
	}
	gs, gb, gw := 0, 0, 0
	seenGateways := map[int]bool{}
	for _, g := range r.Gateways {
		seats, p := passengerSchedule(g.Kind, w.Month)
		if !w.validTile(g.Anchor) || seenGateways[g.Anchor] || p == 0 || g.ArrivalCapacity < 0 || g.ArrivalCapacity > seats || g.ProcessingCapacity < 0 || g.ProcessingCapacity > p || g.Boarded < 0 || g.Settled < 0 || g.Waiting < 0 || g.Waiting > w.CellCount()*4 || g.Boarded > g.ArrivalCapacity || g.Settled > g.ProcessingCapacity || len(g.Reason) > 200 {
			return bad
		}
		seenGateways[g.Anchor] = true
		gs += g.Settled
		gb += g.Boarded
		gw += g.Waiting
	}
	if gs != r.Settled || gb != r.Boarded || gw != r.After {
		return bad
	}
	if r.TransitSettled < 0 || r.TransitSettled > r.Settled || !finite(r.TransitFares) || r.TransitFares < 0 || len(r.TransitBoardings) > w.CellCount() {
		return bad
	}
	actualSeats := map[string]int{}
	if w.Last.Transport != nil {
		for _, line := range w.Last.Transport.Lines {
			if line.ImmigrationPassengers > 0 {
				actualSeats[line.ID] = line.ImmigrationPassengers
			}
		}
	}
	if len(actualSeats) != len(r.TransitBoardings) {
		return bad
	}
	totalBoardings := 0
	for id, n := range r.TransitBoardings {
		if !linePattern.MatchString(id) || n < 1 || n > w.CellCount()*4 || actualSeats[id] != n {
			return bad
		}
		totalBoardings += n
	}
	if totalBoardings < r.TransitSettled || (r.TransitSettled == 0 && totalBoardings > 0) || r.TransitFares > float64(totalBoardings)*10 {
		return bad
	}
	sample := 0
	sampleTransit := 0
	sampleBoardings := map[string]int{}
	for _, j := range r.Journeys {
		if !w.validTile(j.Gateway) || !w.validTile(j.Home) || j.People < 1 || j.People > 4 || (j.Mode != "transit" && j.Cars != math.Ceil(float64(j.People)/2)) || (j.Mode == "transit" && j.Cars != 0 && j.Cars != math.Ceil(float64(j.People)/2)) || (j.Mode != "" && j.Mode != "car" && j.Mode != "transit") || !finite(j.Minutes) || j.Minutes < 0 || len(j.Path) == 0 || len(j.Path) > 2048 {
			return bad
		}
		if j.Mode == "transit" {
			if len(j.Lines) == 0 || len(j.Boardings) == 0 || len(j.Lines) > w.CellCount() || len(j.Boardings) > w.CellCount() {
				return bad
			}
			sampleTransit += j.People
			for _, id := range j.Boardings {
				if !linePattern.MatchString(id) {
					return bad
				}
				sampleBoardings[id] += j.People
			}

		} else if len(j.Lines) > 0 || len(j.Boardings) > 0 {
			return bad
		}
		if len(j.Stops) > 2048 {
			return bad
		}
		for _, stop := range j.Stops {
			if !w.validTile(stop) {
				return bad
			}
		}
		for _, i := range j.Path {
			if !w.validTile(i) {
				return bad
			}
		}
		sample += j.People
	}
	for id, n := range sampleBoardings {
		if n > r.TransitBoardings[id] {
			return bad
		}
	}
	if sample > r.Settled || sampleTransit > r.TransitSettled {
		return bad
	}
	if (r.Settled == 0 && len(r.RoadPasses) > 0) || (r.Settled > r.TransitSettled && len(r.RoadPasses) == 0) || w.Last.Transport == nil || len(w.Last.Transport.ImmigrationPasses) != len(r.RoadPasses) {
		return bad
	}
	for i, n := range r.RoadPasses {
		if !w.validTile(i) || !finite(n) || n <= 0 || w.Last.Transport.ImmigrationPasses[i] != n || w.Last.Traffic == nil || w.Last.Traffic.Cells[i].Arrived.Cars+1e-7 < n || w.Last.Traffic.Cells[i].Served.Cars+1e-7 < n {
			return bad
		}
	}
	return nil
}

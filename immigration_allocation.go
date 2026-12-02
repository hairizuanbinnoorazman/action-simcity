package main

import (
	"fmt"
	"math"
	"sort"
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
	Gateway int     `json:"gateway"`
	Home    int     `json:"home"`
	People  int     `json:"people"`
	Cars    float64 `json:"cars"`
	Path    []int   `json:"path"`
	Minutes float64 `json:"minutes"`
}
type ImmigrationReport struct {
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
func AllocateImmigration(w *World, a *Analysis, wanted map[int]int, movement *MigrationReport) *ImmigrationReport {
	if w.Immigration == nil {
		w.Immigration = &ImmigrationState{Queue: []ImmigrationCohort{}}
	}
	r := &ImmigrationReport{Cancellations: map[string]int{}, Homes: map[int]*ImmigrationHome{}, Gateways: []ImmigrationGateway{}, Journeys: []ImmigrationJourney{}, RoadPasses: map[int]float64{}}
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
		} else if w.Tiles[q.Home].Building != "home" {
			reason = "Home removed"
		} else if w.Tiles[q.Home].Pop >= HomeCapacity(w, a, q.Home) {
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
	router := newGoodsRouter(w)
	router.car = true
	for _, g := range gateways {
		if g.Kind == "roadCheckpoint" {
			router.frontages[g.Anchor] = g.Cells
		}
	}
	homes := make([]int, 0, len(wanted))
	for i := range wanted {
		homes = append(homes, i)
	}
	sort.Ints(homes)
	for _, i := range homes {
		h := immigrationHome(r, i)
		h.Requested = wanted[i]
		n := maxInt(0, wanted[i]-pending[i])
		if n == 0 {
			continue
		}
		best := -1
		bestCost := math.Inf(1)
		for k, g := range gateways {
			if !g.Eligible {
				continue
			}
			path, cost := router.path(g.Anchor, i)
			if len(path) > 0 && cost < bestCost {
				best = k
				bestCost = cost
			}
		}
		if best < 0 {
			h.Reason = "No available passenger gateway with an inland road route"
			continue
		}
		if len(queue) >= Count {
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
		var path []int
		minutes := 0.0
		if n > 0 {
			path, minutes = router.path(q.Gateway, q.Home)
		}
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
		case len(path) == 0:
			h.Reason = "Inland road route unavailable"
			n = 0
		}
		if n > 0 {
			// Two people per arriving car, one way. Reserve every road cell, beyond
			// the display sample limit. Existing backlog leaves no admission capacity.
			carsAvailable := math.Inf(1)
			for _, cell := range path {
				capacity, reserved := roadTrafficCapacity(w.Tiles[cell])
				backlog := 0.0
				if w.Traffic != nil {
					load := w.Traffic.Queues[cell].Load
					backlog = load.Cars + 3*load.Freight + math.Max(0, 2*load.Public-reserved)
				}
				carsAvailable = math.Min(carsAvailable, math.Floor(math.Max(0, capacity-backlog-r.RoadPasses[cell])+1e-9))
			}
			n = minInt(n, int(carsAvailable)*2)
			n = minInt(n, maxInt(0, int(math.Floor(w.Food/.12+1e-9))-population))
			if n == 0 {
				h.Reason = "Inland road capacity or food reserve exhausted"
			} else {
				cars := math.Ceil(float64(n) / 2)
				for _, cell := range path {
					r.RoadPasses[cell] += cars
				}
				w.Tiles[q.Home].Pop += n
				population += n
				RecordArrival(movement, q.Home, n)
				q.Waiting -= n
				g.Settled += n
				r.Settled += n
				h.Settled += n
				remaining[q.Home] -= n
				if len(r.Journeys) < 120 && len(path) <= 2048 {
					r.Journeys = append(r.Journeys, ImmigrationJourney{q.Gateway, q.Home, n, cars, path, minutes})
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
		if len(w.Immigration.Queue) > Count {
			return bad
		}
		for _, q := range w.Immigration.Queue {
			_, processing := passengerSchedule(q.Kind, 2)
			if !validTile(q.Gateway) || !validTile(q.Home) || processing == 0 || q.Created < 1 || q.Created > w.Month || q.Outside < 0 || q.Waiting < 0 || q.Outside+q.Waiting < 1 || q.Outside+q.Waiting > 4 {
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
		if n < 0 || n > Count*4 {
			return bad
		}
	}
	if r.Before != r.BeforeOutside+r.BeforeWaiting || r.After != r.Outside+r.Waiting || r.Before+r.Booked != r.Settled+r.Cancelled+r.After || r.Cancelled != r.CancelledOutside+r.CancelledWaiting || r.BeforeOutside+r.Booked != r.Boarded+r.CancelledOutside+r.Outside || r.BeforeWaiting+r.Boarded != r.Settled+r.CancelledWaiting+r.Waiting || r.After != total || r.Outside != outside || r.Waiting != waiting || w.Last.Migration == nil || r.Settled != w.Last.Migration.Arrived {
		return bad
	}
	if len(r.Journeys) > 120 || len(r.Gateways) > Count || len(r.Homes) > Count || len(r.RoadPasses) > Count || r.Homes == nil || r.Cancellations == nil {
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
		if !validTile(i) || h == nil || h.Requested < 0 || h.Requested > 4 || h.Settled < 0 || h.Settled > h.Requested || h.Waiting < 0 || h.Waiting > 4 || len(h.Reason) > 200 {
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
		if !validTile(g.Anchor) || seenGateways[g.Anchor] || p == 0 || g.ArrivalCapacity < 0 || g.ArrivalCapacity > seats || g.ProcessingCapacity < 0 || g.ProcessingCapacity > p || g.Boarded < 0 || g.Settled < 0 || g.Waiting < 0 || g.Waiting > Count*4 || g.Boarded > g.ArrivalCapacity || g.Settled > g.ProcessingCapacity || len(g.Reason) > 200 {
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
	sample := 0
	for _, j := range r.Journeys {
		if !validTile(j.Gateway) || !validTile(j.Home) || j.People < 1 || j.People > 4 || j.Cars != math.Ceil(float64(j.People)/2) || !finite(j.Minutes) || j.Minutes < 0 || len(j.Path) == 0 || len(j.Path) > 2048 {
			return bad
		}
		for _, i := range j.Path {
			if !validTile(i) {
				return bad
			}
		}
		sample += j.People
	}
	if sample > r.Settled {
		return bad
	}
	if (r.Settled == 0) != (len(r.RoadPasses) == 0) || w.Last.Transport == nil || len(w.Last.Transport.ImmigrationPasses) != len(r.RoadPasses) {
		return bad
	}
	for i, n := range r.RoadPasses {
		if !validTile(i) || !finite(n) || n <= 0 || w.Last.Transport.ImmigrationPasses[i] != n || w.Last.Traffic == nil || w.Last.Traffic.Cells[i].Arrived.Cars+1e-7 < n || w.Last.Traffic.Cells[i].Served.Cars+1e-7 < n {
			return bad
		}
	}
	return nil
}

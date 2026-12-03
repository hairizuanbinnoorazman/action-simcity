package main

import (
	"fmt"
	"math"
	"sort"
)

// Monthly segment-pass requests, not unique vehicles. A bus/tram consumes two
// car-equivalent capacity units and a heavy lorry three.
type TrafficLoad struct {
	Cars    float64 `json:"cars"`
	Public  float64 `json:"public"`
	Freight float64 `json:"freight"`
}

func (v TrafficLoad) units() float64 { return v.Cars + 2*v.Public + 3*v.Freight }
func (v TrafficLoad) add(b TrafficLoad) TrafficLoad {
	return TrafficLoad{v.Cars + b.Cars, v.Public + b.Public, v.Freight + b.Freight}
}
func (v TrafficLoad) scale(n float64) TrafficLoad {
	return TrafficLoad{v.Cars * n, v.Public * n, v.Freight * n}
}
func (v TrafficLoad) sub(b TrafficLoad) TrafficLoad {
	return TrafficLoad{math.Max(0, v.Cars-b.Cars), math.Max(0, v.Public-b.Public), math.Max(0, v.Freight-b.Freight)}
}

type TrafficBacklog struct {
	Load  TrafficLoad `json:"load"`
	Since int         `json:"since"`
}
type TrafficState struct {
	Queues    map[int]TrafficBacklog `json:"queues"`
	Cancelled map[int]TrafficLoad    `json:"cancelled,omitempty"`
}
type TrafficCell struct {
	Before    TrafficLoad `json:"before"`
	Arrived   TrafficLoad `json:"arrived"`
	Served    TrafficLoad `json:"served"`
	After     TrafficLoad `json:"after"`
	Cancelled TrafficLoad `json:"cancelled"`
	Capacity  float64     `json:"capacity"`
	Reserved  float64     `json:"reserved"`
}
type TrafficReport struct {
	Before    TrafficLoad         `json:"before"`
	Arrived   TrafficLoad         `json:"arrived"`
	Served    TrafficLoad         `json:"served"`
	After     TrafficLoad         `json:"after"`
	Cancelled TrafficLoad         `json:"cancelled"`
	Cells     map[int]TrafficCell `json:"cells"`
}
type TrafficRoad struct {
	Tile         int         `json:"tile"`
	Capacity     float64     `json:"capacity"`
	Reserved     float64     `json:"reserved"`
	Demand       TrafficLoad `json:"demand"`
	Queue        TrafficLoad `json:"queue"`
	Ratio        float64     `json:"ratio"`
	CarDelay     float64     `json:"carDelay"`
	PublicDelay  float64     `json:"publicDelay"`
	FreightDelay float64     `json:"freightDelay"`
	Months       int         `json:"months"`
	Jammed       bool        `json:"jammed"`
}
type TrafficAnalysis struct {
	Roads            map[int]TrafficRoad `json:"roads"`
	Bottlenecks      []TrafficRoad       `json:"bottlenecks"`
	JammedCells      int                 `json:"jammedCells"`
	PendingCancelled TrafficLoad         `json:"pendingCancelled"`
}

func roadTrafficCapacity(t Tile) (float64, float64) {
	if !IsRoad(t.Road) {
		return 0, 0
	}
	def := catalog.Tools[string(t.Road)]
	c, r := def.TrafficCapacity, def.TransitCapacity
	if LevelCrossing(t) {
		c *= .75
		r *= .75
	}
	return c, r
}
func trafficDemandRatio(v TrafficLoad, c, reserved float64) float64 {
	if c <= 0 {
		return 0
	}
	shared := v.Cars + 3*v.Freight + math.Max(0, 2*v.Public-reserved)
	return math.Max(shared/c, 2*v.Public/(c+reserved))
}
func trafficState(w *World) *TrafficState {
	if w.Traffic == nil {
		w.Traffic = &TrafficState{Queues: map[int]TrafficBacklog{}, Cancelled: map[int]TrafficLoad{}}
	}
	if w.Traffic.Queues == nil {
		w.Traffic.Queues = map[int]TrafficBacklog{}
	}
	if w.Traffic.Cancelled == nil {
		w.Traffic.Cancelled = map[int]TrafficLoad{}
	}
	return w.Traffic
}
func cancelRoadTraffic(w *World, i int) {
	if w.Traffic == nil {
		return
	}
	if q, ok := w.Traffic.Queues[i]; ok {
		if w.Traffic.Cancelled == nil {
			w.Traffic.Cancelled = map[int]TrafficLoad{}
		}
		w.Traffic.Cancelled[i] = w.Traffic.Cancelled[i].add(q.Load)
		delete(w.Traffic.Queues, i)
	}
}

// Delay is computed from the published previous-month queue. Growth planning
// and previews read it but never create new requests. Walking/cycling are exempt.
func trafficDelay(w *World, i int, mode string) float64 {
	t := w.TileAt(i)
	if !IsRoad(t.Road) {
		return 0
	}
	c, r := roadTrafficCapacity(t)
	if c <= 0 {
		return 0
	}
	q := TrafficLoad{}
	if w.Traffic != nil {
		q = w.Traffic.Queues[i].Load
	}
	if mode == "public" && r > 0 {
		return math.Min(30, q.Public*2/r*.8)
	}
	shared := q.units()
	if r > 0 {
		shared -= math.Min(q.Public*2, r)
	}
	delay := shared / c * .8
	if old := w.Last.Traffic; old != nil {
		flow := old.Cells[i].Arrived
		ratio := trafficDemandRatio(flow, c, r)
		if ratio > .7 && flow.units() > 0 {
			mixing := (ratio - .7) * (flow.Freight * 3 / flow.units()) * 2
			if t.Road == "highway" {
				mixing *= .25
			}
			delay += math.Min(4, mixing)
		}
	}
	if mode == "freight" {
		delay *= 1.25
	}
	return math.Min(30, delay)
}
func StepTraffic(w *World, transport *TransportReport, goods *GoodsReport, foods ...*FoodReport) *TrafficReport {
	s := trafficState(w)
	r := &TrafficReport{Cells: map[int]TrafficCell{}}
	for i, q := range s.Queues {
		cell := r.Cells[i]
		cell.Before = q.Load
		r.Cells[i] = cell
	}
	for i, cancelled := range s.Cancelled {
		cell := r.Cells[i]
		cell.Before = cell.Before.add(cancelled)
		cell.Cancelled = cancelled
		r.Cells[i] = cell
	}
	if transport != nil {
		for i, n := range transport.ImmigrationPasses {
			cell := r.Cells[i]
			cell.Arrived.Cars += n
			r.Cells[i] = cell
		}
		for i, n := range transport.CarPasses {
			cell := r.Cells[i]
			cell.Arrived.Cars += n
			r.Cells[i] = cell
		}
		for i, n := range transport.PublicPasses {
			cell := r.Cells[i]
			cell.Arrived.Public += n
			r.Cells[i] = cell
		}
	}
	for _, food := range foods {
		if food != nil {
			for i, n := range food.RoadPasses {
				cell := r.Cells[i]
				cell.Arrived.Freight += n
				r.Cells[i] = cell
			}
		}
	}
	if goods != nil {
		for i, n := range goods.RoadPasses {
			cell := r.Cells[i]
			cell.Arrived.Freight += n
			r.Cells[i] = cell
		}
	}
	cellKeys := make([]int, 0, len(r.Cells))
	for i := range r.Cells {
		cellKeys = append(cellKeys, i)
	}
	sort.Ints(cellKeys)
	for _, i := range cellKeys {
		cell := r.Cells[i]
		cell.Capacity, cell.Reserved = roadTrafficCapacity(w.TileAt(i))
		available := cell.Before.sub(cell.Cancelled).add(cell.Arrived)
		if cell.Capacity == 0 {
			cell.Cancelled = cell.Cancelled.add(available)
			delete(s.Queues, i)
		} else {
			// Reserved BRT capacity serves only public operations; overflow competes
			// proportionally with cars and freight for the general carriageway.
			reserved := math.Min(available.Public, cell.Reserved/2)
			cell.Served.Public = reserved
			// Admitted arrivals have already reserved a complete route. Their
			// one-way car passes are served first within the shared carriageway;
			// the allocator protects existing backlog before granting a reservation.
			immigration := 0.0
			if transport != nil {
				immigration = math.Min(cell.Capacity, math.Min(available.Cars, transport.ImmigrationPasses[i]))
			}
			cell.Served.Cars = immigration
			remaining := cell.Capacity - immigration
			shared := available.sub(cell.Served)
			fraction := 1.0
			if shared.units() > remaining {
				fraction = remaining / shared.units()
			}
			cell.Served = cell.Served.add(shared.scale(fraction))
			cell.After = available.sub(cell.Served)
			if cell.After.units() > 1e-7 {
				since := maxInt(1, w.Month)
				if old, ok := s.Queues[i]; ok {
					since = old.Since
				}
				s.Queues[i] = TrafficBacklog{cell.After, since}
			} else {
				// Complete sub-epsilon residue rather than silently discarding it.
				cell.Served = available
				cell.After = TrafficLoad{}
				delete(s.Queues, i)
			}
		}
		r.Before = r.Before.add(cell.Before)
		r.Arrived = r.Arrived.add(cell.Arrived)
		r.Served = r.Served.add(cell.Served)
		r.After = r.After.add(cell.After)
		r.Cancelled = r.Cancelled.add(cell.Cancelled)
		r.Cells[i] = cell
	}
	s.Cancelled = map[int]TrafficLoad{}
	return r
}
func AnalyzeTraffic(w *World) *TrafficAnalysis {
	if w.Traffic == nil && w.Last.Traffic == nil {
		return nil
	}
	out := &TrafficAnalysis{Roads: map[int]TrafficRoad{}, Bottlenecks: []TrafficRoad{}}
	cells := map[int]bool{}
	if w.Last.Traffic != nil {
		for i := range w.Last.Traffic.Cells {
			cells[i] = true
		}
	}
	if w.Traffic != nil {
		for i := range w.Traffic.Queues {
			cells[i] = true
		}
		for i, c := range w.Traffic.Cancelled {
			cells[i] = true
			out.PendingCancelled = out.PendingCancelled.add(c)
		}
	}
	sortedCells := make([]int, 0, len(cells))
	for i := range cells {
		sortedCells = append(sortedCells, i)
	}
	sort.Ints(sortedCells)
	for _, i := range sortedCells {
		t := w.TileAt(i)
		if !IsRoad(t.Road) {
			continue
		}
		c, reserved := roadTrafficCapacity(t)
		road := TrafficRoad{Tile: i, Capacity: c, Reserved: reserved, CarDelay: trafficDelay(w, i, "car"), PublicDelay: trafficDelay(w, i, "public"), FreightDelay: trafficDelay(w, i, "freight")}
		if w.Last.Traffic != nil {
			road.Demand = w.Last.Traffic.Cells[i].Arrived
		}
		if w.Traffic != nil {
			if q, ok := w.Traffic.Queues[i]; ok {
				road.Queue = q.Load
				road.Months = maxInt(1, w.Month-q.Since+1)
			}
		}
		road.Ratio = trafficDemandRatio(road.Demand, c, reserved)
		road.Jammed = road.Queue.units() >= c*.25 || (road.Queue.units() > 1e-7 && road.Months >= 2)
		if road.Jammed {
			out.JammedCells++
			out.Bottlenecks = append(out.Bottlenecks, road)
		}
		out.Roads[i] = road
	}
	sort.SliceStable(out.Bottlenecks, func(i, j int) bool {
		a, b := out.Bottlenecks[i], out.Bottlenecks[j]
		if a.Queue.units() == b.Queue.units() {
			return a.Tile < b.Tile
		}
		return a.Queue.units() > b.Queue.units()
	})
	if len(out.Bottlenecks) > 12 {
		out.Bottlenecks = out.Bottlenecks[:12]
	}
	return out
}
func validTrafficLoad(v TrafficLoad) bool {
	for _, n := range []float64{v.Cars, v.Public, v.Freight} {
		if !finite(n) || n < 0 || n > 1e12 {
			return false
		}
	}
	return true
}
func sameTrafficLoad(a, b TrafficLoad) bool {
	return math.Abs(a.Cars-b.Cars) <= 1e-6 && math.Abs(a.Public-b.Public) <= 1e-6 && math.Abs(a.Freight-b.Freight) <= 1e-6
}
func validateTraffic(w *World) error {
	if s := w.Traffic; s != nil {
		if len(s.Queues) > w.CellCount() || len(s.Cancelled) > w.CellCount() {
			return fmt.Errorf("invalid traffic state size")
		}
		for i, q := range s.Queues {
			if !w.validTile(i) || !IsRoad(w.TileAt(i).Road) || !validTrafficLoad(q.Load) || q.Load.units() <= 0 || q.Since < 1 || q.Since > w.Month {
				return fmt.Errorf("invalid traffic backlog")
			}
		}
		for i, v := range s.Cancelled {
			if !w.validTile(i) || !validTrafficLoad(v) || v.units() <= 0 {
				return fmt.Errorf("invalid cancelled road demand")
			}
		}
	}
	r := w.Last.Traffic
	if r == nil {
		return nil
	}
	if len(r.Cells) > w.CellCount() {
		return fmt.Errorf("invalid traffic report size")
	}
	if w.Traffic == nil && r.After.units() > 1e-6 {
		return fmt.Errorf("traffic report has no corresponding queue state")
	}
	if state := w.Traffic; state != nil {
		for i, c := range r.Cells {
			if !sameTrafficLoad(c.After, state.Queues[i].Load.add(state.Cancelled[i])) {
				return fmt.Errorf("traffic backlog does not match completed ledger")
			}
		}
		for i, q := range state.Queues {
			if _, ok := r.Cells[i]; !ok && q.Load.units() > 1e-6 {
				return fmt.Errorf("unrecorded traffic backlog")
			}
		}
		for i, v := range state.Cancelled {
			if _, ok := r.Cells[i]; !ok && v.units() > 1e-6 {
				return fmt.Errorf("unrecorded cancelled backlog")
			}
		}
	}
	sums := TrafficReport{}
	for i, c := range r.Cells {
		if !w.validTile(i) || !validTrafficLoad(c.Before) || !validTrafficLoad(c.Arrived) || !validTrafficLoad(c.Served) || !validTrafficLoad(c.After) || !validTrafficLoad(c.Cancelled) || !finite(c.Capacity) || !finite(c.Reserved) || c.Capacity < 0 || c.Capacity > 10000 || c.Reserved < 0 || c.Reserved > 10000 || !sameTrafficLoad(c.Before.add(c.Arrived), c.Served.add(c.After).add(c.Cancelled)) {
			return fmt.Errorf("invalid traffic conservation ledger")
		}
		if c.Served.units() > c.Capacity+c.Reserved+1e-6 || c.Served.Cars+3*c.Served.Freight > c.Capacity+1e-6 {
			return fmt.Errorf("traffic service exceeds road capacity")
		}
		sums.Before = sums.Before.add(c.Before)
		sums.Arrived = sums.Arrived.add(c.Arrived)
		sums.Served = sums.Served.add(c.Served)
		sums.After = sums.After.add(c.After)
		sums.Cancelled = sums.Cancelled.add(c.Cancelled)
	}
	if !validTrafficLoad(r.Before) || !validTrafficLoad(r.Arrived) || !validTrafficLoad(r.Served) || !validTrafficLoad(r.After) || !validTrafficLoad(r.Cancelled) || !sameTrafficLoad(r.Before, sums.Before) || !sameTrafficLoad(r.Arrived, sums.Arrived) || !sameTrafficLoad(r.Served, sums.Served) || !sameTrafficLoad(r.After, sums.After) || !sameTrafficLoad(r.Cancelled, sums.Cancelled) {
		return fmt.Errorf("traffic totals do not reconcile")
	}
	return nil
}

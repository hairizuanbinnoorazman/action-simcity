package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestFleetPressureMatchesActualEmptyVehicleAccounting(t *testing.T) {
	for _, size := range supportedMapSizes {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w := newWorld(size)
			tile := (size-12)*size + size - 16
			w.MutTile(tile).Road = "road"
			a := &Analysis{Lines: []Line{{ID: fmt.Sprintf("bus:%d", tile), Mode: "bus", Fleet: 4, Path: []int{tile}}}}
			before, _ := json.Marshal(w)
			p := PreviewFleetPressure(w, a, a.Lines[0].ID, 4)
			after, _ := json.Marshal(w)
			if !bytes.Equal(before, after) || a.Lines[0].Fleet != 4 {
				t.Fatal("preview mutated inputs")
			}
			if !p.OK || p.OverloadedCells != 1 || p.MaxFleet != 3 || p.Worst[0].Units != 64 || p.Worst[0].Passes != 32 || p.Worst[0].Capacity != 60 {
				t.Fatalf("unexpected local-road budget: %+v", p)
			}
			transport, _ := PlanTransport(w, a, false)
			if transport.PublicPasses[tile] != p.Worst[0].Passes {
				t.Fatal("preview differs from operated empty fleet")
			}
			w.Month = 1
			actual := StepTraffic(w, transport, nil)
			closeNumber(t, actual.Cells[tile].After.Public, 2)
			smaller := PreviewFleetPressure(w, a, a.Lines[0].ID, 3)
			if smaller.OverloadedCells != 0 || smaller.Worst[0].BacklogUnits != 4 {
				t.Fatal("draft fleet/backlog distinction lost")
			}
			w.MutTile(tile).Road = "busLane"
			protected := PreviewFleetPressure(w, a, a.Lines[0].ID, 8)
			if protected.OverloadedCells != 0 || protected.MaxFleet != 8 || protected.Worst[0].Reserved != 120 {
				t.Fatal("reserved lane capacity ignored")
			}
			w.MutTile(tile).Track = "rail"
			crossing := PreviewFleetPressure(w, a, a.Lines[0].ID, 8)
			if crossing.OverloadedCells != 1 || crossing.Worst[0].Capacity != 30 || crossing.Worst[0].Reserved != 90 {
				t.Fatal("crossing reduction ignored")
			}
		})
	}
}

func TestFleetPressureCountsRepeatedVisitsAndOtherServices(t *testing.T) {
	w := NewWorld()
	one, two := 64*Size+25, 64*Size+26
	w.Tiles[one].Road = "road"
	w.Tiles[two].Road = "road"
	a := &Analysis{Lines: []Line{{ID: "bus:1", Mode: "bus", Fleet: 1, Path: []int{one, two, one}}, {ID: "tram:2", Mode: "tram", Fleet: 1, Path: []int{one}}, {ID: "rail:3", Mode: "rail", Fleet: 8, Path: []int{one}}}}
	p := PreviewFleetPressure(w, a, "bus:1", 2)
	if p.OverloadedCells != 1 || p.MaxFleet != 1 || p.Worst[0].Tile != one || p.Worst[0].Visits != 2 || p.Worst[0].Units != 64 || p.Worst[0].OtherPublicUnits != 16 {
		t.Fatalf("lost visits/other fleets: %+v", p)
	}
	if PreviewFleetPressure(w, a, "rail:3", 1).OK || PreviewFleetPressure(w, a, "bus:9", 1).OK || PreviewFleetPressure(w, a, "bus:1", -1).OK || PreviewFleetPressure(w, a, "bus:1", 9).OK {
		t.Fatal("invalid/unsupported preview accepted")
	}
	zero := PreviewFleetPressure(w, a, "bus:1", 0)
	if zero.OverloadedCells != 0 || zero.Worst[0].Units != 0 {
		t.Fatal("suspension still requests road service")
	}
}

func TestFleetPressureEndpointReadsOneSnapshotWithoutCommands(t *testing.T) {
	e := newEngineTest(t, t.TempDir())
	defer e.Close()
	w := commuteCity(t)
	data, _ := json.Marshal(w)
	if r := doCommand(t, e, Command{Type: "import", Data: data}); !r.OK {
		t.Fatal(r.Reason)
	}
	before := stateOf(t, e)
	id := before.Analysis.Lines[0].ID
	req := httptest.NewRequest("GET", "/api/fleet-pressure?id="+id+"&fleet=8", nil)
	rec := httptest.NewRecorder()
	e.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("bad preview response: %d %s", rec.Code, rec.Body.String())
	}
	var p FleetPressurePreview
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	after := stateOf(t, e)
	if !p.OK || p.Revision != before.Runtime.Revision || p.Instance != before.Runtime.Instance || !reflect.DeepEqual(before, after) {
		t.Fatal("preview was stale or changed published state")
	}
	for _, query := range []string{"id=invalid&fleet=1", "id=" + id + "&fleet=9", "id=" + id + "&fleet=1.5"} {
		rec := httptest.NewRecorder()
		e.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/fleet-pressure?"+query, nil))
		if rec.Code != 400 {
			t.Fatal("malformed endpoint input accepted")
		}
	}
}

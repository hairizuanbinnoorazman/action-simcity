package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestWorldDimensionsKeepGeometryAndSimulationSeparate(t *testing.T) {
	for _, size := range supportedMapSizes {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			w := newWorld(size)
			if w.CellCount() != size*size || (!w.IsSparse() && len(w.Tiles) != size*size) || (w.IsSparse() && len(w.Tiles) != 0) {
				t.Fatal("incorrect world shape")
			}
			if w.validTile(-1) || w.validTile(size*size) {
				t.Fatal("out-of-map index accepted")
			}
			if !reflect.DeepEqual(w.Adjacent(size-1), []int{size - 2, 2*size - 1}) {
				t.Fatal("row edge wrapped")
			}
			y := size - 12
			for x := size - 20; x < size; x++ {
				put(t, w, x, y, "road")
			}
			for _, p := range []struct {
				x int
				k string
			}{{size - 19, "power"}, {size - 18, "water"}, {size - 17, "farm"}, {size - 16, "factory"}, {size - 15, "home"}, {size - 14, "shop"}} {
				put(t, w, p.x, y-1, p.k)
			}
			for x := size - 10; x <= size-3; x++ {
				put(t, w, x, y-2, "rail")
			}
			put(t, w, size-10, y-1, "stationRail")
			put(t, w, size-3, y-1, "stationRail")
			home := (y-1)*size + size - 15
			factory := (y-1)*size + size - 16
			a := Analyze(w)
			if !a.Status[home].Active || len(a.Lines) != 1 {
				t.Fatal("deep city services or railway unavailable")
			}
			preview := PreviewCommute(w, a, home)
			ride := false
			for _, c := range preview.Choices {
				if c.Mode == "transit" {
					ride = true
					for _, i := range c.Path {
						if !w.validTile(i) {
							t.Fatal("station node leaked into physical path")
						}
					}
				}
			}
			if !preview.OK || !ride {
				t.Fatal("deep commute or forced transit path unavailable")
			}
			// Geometry fixture: initial food is staged at this colony's actual border entry.
			w.FoodStocks = []GoodsStock{{y*size + size - 1, "border", w.Food}}
			// Existing local factory stock isolates delivery geometry from new-town staffing.
			w.GoodsStocks = []GoodsStock{{factory, "factory", 3}}
			w.Goods = 3
			Step(w)
			if w.Population != 4 || w.Last.Transport.Served != 2 || w.Last.Goods.Delivered != 3 {
				t.Fatalf("deep city did not operate: pop=%d transport=%+v goods=%+v", w.Population, w.Last.Transport, w.Last.Goods)
			}
			if w.Last.Goods.Movements[0].From != factory {
				t.Fatal("goods origin used default map stride")
			}
			if err := ValidateWorld(w); err != nil {
				t.Fatal(err)
			}
			put(t, w, size-2, y-2, "mall")
			put(t, w, size-2, size-4, "raise")
			if TileElevation(w.TileAt((size-4)*size+size-2)) != 1 {
				t.Fatal("deep terrain edit used default stride")
			}
			if AnchorIndex(w, (y-1)*size+size-1) != (y-2)*size+size-2 {
				t.Fatal("footprint used wrong stride")
			}
			data, err := json.Marshal(w)
			if err != nil {
				t.Fatal(err)
			}
			restored, err := LoadWorld(data)
			if err != nil {
				t.Fatal(err)
			}
			if restored.Size != size {
				t.Fatal("save changed world geometry")
			}
			if !w.IsSparse() && !reflect.DeepEqual(restored.Tiles, w.Tiles) {
				t.Fatal("save changed world geometry")
			}
			if w.IsSparse() {
				if !restored.IsSparse() || restored.TileAt(home) != w.TileAt(home) || restored.TileAt((size-4)*size+size-2) != w.TileAt((size-4)*size+size-2) {
					t.Fatal("sparse save changed world geometry")
				}
			}
			a = Analyze(restored)
			if (!restored.IsSparse() && len(a.RoadLabels) != size*size) || (restored.IsSparse() && a.RoadLabel(y*size+size-15) < 0) || len(a.Lines) != 1 {
				t.Fatal("restored routing dimensions changed")
			}
		})
	}
}
func TestMapSizeCommandsValidationCheckpointAndRestart(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer func() {
		if e != nil {
			e.Close()
		}
	}()
	if !doCommand(t, e, Command{Type: "reset", MapSize: 256}).OK {
		t.Fatal("256 map reset failed")
	}
	s := stateOf(t, e)
	if s.World.Size != 256 || len(s.World.Tiles) != 65536 {
		t.Fatal("reset retained default shape")
	}
	before := s.Runtime.Revision
	if doCommand(t, e, Command{Type: "reset", MapSize: 257}).OK || stateOf(t, e).Runtime.Revision != before {
		t.Fatal("unsupported reset changed city")
	}
	if !doCommand(t, e, Command{Type: "build", Placements: []Placement{{250, 244, "road"}}}).OK {
		t.Fatal("deep map construction rejected")
	}
	if !doCommand(t, e, Command{Type: "save"}).OK {
		t.Fatal("large checkpoint failed")
	}
	if !doCommand(t, e, Command{Type: "reset", MapSize: 128}).OK {
		t.Fatal("default reset failed")
	}
	if !doCommand(t, e, Command{Type: "load"}).OK || stateOf(t, e).World.Size != 256 {
		t.Fatal("checkpoint lost map size")
	}
	for _, test := range []struct{ tile, status int }{{60000, 200}, {65536, 400}} {
		r := httptest.NewRecorder()
		e.Handler().ServeHTTP(r, httptest.NewRequest("GET", fmt.Sprintf("/api/commute-preview?tile=%d", test.tile), nil))
		if r.Code != test.status {
			t.Fatalf("tile %d got HTTP %d", test.tile, r.Code)
		}
	}
	e.Close()
	e = nil
	e = newEngineTest(t, dir)
	if s := stateOf(t, e); s.World.Size != 256 || s.World.Tiles[244*256+250].Road != "road" || !s.Runtime.Paused {
		t.Fatal("restart lost large-map state")
	}
	for _, size := range []int{-1, 0, 129, 257, 1 << 30} {
		w := NewWorld()
		w.Size = size
		if ValidateWorld(w) == nil {
			t.Fatalf("invalid shape %d accepted", size)
		}
	}
}

func TestWorldNeighbourSearchDoesNotAllocatePerCell(t *testing.T) {
	w := newWorld(256)
	sum := 0
	allocated := testing.AllocsPerRun(100, func() {
		for i := 256; i < 512; i++ {
			for _, j := range w.Adjacent(i) {
				sum += j
			}
		}
	})
	if allocated != 0 {
		t.Fatalf("neighbour loop allocated %.0f objects per pass", allocated)
	}
	if sum == 0 {
		t.Fatal("neighbour search did no work")
	}
}

func Test512MapCommandsAndStepWithAnalysisParity(t *testing.T) {
	dir := t.TempDir()
	e := newEngineTest(t, dir)
	defer e.Close()
	if !doCommand(t, e, Command{Type: "reset", MapSize: 512}).OK {
		t.Fatal("512 map reset failed")
	}
	s := stateOf(t, e)
	if s.World.Size != 512 || len(s.World.Tiles) != 512*512 {
		t.Fatalf("expected 512x512 world, got %d (%d tiles)", s.World.Size, len(s.World.Tiles))
	}
	if !doCommand(t, e, Command{Type: "build", Placements: []Placement{{500, 500, "road"}}}).OK {
		t.Fatal("512 deep corner build failed")
	}
	r := httptest.NewRecorder()
	e.Handler().ServeHTTP(r, httptest.NewRequest("GET", "/api/export", nil))
	if r.Code != 200 {
		t.Fatalf("lazy export returned HTTP %d", r.Code)
	}
	exported, err := LoadWorld(r.Body.Bytes())
	if err != nil || exported.Size != 512 || exported.Tiles[500*512+500].Road != "road" {
		t.Fatalf("lazy export invalid: err=%v", err)
	}
	// Verify StepWithAnalysis matches Step identically across multiple months
	// including a dense polluted city (homeMax + soilDep reuse).
	w1 := DenseWorld()
	w2 := w1.Clone()
	a2 := Analyze(w2)
	for m := 0; m < 4; m++ {
		Step(w1)
		a2 = StepWithAnalysis(w2, a2)
	}
	if w1.Population != w2.Population || !reflect.DeepEqual(w1.Tiles, w2.Tiles) {
		t.Fatalf("StepWithAnalysis tiles/pop diverged: %d vs %d", w1.Population, w2.Population)
	}
	closeNumber(t, w1.Money, w2.Money)
	closeNumber(t, w1.Food, w2.Food)
	closeNumber(t, w1.Goods, w2.Goods)
	closeNumber(t, w1.Last.Utilities.Power.Delivered, w2.Last.Utilities.Power.Delivered)
	closeNumber(t, w1.Last.Utilities.Water.Delivered, w2.Last.Utilities.Water.Delivered)
}

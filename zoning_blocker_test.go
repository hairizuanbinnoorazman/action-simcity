package main

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func utilityHeldParcel(t *testing.T, size int) (*World, int) {
	t.Helper()
	w := newWorld(size)
	w.Money = 100000
	y := size / 2
	for x := 21; x <= 35; x++ {
		put(t, w, x, y, "road")
	}
	put(t, w, 18, y-1, "power")
	put(t, w, 19, y-1, "water")
	put(t, w, 30, y-1, "zoneIndustrial")
	Step(w)
	at := (y-1)*size + 30
	if w.TileAt(at).ZoneBuild != 2 {
		t.Fatal("fixture construction was not approved")
	}
	put(t, w, 25, y, "cutPipe")
	Step(w)
	return w, at
}
func TestZoneUtilityHoldsPersistCloneAndClearAfterRecheck(t *testing.T) {
	for _, size := range []int{128, 1024} {
		w, at := utilityHeldParcel(t, size)
		b, ok := w.ZoneBlockers[at]
		if !ok || b.Tile != at || b.Scope != "parcel" || b.WaterDelivered >= b.WaterDemand {
			t.Fatal("missing structured projected water shortfall")
		}
		a := Analyze(w)
		found := false
		for _, p := range a.Zones.Parcels {
			if p.Tile == at {
				found = p.Blocker != nil && *p.Blocker == b && p.CheckedMonth == w.TileAt(at).ZoneChecked
			}
		}
		if !found {
			t.Fatal("published analysis lost held site or check date")
		}
		data, _ := json.Marshal(w)
		loaded, err := LoadWorld(data)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(w.ZoneBlockers, loaded.ZoneBlockers) {
			t.Fatal("save lost utility hold")
		}
		clone := w.Clone()
		changed := clone.ZoneBlockers[at]
		changed.WaterDemand++
		clone.ZoneBlockers[at] = changed
		if w.ZoneBlockers[at] != b {
			t.Fatal("clone aliases utility hold map")
		}
		put(t, w, 25, size/2, "pipe")
		if Analyze(w).Zones.Parcels[0].Blocker == nil {
			t.Fatal("paused repair erased historical check before reapproval")
		}
		Step(w)
		if _, ok := w.ZoneBlockers[at]; ok || w.TileAt(at).ZoneBuild != 1 {
			t.Fatal("successful recheck did not retire old hold")
		}
		if err := ValidateWorld(w); err != nil {
			t.Fatal(err)
		}
	}
}
func TestZoneProjectionNamesRemoteProtectedBuildingWithoutMutation(t *testing.T) {
	w := zonedTown(t)
	put(t, w, 60, 63, "factory")
	put(t, w, 32, 63, "shop")
	for x := 24; x <= 31; x++ {
		put(t, w, x, 65, "home")
		w.Tiles[65*Size+x].Pop = 20
	}
	w.Population = Population(w)
	a := Analyze(w)
	at := 63*Size + 24
	before, _ := json.Marshal(w)
	_, _, reason, b := zoneProjection(w, a, at, 1)
	after, _ := json.Marshal(w)
	if string(before) != string(after) {
		t.Fatal("projection changed authoritative city")
	}
	if reason == "" || b == nil || b.Scope != "protected" || b.Tile == at || !a.Status[b.Tile].Active {
		t.Fatal("failed to identify protected remote customer")
	}
	if b.PowerDelivered >= b.PowerDemand && b.WaterDelivered >= b.WaterDemand && b.SewageTreated >= b.SewageDemand {
		t.Fatal("remote hold omitted service shortfall")
	}
}
func TestZoneUtilityHoldValidationAndZoneRemoval(t *testing.T) {
	w, at := utilityHeldParcel(t, 128)
	for _, kind := range []string{"index", "target", "scope", "self", "nonfinite", "negative", "orphan"} {
		bad := w.Clone()
		b := bad.ZoneBlockers[at]
		switch kind {
		case "index":
			delete(bad.ZoneBlockers, at)
			bad.ZoneBlockers[-1] = b
		case "target":
			b.Tile = bad.CellCount()
		case "scope":
			b.Scope = "unknown"
		case "self":
			b.Tile++
		case "nonfinite":
			b.WaterDemand = math.Inf(1)
		case "negative":
			b.PowerDelivered = -1
		case "orphan":
			bad.MutTile(at).ZoneHold = ""
		}
		if kind != "index" {
			bad.ZoneBlockers[at] = b
		}
		if ValidateWorld(bad) == nil {
			t.Fatal("invalid utility hold accepted", kind)
		}
	}
	for _, tool := range []string{"dezone", "road"} {
		changed := w.Clone()
		put(t, changed, 30, 63, tool)
		if len(changed.ZoneBlockers) != 0 {
			t.Fatal("zone removal retained its held projection", tool)
		}
		if err := ValidateWorld(changed); err != nil {
			t.Fatal(err)
		}
	}
	legacy := w.Clone()
	legacy.ZoneBlockers = nil
	if err := ValidateWorld(legacy); err != nil {
		t.Fatal("legacy unstructured check rejected", err)
	}
}

func TestZoneHoldAnalysisExplainsNoCurrentMarketRecheck(t *testing.T) {
	w := zonedTown(t)
	put(t, w, 32, 63, "shop")
	put(t, w, 33, 63, "zoneCommercial")
	at := 63*Size + 33
	// A saved historical result may outlive a remote commitment and market demand.
	w.Month = 3
	w.MutTile(at).ZoneHold = "Prior committed construction shortfall."
	w.MutTile(at).ZoneChecked = 1
	w.ZoneBlockers = map[int]ZoneUtilityBlocker{at: {Tile: 63*Size + 60, Scope: "committed", WaterDelivered: 1, WaterDemand: 2}}
	before, _ := json.Marshal(w)
	a := Analyze(w)
	if a.Zones.Demand.Commercial != 0 {
		t.Fatal("fixture market was not already covered")
	}
	found := false
	for _, p := range a.Zones.Parcels {
		if p.Tile == at {
			found = p.Blocker != nil && p.CheckedMonth == 1 && strings.Contains(p.RecheckReason, "No current commercial demand")
		}
	}
	if !found {
		t.Fatal("old utility check lacked a current market eligibility explanation")
	}
	after, _ := json.Marshal(w)
	if string(before) != string(after) {
		t.Fatal("read-only diagnostics rewrote historical state")
	}
	if err := ValidateWorld(w); err != nil {
		t.Fatal(err)
	}
}

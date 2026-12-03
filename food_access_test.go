package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestFarmAccessSeparatesLiveRoadIsolationFromServiceReadiness(t *testing.T) {
	for _, size := range []int{128, 16384} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w := newWorld(size)
			y := size - 12
			for x := size - 30; x <= size-10; x++ {
				for _, row := range []int{y, y - 1} {
					tile := w.MutTile(row*size + x)
					tile.Terrain = "land"
					tile.Elevation = 0
				}
				put(t, w, x, y, "road")
			}
			for _, p := range []struct {
				x int
				k string
			}{{size - 30, "power"}, {size - 29, "water"}, {size - 28, "farm"}, {size - 12, "power"}, {size - 11, "water"}, {size - 10, "home"}} {
				put(t, w, p.x, y-1, p.k)
			}
			farm, home, cut := (y-1)*size+size-28, (y-1)*size+size-10, y*size+size-20
			w.MutTile(home).Pop = 4
			w.Population = 4
			a := Analyze(w)
			d := a.FoodSupply.Farms[farm]
			if !d.Homes || d.Isolated || !d.ServiceReady || d.ExampleHome != home {
				t.Fatalf("connected recipient not found: %+v", d)
			}
			before, _ := json.Marshal(w)
			AnalyzeFarmDeliveryAccess(w, a)
			after, _ := json.Marshal(w)
			if string(before) != string(after) {
				t.Fatal("read-only access diagnostic mutated world")
			}
			put(t, w, cut%size, cut/size, "bulldoze")
			d = Analyze(w).FoodSupply.Farms[farm]
			if !d.Isolated || !d.ServiceReady || d.Homes || !strings.Contains(d.Reason, "DELIVERY ISOLATED") {
				t.Fatalf("local farm service masked missing customer route: %+v", d)
			}
			put(t, w, cut%size, cut/size, "sharedPath")
			if !Analyze(w).FoodSupply.Farms[farm].Isolated {
				t.Fatal("walking/cycling path created a food-lorry route")
			}
			put(t, w, cut%size, cut/size, "bulldoze")
			put(t, w, cut%size, cut/size, "road")
			if Analyze(w).FoodSupply.Farms[farm].Isolated {
				t.Fatal("immediate road repair did not clear diagnostic")
			}
			if analyzeInternal(w, false).FoodSupply.Farms != nil {
				t.Fatal("monthly lightweight analysis allocated full diagnostics")
			}
		})
	}
}
func TestFarmAccessUsesCurrentRecipientsAndDeterministicExamples(t *testing.T) {
	w := starter(t)
	farm, home := 63*Size+22, 63*Size+24
	d := Analyze(w).FoodSupply.Farms[farm]
	if d.Isolated || d.Homes || d.Stores || !strings.Contains(d.Reason, "No occupied homes") {
		t.Fatal("empty housing falsely became a food recipient or isolation warning")
	}
	put(t, w, 30, 63, "foodStore")
	put(t, w, 31, 63, "foodStore")
	d = Analyze(w).FoodSupply.Farms[farm]
	if !d.Stores || d.Isolated || d.ExampleStore != 63*Size+30 {
		t.Fatal("operating empty food store was not a recipient")
	}
	// Capacity limits do not alter physical route existence.
	w.Food += 240
	addFoodStock(w, 63*Size+30, "foodStore", 240)
	if !Analyze(w).FoodSupply.Farms[farm].Stores {
		t.Fatal("full store was mislabeled disconnected")
	}
	put(t, w, 29, 64, "bulldoze")
	if !Analyze(w).FoodSupply.Farms[farm].Isolated {
		t.Fatal("disconnected operating stores hid isolation")
	}
	put(t, w, 30, 64, "cutCable")
	put(t, w, 31, 64, "cutCable")
	d = Analyze(w).FoodSupply.Farms[farm]
	if d.Stores || d.Isolated {
		t.Fatal("inactive stores counted as current food recipients")
	}
	w.Tiles[home].Pop = 4
	w.Tiles[home+1].Pop = 4
	w.Population = 8
	put(t, w, 24, 64, "cutCable")
	a := Analyze(w)
	d = a.FoodSupply.Farms[farm]
	if !d.Homes || d.Isolated || d.ExampleHome != home {
		t.Fatal("occupied household was excluded because of its utility failure")
	}
	for repeat := 0; repeat < 20; repeat++ {
		if !reflect.DeepEqual(AnalyzeFarmDeliveryAccess(w, a)[farm], d) {
			t.Fatal("map iteration changed sample recipient")
		}
	}
}

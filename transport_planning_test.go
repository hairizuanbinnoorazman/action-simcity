package main

import "testing"

func TestMonthlyCommutersFollowArrivalAndFoodPopulationChanges(t *testing.T) {
	for _, scenario := range []string{"stable", "arriving", "food shortage"} {
		t.Run(scenario, func(t *testing.T) {
			w := immigrationMetroCity(t)
			home := 63*Size + 60
			if scenario != "arriving" {
				w.Month = 1
				w.Tiles[home].Pop = 20
				// A partially admitted family can still be waiting when its home becomes
				// full. This makes the existing-commuter plan necessary before cancellation.
				w.Immigration = &ImmigrationState{Queue: []ImmigrationCohort{{Gateway: 64 * Size, Kind: "roadCheckpoint", Home: home, Created: 1, Waiting: 2}}}
			}
			if scenario == "food shortage" {
				w.Food = 1
				w.FoodStocks = nil
				if r := Build(w, 58, 63, "bulldoze"); !r.OK {
					t.Fatal(r.Reason)
				}
			}
			Step(w)
			expected := map[string]int{"stable": 20, "arriving": 4, "food shortage": 18}[scenario]
			if w.Tiles[home].Pop != expected || w.Last.Transport.Requested != (expected+1)/2 {
				t.Fatalf("workers did not follow %s population: pop=%d requested=%d", scenario, w.Tiles[home].Pop, w.Last.Transport.Requested)
			}
			if err := ValidateWorld(w); err != nil {
				t.Fatal(err)
			}
		})
	}
}

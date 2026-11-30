package main

import (
	"fmt"
	"math"
)

func Step(w *World) *Analysis {
	a := Analyze(w)
	movement := NewMigration(a.Population)
	beforeFood, beforeGoods := w.Food, w.Goods
	upkeep, foodProduction, goodsProduction := 0.0, 0.0, 0.0
	commercial, labs := 0, 0
	for i, t := range w.Tiles {
		if t.Road != "" {
			upkeep += catalog.Tools[string(t.Road)].Upkeep
		}
		if t.Track != "" {
			upkeep += catalog.Tools[string(t.Track)].Upkeep
		}
		for _, field := range utilityFields {
			if UtilityLevel(t, field) > 0 {
				upkeep += catalog.Tools[field].Upkeep
			}
		}
		if t.Building == "" {
			continue
		}
		tool := catalog.Tools[string(t.Building)]
		if _, civic := civicTypes[string(t.Building)]; civic {
			upkeep += 2 + tool.Upkeep*float64(CivicFunding(w, string(t.Building)))/100
		} else {
			upkeep += tool.Upkeep
		}
		if !a.Status[i].Active {
			continue
		}
		switch t.Building {
		case "farm":
			foodProduction += 24
		case "factory":
			if w.Tech {
				goodsProduction += 14
			} else {
				goodsProduction += 10
			}
		case "shop":
			commercial++
		case "lab":
			labs++
		}
	}
	w.Food += foodProduction
	w.Goods += goodsProduction
	_, growthAccess := PlanTransport(w, a, true)
	projected := a.Population
	for i := range w.Tiles {
		if w.Tiles[i].Building == "home" && !a.Status[i].Road {
			leaving := minInt(2, w.Tiles[i].Pop)
			w.Tiles[i].Pop -= leaving
			projected -= leaving
			RecordDeparture(movement, i, leaving, "No road access")
		}
	}
	for _, g := range a.Groups {
		capacity := 20
		if g.Park {
			capacity += 2
		}
		if g.Clinic {
			capacity += 4
		}
		for _, i := range g.Buildings {
			t := &w.Tiles[i]
			if t.Building != "home" {
				continue
			}
			st := a.Status[i]
			support := growthAccess[i]
			if st.Active && w.Food >= math.Max(1, float64(projected+1)*.12) && t.Pop < support && t.Pop < capacity && w.Tax <= 18 {
				growth := minInt(4, minInt(capacity-t.Pop, minInt(support-t.Pop, maxInt(0, int(math.Floor(w.Food/.12))-projected))))
				t.Pop += growth
				RecordArrival(movement, i, growth)
				projected += growth
			} else if !st.Active || w.Food < 1 || w.Tax > 18 || t.Pop > support {
				leaving := minInt(2, t.Pop)
				t.Pop -= leaving
				RecordDeparture(movement, i, leaving, departureCause(st, w))
				projected -= leaving
			}
		}
	}
	population := Population(w)
	foodNeed := float64(population) * .12
	served := math.Min(w.Food, foodNeed)
	w.Food -= served
	if served < foodNeed {
		for i := range w.Tiles {
			if w.Tiles[i].Pop > 0 {
				old := w.Tiles[i].Pop
				w.Tiles[i].Pop = maxInt(0, w.Tiles[i].Pop-2)
				RecordDeparture(movement, i, old-w.Tiles[i].Pop, "Food shortage")
			}
		}
		population = Population(w)
	}
	sold := math.Min(w.Goods, float64(commercial)*3)
	w.Goods -= sold
	transport, _ := PlanTransport(w, a, false)
	firePopulation := map[int]int{}
	for i, t := range w.Tiles {
		if t.Fire > 0 {
			firePopulation[i] = t.Pop
		}
	}
	civic := StepCivics(w, a, transport, w.Month+1)
	for _, event := range civic.Incidents {
		if event.Outcome == "destroyed" {
			RecordDisplacement(movement, event.I, firePopulation[event.I])
		}
	}

	population = Population(w)
	upkeep += transport.OperatingCost + civic.CrimeLoss
	income := float64(population*w.Tax)*.32 + sold*8 + goodsProduction*2 + transport.Fares
	funding := math.Min(float64(w.Funding), math.Max(0, w.Money+income-upkeep))
	wasTech := w.Tech
	if labs > 0 && population >= 24 && !w.Tech {
		w.Research = math.Min(100, w.Research+funding/50*float64(minInt(labs, 3))*(1+civic.MeanEducation/200))
		if w.Research >= 100 {
			w.Tech = true
			w.Message = "Breakthrough: advanced manufacturing! Industry now produces 40% more goods."
		}
	}
	researchExpense := 0.0
	if labs > 0 && population >= 24 && w.Research > 0 && !wasTech {
		researchExpense = funding
	}
	w.Money = math.Floor((w.Money+income-upkeep-researchExpense)*100+.5) / 100
	w.Month++
	w.Population = population
	movement.After = population
	for i := range w.Shipments {
		s := &w.Shipments[i]
		if s.Status == "transit" && s.Arrival <= w.Month {
			s.Status = "delivered"
			w.Neighbors[s.To] += s.Amount
		}
	}
	report := a.Utilities.Report
	w.Last = Last{Migration: movement, Income: income, Expense: upkeep + researchExpense, FoodDelta: w.Food - beforeFood, GoodsDelta: w.Goods - beforeGoods, FoodProduction: foodProduction, FoodConsumption: served, GoodsProduction: goodsProduction, GoodsConsumption: sold, Transport: transport, Civic: civic, Utilities: &report}
	AdvanceStorage(w, a.Utilities)
	w.History = append(w.History, History{w.Month, population, w.Money, w.Food, w.Goods})
	if len(w.History) > 120 {
		w.History = w.History[len(w.History)-120:]
	}
	return Analyze(w)
}
func Redirect(w *World, a *Analysis, to, resource string, amount float64) Result {
	if (to != "Harbor" && to != "Highland") || (resource != "food" && resource != "goods") || !finite(amount) || amount <= 0 {
		return failure("Choose a valid city, resource and positive quantity.")
	}
	reserve := 0.0
	if resource == "food" {
		reserve = math.Ceil(float64(a.Population) * .12 * 3)
	}
	access := false
	for _, g := range a.Groups {
		if !g.External {
			continue
		}
		for _, i := range g.Buildings {
			kind := w.Tiles[i].Building
			if a.Status[i].Active && (kind == "farm" || kind == "factory" || kind == "shop") {
				access = true
				break
			}
		}
	}
	if !access {
		return failure("Connect a working producer/shop to the map edge with roads.")
	}
	stock := w.Food
	if resource == "goods" {
		stock = w.Goods
	}
	if stock-amount < reserve {
		return failure(fmt.Sprintf("Protecting %.0f %s as a three-month civilian reserve. Not enough surplus.", reserve, resource))
	}
	cost := amount * 2
	if w.Money < cost {
		return failure(fmt.Sprintf("Transport costs $%.0f. Insufficient funds.", cost))
	}
	if resource == "food" {
		w.Food -= amount
	} else {
		w.Goods -= amount
	}
	w.Money -= cost
	w.Shipments = append(w.Shipments, Shipment{len(w.Shipments) + 1, to, resource, amount, "transit", w.Month + 3})
	w.Message = fmt.Sprintf("Dispatched %.0f %s to %s; arrival in 3 months. Transport $%.0f.", amount, resource, to, cost)
	return success(w.Message)
}

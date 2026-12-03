package main

import (
	"fmt"
	"math"
	"time"
)

func Step(w *World) *Analysis {
	return StepWithAnalysis(w, nil)
}

// StepWithAnalysis advances the world one month, optionally reusing an
// immutable pre-step Analysis computed for the exact current World state.
func StepWithAnalysis(w *World, pre *Analysis) *Analysis {
	return stepWithTimings(w, pre, nil)
}

func stepWithTimings(w *World, pre *Analysis, timings *stepTimings) *Analysis {
	var mark time.Time
	a := pre
	if a == nil {
		if timings != nil {
			mark = time.Now()
		}
		a = analyzeInternalTimed(w, false, nil)
		if timings != nil {
			timings.PreAnalyze = time.Since(mark)
		}
	}
	transportWork := &transportWorkspace{}
	staff, productionTransport := planProductionStaff(w, a, transportWork)
	harvest, harvestWorkers := farmHarvestWithStaff(w, a, staff)
	movement := NewMigration(a.Population)
	beforeFood, beforeGoods := w.Food, w.Goods
	upkeep, foodProduction, goodsProduction := 0.0, 0.0, 0.0
	labs := 0
	goods := newGoodsReport(w)
	advanceGoodsImports(w, a, goods)
	factoryStockIdx := make(map[int]int, len(w.GoodsStocks))
	for j, lot := range w.GoodsStocks {
		if lot.Kind == "factory" {
			factoryStockIdx[lot.Origin] = j
		}
	}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Road != "" {
			upkeep += catalog.Tools[string(t.Road)].Upkeep
		}
		if LevelCrossing(*t) {
			upkeep += crossingUpkeep
		}
		if t.Track != "" {
			upkeep += catalog.Tools[string(t.Track)].Upkeep
		}
		if t.Surface != "" {
			upkeep += catalog.Tools[string(t.Surface)].Upkeep
		}
		for _, field := range utilityFields {
			if UtilityLevel(*t, field) > 0 {
				upkeep += catalog.Tools[field].Upkeep
			}
		}
		if t.Building == "" {
			return
		}
		tool := catalog.Tools[string(t.Building)]
		if _, civic := civicTypes[string(t.Building)]; civic {
			upkeep += 2 + tool.Upkeep*float64(CivicFunding(w, string(t.Building)))/100
		} else {
			upkeep += tool.Upkeep * float64(BuildingLevel(*t))
		}
		if !a.Status[i].Active {
			return
		}
		switch t.Building {
		case "farm":
			produced := harvest[i].Produced
			foodProduction += produced
			addFoodStock(w, i, "farm", produced)
		case "factory":
			f := a.Factories[i]
			factor := staff.fraction(a.Status[i].Component, "industry")
			staffed := f.Nominal * factor
			produced := math.Min(staffed, math.Max(0, f.Capacity-f.Stored))
			goods.Factories[i] = FactoryProduction{
				Before: f.Stored, Capacity: f.Capacity, Potential: f.Nominal,
				Produced: produced, Blocked: staffed - produced,
				Staffing: &FactoryStaffing{
					Required: BuildingJobs(w, *t), Staff: float64(BuildingJobs(w, *t)) * factor,
					Factor: factor, LaborBlocked: f.Nominal - staffed,
				},
			}
			goodsProduction += produced
			if produced > 0 {
				if idx, ok := factoryStockIdx[i]; ok {
					w.GoodsStocks[idx].Amount += produced
				} else {
					factoryStockIdx[i] = len(w.GoodsStocks)
					w.GoodsStocks = append(w.GoodsStocks, GoodsStock{i, "factory", produced})
				}
			}
		case "lab":
			labs++
		}
	})
	w.Food += foodProduction
	foodSupply := AnalyzeFoodSupply(w, a)
	w.Goods += goodsProduction
	if timings != nil {
		mark = time.Now()
	}
	_, growthAccess := planTransport(w, a, true, nil, transportWork)
	if timings != nil {
		timings.TransportGrowth = time.Since(mark)
	}
	wanted := map[int]int{}
	projected := a.Population
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "home" && !a.Status[i].Road {
			leaving := minInt(2, t.Pop)
			t.Pop -= leaving
			projected -= leaving
			RecordDeparture(movement, i, leaving, "No road access")
		}
	})
	for _, g := range a.Groups {
		for _, i := range g.Buildings {
			t := w.MutTile(i)
			if t.Building != "home" {
				continue
			}
			capacity := HomeCapacity(w, a, i)
			st := a.Status[i]
			support := growthAccess[i]
			severePoll := false
			if a.Pollution != nil {
				maxE := float64(a.Pollution.HomeMax(i))
				if g.Clinic {
					maxE *= 0.85
				}
				severePoll = maxE >= 75
			}
			inRiot := w.UnrestStage == "riot"
			inStrikeTile := w.UnrestStage == "strike" && w.Last.Labor != nil && w.Last.Labor.ActiveEvent != nil && w.Last.Labor.ActiveEvent.Location == i
			if st.Active && foodSupply.reachable(w, a, i) && !severePoll && !inRiot && !inStrikeTile && w.Food >= math.Max(1, float64(projected+1)*.12) && t.Pop < support && t.Pop < capacity && w.Tax <= 18 {
				growth := minInt(4, minInt(capacity-t.Pop, minInt(support-t.Pop, maxInt(0, int(math.Floor(w.Food/.12))-projected))))
				wanted[i] = growth
			} else if !st.Active || severePoll || inRiot || w.Food < 1 || w.Tax > 18 || t.Pop > support {
				leaving := minInt(2, t.Pop)
				t.Pop -= leaving
				cause := departureCause(st, w)
				if st.Active && w.Food >= 1 && w.Tax <= 18 && t.Pop+leaving <= support {
					if inRiot {
						cause = "Civil unrest"
					} else if severePoll {
						cause = "Severe pollution"
					}
				}
				RecordDeparture(movement, i, leaving, cause)
				projected -= leaving
			}
		}
	}
	if timings != nil {
		mark = time.Now()
	}
	var currentTransport *TransportReport
	if productionTransport != nil && movement.Departed == 0 {
		currentTransport = productionTransport
	} else if len(a.Lines) > 0 && (len(wanted) > 0 || (w.Immigration != nil && len(w.Immigration.Queue) > 0)) {
		currentTransport, _ = planTransport(w, a, false, nil, transportWork)
	}
	foodPlan := newMonthlyFoodPlan(w, a)
	immigration := allocateImmigration(w, a, wanted, movement, foodPlan, currentTransport)
	if timings != nil {
		timings.Immigration = time.Since(mark)
	}
	population := Population(w)
	food := foodPlan.commit(w)
	food.Farms = harvest
	food.HarvestWorkers = harvestWorkers
	fillFoodStores(w, a, food)
	served := food.Delivered + food.UnlocatedUsed
	foodShortage := food.Unmet > 1e-7
	if foodShortage {
		for i, h := range food.Homes {
			if h.Delivered+1e-7 < h.Need {
				t := w.MutTile(i)
				old := t.Pop
				already := 0
				if h := movement.Homes[i]; h != nil {
					already = h.Departed
				}
				t.Pop = maxInt(0, t.Pop-maxInt(0, 2-already))
				RecordDeparture(movement, i, old-t.Pop, "Food shortage")
			}
		}
		population = Population(w)
	}
	if timings != nil {
		mark = time.Now()
	}
	freight := AdvanceFreight(w, a, goods)
	railSold := 0.0
	if freight != nil {
		railSold = freight.RailSales
		DispatchFreight(w, a, factoryStocks(w), freight, goods)
		upkeep += freight.OperatingCost
	}
	roadSold := 0.0
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "shop" && a.Status[i] != nil && a.Status[i].Active {
			roadSold += deliverGoods(w, a, goods, i, math.Max(0, ShopDemand(*t)-goods.shopSales[i]), "shop", true, -1)
		}
	})
	sold := roadSold + railSold
	if freight != nil {
		freight.RoadSales = roadSold
	}
	if timings != nil {
		timings.GoodsFreight = time.Since(mark)
		mark = time.Now()
	}
	var transport *TransportReport
	// Cargo handling does not change population or the fixed analysis. Reuse the
	// pre-arrival commuter allocation only if arrivals and food loss changed none
	// of its workers; otherwise recompute with the new residents and reservations.
	if currentTransport != nil && immigration.Settled == 0 && !foodShortage {
		transport = currentTransport
	} else {
		transport, _ = planTransport(w, a, false, immigration.TransitBoardings, transportWork)
	}
	transport.Fares += immigration.TransitFares
	transport.ImmigrationPasses = immigration.RoadPasses
	if timings != nil {
		timings.TransportCommute = time.Since(mark)
		mark = time.Now()
	}
	firePopulation := map[int]int{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Fire > 0 {
			firePopulation[i] = t.Pop
		}
	})
	civic := StepCivics(w, a, transport, w.Month+1)
	for _, event := range civic.Incidents {
		if event.Outcome == "destroyed" {
			food.Lost += discardFoodStock(w, event.I)
			RecordDisplacement(movement, event.I, firePopulation[event.I])
		}
	}

	pollution := StepPollution(w, a, transport)
	labor, laborAndProgramCost := StepLaborAndUnrest(w, a, transport, civic, pollution, foodShortage)
	tourism, tourismNet, mallRedirected := StepTourism(w, a, transport, civic, pollution, sold*8, goods)
	maritime, aviation, airSeaRev := StepMaritimeAndAviation(w, a, transport, goods, immigration)

	population = Population(w)
	upkeep += transport.OperatingCost + civic.CrimeLoss + laborAndProgramCost
	if tourismNet < 0 {
		upkeep += -tourismNet
	}
	income := float64(population*w.Tax)*.32 + sold*8 + goodsProduction*2 + transport.Fares + airSeaRev - mallRedirected
	if tourismNet > 0 {
		income += tourismNet
	}
	if income < 0 {
		income = 0
	}
	availableForResearch := math.Max(0, w.Money+income-upkeep)
	funding := math.Min(float64(w.Funding), availableForResearch)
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
	spaceRep, spaceSpend := StepSpace(w, a, civic, math.Max(0, availableForResearch-researchExpense))
	upkeep += spaceSpend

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
	totalGoodsConsumed := sold
	if tourism != nil {
		totalGoodsConsumed += tourism.MallGoodsSold
	}
	if maritime != nil {
		totalGoodsConsumed += maritime.CargoExported
	}
	if aviation != nil {
		totalGoodsConsumed += aviation.AirCargoExported
	}
	report := a.Utilities.Report
	goods.router = nil
	goods.shopSales = nil
	if timings != nil {
		timings.CivicsEnvSectors = time.Since(mark)
		mark = time.Now()
	}
	traffic := StepTraffic(w, transport, goods, food)
	w.Last = Last{
		FoodLogistics:    food,
		Immigration:      immigration,
		Traffic:          traffic,
		Goods:            goods,
		Freight:          freight,
		Migration:        movement,
		Income:           income,
		Expense:          upkeep + researchExpense,
		FoodDelta:        w.Food - beforeFood,
		GoodsDelta:       w.Goods - beforeGoods,
		FoodProduction:   foodProduction,
		FoodConsumption:  served,
		GoodsProduction:  goodsProduction,
		GoodsConsumption: round1(totalGoodsConsumed),
		Transport:        transport,
		Civic:            civic,
		Utilities:        &report,
		Pollution:        pollution,
		Labor:            labor,
		Tourism:          tourism,
		Maritime:         maritime,
		Aviation:         aviation,
		Space:            spaceRep,
	}
	AdvanceStorage(w, a.Utilities)
	w.Last.Zones = StepZones(w)
	avgPoll := 0.0
	if pollution != nil {
		avgPoll = round1((pollution.Air.CityAverage + pollution.Water.CityAverage + pollution.Soil.CityAverage + pollution.Noise.CityAverage) / 4)
	}
	tourists := 0
	if tourism != nil {
		tourists = tourism.Tourists
	}
	w.History = append(w.History, History{w.Month, population, w.Money, w.Food, w.Goods, w.Resentment, avgPoll, tourists})
	if len(w.History) > 120 {
		w.History = w.History[len(w.History)-120:]
	}
	if timings != nil {
		timings.TrafficZones = time.Since(mark)
		mark = time.Now()
		res := analyzeInternalTimed(w, true, &timings.Analyze)
		timings.PostAnalyze = time.Since(mark)
		return res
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
			kind := w.TileAt(i).Building
			if a.Status[i].Active && (kind == "farm" || kind == "factory" || kind == "shop" || kind == "cargoPort" || kind == "cargoAirport") {
				access = true
				break
			}
		}
	}
	if !access {
		return failure("Connect a working producer, shop or freight terminal to the map edge with roads.")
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
		consumeFood(w, amount)
	} else {
		consumeGoods(w, amount)
	}
	w.Money -= cost
	w.Shipments = append(w.Shipments, Shipment{len(w.Shipments) + 1, to, resource, amount, "transit", w.Month + 3})
	w.Message = fmt.Sprintf("Dispatched %.0f %s to %s; arrival in 3 months. Transport $%.0f.", amount, resource, to, cost)
	return success(w.Message)
}

package main

import (
	"fmt"
	"math"
	"sort"
)

type SectorEmployment struct {
	Sector            string  `json:"sector"`
	Label             string  `json:"label"`
	Positions         int     `json:"positions"`
	Employed          int     `json:"employed"`
	Vacancies         int     `json:"vacancies"`
	SkillMismatch     int     `json:"skillMismatch"`
	ShareOfEmployed   float64 `json:"shareOfEmployed"`
	ShareOfPopulation float64 `json:"shareOfPopulation"`
}

type Grievance struct {
	Cause             string  `json:"cause"`
	Contribution      float64 `json:"contribution"`
	AffectedResidents int     `json:"affectedResidents"`
	Detail            string  `json:"detail"`
}

type UnrestEvent struct {
	Stage        string   `json:"stage"`
	Location     int      `json:"location"`
	Participants int      `json:"participants"`
	Causes       []string `json:"causes"`
	Demand       string   `json:"demand"`
	DamageCost   float64  `json:"damageCost,omitempty"`
}

type LaborReport struct {
	TotalPopulation   int                `json:"totalPopulation"`
	WorkingAge        int                `json:"workingAge"`
	LaborForce        int                `json:"laborForce"`
	NotInLaborForce   int                `json:"notInLaborForce"`
	Students          int                `json:"students"`
	Retired           int                `json:"retired"`
	Employed          int                `json:"employed"`
	UnemployedSeeking int                `json:"unemployedSeeking"`
	UnemploymentRate  float64            `json:"unemploymentRate"`
	ParticipationRate float64            `json:"participationRate"`
	TotalPositions    int                `json:"totalPositions"`
	TotalVacancies    int                `json:"totalVacancies"`
	SkillShortage     int                `json:"skillShortage"`
	Sectors           []SectorEmployment `json:"sectors"`
	Resentment        float64            `json:"resentment"`
	ResentmentDelta   float64            `json:"resentmentDelta"`
	GrievancePressure float64            `json:"grievancePressure,omitempty"`
	ReliefOffset      float64            `json:"reliefOffset,omitempty"`
	UnrestStage       string             `json:"unrestStage"`
	Grievances        []Grievance        `json:"grievances"`
	ActiveEvent       *UnrestEvent       `json:"activeEvent,omitempty"`
}

var sectorOrder = []struct {
	id     string
	label  string
	minEdu float64
}{
	{"agriculture", "Agriculture & food", 0},
	{"industry", "Industry & manufacturing", 0},
	{"retail_tourism", "Retail, hospitality & tourism", 0},
	{"transport", "Transport & logistics", 5},
	{"utilities", "Utilities & energy", 5},
	{"civic_safety", "Civic, health & safety", 10},
	{"education_research", "Education & research", 20},
	{"aerospace", "Aerospace & space", 35},
}

func buildingSector(kind Key) string {
	if t, ok := catalog.Tools[string(kind)]; ok && t.Sector != "" {
		return t.Sector
	}
	switch kind {
	case "farm":
		return "agriculture"
	case "factory":
		return "industry"
	case "shop", "hotel", "mall", "expo", "concert", "landmark", "marina":
		return "retail_tourism"
	case "stationRail", "stationMetro", "stationLrt", "stationTram", "busStop", "busDepot", "ferryTerminal", "passengerPort", "cargoPort", "airport", "cargoAirport", "privateJet":
		return "transport"
	case "power", "solar", "battery", "water", "well", "sewage", "tank":
		return "utilities"
	case "police", "fire", "clinic":
		return "civic_safety"
	case "school", "lab":
		return "education_research"
	case "spaceCampus", "launchComplex", "recoveryPad":
		return "aerospace"
	}
	return ""
}

func demographicBreakdown(w *World) (total, workingAge, laborForce, notInLF, students, retired int) {
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building != "home" || t.Pop <= 0 {
			return
		}
		p := t.Pop
		lf := (p + 1) / 2
		rem := p - lf
		ch := minInt(int(math.Ceil(float64(p)*0.2)), rem)
		rem -= ch
		nonLF := rem / 3
		ret := rem - nonLF
		total += p
		laborForce += lf
		notInLF += nonLF
		workingAge += lf + nonLF
		students += ch
		retired += ret
	})
	return
}

func computeLabor(w *World, a *Analysis, transport *TransportReport, meanEdu float64) *LaborReport {
	return computeLaborWithAssignments(w, a, transport, meanEdu, nil)
}

func computeLaborWithAssignments(w *World, a *Analysis, transport *TransportReport, meanEdu float64, assignments *laborAssignments) *LaborReport {
	total, workingAge, laborForce, notInLF, students, retired := demographicBreakdown(w)
	rep := &LaborReport{
		TotalPopulation: total,
		WorkingAge:      workingAge,
		LaborForce:      laborForce,
		NotInLaborForce: notInLF,
		Students:        students,
		Retired:         retired,
		Resentment:      round1(w.Resentment),
		UnrestStage:     w.UnrestStage,
		Sectors:         []SectorEmployment{},
		Grievances:      []Grievance{},
	}
	if rep.UnrestStage == "" {
		rep.UnrestStage = "calm"
	}

	trainingBoost := float64(w.PolicyPrograms["training"]) / 15.0
	effectiveEdu := math.Min(100, meanEdu+trainingBoost)
	sectorMinEdu := map[string]float64{}
	for _, s := range sectorOrder {
		sectorMinEdu[s.id] = s.minEdu
	}

	compSectorJobs := map[int]map[string]int{}
	sectorPositions := map[string]int{}
	w.ForEachActiveTile(func(i int, t *Tile) {
		b := t.Building
		if b == "" {
			return
		}
		st := a.Status[i]
		if st == nil || !st.Active || st.Component < 0 {
			return
		}
		jobs := BuildingJobs(w, *t)
		if jobs <= 0 {
			return
		}
		sec := buildingSector(b)
		if sec == "" {
			sec = "industry"
		}
		if compSectorJobs[st.Component] == nil {
			compSectorJobs[st.Component] = map[string]int{}
		}
		compSectorJobs[st.Component][sec] += jobs
		sectorPositions[sec] += jobs
		rep.TotalPositions += jobs
	})

	if assignments != nil {
		assignments.Positions = compSectorJobs
		assignments.Employed = map[int]map[string]int{}
	}

	// Compute skill-mismatch unfilled cap per sector (aerospace & high-skill sectors leave vacancies if under-educated!).
	sectorMismatch := map[string]int{}
	for _, s := range sectorOrder {
		pos := sectorPositions[s.id]
		if s.minEdu > 0 && effectiveEdu < s.minEdu && pos > 0 {
			deficitRatio := (s.minEdu - effectiveEdu) / s.minEdu
			sectorMismatch[s.id] = minInt(pos, int(math.Ceil(float64(pos)*deficitRatio*0.55)))
		}
	}

	sectorEmployed := map[string]int{}
	totalEmployed := 0
	if transport != nil && laborForce > 0 {
		compIDs := make([]int, 0, len(transport.WorkersByComponent))
		for cid := range transport.WorkersByComponent {
			compIDs = append(compIDs, cid)
		}
		sort.Ints(compIDs)
		remainingLF := laborForce
		for _, cid := range compIDs {
			workers := minInt(transport.WorkersByComponent[cid], remainingLF)
			if workers <= 0 {
				continue
			}
			secMap := compSectorJobs[cid]
			compFillable := 0
			fillableBySec := map[string]int{}
			for _, s := range sectorOrder {
				jobs := secMap[s.id]
				if jobs == 0 {
					continue
				}
				// High-skill aerospace vacancies cannot be filled until education/training catches up.
				capJobs := jobs
				if s.id == "aerospace" && sectorMismatch[s.id] > 0 && sectorPositions[s.id] > 0 {
					capJobs = maxInt(0, jobs-int(math.Round(float64(jobs)*float64(sectorMismatch[s.id])/float64(sectorPositions[s.id]))))
				}
				fillableBySec[s.id] = capJobs
				compFillable += capJobs
			}
			if compFillable <= 0 {
				continue
			}
			if assignments != nil {
				assignments.Employed[cid] = map[string]int{}
			}
			alloc := minInt(workers, compFillable)
			assigned := 0
			type remItem struct {
				sec  string
				frac float64
				cap  int
			}
			rems := []remItem{}
			for _, s := range sectorOrder {
				capJobs := fillableBySec[s.id]
				if capJobs == 0 {
					continue
				}
				exact := float64(alloc) * float64(capJobs) / float64(compFillable)
				base := minInt(capJobs, int(math.Floor(exact)))
				sectorEmployed[s.id] += base
				if assignments != nil {
					assignments.Employed[cid][s.id] += base
				}
				assigned += base
				if base < capJobs {
					rems = append(rems, remItem{s.id, exact - float64(base), capJobs - base})
				}
			}
			sort.SliceStable(rems, func(i, j int) bool {
				if rems[i].frac == rems[j].frac {
					return rems[i].sec < rems[j].sec
				}
				return rems[i].frac > rems[j].frac
			})
			left := alloc - assigned
			for _, item := range rems {
				if left <= 0 {
					break
				}
				give := minInt(left, item.cap)
				sectorEmployed[item.sec] += give
				if assignments != nil {
					assignments.Employed[cid][item.sec] += give
				}
				assigned += give
				left -= give
			}
			totalEmployed += assigned
			remainingLF -= assigned
		}
	}

	// Strictly guarantee sum(sectorEmployed) == rep.Employed <= laborForce!
	rep.Employed = totalEmployed
	rep.UnemployedSeeking = maxInt(0, laborForce-totalEmployed)
	if laborForce > 0 {
		rep.UnemploymentRate = round1(float64(rep.UnemployedSeeking) / float64(laborForce) * 100)
	}
	if workingAge > 0 {
		rep.ParticipationRate = round1(float64(laborForce) / float64(workingAge) * 100)
	}

	for _, s := range sectorOrder {
		pos := sectorPositions[s.id]
		emp := sectorEmployed[s.id]
		vac := maxInt(0, pos-emp)
		mismatch := minInt(vac, sectorMismatch[s.id])
		if s.id != "aerospace" && sectorMismatch[s.id] > 0 && vac == 0 {
			mismatch = 0 // Do not claim unfilled skill mismatch if all positions are actually filled
		}
		rep.TotalVacancies += vac
		rep.SkillShortage += mismatch
		shareEmp := 0.0
		if rep.Employed > 0 {
			shareEmp = round1(float64(emp) / float64(rep.Employed) * 100)
		}
		sharePop := 0.0
		if rep.TotalPopulation > 0 {
			sharePop = round1(float64(emp) / float64(rep.TotalPopulation) * 100)
		}
		rep.Sectors = append(rep.Sectors, SectorEmployment{
			Sector:            s.id,
			Label:             s.label,
			Positions:         pos,
			Employed:          emp,
			Vacancies:         vac,
			SkillMismatch:     mismatch,
			ShareOfEmployed:   shareEmp,
			ShareOfPopulation: sharePop,
		})
	}
	return rep
}

func AnalyzeLabor(w *World, a *Analysis) *LaborReport {
	meanEdu := 0.0
	if w.Last.Civic != nil {
		meanEdu = w.Last.Civic.MeanEducation
	}
	return computeLabor(w, a, w.Last.Transport, meanEdu)
}

func StepLaborAndUnrest(w *World, a *Analysis, transport *TransportReport, civic *CivicReport, pollution *PollutionReport, foodShortage bool) (*LaborReport, float64) {
	meanEdu := 0.0
	if civic != nil {
		meanEdu = civic.MeanEducation
	}
	rep := computeLabor(w, a, transport, meanEdu)
	prevResentment := w.Resentment

	if rep.TotalPopulation == 0 {
		w.Resentment = 0
		w.UnrestStage = "calm"
		w.HighResentmentMonths = 0
		rep.Resentment = 0
		rep.ResentmentDelta = round1(-prevResentment)
		rep.UnrestStage = "calm"
		return rep, float64(w.PolicyPrograms["training"] + w.PolicyPrograms["relief"] + w.PolicyPrograms["cleanAir"])
	}

	grievances := []Grievance{}
	pressure := 0.0

	// 1. Unemployment pressure
	if rep.LaborForce >= 4 && rep.UnemploymentRate >= 15 {
		contrib := (rep.UnemploymentRate - 12) * 0.42
		if w.PolicyPrograms["training"] > 0 {
			contrib *= math.Max(0.55, 1.0-float64(w.PolicyPrograms["training"])/450.0)
		}
		pressure += contrib
		aff := minInt(rep.TotalPopulation, rep.UnemployedSeeking*2)
		grievances = append(grievances, Grievance{
			Cause:             "Unemployment",
			Contribution:      round1(contrib),
			AffectedResidents: aff,
			Detail:            fmt.Sprintf("%d job seekers (~%d household residents); expand jobs, transit or training.", rep.UnemployedSeeking, aff),
		})
	}

	// 2. Food shortage
	if foodShortage {
		contrib := 18.0
		pressure += contrib
		grievances = append(grievances, Grievance{
			Cause:             "Food shortage",
			Contribution:      contrib,
			AffectedResidents: rep.TotalPopulation,
			Detail:            "City food supply fell below consumption; add connected farms or reduce exports.",
		})
	}

	// 3. Utility failures on occupied homes
	utilityAffected := 0
	worstHome := -1
	w.ForEachActiveTile(func(i int, t *Tile) {
		if t.Building == "home" && t.Pop > 0 {
			st := a.Status[i]
			if st == nil || !st.Power || !st.Water || !st.Sewer {
				utilityAffected += t.Pop
				if worstHome < 0 {
					worstHome = i
				}
			}
		}
	})
	if utilityAffected > 0 {
		share := float64(utilityAffected) / float64(rep.TotalPopulation)
		contrib := math.Min(22, share*26)
		pressure += contrib
		grievances = append(grievances, Grievance{
			Cause:             "Utility failure",
			Contribution:      round1(contrib),
			AffectedResidents: utilityAffected,
			Detail:            "Homes lack power, water or sewage treatment.",
		})
	}

	// 4. High taxes (>15% builds pressure)
	if w.Tax >= 16 {
		contrib := float64(w.Tax-15) * 4.2
		pressure += contrib
		grievances = append(grievances, Grievance{
			Cause:             "High taxes",
			Contribution:      round1(contrib),
			AffectedResidents: rep.TotalPopulation,
			Detail:            "Residential tax rate strains household budgets.",
		})
	}

	// 5. Pollution hotspots affecting inhabited homes (check ALL 4 layers!)
	if pollution != nil {
		worstPoll := pollution.Air.WorstHotspot
		worstPollTile := pollution.Air.WorstTile
		for _, m := range []PollutionMetric{pollution.Water, pollution.Soil, pollution.Noise} {
			if m.WorstHotspot > worstPoll {
				worstPoll = m.WorstHotspot
				worstPollTile = m.WorstTile
			}
		}
		pollAffected := maxInt(maxInt(pollution.Air.AffectedResidents, pollution.Water.AffectedResidents), maxInt(pollution.Soil.AffectedResidents, pollution.Noise.AffectedResidents))
		if worstPoll >= 42 && pollAffected > 0 {
			contrib := math.Min(20, (worstPoll-38)*0.4)
			pressure += contrib
			grievances = append(grievances, Grievance{
				Cause:             "Severe pollution",
				Contribution:      round1(contrib),
				AffectedResidents: minInt(rep.TotalPopulation, pollAffected),
				Detail:            "Inhabited neighborhoods face heavy air, water, soil or noise exposure.",
			})
			if worstHome < 0 && worstPollTile >= 0 {
				worstHome = worstPollTile
			}
		}
	}

	// 6. Safety / crime incidents & civic service neglect
	if civic != nil && rep.TotalPopulation >= 50 && civic.CrimeLoss > 0 {
		contrib := 6.0
		pressure += contrib
		grievances = append(grievances, Grievance{
			Cause:             "Crime & safety",
			Contribution:      contrib,
			AffectedResidents: maxInt(0, rep.TotalPopulation-int(civic.PoliceCovered)),
			Detail:            "Unpoliced neighborhoods suffered recent thefts.",
		})
	}
	if civic != nil && rep.TotalPopulation >= 40 {
		if civic.Displaced > 0 {
			contrib := 10.0
			pressure += contrib
			grievances = append(grievances, Grievance{
				Cause:             "Uncontrolled fires",
				Contribution:      contrib,
				AffectedResidents: civic.Displaced,
				Detail:            "Homes burned down without fire response; fund and staff fire stations.",
			})
		}
		cutServices := 0
		cutAffected := 0
		hasType := map[string]bool{}
		for _, f := range civic.Facilities {
			hasType[f.Type] = true
		}
		if hasType["school"] && CivicFunding(w, "school") < 50 && civic.Children > 0 && civic.Enrolled < civic.Children {
			cutServices++
			cutAffected = maxInt(cutAffected, civic.Children-civic.Enrolled)
		}
		if hasType["police"] && CivicFunding(w, "police") < 50 && int(civic.PoliceCovered) < rep.TotalPopulation {
			cutServices++
			cutAffected = maxInt(cutAffected, rep.TotalPopulation-int(civic.PoliceCovered))
		}
		if hasType["fire"] && CivicFunding(w, "fire") < 50 && int(civic.FireCovered) < rep.TotalPopulation {
			cutServices++
			cutAffected = maxInt(cutAffected, rep.TotalPopulation-int(civic.FireCovered))
		}
		if cutServices > 0 {
			contrib := math.Min(12.0, float64(cutServices)*4.0)
			pressure += contrib
			grievances = append(grievances, Grievance{
				Cause:             "Civic service cuts",
				Contribution:      round1(contrib),
				AffectedResidents: cutAffected,
				Detail:            "Severely underfunded schools, police or fire stations leave neighborhoods underserved.",
			})
		}
	}

	// Cap monthly escalation to <= 22/mo so players get readable warning stages (grievances -> protest -> strike -> riot),
	// AND grant responsive recovery when root causes are fixed + relief funded (prevents unrecoverable riot death spiral!).
	relief := float64(w.PolicyPrograms["relief"]) / 16.0
	rep.GrievancePressure = round1(pressure)
	rep.ReliefOffset = round1(relief)
	if pressure > 0 {
		net := pressure - relief
		if net > 0 {
			delta := math.Min(22.0, math.Max(1.0, net*0.55))
			w.Resentment = clamp100(w.Resentment + delta)
		} else {
			decay := math.Min(w.Resentment, (-net)*0.6+6.0)
			w.Resentment = math.Max(0, w.Resentment-decay)
		}
	} else {
		decay := 14.0 + relief
		w.Resentment = math.Max(0, w.Resentment-decay)
	}
	w.Resentment = round1(w.Resentment)

	if w.Resentment >= 80 && pressure > 0 {
		w.HighResentmentMonths++
	} else {
		w.HighResentmentMonths = 0
	}

	stage := "calm"
	switch {
	case w.Resentment >= 83 && w.HighResentmentMonths >= 2:
		stage = "riot"
	case w.Resentment >= 65:
		stage = "strike"
	case w.Resentment >= 45:
		stage = "protest"
	case w.Resentment >= 25:
		stage = "grievances"
	}
	w.UnrestStage = stage

	sort.Slice(grievances, func(i, j int) bool {
		if grievances[i].Contribution == grievances[j].Contribution {
			return grievances[i].Cause < grievances[j].Cause
		}
		return grievances[i].Contribution > grievances[j].Contribution
	})

	damageCost := 0.0
	if stage != "calm" {
		loc := worstHome
		if loc < 0 {
			w.ForEachActiveTile(func(i int, t *Tile) {
				if loc < 0 && t.Building == "home" && t.Pop > 0 {
					loc = i
				}
			})
		}
		causeNames := make([]string, 0, minInt(3, len(grievances)))
		for _, g := range grievances[:minInt(3, len(grievances))] {
			causeNames = append(causeNames, g.Cause)
		}
		demand := "Maintain stability and recovery"
		if len(grievances) > 0 {
			demand = "Address " + grievances[0].Cause
		}
		participants := maxInt(4, int(math.Round(float64(rep.TotalPopulation)*w.Resentment/250.0)))

		policeRatio := 0.0
		if civic != nil && rep.TotalPopulation > 0 {
			policeRatio = math.Min(1.0, civic.PoliceCovered/float64(rep.TotalPopulation))
		}

		if stage == "strike" {
			damageCost = math.Round(float64(participants) * 1.5)
		} else if stage == "riot" {
			mitigation := 1.0 - policeRatio*0.55
			damageCost = math.Round(float64(participants)*4.5*mitigation + 60*mitigation)
			if loc >= 0 && policeRatio < 0.75 {
				lt := w.TileAt(loc)
				if lt.Building == "home" && lt.Fire == 0 {
					w.MutTile(loc).Fire = 1
				}
			}
			w.Message = "RIOT: unresolved grievances escalated! Address root causes (jobs, utilities, food, taxes or pollution) and deploy services."
		}

		rep.ActiveEvent = &UnrestEvent{
			Stage:        stage,
			Location:     loc,
			Participants: participants,
			Causes:       causeNames,
			Demand:       demand,
			DamageCost:   damageCost,
		}
	}

	rep.Resentment = w.Resentment
	rep.ResentmentDelta = round1(w.Resentment - prevResentment)
	rep.UnrestStage = stage
	rep.Grievances = grievances

	programCost := float64(w.PolicyPrograms["training"] + w.PolicyPrograms["relief"] + w.PolicyPrograms["cleanAir"])
	return rep, damageCost + programCost
}

type laborAssignments struct {
	Positions map[int]map[string]int
	Employed  map[int]map[string]int
}

// One beginning-of-month allocation supplies every production sector.
func planProductionStaff(w *World, a *Analysis, workspace *transportWorkspace) (*laborAssignments, *TransportReport) {
	var transport *TransportReport
	assignments := &laborAssignments{}
	active := false
	for i, st := range a.Status {
		kind := w.TileAt(i).Building
		if st.Active && (kind == "farm" || kind == "factory" || kind == "lab" || kind == "foodStore") {
			active = true
			break
		}
	}
	if active && a.Population > 0 {
		transport, _ = planTransport(w, a, false, nil, workspace)
		education := 0.0
		if w.Last.Civic != nil {
			education = w.Last.Civic.MeanEducation
		}
		computeLaborWithAssignments(w, a, transport, education, assignments)
	}
	return assignments, transport
}

func (s *laborAssignments) fraction(component int, sector string) float64 {
	positions := s.Positions[component][sector]
	if positions <= 0 {
		return 0
	}
	return math.Min(1, float64(s.Employed[component][sector])/float64(positions))
}

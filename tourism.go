package main

import (
	"fmt"
	"math"
)

type ScheduledEvent struct {
	ID          int     `json:"id"`
	VenueTile   int     `json:"venueTile"`
	VenueType   string  `json:"venueType"`
	Title       string  `json:"title"`
	Month       int     `json:"month"`
	BookingCost float64 `json:"bookingCost"`
	Status      string  `json:"status"`
	Attendees   int     `json:"attendees,omitempty"`
	Revenue     float64 `json:"revenue,omitempty"`
}

type TourismReport struct {
	Tourists            int              `json:"tourists"`
	OvernightGuests     int              `json:"overnightGuests"`
	HotelCapacity       int              `json:"hotelCapacity"`
	DayTrippers         int              `json:"dayTrippers"`
	BusinessVisitors    int              `json:"businessVisitors"`
	EventAttendees      int              `json:"eventAttendees"`
	PremiumVisitors     int              `json:"premiumVisitors"`
	DeniedAccess        int              `json:"deniedAccess"`
	DepartureSurge      int              `json:"departureSurge"`
	Revenue             float64          `json:"revenue"`
	OperatingCost       float64          `json:"operatingCost"`
	BookingSpend        float64          `json:"bookingSpend,omitempty"`
	MallGoodsSold       float64          `json:"mallGoodsSold"`
	MallRedirectedShops float64          `json:"mallRedirectedShops"`
	Reputation          float64          `json:"reputation"`
	CompletedEvents     []ScheduledEvent `json:"completedEvents"`
}

type TourismAnalysis struct {
	Hotels         int              `json:"hotels"`
	HotelCapacity  int              `json:"hotelCapacity"`
	Malls          int              `json:"malls"`
	Expos          int              `json:"expos"`
	Concerts       int              `json:"concerts"`
	Landmarks      int              `json:"landmarks"`
	Marinas        int              `json:"marinas"`
	Appeal         float64          `json:"appeal"`
	Reputation     float64          `json:"reputation"`
	UpcomingEvents []ScheduledEvent `json:"upcomingEvents"`
}

func hasEventOnTile(w *World, tile, month int) bool {
	for _, ev := range w.ScheduledEvents {
		if ev.VenueTile == tile && ev.Month == month && ev.Status == "scheduled" {
			return true
		}
	}
	return false
}

func ScheduleEvent(w *World, a *Analysis, venueTile int) Result {
	if !w.validTile(venueTile) {
		return failure("Select a valid Expo centre or Concert hall.")
	}
	anchor := AnchorIndex(w, venueTile)
	t := w.TileAt(anchor)
	if t.Building != "expo" && t.Building != "concert" {
		return failure("Only an Expo centre or Concert hall can host scheduled events.")
	}
	st := a.Status[anchor]
	if st == nil || !st.Active {
		return failure("Venue must be connected to roads, power, water and sewage before booking events.")
	}
	targetMonth := w.Month + 1
	for _, ev := range w.ScheduledEvents {
		if ev.VenueTile == anchor && ev.Month == targetMonth && ev.Status == "scheduled" {
			return failure("An event is already scheduled at this venue for next month.")
		}
	}
	cost := 280.0
	title := fmt.Sprintf("Symphony & Arena Night (M%d)", targetMonth)
	if t.Building == "expo" {
		cost = 400.0
		title = fmt.Sprintf("Regional Trade Expo (M%d)", targetMonth)
	}
	if w.Money < cost {
		return failure(fmt.Sprintf("Booking costs $%.0f. Insufficient funds.", cost))
	}
	w.Money -= cost
	nextID := 1
	for _, ev := range w.ScheduledEvents {
		if ev.ID >= nextID {
			nextID = ev.ID + 1
		}
	}
	w.ScheduledEvents = append(w.ScheduledEvents, ScheduledEvent{
		ID:          nextID,
		VenueTile:   anchor,
		VenueType:   string(t.Building),
		Title:       title,
		Month:       targetMonth,
		BookingCost: cost,
		Status:      "scheduled",
	})
	if len(w.ScheduledEvents) > 60 {
		w.ScheduledEvents = w.ScheduledEvents[len(w.ScheduledEvents)-60:]
	}
	w.Message = fmt.Sprintf("Booked %s for $%.0f. Opens next month.", title, cost)
	return success(w.Message)
}

func CancelEvent(w *World, eventID int) Result {
	for idx := range w.ScheduledEvents {
		ev := &w.ScheduledEvents[idx]
		if ev.ID == eventID {
			if ev.Status != "scheduled" {
				return failure("Only upcoming scheduled events can be cancelled.")
			}
			refund := math.Round(ev.BookingCost * 0.5)
			ev.Status = "cancelled"
			w.Money += refund
			w.TourismReputation = math.Max(10, w.TourismReputation-2.0)
			w.Message = fmt.Sprintf("Cancelled %s (50%% refund: $%.0f).", ev.Title, refund)
			return success(w.Message)
		}
	}
	return failure("Scheduled event not found.")
}

func plazaHasAccess(w *World, idx int) bool {
	for _, j := range w.Adjacent(idx) {
		nt := w.TileAt(j)
		if Front(nt.Road) || nt.Building != "" || nt.PartOf > 0 {
			return true
		}
	}
	return false
}

func nearbyPlazaOrParkBonus(w *World, a *Analysis, anchor int) float64 {
	ax, ay := anchor%w.Size, anchor/w.Size
	bonus := 0.0
	for dy := -3; dy <= 3; dy++ {
		ny := ay + dy
		if ny < 0 || ny >= w.Size {
			continue
		}
		for dx := -3; dx <= 3; dx++ {
			nx := ax + dx
			if nx < 0 || nx >= w.Size {
				continue
			}
			nIdx := ny*w.Size + nx
			nt := w.TilePtr(nIdx)
			if nt == nil {
				continue
			}
			if nt.Surface == "plaza" && plazaHasAccess(w, nIdx) {
				bonus += 3.0
			} else if (nt.Building == "park" && a.Status[nIdx] != nil && a.Status[nIdx].Active) || nt.Surface == "trees" {
				bonus += 1.5
			}
		}
	}
	return math.Min(15, bonus)
}

func AnalyzeTourism(w *World, a *Analysis) *TourismAnalysis {
	ta := &TourismAnalysis{
		Reputation:     w.TourismReputation,
		UpcomingEvents: []ScheduledEvent{},
	}
	if ta.Reputation == 0 {
		ta.Reputation = 50
	}
	landmarkCount := 0
	appeal := 0.0
	w.ForEachActiveTile(func(i int, t *Tile) {
		b := t.Building
		if b == "" {
			return
		}
		switch b {
		case "hotel", "mall", "expo", "concert", "landmark", "marina":
		default:
			return
		}
		st := a.Status[i]
		if st == nil || !st.Active {
			return
		}
		switch b {
		case "hotel":
			ta.Hotels++
			ta.HotelCapacity += 40
		case "mall":
			ta.Malls++
			appeal += 14 + nearbyPlazaOrParkBonus(w, a, i)*0.4
		case "expo":
			ta.Expos++
			appeal += 20 + nearbyPlazaOrParkBonus(w, a, i)*0.5
		case "concert":
			ta.Concerts++
			appeal += 18 + nearbyPlazaOrParkBonus(w, a, i)*0.5
		case "landmark":
			ta.Landmarks++
			landmarkCount++
			mult := 1.0
			if landmarkCount == 2 {
				mult = 0.6
			} else if landmarkCount >= 3 {
				mult = 0.35
			}
			appeal += (28 + nearbyPlazaOrParkBonus(w, a, i)*0.6) * mult
		case "marina":
			ta.Marinas++
			appeal += 12 + nearbyPlazaOrParkBonus(w, a, i)*0.3
		}
	})
	ta.Appeal = round1(math.Min(100, appeal))
	for _, ev := range w.ScheduledEvents {
		if ev.Status == "scheduled" && ev.Month >= w.Month {
			ta.UpcomingEvents = append(ta.UpcomingEvents, ev)
		}
	}
	return ta
}

func componentTransitLines(a *Analysis, comp int) int {
	if comp < 0 {
		return 0
	}
	count := 0
	for _, l := range a.Lines {
		if l.Fleet <= 0 {
			continue
		}
		for _, s := range l.Stations {
			if st := a.Status[s]; st != nil && st.Component == comp {
				count++
				break
			}
		}
	}
	return count
}

func StepTourism(w *World, a *Analysis, transport *TransportReport, civic *CivicReport, pollution *PollutionReport, shopRevenue float64, goods *GoodsReport) (*TourismReport, float64, float64) {
	ta := a.Tourism
	if ta == nil {
		ta = AnalyzeTourism(w, a)
	}
	hasTourismInfra := ta.Hotels > 0 || ta.Malls > 0 || ta.Expos > 0 || ta.Concerts > 0 || ta.Landmarks > 0 || ta.Marinas > 0 || len(ta.UpcomingEvents) > 0
	if !hasTourismInfra {
		return &TourismReport{Reputation: w.TourismReputation, CompletedEvents: []ScheduledEvent{}}, 0, 0
	}

	if w.TourismReputation == 0 {
		w.TourismReputation = 50
	}

	accessFactor := 0.25
	if a.External {
		accessFactor += 0.35
	}
	activeTransitLines := 0
	for _, l := range a.Lines {
		if l.Fleet > 0 {
			activeTransitLines++
		}
	}
	accessFactor += math.Min(0.35, float64(activeTransitLines)*0.12)

	airports, privateJets := 0, 0
	w.ForEachActiveTile(func(i int, t *Tile) {
		b := t.Building
		if b != "airport" && b != "privateJet" {
			return
		}
		st := a.Status[i]
		if st == nil || !st.Active {
			return
		}
		if b == "airport" {
			airports++
		} else {
			privateJets++
		}
	})
	accessFactor += math.Min(0.45, float64(airports)*0.30)

	cleanFactor := 1.0
	if pollution != nil {
		avgPoll := (pollution.Air.CityAverage + pollution.Water.CityAverage + pollution.Noise.CityAverage) / 3.0
		cleanFactor = math.Max(0.35, 1.0-avgPoll/110.0)
	}

	safetyFactor := 1.0
	if w.UnrestStage == "protest" {
		safetyFactor = 0.85
	} else if w.UnrestStage == "strike" {
		safetyFactor = 0.55
	} else if w.UnrestStage == "riot" {
		safetyFactor = 0.15
	}
	if civic != nil && a.Population > 0 {
		polShare := math.Min(1.0, civic.PoliceCovered/float64(a.Population))
		safetyFactor *= 0.75 + 0.25*polShare
	}

	repFactor := 0.4 + 0.6*(w.TourismReputation/100.0)
	overallMult := accessFactor * cleanFactor * safetyFactor * repFactor

	venueStaffRatio := 1.0
	if transport != nil && a.Jobs > 0 {
		venueStaffRatio = math.Min(1.0, math.Max(0.2, float64(transport.Served)/float64(maxInt(1, a.Jobs))*1.3))
	}

	rep := &TourismReport{
		HotelCapacity:   ta.HotelCapacity,
		Reputation:      w.TourismReputation,
		CompletedEvents: []ScheduledEvent{},
	}

	culturalDemand := int(math.Round(ta.Appeal * 1.4 * overallMult))
	marinaDemand := 0
	if ta.Marinas > 0 {
		waterQuality := 1.0
		if pollution != nil {
			waterQuality = math.Max(0.25, 1.0-pollution.Water.CityAverage/90.0)
		}
		marinaDemand = int(math.Round(float64(ta.Marinas) * 24 * overallMult * waterQuality))
	}

	thisMonth := w.Month + 1
	eventAttendees := 0
	businessVisitors := 0
	eventRevenue := 0.0
	eventCost := 0.0
	bookingSpend := 0.0
	deniedAccess := 0
	departureSurge := 0

	for idx := range w.ScheduledEvents {
		ev := &w.ScheduledEvents[idx]
		if ev.Status != "scheduled" || ev.Month != thisMonth {
			continue
		}
		st := a.Status[ev.VenueTile]
		// Verify the exact booked venue building still stands and is active!
		if st == nil || !st.Active || w.TileAt(ev.VenueTile).Building != Key(ev.VenueType) || w.UnrestStage == "riot" {
			ev.Status = "cancelled"
			w.TourismReputation = math.Max(10, w.TourismReputation-8)
			rep.CompletedEvents = append(rep.CompletedEvents, *ev)
			continue
		}
		venueCap := 180
		ticketPrice := 6.5
		if ev.VenueType == "expo" {
			venueCap = 220
			ticketPrice = 9.0
		}
		// Venue's own road component connectivity + transit lines determine arrival capacity!
		localLines := componentTransitLines(a, st.Component)
		localExt := st.Component >= 0 && a.Groups[st.Component].External
		transportCap := 45 + localLines*95 + airports*110
		if localExt {
			transportCap += 85
		}
		venueAccess := overallMult
		if !localExt && localLines == 0 {
			venueAccess *= 0.45
		}
		rawDemand := int(math.Round(float64(venueCap) * math.Min(1.0, venueAccess*1.15) * venueStaffRatio))
		attending := minInt(venueCap, minInt(rawDemand, transportCap))
		if rawDemand > transportCap {
			deniedAccess += rawDemand - transportCap
		}
		ev.Attendees = attending
		ev.Revenue = math.Round(float64(attending)*ticketPrice*10) / 10
		ev.Status = "completed"
		eventAttendees += attending
		if ev.VenueType == "expo" {
			businessVisitors += int(math.Round(float64(attending) * 0.7))
		}
		departureSurge += attending
		eventRevenue += ev.Revenue
		eventCost += math.Round(float64(attending) * 1.2)
		bookingSpend += ev.BookingCost
		rep.CompletedEvents = append(rep.CompletedEvents, *ev)

		if attending >= venueCap/2 {
			w.TourismReputation = math.Min(100, w.TourismReputation+3.5)
		} else {
			w.TourismReputation = math.Max(10, w.TourismReputation-2.0)
		}
	}

	mallRevenue := 0.0
	mallGoodsSold := 0.0
	mallRedirected := 0.0
	if ta.Malls > 0 {
		customerDemand := float64(a.Population)*0.08 + float64(culturalDemand+eventAttendees)*0.05
		maxMallGoods := math.Min(float64(ta.Malls)*10*venueStaffRatio, customerDemand)

		remaining := maxMallGoods
		perMall := maxMallGoods / float64(ta.Malls)
		w.ForEachActiveTile(func(i int, t *Tile) {
			if t.Building == "mall" && a.Status[i] != nil && a.Status[i].Active {
				got := deliverGoods(w, a, goods, i, math.Min(perMall, remaining), "mall", true, -1)
				mallGoodsSold += got
				remaining -= got
			}
		})
		mallRevenue = mallGoodsSold * 11.0
		// Cap shop redirection to actual small-shop revenue so mall competition cannot deduct from taxes!
		if shopRevenue > 0 && mallGoodsSold > 0 {
			mallRedirected = math.Round(math.Min(shopRevenue*0.35, mallRevenue*0.22)*10) / 10
		}
	}

	premiumVisitors := 0
	if privateJets > 0 && (ta.Landmarks > 0 || ta.Expos > 0 || ta.Concerts > 0 || ta.Marinas > 0) && safetyFactor >= 0.7 {
		premiumVisitors = int(math.Round(float64(privateJets) * 10 * overallMult))
	}

	totalVisitors := culturalDemand + marinaDemand + eventAttendees + premiumVisitors
	overnightDemand := int(math.Round(float64(culturalDemand)*0.4 + float64(businessVisitors)*0.85 + float64(premiumVisitors)*0.9))
	overnightGuests := minInt(ta.HotelCapacity, overnightDemand)
	dayTrippers := maxInt(0, totalVisitors-overnightGuests)

	hotelRevenue := float64(overnightGuests) * 7.5
	daySpend := float64(dayTrippers) * 2.4
	marinaRevenue := float64(marinaDemand) * 4.0
	vipRevenue := float64(premiumVisitors) * 28.0
	totalRevenue := math.Round((hotelRevenue+daySpend+marinaRevenue+vipRevenue+eventRevenue+mallRevenue)*10) / 10

	targetRep := clamp100(30 + ta.Appeal*0.35 + cleanFactor*25 + safetyFactor*20 - float64(deniedAccess)*0.2)
	w.TourismReputation = round1(clamp100(w.TourismReputation + (targetRep-w.TourismReputation)*0.15))

	rep.Tourists = totalVisitors
	rep.OvernightGuests = overnightGuests
	rep.DayTrippers = dayTrippers
	rep.BusinessVisitors = businessVisitors
	rep.EventAttendees = eventAttendees
	rep.PremiumVisitors = premiumVisitors
	rep.DeniedAccess = deniedAccess
	rep.DepartureSurge = departureSurge
	rep.Revenue = totalRevenue
	rep.OperatingCost = eventCost
	rep.BookingSpend = bookingSpend
	rep.MallGoodsSold = round1(mallGoodsSold)
	rep.MallRedirectedShops = mallRedirected
	rep.Reputation = w.TourismReputation

	return rep, totalRevenue - eventCost, mallRedirected
}

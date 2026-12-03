package main

// These are current road-access diagnostics, not demand allocations. An occupied
// household can receive food despite a utility outage; a store must be operating
// to collect it. Empty homes, future zones and inactive stores are not recipients.
type FarmDeliveryAccess struct {
	Homes        bool   `json:"homes"`
	Stores       bool   `json:"stores"`
	ExampleHome  int    `json:"exampleHome"`
	ExampleStore int    `json:"exampleStore"`
	Isolated     bool   `json:"isolated"`
	ServiceReady bool   `json:"serviceReady"`
	Reason       string `json:"reason"`
}

func AnalyzeFarmDeliveryAccess(w *World, a *Analysis) map[int]FarmDeliveryAccess {
	type recipients struct {
		home, store       int
		hasHome, hasStore bool
	}
	byComponent := map[int]recipients{}
	anyRecipients := false
	for i, st := range a.Status {
		t := w.TileAt(i)
		home := t.Building == "home" && t.Pop > 0
		store := t.Building == "foodStore" && st.Active
		if !home && !store {
			continue
		}
		anyRecipients = true
		for _, front := range goodsEntrances(w, i) {
			c := a.RoadLabel(front)
			if c < 0 {
				continue
			}
			recipients := byComponent[c]
			if home && (!recipients.hasHome || i < recipients.home) {
				recipients.hasHome = true
				recipients.home = i
			}
			if store && (!recipients.hasStore || i < recipients.store) {
				recipients.hasStore = true
				recipients.store = i
			}
			byComponent[c] = recipients
		}
	}
	result := map[int]FarmDeliveryAccess{}
	for i, st := range a.Status {
		if w.TileAt(i).Building != "farm" {
			continue
		}
		d := FarmDeliveryAccess{ExampleHome: -1, ExampleStore: -1, ServiceReady: st.Active}
		for _, front := range goodsEntrances(w, i) {
			c := a.RoadLabel(front)
			if c < 0 {
				continue
			}
			recipients := byComponent[c]
			if recipients.hasHome {
				d.Homes = true
				if d.ExampleHome < 0 || recipients.home < d.ExampleHome {
					d.ExampleHome = recipients.home
				}
			}
			if recipients.hasStore {
				d.Stores = true
				if d.ExampleStore < 0 || recipients.store < d.ExampleStore {
					d.ExampleStore = recipients.store
				}
			}
		}
		d.Isolated = anyRecipients && !d.Homes && !d.Stores
		switch {
		case d.Isolated:
			d.Reason = "DELIVERY ISOLATED: no road route to occupied homes or operating food stores. Reconnect the farm's road network; local services alone do not move harvest."
		case !anyRecipients:
			d.Reason = "No occupied homes or operating food stores yet. Build recipients or restore store services."
		case !d.ServiceReady:
			d.Reason = "Road recipients are reachable; restore farm services before shipping harvest."
		default:
			d.Reason = "Road recipients are reachable. Stock, competing sources and food-store capacity determine actual deliveries."
		}
		result[i] = d
	}
	return result
}

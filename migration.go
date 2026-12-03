package main

type HomeMigration struct {
	Arrived   int            `json:"arrived"`
	Departed  int            `json:"departed"`
	Displaced int            `json:"displaced"`
	Causes    map[string]int `json:"causes"`
}
type MigrationReport struct {
	Before    int                    `json:"before"`
	After     int                    `json:"after"`
	Arrived   int                    `json:"arrived"`
	Departed  int                    `json:"departed"`
	Displaced int                    `json:"displaced"`
	Causes    map[string]int         `json:"causes"`
	Homes     map[int]*HomeMigration `json:"homes"`
}

var migrationCauses = map[string]bool{"No road access": true, "Power shortfall": true, "Water shortfall": true, "Sewage treatment": true, "Food shortage": true, "High residential tax": true, "Unreachable jobs": true, "Fire displacement": true, "Severe pollution": true, "Civil unrest": true}

func NewMigration(before int) *MigrationReport {
	return &MigrationReport{Before: before, Causes: map[string]int{}, Homes: map[int]*HomeMigration{}}
}
func homeMovement(r *MigrationReport, i int) *HomeMigration {
	h := r.Homes[i]
	if h == nil {
		h = &HomeMigration{Causes: map[string]int{}}
		r.Homes[i] = h
	}
	return h
}
func RecordArrival(r *MigrationReport, i, n int) {
	if n <= 0 {
		return
	}
	r.Arrived += n
	homeMovement(r, i).Arrived += n
}
func RecordDeparture(r *MigrationReport, i, n int, cause string) {
	if n <= 0 {
		return
	}
	r.Departed += n
	r.Causes[cause] += n
	h := homeMovement(r, i)
	h.Departed += n
	h.Causes[cause] += n
}
func RecordDisplacement(r *MigrationReport, i, n int) {
	if n <= 0 {
		return
	}
	r.Displaced += n
	r.Causes["Fire displacement"] += n
	h := homeMovement(r, i)
	h.Displaced += n
	h.Causes["Fire displacement"] += n
}
func departureCause(s *Status, w *World) string {
	switch {
	case !s.Road:
		return "No road access"
	case !s.Power:
		return "Power shortfall"
	case !s.Water:
		return "Water shortfall"
	case !s.Sewer:
		return "Sewage treatment"
	case w.Food < 1:
		return "Food shortage"
	case w.Tax > 18:
		return "High residential tax"
	default:
		return "Unreachable jobs"
	}
}
func validMigration(r *MigrationReport) bool {
	return validMigrationInGrid(&World{Size: DefaultMapSize}, r)
}
func validMigrationInGrid(w *World, r *MigrationReport) bool {
	if r == nil {
		return true
	}
	if r.Before < 0 || r.After < 0 || r.Arrived < 0 || r.Departed < 0 || r.Displaced < 0 || r.After != r.Before+r.Arrived-r.Departed-r.Displaced || r.Causes == nil || r.Homes == nil || len(r.Homes) > w.CellCount() {
		return false
	}
	a, d, f, causes := 0, 0, 0, 0
	for cause, n := range r.Causes {
		if !migrationCauses[cause] || n < 0 {
			return false
		}
		causes += n
	}
	for i, h := range r.Homes {
		if !w.validTile(i) || h == nil || h.Arrived < 0 || h.Departed < 0 || h.Displaced < 0 || h.Causes == nil {
			return false
		}
		a += h.Arrived
		d += h.Departed
		f += h.Displaced
		sum := 0
		for cause, n := range h.Causes {
			if !migrationCauses[cause] || n < 0 {
				return false
			}
			sum += n
		}
		if sum != h.Departed+h.Displaced {
			return false
		}
	}
	return a == r.Arrived && d == r.Departed && f == r.Displaced && causes == d+f
}

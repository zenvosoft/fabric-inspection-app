package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"zenvosoft.com/fabric-inspection-app/internal/platform/audit"
	"zenvosoft.com/fabric-inspection-app/internal/platform/fault"
	"zenvosoft.com/fabric-inspection-app/internal/platform/store"
)

// DeliveryRow is a delivery with the figures of its rolls.
type DeliveryRow struct {
	Delivery
	Rolls     int
	Need      int // rolls to inspect
	Chosen    int
	Inspected int
	Rejected  int
	Points    int64
	Area      float64 // of the inspected rolls
	TicketM   float64 // of the inspected rolls
	MeasuredM float64
}

// Rate is the average of the inspected rolls: all points ÷ all area, so that a
// long roll counts more than a short one.
func (d DeliveryRow) Rate() float64 { return Rate(d.Points, d.Area) }

// MissingM is ticket length − measured length of the inspected rolls.
func (d DeliveryRow) MissingM() float64 { return d.TicketM - d.MeasuredM }

// Ready reports whether enough rolls and all chosen rolls were inspected.
func (d DeliveryRow) Ready() bool {
	return d.Rolls > 0 && d.Inspected >= d.Need && d.Inspected >= d.Chosen
}

// Advice is what the limits say about the delivery, "" while it is not ready.
func (d DeliveryRow) Advice() string {
	switch {
	case !d.Ready():
		return ""
	case d.Rate() > d.Limits.MaxLot+1e-9 || d.Rejected > 0:
		return Rejected
	}
	return Accepted
}

// AdviceText explains the advice.
func (d DeliveryRow) AdviceText() string {
	switch {
	case d.Rolls == 0:
		return "Add the rolls of the packing list."
	case !d.Ready():
		return fmt.Sprintf("%d of %d rolls are inspected.", d.Inspected, max(d.Need, d.Chosen))
	case d.Rate() > d.Limits.MaxLot+1e-9:
		return fmt.Sprintf("The average of %.1f points is above the limit of %g.", d.Rate(), d.Limits.MaxLot)
	case d.Rejected > 0:
		return fmt.Sprintf("The average is within the limit, but %d of the inspected rolls are rejected. Inspect more rolls, or return these.", d.Rejected)
	}
	return "The average and all inspected rolls are within the limits."
}

// StateText is the state in words.
func (d DeliveryRow) StateText() string {
	switch {
	case d.Decision == Accepted:
		return "Accepted"
	case d.Decision == Rejected:
		return "Rejected"
	case d.Ready():
		return "To decide"
	case d.Inspected > 0 || d.Chosen > 0:
		return "In inspection"
	}
	return "Received"
}

// StateKind is the badge colour.
func (d DeliveryRow) StateKind() string {
	switch d.StateText() {
	case "Accepted":
		return "good"
	case "Rejected":
		return "bad"
	case "To decide":
		return "warn"
	case "In inspection":
		return "info"
	}
	return "muted"
}

func (s *Service) deliveryRows(tx *store.Tx, keep func(Delivery) bool) []DeliveryRow {
	rolls := map[int64][]RollRow{}
	for _, r := range s.rollRows(tx, nil) {
		rolls[r.DeliveryID] = append(rolls[r.DeliveryID], r)
	}
	var out []DeliveryRow
	for _, d := range s.deliveries.List(tx, keep) {
		row := DeliveryRow{Delivery: d, Rolls: len(rolls[d.ID])}
		row.Need = SampleSize(row.Rolls, d.Limits.SamplePct)
		for _, r := range rolls[d.ID] {
			if r.Sample {
				row.Chosen++
			}
			if r.Status != RollDone {
				continue
			}
			row.Inspected++
			row.Points += r.Points
			row.Area += r.Area()
			row.TicketM += r.LengthM
			row.MeasuredM += r.MeasuredM
			if r.Result() == Rejected {
				row.Rejected++
			}
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Received.After(out[b].Received) })
	return out
}

// Deliveries searches the deliveries. state is "" for undecided ones, accepted,
// rejected or all.
func (s *Service) Deliveries(q, state string) ([]DeliveryRow, error) {
	var out []DeliveryRow
	err := s.db.View(func(tx *store.Tx) error {
		out = s.deliveryRows(tx, func(d Delivery) bool {
			return (state == "all" || d.Decision == state) && has(d.Number+" "+d.Supplier+" "+d.Fabric+" "+d.Color, q)
		})
		return nil
	})
	return out, err
}

// ShadeGroup counts the inspected rolls of a shade and dye lot.
type ShadeGroup struct {
	Lot, Shade string
	Rolls      int
	Metres     float64
}

// DeliveryView is everything on a delivery's page.
type DeliveryView struct {
	DeliveryRow
	List    []RollRow
	Shades  []ShadeGroup
	Defects []TypeSum
	History []audit.Entry
}

// DeliveryByID returns a delivery with its rolls.
func (s *Service) DeliveryByID(id int64) (DeliveryView, error) {
	var v DeliveryView
	err := s.db.View(func(tx *store.Tx) error {
		if _, err := s.deliveries.Get(tx, id); err != nil {
			return err
		}
		v.DeliveryRow = s.deliveryRows(tx, func(d Delivery) bool { return d.ID == id })[0]
		v.List = s.rollRows(tx, func(r Roll) bool { return r.DeliveryID == id })
		// Rolls that wait for the inspector stand first.
		sort.SliceStable(v.List, func(a, b int) bool { return v.List[a].Sample && !v.List[b].Sample })
		groups, rolls := map[[2]string]*ShadeGroup{}, map[int64]bool{}
		for _, r := range v.List {
			rolls[r.ID] = r.Status == RollDone
			if r.Status != RollDone {
				continue
			}
			k := [2]string{r.Lot, r.Shade}
			if groups[k] == nil {
				groups[k] = &ShadeGroup{Lot: r.Lot, Shade: r.Shade}
			}
			groups[k].Rolls++
			groups[k].Metres += r.MeasuredM
		}
		for _, g := range groups {
			v.Shades = append(v.Shades, *g)
		}
		sort.Slice(v.Shades, func(a, b int) bool {
			if v.Shades[a].Lot != v.Shades[b].Lot {
				return v.Shades[a].Lot < v.Shades[b].Lot
			}
			return v.Shades[a].Shade < v.Shades[b].Shade
		})
		v.Defects = s.typeSums(tx, rolls)
		v.History = s.audit.For(tx, "delivery", id)
		return nil
	})
	return v, err
}

func (s *Service) openDelivery(tx *store.Tx, id int64) (Delivery, error) {
	d, err := s.deliveries.Get(tx, id)
	if err == nil && d.Decision != "" {
		err = fault.Invalid("", "Delivery %s is decided. A manager can take the decision back.", d.Number)
	}
	return d, err
}

// SaveDelivery adds a delivery (id 0) or changes one. The limits are copied
// when they are chosen; the scoring scale when the delivery is created.
func (s *Service) SaveDelivery(actor string, id int64, in Delivery) (int64, error) {
	in.Number = code(in.Number)
	err := s.db.Update(func(tx *store.Tx) error {
		if _, dup := s.deliveries.First(tx, func(d Delivery) bool { return d.Number == in.Number && d.ID != id }); dup {
			return fault.Invalid("number", "Delivery %s exists already.", in.Number)
		}
		set, err := s.limits.Get(tx, in.LimitSetID)
		if err != nil {
			return fault.Invalid("limit_set_id", "Choose the limits.")
		}
		action := "changed"
		if id == 0 {
			if !set.Active {
				return fault.Invalid("limit_set_id", "These limits are not in use.")
			}
			action = "created"
			in.LimitName, in.Limits, in.Scale = set.Name, set.Limits, s.currentSettings(tx).Scale
			err = s.deliveries.Insert(tx, &in)
		} else {
			var old Delivery
			if old, err = s.openDelivery(tx, id); err != nil {
				return err
			}
			if old.WidthCM != in.WidthCM && s.rolls.Count(tx, func(r Roll) bool { return r.DeliveryID == id && r.Status != RollWaiting }) > 0 {
				return fault.Invalid("width_cm", "Rolls were inspected with this width already.")
			}
			in.Meta, in.Scale, in.LimitName, in.Limits = old.Meta, old.Scale, old.LimitName, old.Limits
			if old.LimitSetID != in.LimitSetID {
				in.LimitName, in.Limits = set.Name, set.Limits
			}
			err = s.deliveries.Update(tx, &in)
		}
		if err != nil {
			return err
		}
		return s.audit.Add(tx, actor, action, "delivery", in.ID, fmt.Sprintf("%s, %s, %s %s, %g cm, limits %s (%s)", in.Number, in.Supplier, in.Fabric, in.Color, in.WidthCM, in.LimitName, in.Limits.text()))
	})
	return in.ID, err
}

// DeleteDelivery removes a delivery that was entered by mistake, with its
// rolls, as long as no inspection began.
func (s *Service) DeleteDelivery(actor string, id int64) error {
	return s.db.Update(func(tx *store.Tx) error {
		d, err := s.openDelivery(tx, id)
		if err != nil {
			return err
		}
		rolls := s.rolls.List(tx, func(r Roll) bool { return r.DeliveryID == id })
		for _, r := range rolls {
			if r.Status != RollWaiting {
				return fault.Invalid("", "Roll %s was inspected. The delivery cannot be deleted.", r.Number)
			}
			if err := s.rolls.Delete(tx, r.ID); err != nil {
				return err
			}
		}
		if err := s.deliveries.Delete(tx, id); err != nil {
			return err
		}
		return s.audit.Add(tx, actor, "deleted", "delivery", id, fmt.Sprintf("%s with %d rolls", d.Number, len(rolls)))
	})
}

// Decide accepts or rejects a delivery. A decision against the advice needs a
// reason. An empty decision takes the last one back, also with a reason.
func (s *Service) Decide(actor string, id int64, decision, reason string) error {
	return s.db.Update(func(tx *store.Tx) error {
		d, err := s.deliveries.Get(tx, id)
		if err != nil {
			return err
		}
		if decision == "" {
			if d.Decision == "" {
				return fault.Invalid("", "The delivery is not decided.")
			}
			if reason == "" {
				return fault.Invalid("reason", "Give the reason why the decision is taken back.")
			}
			was := d.Decision
			d.Decision, d.Reason, d.DecidedBy, d.DecidedAt = "", "", "", time.Time{}
			if err := s.deliveries.Update(tx, &d); err != nil {
				return err
			}
			return s.audit.Add(tx, actor, "took the decision back", "delivery", id, "was "+was+": "+reason)
		}
		if d.Decision != "" {
			return fault.Invalid("", "Delivery %s is decided already.", d.Number)
		}
		row := s.deliveryRows(tx, func(x Delivery) bool { return x.ID == id })[0]
		if s.rolls.Count(tx, func(r Roll) bool { return r.DeliveryID == id && r.Status == RollRunning }) > 0 {
			return fault.Invalid("", "A roll of this delivery is still on the machine.")
		}
		if row.Inspected == 0 {
			return fault.Invalid("", "No roll of this delivery was inspected.")
		}
		if decision != row.Advice() && reason == "" {
			return fault.Invalid("reason", "This decision differs from the result of the inspection. Give the reason.")
		}
		d.Decision, d.Reason, d.DecidedBy, d.DecidedAt = decision, reason, actor, time.Now().UTC()
		if err := s.deliveries.Update(tx, &d); err != nil {
			return err
		}
		return s.audit.Add(tx, actor, decision, "delivery", id, strings.TrimSpace(fmt.Sprintf("%.1f points per %s, %d of %d inspected rolls rejected. %s", row.Rate(), d.Scale.AreaUnit(), row.Rejected, row.Inspected, reason)))
	})
}

// TypeSum adds up one type of defect.
type TypeSum struct {
	Name   string
	Count  int
	Points int64
	Share  float64 // of all points
}

// typeSums adds up the defects of the rolls that are true in the map. The
// points are those of the single defects, before the limit of four per yard.
func (s *Service) typeSums(tx *store.Tx, rolls map[int64]bool) []TypeSum {
	sums := map[int64]*TypeSum{}
	total := int64(0)
	for _, d := range s.defects.List(tx, func(d Defect) bool { return rolls[d.RollID] }) {
		if sums[d.TypeID] == nil {
			t, _ := s.types.Get(tx, d.TypeID)
			sums[d.TypeID] = &TypeSum{Name: t.Name}
		}
		sums[d.TypeID].Count++
		sums[d.TypeID].Points += d.Points
		total += d.Points
	}
	var out []TypeSum
	for _, t := range sums {
		t.Share = Percent(float64(t.Points), float64(total))
		out = append(out, *t)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Points != out[b].Points {
			return out[a].Points > out[b].Points
		}
		return out[a].Name < out[b].Name
	})
	return out
}

// SupplierSum is the result of a supplier in a period.
type SupplierSum struct {
	Name                string
	Deliveries, Refused int // decided ones
	Rolls, Rejected     int
	Metres, MissingM    float64
	points              [2]int64   // per 100 yd² and per 100 m²
	area                [2]float64 // of the same
}

// scaleIndex is the place of a scale in points and area.
func scaleIndex(metric bool) int {
	if metric {
		return 1
	}
	return 0
}

// RateYards is the average per 100 yd² of the deliveries scored that way.
func (s SupplierSum) RateYards() float64 { return Rate(s.points[0], s.area[0]) }

// RateMetres is the average per 100 m² of the deliveries scored that way.
func (s SupplierSum) RateMetres() float64 { return Rate(s.points[1], s.area[1]) }

// RejectPct is rejected ÷ inspected rolls × 100.
func (s SupplierSum) RejectPct() float64 { return Percent(float64(s.Rejected), float64(s.Rolls)) }

// Report is the inspection result of a period.
type Report struct {
	Total     SupplierSum
	Suppliers []SupplierSum
	Types     []TypeSum
	Rolls     []RollRow
}

// Report adds up the rolls inspected between two days, both inclusive.
func (s *Service) Report(from, to time.Time, supplier string) (Report, error) {
	var out Report
	inside := func(t time.Time) bool {
		return !t.IsZero() && !t.Before(from) && t.Before(to.AddDate(0, 0, 1))
	}
	err := s.db.View(func(tx *store.Tx) error {
		sums, used := map[string]*SupplierSum{}, map[int64]bool{}
		get := func(name string) *SupplierSum {
			if sums[name] == nil {
				sums[name] = &SupplierSum{Name: name}
			}
			return sums[name]
		}
		for _, r := range s.rollRows(tx, func(r Roll) bool { return r.Status == RollDone && inside(r.DoneAt) }) {
			if supplier != "" && r.Delivery.Supplier != supplier {
				continue
			}
			used[r.ID] = true
			out.Rolls = append(out.Rolls, r)
			for _, x := range []*SupplierSum{get(r.Delivery.Supplier), &out.Total} {
				x.Rolls++
				if r.Result() == Rejected {
					x.Rejected++
				}
				x.Metres += r.MeasuredM
				x.MissingM += r.LengthM - r.MeasuredM
				i := scaleIndex(r.Delivery.Scale.Metric)
				x.points[i] += r.Points
				x.area[i] += r.Area()
			}
		}
		for _, d := range s.deliveries.List(tx, func(d Delivery) bool { return d.Decision != "" && inside(d.DecidedAt) }) {
			if supplier != "" && d.Supplier != supplier {
				continue
			}
			for _, x := range []*SupplierSum{get(d.Supplier), &out.Total} {
				x.Deliveries++
				if d.Decision == Rejected {
					x.Refused++
				}
			}
		}
		for _, x := range sums {
			out.Suppliers = append(out.Suppliers, *x)
		}
		sort.Slice(out.Suppliers, func(a, b int) bool { return out.Suppliers[a].Name < out.Suppliers[b].Name })
		sort.SliceStable(out.Rolls, func(a, b int) bool { return out.Rolls[a].DoneAt.After(out.Rolls[b].DoneAt) })
		out.Types = s.typeSums(tx, used)
		return nil
	})
	return out, err
}

// Suppliers lists the names that were used, for the forms.
func (s *Service) Suppliers() ([]string, error) {
	seen := map[string]bool{}
	var out []string
	err := s.db.View(func(tx *store.Tx) error {
		for _, d := range s.deliveries.List(tx, nil) {
			if !seen[d.Supplier] {
				seen[d.Supplier] = true
				out = append(out, d.Supplier)
			}
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// Dashboard is the inspection at a glance.
type Dashboard struct {
	Running  []RollRow
	Todo     []RollRow
	Decide   []DeliveryRow
	Open     []DeliveryRow
	Today    int // rolls finished today
	TodayM   float64
	Rejected int // of them
}

// Dashboard collects the overview.
func (s *Service) Dashboard() (Dashboard, error) {
	var d Dashboard
	err := s.db.View(func(tx *store.Tx) error {
		today := Today()
		for _, r := range s.rollRows(tx, nil) {
			switch {
			case r.Status == RollRunning:
				d.Running = append(d.Running, r)
			case r.Status == RollWaiting && r.Sample && r.Delivery.Decision == "":
				d.Todo = append(d.Todo, r)
			case r.Status == RollDone && !r.DoneAt.Before(today):
				d.Today++
				d.TodayM += r.MeasuredM
				if r.Result() == Rejected {
					d.Rejected++
				}
			}
		}
		for _, x := range s.deliveryRows(tx, func(x Delivery) bool { return x.Decision == "" }) {
			if x.Ready() {
				d.Decide = append(d.Decide, x)
			} else {
				d.Open = append(d.Open, x)
			}
		}
		return nil
	})
	return d, err
}

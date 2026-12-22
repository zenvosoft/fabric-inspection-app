package domain

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"zenvosoft.com/fabric-inspection-app/internal/platform/audit"
	"zenvosoft.com/fabric-inspection-app/internal/platform/fault"
	"zenvosoft.com/fabric-inspection-app/internal/platform/store"
)

// RollRow is a roll with its score.
type RollRow struct {
	Roll
	Delivery Delivery
	Defects  int
	Points   int64
	Zones    map[int]int64
}

// Length is the measured length, or the length on the ticket until then.
func (r RollRow) Length() float64 {
	if r.MeasuredM > 0 {
		return r.MeasuredM
	}
	return r.LengthM
}

// Width is the average measured width, or the ordered width until then.
func (r RollRow) Width() float64 {
	sum := 0.0
	for _, w := range r.Widths {
		sum += w
	}
	if len(r.Widths) == 0 {
		return r.Delivery.WidthCM
	}
	return sum / float64(len(r.Widths))
}

// Narrowest is the smallest measured width.
func (r RollRow) Narrowest() float64 {
	v := r.Width()
	for _, w := range r.Widths {
		v = min(v, w)
	}
	return v
}

// Area is the area in units of 100 yd² or 100 m².
func (r RollRow) Area() float64 { return r.Delivery.Scale.Area(r.Length(), r.Width()) }

// Rate is the points per 100 yd² or 100 m².
func (r RollRow) Rate() float64 { return Rate(r.Points, r.Area()) }

// ShortPct is (ticket − measured) ÷ ticket × 100. It is below 0 for a roll that
// is longer than its ticket.
func (r RollRow) ShortPct() float64 {
	if r.MeasuredM == 0 {
		return 0
	}
	return Percent(r.LengthM-r.MeasuredM, r.LengthM)
}

// Failures lists the limits that the roll breaks.
func (r RollRow) Failures() []string {
	var out []string
	l := r.Delivery.Limits
	if r.Status != RollDone {
		return nil
	}
	const eps = 1e-9
	if r.Rate() > l.MaxRoll+eps {
		out = append(out, fmt.Sprintf("%.1f points per %s, limit %g", r.Rate(), r.Delivery.Scale.AreaUnit(), l.MaxRoll))
	}
	if r.ShortPct() > l.ShortPct+eps {
		out = append(out, fmt.Sprintf("%.1f %% too short, limit %g %%", r.ShortPct(), l.ShortPct))
	}
	if gap := r.Delivery.WidthCM - r.Narrowest(); gap > l.NarrowCM+eps {
		out = append(out, fmt.Sprintf("%.1f cm too narrow, limit %g cm", gap, l.NarrowCM))
	}
	return out
}

// Result is accepted or rejected for an inspected roll, "" before.
func (r RollRow) Result() string {
	switch {
	case r.Status != RollDone:
		return ""
	case r.Override != "":
		return r.Override
	case len(r.Failures()) > 0:
		return Rejected
	}
	return Accepted
}

// StateText is the state in words.
func (r RollRow) StateText() string {
	switch r.Result() {
	case Accepted:
		if r.Override != "" {
			return "Accepted by manager"
		}
		return "Accepted"
	case Rejected:
		return "Rejected"
	}
	switch {
	case r.Status == RollRunning:
		return "On the machine"
	case r.Sample:
		return "To inspect"
	}
	return "Not inspected"
}

// StateKind is the badge colour.
func (r RollRow) StateKind() string {
	switch {
	case r.Result() == Accepted && r.Override == "":
		return "good"
	case r.Result() == Accepted || r.Status == RollRunning:
		return "warn"
	case r.Result() == Rejected:
		return "bad"
	case r.Sample:
		return "info"
	}
	return "muted"
}

func (s *Service) rollRows(tx *store.Tx, keep func(Roll) bool) []RollRow {
	deliveries := map[int64]Delivery{}
	for _, d := range s.deliveries.List(tx, nil) {
		deliveries[d.ID] = d
	}
	marks := map[int64][]Mark{}
	for _, d := range s.defects.List(tx, nil) {
		marks[d.RollID] = append(marks[d.RollID], Mark{At: d.At, Until: d.Until, Points: d.Points})
	}
	var out []RollRow
	for _, r := range s.rolls.List(tx, keep) {
		row := RollRow{Roll: r, Delivery: deliveries[r.DeliveryID], Defects: len(marks[r.ID])}
		row.Zones = row.Delivery.Scale.Zones(marks[r.ID])
		row.Points = Total(row.Zones)
		out = append(out, row)
	}
	return out
}

// Rolls searches the rolls. state is a roll state, "todo" for chosen rolls that
// are not finished, accepted or rejected.
func (s *Service) Rolls(q, state string) ([]RollRow, error) {
	var out []RollRow
	err := s.db.View(func(tx *store.Tx) error {
		for _, r := range s.rollRows(tx, nil) {
			ok := true
			switch state {
			case "":
			case "todo":
				ok = r.Sample && r.Status != RollDone && r.Delivery.Decision == ""
			case Accepted, Rejected:
				ok = r.Result() == state
			default:
				ok = r.Status == state
			}
			if ok && has(r.Number+" "+r.Lot+" "+r.Delivery.Number+" "+r.Delivery.Supplier+" "+r.Delivery.Fabric+" "+r.Delivery.Color, q) {
				out = append(out, r)
			}
		}
		return nil
	})
	return out, err
}

// DefectRow is a defect with its type.
type DefectRow struct {
	Defect
	Type DefectType
}

// Pattern is a regularity that points to a cause in a machine.
type Pattern struct{ Type, Text string }

// RollView is everything on a roll's page.
type RollView struct {
	RollRow
	List     []DefectRow // in the order of the roll
	Patterns []Pattern
	History  []audit.Entry
}

// RollByID returns a roll with its defects.
func (s *Service) RollByID(id int64) (RollView, error) {
	var v RollView
	err := s.db.View(func(tx *store.Tx) error {
		if _, err := s.rolls.Get(tx, id); err != nil {
			return err
		}
		v.RollRow = s.rollRows(tx, func(r Roll) bool { return r.ID == id })[0]
		at, across := map[string][]float64{}, map[string][]float64{}
		for _, d := range s.defects.List(tx, func(d Defect) bool { return d.RollID == id }) {
			row := DefectRow{Defect: d}
			row.Type, _ = s.types.Get(tx, d.TypeID)
			v.List = append(v.List, row)
			at[row.Type.Name] = append(at[row.Type.Name], d.At)
			if d.AcrossCM >= 0 {
				across[row.Type.Name] = append(across[row.Type.Name], d.AcrossCM)
			}
		}
		sort.SliceStable(v.List, func(a, b int) bool { return v.List[a].At < v.List[b].At })
		names := make([]string, 0, len(at))
		for n := range at {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if every, ok := Repeat(at[n]); ok {
				v.Patterns = append(v.Patterns, Pattern{n, fmt.Sprintf("repeats about every %.2f m. Look for a roller or another turning part with this circumference.", every)})
			}
			if cm, ok := SameLine(across[n]); ok {
				v.Patterns = append(v.Patterns, Pattern{n, fmt.Sprintf("lies on one line, about %.0f cm from the left edge. Look for one needle, yarn or guide.", cm)})
			}
		}
		v.History = s.audit.For(tx, "roll", id)
		return nil
	})
	return v, err
}

// changeRoll runs fn on a roll of a delivery that is not decided yet.
func (s *Service) changeRoll(actor string, id int64, action string, fn func(tx *store.Tx, d Delivery, r *Roll) (detail string, err error)) error {
	return s.db.Update(func(tx *store.Tx) error {
		r, err := s.rolls.Get(tx, id)
		if err != nil {
			return err
		}
		d, err := s.openDelivery(tx, r.DeliveryID)
		if err != nil {
			return err
		}
		detail, err := fn(tx, d, &r)
		if err != nil {
			return err
		}
		if err := s.rolls.Update(tx, &r); err != nil {
			return err
		}
		return s.audit.Add(tx, actor, action, "roll", id, detail)
	})
}

// RollInput is a line of a packing list.
type RollInput struct {
	Number  string
	LengthM float64
	Lot     string
	Line    int // of the file, for messages
}

// AddRolls adds rolls to a delivery, all or nothing.
func (s *Service) AddRolls(actor string, deliveryID int64, list []RollInput) error {
	return s.db.Update(func(tx *store.Tx) error {
		d, err := s.openDelivery(tx, deliveryID)
		if err != nil {
			return err
		}
		there := map[string]bool{}
		for _, r := range s.rolls.List(tx, func(r Roll) bool { return r.DeliveryID == deliveryID }) {
			there[r.Number] = true
		}
		total := 0.0
		for _, in := range list {
			n := code(in.Number)
			if n == "" || len(n) > 40 || len(in.Lot) > 40 || !(in.LengthM > 0 && in.LengthM <= 10_000) {
				return fault.Invalid("text", "Line %d needs a roll number and a length up to 10000 m.", in.Line)
			}
			if there[n] {
				return fault.Invalid("text", "Line %d: roll %s is in this delivery already.", in.Line, n)
			}
			there[n] = true
			total += in.LengthM
			if err := s.rolls.Insert(tx, &Roll{DeliveryID: deliveryID, Number: n, LengthM: in.LengthM, Lot: strings.TrimSpace(in.Lot), Status: RollWaiting}); err != nil {
				return err
			}
		}
		if len(list) == 0 {
			return fault.Invalid("text", "The list has no rolls.")
		}
		return s.audit.Add(tx, actor, "added rolls", "delivery", d.ID, fmt.Sprintf("%d rolls, %.1f m", len(list), total))
	})
}

// SaveRoll corrects the ticket data of a roll.
func (s *Service) SaveRoll(actor string, id int64, number string, lengthM float64, lot, note string) error {
	return s.changeRoll(actor, id, "changed", func(tx *store.Tx, d Delivery, r *Roll) (string, error) {
		number = code(number)
		if _, dup := s.rolls.First(tx, func(x Roll) bool { return x.DeliveryID == d.ID && x.Number == number && x.ID != id }); dup {
			return "", fault.Invalid("number", "Roll %s is in this delivery already.", number)
		}
		r.Number, r.LengthM, r.Lot, r.Note = number, lengthM, lot, note
		return fmt.Sprintf("%s, %g m, lot %s", number, lengthM, lot), nil
	})
}

// DeleteRoll removes a roll that was not inspected.
func (s *Service) DeleteRoll(actor string, id int64) (deliveryID int64, err error) {
	err = s.db.Update(func(tx *store.Tx) error {
		r, err := s.rolls.Get(tx, id)
		if err != nil {
			return err
		}
		deliveryID = r.DeliveryID
		if _, err := s.openDelivery(tx, r.DeliveryID); err != nil {
			return err
		}
		if r.Status != RollWaiting || s.defects.Count(tx, func(d Defect) bool { return d.RollID == id }) > 0 {
			return fault.Invalid("", "The inspection of this roll has begun. It cannot be deleted.")
		}
		if err := s.rolls.Delete(tx, id); err != nil {
			return err
		}
		return s.audit.Add(tx, actor, "deleted a roll", "delivery", r.DeliveryID, r.Number)
	})
	return deliveryID, err
}

// DrawSample chooses rolls at random until the share of the limits is reached.
// Rolls that were chosen by hand count.
func (s *Service) DrawSample(actor string, deliveryID int64) (int, error) {
	drawn := 0
	err := s.db.Update(func(tx *store.Tx) error {
		d, err := s.openDelivery(tx, deliveryID)
		if err != nil {
			return err
		}
		rolls := s.rolls.List(tx, func(r Roll) bool { return r.DeliveryID == deliveryID })
		need := SampleSize(len(rolls), d.Limits.SamplePct)
		var rest []Roll
		for _, r := range rolls {
			if r.Sample {
				need--
			} else {
				rest = append(rest, r)
			}
		}
		if need <= 0 {
			return fault.Invalid("", "Enough rolls are chosen, or the delivery has no rolls.")
		}
		rand.Shuffle(len(rest), func(a, b int) { rest[a], rest[b] = rest[b], rest[a] })
		var names []string
		for _, r := range rest[:need] {
			r.Sample = true
			names = append(names, r.Number)
			if err := s.rolls.Update(tx, &r); err != nil {
				return err
			}
		}
		drawn = need
		return s.audit.Add(tx, actor, "drew a sample", "delivery", deliveryID, strings.Join(names, ", "))
	})
	return drawn, err
}

// Choose adds a roll to the sample or takes it out.
func (s *Service) Choose(actor string, id int64, sample bool) error {
	action := "chose for inspection"
	if !sample {
		action = "took out of the sample"
	}
	return s.changeRoll(actor, id, action, func(_ *store.Tx, _ Delivery, r *Roll) (string, error) {
		if r.Status != RollWaiting || r.Sample == sample {
			return "", fault.Invalid("", "Nothing to change. The inspection may have begun.")
		}
		r.Sample = sample
		return "", nil
	})
}

// StartRoll puts a roll on the machine.
func (s *Service) StartRoll(actor string, id int64) error {
	return s.changeRoll(actor, id, "started the inspection", func(_ *store.Tx, _ Delivery, r *Roll) (string, error) {
		if r.Status != RollWaiting {
			return "", fault.Invalid("", "The inspection of this roll began before.")
		}
		r.Status, r.Sample, r.StartedAt, r.Inspector = RollRunning, true, time.Now().UTC(), actor
		return "", nil
	})
}

// DefectInput is a defect as the inspector sees it.
type DefectInput struct {
	TypeID   int64
	At       float64
	Until    float64
	AcrossCM float64 // −1 = not measured
	SizeMM   float64
	Note     string
	Ref      string // reference of a device; sent twice, booked once
}

// AddDefect records a defect of a roll on the machine and returns its points.
func (s *Service) AddDefect(actor string, rollID int64, in DefectInput) (Defect, bool, error) {
	var out Defect
	repeated := false
	err := s.db.Update(func(tx *store.Tx) error {
		if in.Ref != "" {
			if d, ok := s.defects.First(tx, func(d Defect) bool { return d.Ref == in.Ref && d.RollID == rollID }); ok {
				out, repeated = d, true
				return nil
			}
		}
		r, err := s.rolls.Get(tx, rollID)
		if err != nil {
			return err
		}
		d, err := s.openDelivery(tx, r.DeliveryID)
		if err != nil {
			return err
		}
		if r.Status != RollRunning {
			return fault.Invalid("", "Start the inspection of roll %s first.", r.Number)
		}
		t, err := s.types.Get(tx, in.TypeID)
		if err != nil || !t.Active {
			return fault.Invalid("type_id", "Choose a defect type that is in use.")
		}
		// The ticket may be wrong, so a position a little behind its end is allowed.
		if in.At < 0 || in.At > r.LengthM*1.2 || in.Until > r.LengthM*1.2 {
			return fault.Invalid("at", "The ticket says %g m. The position cannot be right.", r.LengthM)
		}
		if in.Until != 0 && in.Until <= in.At {
			return fault.Invalid("until", "The end must be behind the start.")
		}
		if in.AcrossCM > d.WidthCM*1.2 {
			return fault.Invalid("across", "The fabric is %g cm wide.", d.WidthCM)
		}
		out = Defect{RollID: rollID, TypeID: t.ID, At: in.At, Until: in.Until, AcrossCM: in.AcrossCM, SizeMM: in.SizeMM, Note: in.Note, By: actor, Ref: in.Ref}
		out.Points = d.Scale.Points(t.Hole, in.SizeMM)
		if in.Until > 0 {
			out.Points = MaxPoints
		}
		if err := s.defects.Insert(tx, &out); err != nil {
			return err
		}
		return s.audit.Add(tx, actor, "recorded a defect", "roll", rollID, fmt.Sprintf("%s at %g m, %d points", t.Name, in.At, out.Points))
	})
	return out, repeated, err
}

// RemoveDefect deletes a wrong entry while the roll is on the machine.
func (s *Service) RemoveDefect(actor string, id int64) (rollID int64, err error) {
	err = s.db.Update(func(tx *store.Tx) error {
		d, err := s.defects.Get(tx, id)
		if err != nil {
			return err
		}
		rollID = d.RollID
		r, err := s.rolls.Get(tx, d.RollID)
		if err != nil {
			return err
		}
		if r.Status != RollRunning {
			return fault.Invalid("", "The inspection is finished. A manager can open it again.")
		}
		if err := s.defects.Delete(tx, id); err != nil {
			return err
		}
		t, _ := s.types.Get(tx, d.TypeID)
		return s.audit.Add(tx, actor, "removed a defect", "roll", d.RollID, fmt.Sprintf("%s at %g m, %d points", t.Name, d.At, d.Points))
	})
	return rollID, err
}

// FinishRoll ends the inspection with the measured length and widths.
func (s *Service) FinishRoll(actor string, id int64, measuredM float64, widths []float64, shade, note string) error {
	return s.changeRoll(actor, id, "finished the inspection", func(tx *store.Tx, _ Delivery, r *Roll) (string, error) {
		if r.Status != RollRunning {
			return "", fault.Invalid("", "This roll is not on the machine.")
		}
		if len(widths) == 0 {
			return "", fault.Invalid("width_1", "Measure the width at least once.")
		}
		for _, d := range s.defects.List(tx, func(d Defect) bool { return d.RollID == id }) {
			if d.At > measuredM || d.Until > measuredM {
				return "", fault.Invalid("measured_m", "A defect lies at %g m, behind this length.", max(d.At, d.Until))
			}
		}
		r.Status, r.DoneAt, r.MeasuredM, r.Widths, r.Shade, r.Note = RollDone, time.Now().UTC(), measuredM, widths, shade, note
		if err := s.rolls.Update(tx, r); err != nil {
			return "", err
		}
		row := s.rollRows(tx, func(x Roll) bool { return x.ID == id })[0]
		return fmt.Sprintf("%g m × %.1f cm, %d points, %.1f per %s: %s", measuredM, row.Width(), row.Points, row.Rate(), row.Delivery.Scale.AreaUnit(), strings.ToLower(row.StateText())), nil
	})
}

// ReopenRoll puts a finished roll back on the machine.
func (s *Service) ReopenRoll(actor string, id int64, reason string) error {
	return s.changeRoll(actor, id, "opened again", func(_ *store.Tx, _ Delivery, r *Roll) (string, error) {
		if r.Status != RollDone {
			return "", fault.Invalid("", "This roll is not finished.")
		}
		r.Status, r.DoneAt, r.Override, r.Reason = RollRunning, time.Time{}, "", ""
		return reason, nil
	})
}

// OverrideRoll decides against the result of a roll. An empty decision returns
// to the result.
func (s *Service) OverrideRoll(actor string, id int64, decision, reason string) error {
	return s.changeRoll(actor, id, "decided", func(_ *store.Tx, _ Delivery, r *Roll) (string, error) {
		if r.Status != RollDone {
			return "", fault.Invalid("", "Finish the inspection first.")
		}
		r.Override, r.Reason = decision, reason
		if decision == "" {
			return "the result counts again: " + reason, nil
		}
		return decision + ": " + reason, nil
	})
}

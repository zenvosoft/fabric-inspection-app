package handlers

import (
	"math"

	"zenvosoft.com/fabric-inspection-app/internal/domain"
	"zenvosoft.com/fabric-inspection-app/internal/platform/fault"
	"zenvosoft.com/fabric-inspection-app/internal/platform/web"
)

type apiDelivery struct {
	Number    string  `json:"delivery"`
	Supplier  string  `json:"supplier"`
	Fabric    string  `json:"fabric"`
	Color     string  `json:"color"`
	State     string  `json:"state"`
	Rolls     int     `json:"rolls"`
	Need      int     `json:"rolls_to_inspect"`
	Inspected int     `json:"rolls_inspected"`
	Rejected  int     `json:"rolls_rejected"`
	Rate      float64 `json:"points_rate"`
	RatePer   string  `json:"rate_per"`
	Limit     float64 `json:"limit"`
}

// apiDeliveries lists deliveries. Filters: q and state (accepted, rejected, all).
func (s *server) apiDeliveries(c *web.Ctx) error {
	rows, err := s.svc.Deliveries(c.Query("q"), c.Query("state"))
	if err != nil {
		return err
	}
	out := make([]apiDelivery, 0, len(rows))
	for _, d := range rows {
		out = append(out, apiDelivery{
			Number: d.Number, Supplier: d.Supplier, Fabric: d.Fabric, Color: d.Color, State: d.StateText(), Rolls: d.Rolls, Need: d.Need, Inspected: d.Inspected,
			Rejected: d.Rejected, Rate: tenth(d.Rate()), RatePer: d.Scale.AreaUnit(), Limit: d.Limits.MaxLot,
		})
	}
	return c.JSON(200, map[string]any{"deliveries": out})
}

func tenth(v float64) float64 { return math.Round(v*10) / 10 }

type apiRollRow struct {
	ID        int64    `json:"id"`
	Delivery  string   `json:"delivery"`
	Number    string   `json:"roll"`
	Lot       string   `json:"lot"`
	TicketM   float64  `json:"ticket_m"`
	MeasuredM float64  `json:"measured_m"`
	WidthCM   float64  `json:"width_cm"`
	Shade     string   `json:"shade"`
	Status    string   `json:"status"` // waiting, running or done
	Result    string   `json:"result"` // accepted, rejected or ""
	Points    int64    `json:"points"`
	Rate      float64  `json:"points_rate"`
	RatePer   string   `json:"rate_per"`
	Failures  []string `json:"failures"`
}

func rollJSON(r domain.RollRow) apiRollRow {
	out := apiRollRow{
		ID: r.ID, Delivery: r.Delivery.Number, Number: r.Number, Lot: r.Lot, TicketM: r.LengthM, MeasuredM: r.MeasuredM, WidthCM: tenth(r.Width()), Shade: r.Shade,
		Status: r.Status, Result: r.Result(), Points: r.Points, Rate: tenth(r.Rate()), RatePer: r.Delivery.Scale.AreaUnit(), Failures: r.Failures(),
	}
	if out.Failures == nil {
		out.Failures = []string{}
	}
	return out
}

// apiRolls lists rolls. Filters: q and state (todo, running, done, accepted,
// rejected).
func (s *server) apiRolls(c *web.Ctx) error {
	rows, err := s.svc.Rolls(c.Query("q"), c.Query("state"))
	if err != nil {
		return err
	}
	out := make([]apiRollRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, rollJSON(r))
	}
	return c.JSON(200, map[string]any{"rolls": out})
}

type apiDefectRow struct {
	Type   string   `json:"type"`
	At     float64  `json:"at_m"`
	Until  float64  `json:"until_m"`
	Across *float64 `json:"from_left_cm"` // null = not measured
	Size   float64  `json:"size_mm"`
	Points int64    `json:"points"`
	Note   string   `json:"note"`
}

// apiRoll returns a roll with its defects, for example for a cutting plan that
// avoids them.
func (s *server) apiRoll(c *web.Ctx) error {
	id, err := c.PathID()
	if err != nil {
		return err
	}
	v, err := s.svc.RollByID(id)
	if err != nil {
		return err
	}
	defects := make([]apiDefectRow, 0, len(v.List))
	for _, d := range v.List {
		row := apiDefectRow{Type: d.Type.Code, At: d.At, Until: d.Until, Size: d.SizeMM, Points: d.Points, Note: d.Note}
		if d.AcrossCM >= 0 {
			across := d.AcrossCM
			row.Across = &across
		}
		defects = append(defects, row)
	}
	return c.JSON(200, map[string]any{"roll": rollJSON(v.RollRow), "defects": defects})
}

// apiDefect records a defect, for example from a camera or a keypad on the
// inspection machine. It answers 201, or 200 when the ref was booked before.
func (s *server) apiDefect(c *web.Ctx) error {
	id, err := c.PathID()
	if err != nil {
		return err
	}
	var in struct {
		Type   string   `json:"type"`
		At     *float64 `json:"at_m"`
		Until  float64  `json:"until_m"`
		Across *float64 `json:"from_left_cm"`
		Size   float64  `json:"size_mm"`
		Note   string   `json:"note"`
		Ref    string   `json:"ref"`
	}
	if err := c.ReadJSON(&in); err != nil {
		return err
	}
	if in.At == nil {
		return fault.Invalid("at_m", "Send the position at_m.")
	}
	if in.Size < 0 || in.Size > 100_000 || in.Until < 0 || len(in.Note) > 200 || len(in.Ref) > 100 {
		return fault.Invalid("", "A value is out of range or too long.")
	}
	req := domain.DefectInput{At: *in.At, Until: in.Until, AcrossCM: -1, SizeMM: in.Size, Note: in.Note, Ref: in.Ref}
	if in.Across != nil {
		if req.AcrossCM = *in.Across; req.AcrossCM < 0 {
			return fault.Invalid("from_left_cm", "The distance from the left edge cannot be negative.")
		}
	}
	types, err := s.svc.Types(true)
	if err != nil {
		return err
	}
	for _, t := range types {
		if t.Code == in.Type {
			req.TypeID = t.ID
		}
	}
	d, repeated, err := s.svc.AddDefect(c.Actor(), id, req)
	if err != nil {
		return err
	}
	status := 201
	if repeated {
		status = 200
	}
	return c.JSON(status, map[string]any{"id": d.ID, "points": d.Points, "repeated": repeated})
}

package handlers

import (
	"fmt"
	"math"

	"zenvosoft.com/fabric-inspection-app/internal/domain"
	"zenvosoft.com/fabric-inspection-app/internal/platform/web"
)

var rollStates = []web.Option{
	{Value: "todo", Label: "To inspect"},
	{Value: domain.RollRunning, Label: "On the machine"},
	{Value: domain.RollDone, Label: "Inspected"},
	{Value: domain.Accepted, Label: "Accepted"},
	{Value: domain.Rejected, Label: "Rejected"},
}

type rollListPage struct {
	F      *web.Form
	Rows   []domain.RollRow
	Pager  web.Pager
	States []web.Option
	Export string
}

func (s *server) rollList(c *web.Ctx) error {
	rows, err := s.svc.Rolls(c.Query("q"), c.Query("state"))
	if err != nil {
		return err
	}
	d := rollListPage{F: queryForm(c, "q", "state"), States: rollStates, Export: exportLink(c, "/rolls/export.csv")}
	d.Rows, d.Pager = web.Paginate(c, rows, 25)
	return c.Render("rolls", "Rolls", d)
}

func (s *server) rollExport(c *web.Ctx) error {
	rows, err := s.svc.Rolls(c.Query("q"), c.Query("state"))
	if err != nil {
		return err
	}
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		rate, width := "", ""
		if r.Status == domain.RollDone {
			rate, width = fixed(r.Rate(), 1), fixed(r.Width(), 1)
		}
		out = append(out, []string{
			r.Delivery.Number, r.Delivery.Supplier, r.Delivery.Fabric, r.Delivery.Color, r.Number, r.Lot, fixed(r.LengthM, 1), number(r.MeasuredM), width, r.Shade,
			whole(r.Defects), whole(r.Points), rate, r.Delivery.Scale.AreaUnit(), r.StateText(), stamp(r.DoneAt), r.Inspector,
		})
	}
	return c.CSV("rolls.csv", []string{
		"delivery", "supplier", "fabric", "color", "roll", "lot", "ticket_m", "measured_m", "width_cm", "shade", "defects", "points", "points_rate", "rate_per", "state", "finished_utc", "inspector",
	}, out)
}

func (s *server) defectExport(c *web.Ctx, id int64) error {
	v, err := s.svc.RollByID(id)
	if err != nil {
		return err
	}
	out := make([][]string, 0, len(v.List))
	for _, d := range v.List {
		across := ""
		if d.AcrossCM >= 0 {
			across = web.FormatFloat(d.AcrossCM)
		}
		out = append(out, []string{v.Number, d.Type.Code, d.Type.Name, web.FormatFloat(d.At), number(d.Until), across, web.FormatFloat(d.SizeMM), whole(d.Points), d.Note})
	}
	return c.CSV("defects-"+v.Number+".csv", []string{"roll", "type", "name", "at_m", "until_m", "from_left_cm", "size_mm", "points", "note"}, out)
}

// The drawing of a roll: its length runs from left to right.
const (
	mapWide = 1000.0
	mapHigh = 150.0
	mapLeft = 44.0
	mapTop  = 10.0
)

type mapDot struct {
	X, Y, W, R float64 // W > 0 is a running defect
	Class      string
	Text       string
}

type mapTick struct {
	X    float64
	Text string
}

type rollMap struct {
	Dots       []mapDot
	Ticks      []mapTick
	Full       []mapDot // yards or metres with four points
	WidthText  string
	Unmeasured bool
}

// drawMap places the defects. Defects without a distance from the edge lie on
// a strip below the fabric.
func drawMap(v domain.RollView) rollMap {
	var m rollMap
	length, width := v.Length(), v.Width()
	for _, d := range v.List {
		length, width = max(length, d.At, d.Until), max(width, d.AcrossCM)
	}
	if length <= 0 || width <= 0 {
		return m
	}
	x := func(at float64) float64 { return mapLeft + at/length*mapWide }
	round := func(f float64) float64 { return math.Round(f*10) / 10 }
	step := v.Delivery.Scale.Step()
	for z, p := range v.Zones {
		if p == domain.MaxPoints {
			from := x(float64(z) * step)
			m.Full = append(m.Full, mapDot{X: round(from), W: round(max(1.5, x(float64(z+1)*step)-from))})
		}
	}
	for _, d := range v.List {
		dot := mapDot{X: round(x(d.At)), Y: mapTop + mapHigh + 18, R: 4 + float64(d.Points), Class: fmt.Sprintf("p%d", d.Points)}
		dot.Text = fmt.Sprintf("%s at %g m, %d points", d.Type.Name, d.At, d.Points)
		if d.AcrossCM >= 0 {
			dot.Y = round(mapTop + d.AcrossCM/width*mapHigh)
			dot.Text += fmt.Sprintf(", %g cm from the left edge", d.AcrossCM)
		} else {
			m.Unmeasured = true
		}
		if d.Until > 0 {
			dot.W = round(max(3, x(d.Until)-x(d.At)))
			dot.Text = fmt.Sprintf("%s from %g to %g m", d.Type.Name, d.At, d.Until)
		}
		m.Dots = append(m.Dots, dot)
	}
	// At most twelve marks at 1, 2 or 5 times a power of ten.
	base := math.Pow(10, math.Floor(math.Log10(length/10)))
	for _, k := range []float64{1, 2, 5, 10} {
		if length/(base*k) <= 12 {
			base *= k
			break
		}
	}
	for at := 0.0; at <= length+1e-9; at += base {
		m.Ticks = append(m.Ticks, mapTick{round(x(at)), web.FormatFloat(math.Round(at*100) / 100)})
	}
	m.WidthText = web.FormatFloat(math.Round(width)) + " cm"
	return m
}

type rollPage struct {
	domain.RollView
	Map   rollMap
	Types []domain.DefectType
	F     *web.Form
}

func (s *server) rollPage(v domain.RollView, f *web.Form) (rollPage, error) {
	d := rollPage{RollView: v, Map: drawMap(v), F: f}
	var err error
	if v.Status == domain.RollRunning {
		d.Types, err = s.svc.Types(true)
	}
	return d, err
}

func (s *server) rollView(c *web.Ctx, id int64) error {
	v, err := s.svc.RollByID(id)
	if err != nil {
		return err
	}
	d, err := s.rollPage(v, web.NewForm(map[string]string{"type_id": c.Query("type")}))
	if err != nil {
		return err
	}
	return c.Render("roll", "Roll "+v.Number, d)
}

func (s *server) rollEdit(c *web.Ctx, id int64) error {
	v, err := s.svc.RollByID(id)
	if err != nil {
		return err
	}
	f := web.NewForm(map[string]string{"number": v.Number, "length_m": web.FormatFloat(v.LengthM), "lot": v.Lot, "note": v.Note})
	return c.Render("roll_form", "Edit roll", formPage{F: f, Title: "Edit roll", Action: path("/rolls/%d/edit", id), Back: path("/rolls/%d", id)})
}

func (s *server) rollUpdate(c *web.Ctx, id int64) error {
	f := c.Form()
	number, length := f.Text("number", "Roll number", 40, true), f.Float("length_m", "Length on the ticket", 0.1, 10_000, true)
	lot, note := f.Text("lot", "Dye lot", 40, false), f.Text("note", "Note", 300, false)
	return save(c, f, func() (string, string, error) {
		return path("/rolls/%d", id), "Roll saved.", s.svc.SaveRoll(c.Actor(), id, number, length, lot, note)
	}, func() error {
		return c.RenderInvalid("roll_form", "Edit roll", formPage{F: f, Title: "Edit roll", Action: path("/rolls/%d/edit", id), Back: path("/rolls/%d", id)})
	})
}

func (s *server) rollChoose(c *web.Ctx, id int64) error {
	return done(c, s.svc.Choose(c.Actor(), id, true), path("/rolls/%d", id), "The roll will be inspected.")
}

func (s *server) rollSkip(c *web.Ctx, id int64) error {
	return done(c, s.svc.Choose(c.Actor(), id, false), path("/rolls/%d", id), "The roll is not in the sample any more.")
}

func (s *server) rollStart(c *web.Ctx, id int64) error {
	return done(c, s.svc.StartRoll(c.Actor(), id), path("/rolls/%d", id), "Inspection started.")
}

func (s *server) defectAdd(c *web.Ctx, id int64) error {
	f := c.Form()
	in := domain.DefectInput{
		TypeID: f.ID("type_id", "Defect", true), At: f.Float("at", "Position", 0, 20_000, true), Until: f.Float("until", "End", 0, 20_000, false),
		AcrossCM: -1, SizeMM: f.Float("size", "Size", 0, 100_000, false), Note: f.Text("note", "Note", 200, false),
	}
	if f.Get("across") != "" {
		in.AcrossCM = f.Float("across", "Distance from the left edge", 0, 2000, true)
	}
	if f.Get("size") == "" && in.Until == 0 {
		f.Fail("size", "Enter the size of the defect.")
	}
	if f.OK() {
		d, _, err := s.svc.AddDefect(c.Actor(), id, in)
		if err == nil {
			return c.Redirect(path("/rolls/%d", id)+path("?type=%d", in.TypeID), "ok", fmt.Sprintf("Recorded at %g m, points: %d.", d.At, d.Points))
		}
		if !f.Absorb(err) {
			return err
		}
	}
	v, err := s.svc.RollByID(id)
	if err != nil {
		return err
	}
	if v.Status != domain.RollRunning {
		return formFault(f)
	}
	d, err := s.rollPage(v, f)
	if err != nil {
		return err
	}
	return c.RenderInvalid("roll", "Roll "+v.Number, d)
}

func (s *server) defectRemove(c *web.Ctx, id int64) error {
	roll, err := s.svc.RemoveDefect(c.Actor(), id)
	return done(c, err, path("/rolls/%d", roll), "Defect removed.")
}

func (s *server) rollFinish(c *web.Ctx, id int64) error {
	f := c.Form()
	length := f.Float("measured_m", "Measured length", 0.1, 20_000, true)
	var widths []float64
	for _, name := range []string{"width_1", "width_2", "width_3"} {
		if w := f.Float(name, "Width", 10, 2000, name == "width_1"); w > 0 {
			widths = append(widths, w)
		}
	}
	shade, note := f.Text("shade", "Shade group", 20, false), f.Text("note", "Note", 300, false)
	if err := formFault(f); err != nil {
		return err
	}
	return done(c, s.svc.FinishRoll(c.Actor(), id, length, widths, shade, note), path("/rolls/%d", id), "Inspection finished.")
}

func (s *server) rollReopen(c *web.Ctx, id int64) error {
	f := c.Form()
	reason := f.Text("reason", "Reason", 200, true)
	if err := formFault(f); err != nil {
		return err
	}
	return done(c, s.svc.ReopenRoll(c.Actor(), id, reason), path("/rolls/%d", id), "The roll is on the machine again.")
}

func (s *server) rollOverride(c *web.Ctx, id int64) error {
	f := c.Form()
	decision := f.Choice("decision", "Decision", decisions, false)
	reason := f.Text("reason", "Reason", 200, true)
	if err := formFault(f); err != nil {
		return err
	}
	return done(c, s.svc.OverrideRoll(c.Actor(), id, decision, reason), path("/rolls/%d", id), "Decision saved.")
}

func (s *server) rollDelete(c *web.Ctx, id int64) error {
	delivery, err := s.svc.DeleteRoll(c.Actor(), id)
	return done(c, err, path("/deliveries/%d", delivery), "Roll deleted.")
}

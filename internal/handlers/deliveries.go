package handlers

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"zenvosoft.com/fabric-inspection-app/internal/domain"
	"zenvosoft.com/fabric-inspection-app/internal/platform/fault"
	"zenvosoft.com/fabric-inspection-app/internal/platform/web"
)

var deliveryStates = []web.Option{
	{Value: domain.Accepted, Label: "Accepted"},
	{Value: domain.Rejected, Label: "Rejected"},
	{Value: "all", Label: "All"},
}

type deliveryListPage struct {
	F      *web.Form
	Rows   []domain.DeliveryRow
	Pager  web.Pager
	States []web.Option
	Export string
}

func (s *server) deliveryList(c *web.Ctx) error {
	rows, err := s.svc.Deliveries(c.Query("q"), c.Query("state"))
	if err != nil {
		return err
	}
	d := deliveryListPage{F: queryForm(c, "q", "state"), States: deliveryStates, Export: exportLink(c, "/deliveries/export.csv")}
	d.Rows, d.Pager = web.Paginate(c, rows, 25)
	return c.Render("deliveries", "Deliveries", d)
}

func (s *server) deliveryExport(c *web.Ctx) error {
	rows, err := s.svc.Deliveries(c.Query("q"), c.Query("state"))
	if err != nil {
		return err
	}
	out := make([][]string, 0, len(rows))
	for _, d := range rows {
		out = append(out, []string{
			d.Number, d.Supplier, d.Fabric, d.Color, web.FormatDate(d.Received), whole(d.Rolls), whole(d.Inspected), whole(d.Rejected), whole(d.Points),
			fixed(d.Rate(), 1), d.Scale.AreaUnit(), web.FormatFloat(d.Limits.MaxLot), fixed(d.MissingM(), 1), d.StateText(), d.Reason,
		})
	}
	return c.CSV("deliveries.csv", []string{
		"delivery", "supplier", "fabric", "color", "received", "rolls", "inspected", "rejected", "points", "points_rate", "rate_per", "limit", "metres_missing", "state", "reason",
	}, out)
}

type deliveryFormPage struct {
	formPage
	Limits    []web.Option
	Suppliers []string
}

func (s *server) deliveryForm(f *web.Form, id int64) (deliveryFormPage, error) {
	d := deliveryFormPage{formPage: formPage{F: f, Title: "Add delivery", Action: "/deliveries/new", Back: "/deliveries", New: true}}
	if id != 0 {
		d.formPage = formPage{F: f, Title: "Edit delivery", Action: path("/deliveries/%d/edit", id), Back: path("/deliveries/%d", id)}
	}
	sets, err := s.svc.LimitSets(id == 0)
	if err != nil {
		return d, err
	}
	for _, l := range sets {
		d.Limits = append(d.Limits, web.Option{Value: web.IDString(l.ID), Label: fmt.Sprintf("%s: roll %g, delivery %g", l.Name, l.MaxRoll, l.MaxLot)})
	}
	d.Suppliers, err = s.svc.Suppliers()
	return d, err
}

func (s *server) deliveryNew(c *web.Ctx) error {
	d, err := s.deliveryForm(web.NewForm(map[string]string{"received": web.FormatDate(domain.Today())}), 0)
	if err != nil {
		return err
	}
	return c.Render("delivery_form", d.Title, d)
}

func (s *server) deliveryEdit(c *web.Ctx, id int64) error {
	v, err := s.svc.DeliveryByID(id)
	if err != nil {
		return err
	}
	d, err := s.deliveryForm(web.NewForm(map[string]string{
		"number": v.Number, "supplier": v.Supplier, "fabric": v.Fabric, "color": v.Color, "width_cm": web.FormatFloat(v.WidthCM),
		"received": web.FormatDate(v.Received), "note": v.Note, "limit_set_id": web.IDString(v.LimitSetID),
	}), id)
	if err != nil {
		return err
	}
	return c.Render("delivery_form", d.Title, d)
}

func (s *server) deliveryWrite(c *web.Ctx, id int64) error {
	f := c.Form()
	in := domain.Delivery{
		Number: f.Text("number", "Delivery number", 40, true), Supplier: f.Text("supplier", "Supplier", 80, true), Fabric: f.Text("fabric", "Fabric", 80, true),
		Color: f.Text("color", "Colour", 40, true), WidthCM: f.Float("width_cm", "Usable width", 10, 1000, true), Received: f.Date("received", "Received on", true),
		Note: f.Text("note", "Note", 500, false), LimitSetID: f.ID("limit_set_id", "Limits", true),
	}
	return save(c, f, func() (string, string, error) {
		id, err := s.svc.SaveDelivery(c.Actor(), id, in)
		return path("/deliveries/%d", id), "Delivery saved.", err
	}, func() error {
		d, err := s.deliveryForm(f, id)
		if err != nil {
			return err
		}
		return c.RenderInvalid("delivery_form", d.Title, d)
	})
}

func (s *server) deliveryCreate(c *web.Ctx) error { return s.deliveryWrite(c, 0) }

func (s *server) deliveryUpdate(c *web.Ctx, id int64) error { return s.deliveryWrite(c, id) }

type deliveryPage struct {
	domain.DeliveryView
	Shown []domain.RollRow
	Pager web.Pager
	Bars  []web.Point
}

func (s *server) deliveryView(c *web.Ctx, id int64) error {
	v, err := s.svc.DeliveryByID(id)
	if err != nil {
		return err
	}
	d := deliveryPage{DeliveryView: v, Bars: typeBars(v.Defects)}
	d.Shown, d.Pager = web.Paginate(c, v.List, 50)
	return c.Render("delivery", "Delivery "+v.Number, d)
}

func (s *server) deliverySample(c *web.Ctx, id int64) error {
	n, err := s.svc.DrawSample(c.Actor(), id)
	return done(c, err, path("/deliveries/%d", id), fmt.Sprintf("Rolls drawn at random: %d.", n))
}

var decisions = []web.Option{{Value: domain.Accepted, Label: "Accept"}, {Value: domain.Rejected, Label: "Reject"}}

func (s *server) deliveryDecide(c *web.Ctx, id int64) error {
	f := c.Form()
	decision := f.Choice("decision", "Decision", decisions, true)
	reason := f.Text("reason", "Reason", 300, false)
	if err := formFault(f); err != nil {
		return err
	}
	return done(c, s.svc.Decide(c.Actor(), id, decision, reason), path("/deliveries/%d", id), "Delivery "+decision+".")
}

func (s *server) deliveryUndecide(c *web.Ctx, id int64) error {
	f := c.Form()
	reason := f.Text("reason", "Reason", 300, true)
	if err := formFault(f); err != nil {
		return err
	}
	return done(c, s.svc.Decide(c.Actor(), id, "", reason), path("/deliveries/%d", id), "The delivery is open again.")
}

func (s *server) deliveryDelete(c *web.Ctx, id int64) error {
	return done(c, s.svc.DeleteDelivery(c.Actor(), id), "/deliveries", "Delivery deleted.")
}

type importPage struct {
	formPage
	Delivery domain.DeliveryView
	Units    []web.Option
}

var lengthUnits = []web.Option{{Value: "m", Label: "Metres"}, {Value: "yd", Label: "Yards"}}

func (s *server) importPage(id int64, f *web.Form) (importPage, error) {
	v, err := s.svc.DeliveryByID(id)
	return importPage{formPage{F: f, Title: "Add rolls", Action: path("/deliveries/%d/import", id), Back: path("/deliveries/%d", id)}, v, lengthUnits}, err
}

func (s *server) importForm(c *web.Ctx, id int64) error {
	d, err := s.importPage(id, web.NewForm(map[string]string{"unit": "m"}))
	if err != nil {
		return err
	}
	return c.Render("import", d.Title, d)
}

func (s *server) importSave(c *web.Ctx, id int64) error {
	f := c.Form()
	unit := f.Choice("unit", "Unit", lengthUnits, true)
	if raw, err := c.Upload("file"); err == nil && len(raw) > 0 {
		f.Values.Set("text", strings.ToValidUTF8(string(raw), "?"))
	}
	if f.Get("text") == "" {
		f.Fail("text", "Choose the packing list as a CSV file, or type the rolls.")
	}
	return save(c, f, func() (string, string, error) {
		factor := 1.0
		if unit == "yd" {
			factor = domain.Yard
		}
		rolls, err := readRolls(f.Get("text"), factor)
		if err != nil {
			return "", "", err
		}
		return path("/deliveries/%d", id), fmt.Sprintf("Rolls added: %d.", len(rolls)), s.svc.AddRolls(c.Actor(), id, rolls)
	}, func() error {
		d, err := s.importPage(id, f)
		if err != nil {
			return err
		}
		return c.RenderInvalid("import", d.Title, d)
	})
}

// readRolls reads a list with the columns roll, length and lot, separated by
// commas, semicolons or tabs. A first line that names the columns may put them
// in another order. In a list with semicolons or tabs, 45,5 is a number.
func readRolls(text string, factor float64) ([]domain.RollInput, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	first, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.TrimLeadingSpace, r.LazyQuotes = -1, true, true
	switch {
	case strings.Contains(first, "\t"):
		r.Comma = '\t'
	case strings.Contains(first, ";"):
		r.Comma = ';'
	}
	at := map[string]int{"roll": 0, "length": 1, "lot": 2}
	var out []domain.RollInput
	for start := true; ; start = false {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fault.Invalid("text", "The list cannot be read: %s", err.Error())
		}
		line, _ := r.FieldPos(0)
		if start {
			names := map[string]int{}
			for i, name := range rec {
				names[strings.ToLower(strings.TrimSpace(name))] = i
			}
			_, a := names["roll"]
			if _, b := names["length"]; a && b {
				if _, ok := names["lot"]; !ok {
					names["lot"] = len(rec) + 1000 // not in the list
				}
				at = names
				continue
			}
		}
		get := func(name string) string {
			if i := at[name]; i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		number := get("length")
		if r.Comma != ',' {
			number = strings.Replace(number, ",", ".", 1)
		}
		length, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return nil, fault.Invalid("text", "Line %d: %q is not a length.", line, number)
		}
		if len(out) == 2000 {
			return nil, fault.Invalid("text", "The list has more than 2000 rolls. Divide it.")
		}
		out = append(out, domain.RollInput{Number: get("roll"), LengthM: length * factor, Lot: get("lot"), Line: line})
	}
}

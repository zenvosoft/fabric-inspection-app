// Package handlers connects the web pages and the API to the domain.
package handlers

import (
	"fmt"

	"zenvosoft.com/fabric-inspection-app/internal/domain"
	"zenvosoft.com/fabric-inspection-app/internal/platform/auth"
	"zenvosoft.com/fabric-inspection-app/internal/platform/web"
)

type server struct {
	svc *domain.Service
}

// Register adds every route of the application.
func Register(app *web.App, svc *domain.Service) {
	s := &server{svc: svc}

	app.Page("GET /dashboard", auth.Viewer, s.dashboard)

	app.Page("GET /deliveries", auth.Viewer, s.deliveryList)
	app.Page("GET /deliveries/export.csv", auth.Viewer, s.deliveryExport)
	app.Page("GET /deliveries/new", auth.Supervisor, s.deliveryNew)
	app.Page("POST /deliveries/new", auth.Supervisor, s.deliveryCreate)
	app.Page("GET /deliveries/{id}", auth.Viewer, withID(s.deliveryView))
	app.Page("GET /deliveries/{id}/edit", auth.Supervisor, withID(s.deliveryEdit))
	app.Page("POST /deliveries/{id}/edit", auth.Supervisor, withID(s.deliveryUpdate))
	app.Page("GET /deliveries/{id}/import", auth.Operator, withID(s.importForm))
	app.Page("POST /deliveries/{id}/import", auth.Operator, withID(s.importSave))
	app.Page("POST /deliveries/{id}/sample", auth.Operator, withID(s.deliverySample))
	app.Page("POST /deliveries/{id}/decide", auth.Supervisor, withID(s.deliveryDecide))
	app.Page("POST /deliveries/{id}/undecide", auth.Supervisor, withID(s.deliveryUndecide))
	app.Page("POST /deliveries/{id}/delete", auth.Supervisor, withID(s.deliveryDelete))

	app.Page("GET /rolls", auth.Viewer, s.rollList)
	app.Page("GET /rolls/export.csv", auth.Viewer, s.rollExport)
	app.Page("GET /rolls/{id}", auth.Viewer, withID(s.rollView))
	app.Page("GET /rolls/{id}/defects.csv", auth.Viewer, withID(s.defectExport))
	app.Page("GET /rolls/{id}/edit", auth.Operator, withID(s.rollEdit))
	app.Page("POST /rolls/{id}/edit", auth.Operator, withID(s.rollUpdate))
	app.Page("POST /rolls/{id}/choose", auth.Operator, withID(s.rollChoose))
	app.Page("POST /rolls/{id}/skip", auth.Supervisor, withID(s.rollSkip))
	app.Page("POST /rolls/{id}/start", auth.Operator, withID(s.rollStart))
	app.Page("POST /rolls/{id}/defects", auth.Operator, withID(s.defectAdd))
	app.Page("POST /rolls/{id}/finish", auth.Operator, withID(s.rollFinish))
	app.Page("POST /rolls/{id}/reopen", auth.Supervisor, withID(s.rollReopen))
	app.Page("POST /rolls/{id}/override", auth.Supervisor, withID(s.rollOverride))
	app.Page("POST /rolls/{id}/delete", auth.Supervisor, withID(s.rollDelete))
	app.Page("POST /defects/{id}/remove", auth.Operator, withID(s.defectRemove))

	app.Page("GET /reports", auth.Viewer, s.report)
	app.Page("GET /reports/suppliers.csv", auth.Viewer, s.supplierExport)

	app.Page("GET /limits", auth.Viewer, s.limitList)
	app.Page("GET /limits/new", auth.Supervisor, s.limitNew)
	app.Page("POST /limits/new", auth.Supervisor, s.limitCreate)
	app.Page("GET /limits/{id}/edit", auth.Supervisor, withID(s.limitEdit))
	app.Page("POST /limits/{id}/edit", auth.Supervisor, withID(s.limitUpdate))
	app.Page("GET /types", auth.Viewer, s.typeList)
	app.Page("GET /types/new", auth.Supervisor, s.typeNew)
	app.Page("POST /types/new", auth.Supervisor, s.typeCreate)
	app.Page("POST /types/common", auth.Supervisor, s.typeCommon)
	app.Page("GET /types/{id}/edit", auth.Supervisor, withID(s.typeEdit))
	app.Page("POST /types/{id}/edit", auth.Supervisor, withID(s.typeUpdate))
	app.Page("GET /settings", auth.Supervisor, s.settingsForm)
	app.Page("POST /settings", auth.Supervisor, s.settingsSave)

	app.API("GET /api/v1/deliveries", auth.Viewer, s.apiDeliveries)
	app.API("GET /api/v1/rolls", auth.Viewer, s.apiRolls)
	app.API("GET /api/v1/rolls/{id}", auth.Viewer, s.apiRoll)
	app.API("POST /api/v1/rolls/{id}/defects", auth.Operator, s.apiDefect)
}

func (s *server) dashboard(c *web.Ctx) error {
	d, err := s.svc.Dashboard()
	if err != nil {
		return err
	}
	return c.Render("dashboard", "Dashboard", d)
}

type formPage struct {
	F      *web.Form
	Title  string
	Action string
	Back   string
	New    bool
}

func (s *server) limitList(c *web.Ctx) error {
	list, err := s.svc.LimitSets(false)
	if err != nil {
		return err
	}
	return c.Render("limits", "Limits", list)
}

func limitForm(f *web.Form, id int64) formPage {
	if id == 0 {
		return formPage{F: f, Title: "Add limits", Action: "/limits/new", Back: "/limits", New: true}
	}
	return formPage{F: f, Title: "Edit limits", Action: path("/limits/%d/edit", id), Back: "/limits"}
}

func (s *server) limitNew(c *web.Ctx) error {
	return c.Render("limit_form", "Add limits", limitForm(web.NewForm(map[string]string{"sample_pct": "10"}), 0))
}

func (s *server) limitEdit(c *web.Ctx, id int64) error {
	l, err := s.svc.LimitSetByID(id)
	if err != nil {
		return err
	}
	f := web.NewForm(map[string]string{
		"name": l.Name, "note": l.Note, "max_roll": web.FormatFloat(l.MaxRoll), "max_lot": web.FormatFloat(l.MaxLot), "sample_pct": web.FormatFloat(l.SamplePct),
		"short_pct": web.FormatFloat(l.ShortPct), "narrow_cm": web.FormatFloat(l.NarrowCM), "active": web.Checked(l.Active),
	})
	return c.Render("limit_form", "Edit limits", limitForm(f, id))
}

func (s *server) limitWrite(c *web.Ctx, id int64) error {
	f := c.Form()
	in := domain.LimitSet{Name: f.Text("name", "Name", 60, true), Note: f.Text("note", "Source", 200, false), Active: f.Bool("active"), Limits: domain.Limits{
		MaxRoll: f.Float("max_roll", "Points of one roll", 0, 1000, true), MaxLot: f.Float("max_lot", "Average of a delivery", 0, 1000, true),
		SamplePct: f.Float("sample_pct", "Rolls to inspect", 1, 100, true), ShortPct: f.Float("short_pct", "Missing length", 0, 100, true),
		NarrowCM: f.Float("narrow_cm", "Missing width", 0, 100, true),
	}}
	return save(c, f, func() (string, string, error) {
		return "/limits", "Limits saved.", s.svc.SaveLimitSet(c.Actor(), id, in)
	}, func() error {
		d := limitForm(f, id)
		return c.RenderInvalid("limit_form", d.Title, d)
	})
}

func (s *server) limitCreate(c *web.Ctx) error { return s.limitWrite(c, 0) }

func (s *server) limitUpdate(c *web.Ctx, id int64) error { return s.limitWrite(c, id) }

func (s *server) typeList(c *web.Ctx) error {
	list, err := s.svc.Types(false)
	if err != nil {
		return err
	}
	return c.Render("types", "Defect types", list)
}

func typeForm(f *web.Form, id int64) formPage {
	if id == 0 {
		return formPage{F: f, Title: "Add defect type", Action: "/types/new", Back: "/types", New: true}
	}
	return formPage{F: f, Title: "Edit defect type", Action: path("/types/%d/edit", id), Back: "/types"}
}

func (s *server) typeNew(c *web.Ctx) error {
	return c.Render("type_form", "Add defect type", typeForm(web.NewForm(nil), 0))
}

func (s *server) typeCommon(c *web.Ctx) error {
	n, err := s.svc.AddCommonTypes(c.Actor())
	return done(c, err, "/types", fmt.Sprintf("Defect types added: %d.", n))
}

func (s *server) typeEdit(c *web.Ctx, id int64) error {
	t, err := s.svc.TypeByID(id)
	if err != nil {
		return err
	}
	f := web.NewForm(map[string]string{"code": t.Code, "name": t.Name, "hole": web.Checked(t.Hole), "active": web.Checked(t.Active)})
	return c.Render("type_form", "Edit defect type", typeForm(f, id))
}

func (s *server) typeWrite(c *web.Ctx, id int64) error {
	f := c.Form()
	in := domain.DefectType{Code: f.Text("code", "Code", 20, true), Name: f.Text("name", "Name", 60, true), Hole: f.Bool("hole"), Active: f.Bool("active")}
	return save(c, f, func() (string, string, error) {
		return "/types", "Defect type saved.", s.svc.SaveType(c.Actor(), id, in)
	}, func() error {
		d := typeForm(f, id)
		return c.RenderInvalid("type_form", d.Title, d)
	})
}

func (s *server) typeCreate(c *web.Ctx) error { return s.typeWrite(c, 0) }

func (s *server) typeUpdate(c *web.Ctx, id int64) error { return s.typeWrite(c, id) }

type settingsPage struct {
	F     *web.Form
	Units []web.Option
}

var units = []web.Option{
	{Value: "yd", Label: "4 points per yard, result per 100 yd²"},
	{Value: "m", Label: "4 points per metre, result per 100 m²"},
}

func (s *server) settingsForm(c *web.Ctx) error {
	v, err := s.svc.Settings()
	if err != nil {
		return err
	}
	unit := "yd"
	if v.Scale.Metric {
		unit = "m"
	}
	f := web.NewForm(map[string]string{
		"unit": unit, "len1": web.FormatFloat(v.Scale.Len1), "len2": web.FormatFloat(v.Scale.Len2), "len3": web.FormatFloat(v.Scale.Len3), "hole": web.FormatFloat(v.Scale.Hole),
	})
	return c.Render("settings", "Scoring settings", settingsPage{f, units})
}

func (s *server) settingsSave(c *web.Ctx) error {
	f := c.Form()
	in := domain.Scale{
		Metric: f.Choice("unit", "Unit", units, true) == "m", Len1: f.Float("len1", "1 point up to", 1, 2000, true), Len2: f.Float("len2", "2 points up to", 1, 2000, true),
		Len3: f.Float("len3", "3 points up to", 1, 2000, true), Hole: f.Float("hole", "Small hole up to", 0, 1000, true),
	}
	return save(c, f, func() (string, string, error) {
		return "/settings", "Settings saved. They count for new deliveries.", s.svc.SaveSettings(c.Actor(), in)
	}, func() error { return c.RenderInvalid("settings", "Scoring settings", settingsPage{f, units}) })
}

type reportPage struct {
	domain.Report
	F         *web.Form
	Suppliers []web.Option
	Export    string
	Bars      []web.Point
	Shown     []domain.RollRow
	Pager     web.Pager
}

func typeBars(list []domain.TypeSum) []web.Point {
	var out []web.Point
	for _, t := range list[:min(len(list), 12)] {
		out = append(out, web.Point{Label: t.Name, Value: float64(t.Points), Text: fmt.Sprintf("%d points, %d ×", t.Points, t.Count)})
	}
	return out
}

func (s *server) report(c *web.Ctx) error {
	from, to := period(c, 30)
	r, err := s.svc.Report(from, to, c.Query("supplier"))
	if err != nil {
		return err
	}
	names, err := s.svc.Suppliers()
	if err != nil {
		return err
	}
	d := reportPage{
		Report: r, Suppliers: options(names), Export: exportLink(c, "/reports/suppliers.csv"), Bars: typeBars(r.Types),
		F: web.NewForm(map[string]string{"from": web.FormatDate(from), "to": web.FormatDate(to), "supplier": c.Query("supplier")}),
	}
	d.Shown, d.Pager = web.Paginate(c, r.Rolls, 25)
	return c.Render("reports", "Reports", d)
}

func (s *server) supplierExport(c *web.Ctx) error {
	from, to := period(c, 30)
	r, err := s.svc.Report(from, to, c.Query("supplier"))
	if err != nil {
		return err
	}
	out := make([][]string, 0, len(r.Suppliers))
	for _, x := range r.Suppliers {
		out = append(out, []string{
			x.Name, whole(x.Deliveries), whole(x.Refused), whole(x.Rolls), whole(x.Rejected), fixed(x.RejectPct(), 1), fixed(x.Metres, 1), fixed(x.MissingM, 1),
			fixed(x.RateYards(), 1), fixed(x.RateMetres(), 1),
		})
	}
	return c.CSV("suppliers.csv", []string{
		"supplier", "deliveries_decided", "deliveries_rejected", "rolls_inspected", "rolls_rejected", "rolls_rejected_pct", "metres", "metres_missing", "points_per_100_yd2", "points_per_100_m2",
	}, out)
}

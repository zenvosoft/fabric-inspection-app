// Command fabric-inspection-app scores fabric rolls with the four-point system
// and draws a map of their defects.
package main

import (
	"log"

	"zenvosoft.com/fabric-inspection-app/internal/domain"
	"zenvosoft.com/fabric-inspection-app/internal/handlers"
	"zenvosoft.com/fabric-inspection-app/internal/platform/auth"
	"zenvosoft.com/fabric-inspection-app/internal/platform/web"
	"zenvosoft.com/fabric-inspection-app/ui"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	app, err := web.New(web.Config{
		Name:      "Fabric Inspection",
		Tagline:   "Score every roll with the four-point system, see where its defects lie, and decide about the delivery with facts.",
		Accent:    "#1d4ed8",
		Port:      8153,
		RoleNames: map[string]string{auth.Operator: "Fabric inspector", auth.Supervisor: "Quality manager"},
		Nav: []web.NavItem{
			{Label: "Dashboard", Path: "/dashboard", Role: auth.Viewer},
			{Label: "Deliveries", Path: "/deliveries", Role: auth.Viewer},
			{Label: "Rolls", Path: "/rolls", Role: auth.Viewer},
			{Label: "Reports", Path: "/reports", Role: auth.Viewer},
			{Label: "Limits", Path: "/limits", Role: auth.Viewer},
			{Label: "Defect types", Path: "/types", Role: auth.Viewer},
			{Label: "Scoring settings", Path: "/settings", Role: auth.Supervisor},
		},
		Templates: ui.Templates,
		Static:    ui.Static,
	})
	if err != nil {
		return err
	}
	handlers.Register(app, domain.New(app.DB, app.Audit))
	return app.Run()
}

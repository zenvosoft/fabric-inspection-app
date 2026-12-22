// Package domain holds the rules of fabric inspection: deliveries, rolls,
// defects with four-point scores, limits and decisions. It knows nothing about
// HTTP.
package domain

import (
	"strings"
	"time"

	"zenvosoft.com/fabric-inspection-app/internal/platform/audit"
	"zenvosoft.com/fabric-inspection-app/internal/platform/store"
)

// Roll states.
const (
	RollWaiting = "waiting"
	RollRunning = "running" // on the inspection machine
	RollDone    = "done"
)

// Decisions about rolls and deliveries.
const (
	Accepted = "accepted"
	Rejected = "rejected"
)

// Settings hold how new deliveries are scored.
type Settings struct {
	store.Meta
	Scale Scale `json:"scale"`
}

// Limits decide whether a roll and a delivery are good enough.
type Limits struct {
	MaxRoll   float64 `json:"max_roll"`   // points per 100 units of area for one roll
	MaxLot    float64 `json:"max_lot"`    // average of the inspected rolls
	SamplePct float64 `json:"sample_pct"` // rolls of a delivery to inspect
	ShortPct  float64 `json:"short_pct"`  // accepted missing length of a roll
	NarrowCM  float64 `json:"narrow_cm"`  // accepted missing width
}

// LimitSet is a named set of limits, such as one for a customer.
type LimitSet struct {
	store.Meta
	Name string `json:"name"`
	Note string `json:"note"` // where the figures come from
	Limits
	Active bool `json:"active"`
}

// DefectType is a kind of defect.
type DefectType struct {
	store.Meta
	Code   string `json:"code"`
	Name   string `json:"name"`
	Hole   bool   `json:"hole"` // scored by its opening
	Active bool   `json:"active"`
}

// Delivery is a number of rolls of one fabric and colour from one supplier.
// Limits and scale are copied when it is created, so that later changes do not
// change its results.
type Delivery struct {
	store.Meta
	Number     string    `json:"number"`
	Supplier   string    `json:"supplier"`
	Fabric     string    `json:"fabric"`
	Color      string    `json:"color"`
	WidthCM    float64   `json:"width_cm"` // usable width that was ordered
	Received   time.Time `json:"received"` // local date
	Note       string    `json:"note"`
	LimitSetID int64     `json:"limit_set_id"`
	LimitName  string    `json:"limit_name"`
	Limits     Limits    `json:"limits"`
	Scale      Scale     `json:"scale"`
	Decision   string    `json:"decision"`
	Reason     string    `json:"reason"`
	DecidedBy  string    `json:"decided_by"`
	DecidedAt  time.Time `json:"decided_at"`
}

// Roll is one roll of a delivery.
type Roll struct {
	store.Meta
	DeliveryID int64     `json:"delivery_id"`
	Number     string    `json:"number"`
	Lot        string    `json:"lot"`      // dye lot
	LengthM    float64   `json:"length_m"` // on the ticket
	Sample     bool      `json:"sample"`   // chosen for inspection
	Status     string    `json:"status"`
	MeasuredM  float64   `json:"measured_m"`
	Widths     []float64 `json:"widths"` // usable width at start, middle and end in cm; replaced as a whole
	Shade      string    `json:"shade"`  // shade group given by the inspector
	Note       string    `json:"note"`
	Inspector  string    `json:"inspector"`
	StartedAt  time.Time `json:"started_at"`
	DoneAt     time.Time `json:"done_at"`
	Override   string    `json:"override"` // decision of a manager against the result
	Reason     string    `json:"reason"`
}

// Defect is one fault in a roll.
type Defect struct {
	store.Meta
	RollID   int64   `json:"roll_id"`
	TypeID   int64   `json:"type_id"`
	At       float64 `json:"at"`        // metres from the start
	Until    float64 `json:"until"`     // end of a running defect, or 0
	AcrossCM float64 `json:"across_cm"` // from the left edge, −1 = not measured
	SizeMM   float64 `json:"size_mm"`
	Points   int64   `json:"points"`
	Note     string  `json:"note"`
	By       string  `json:"by"`
	Ref      string  `json:"ref"`
}

// Service holds the tables and applies the rules.
type Service struct {
	db    *store.DB
	audit *audit.Log

	settings   *store.Table[Settings, *Settings]
	limits     *store.Table[LimitSet, *LimitSet]
	types      *store.Table[DefectType, *DefectType]
	deliveries *store.Table[Delivery, *Delivery]
	rolls      *store.Table[Roll, *Roll]
	defects    *store.Table[Defect, *Defect]
}

// New registers the tables. Call it before the application runs.
func New(db *store.DB, log *audit.Log) *Service {
	return &Service{
		db: db, audit: log,
		settings:   store.NewTable[Settings](db, "settings"),
		limits:     store.NewTable[LimitSet](db, "limits"),
		types:      store.NewTable[DefectType](db, "defect_types"),
		deliveries: store.NewTable[Delivery](db, "deliveries"),
		rolls:      store.NewTable[Roll](db, "rolls"),
		defects:    store.NewTable[Defect](db, "defects"),
	}
}

// Today is local midnight at the start of the current day.
func Today() time.Time {
	y, m, d := time.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// has is a case-insensitive "contains" for searches.
func has(text, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(text), strings.ToLower(q))
}

func code(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func (s *Service) currentSettings(tx *store.Tx) Settings {
	if v, ok := s.settings.First(tx, nil); ok {
		return v
	}
	return Settings{Scale: Scale{Len1: 76, Len2: 152, Len3: 229, Hole: 25}}
}

// Settings returns the settings in force.
func (s *Service) Settings() (Settings, error) {
	var v Settings
	err := s.db.View(func(tx *store.Tx) error {
		v = s.currentSettings(tx)
		return nil
	})
	return v, err
}

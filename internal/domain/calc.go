package domain

import (
	"math"
	"sort"
)

// Yard is the length of a yard in metres.
const Yard = 0.9144

// MaxPoints is what one defect, and one yard or metre of a roll, can count.
const MaxPoints = 4

// Scale says how defects are scored. The lengths are in millimetres.
type Scale struct {
	Metric bool    `json:"metric"` // per metre and 100 m² instead of per yard and 100 yd²
	Len1   float64 `json:"len1"`   // up to this length 1 point
	Len2   float64 `json:"len2"`   // up to this length 2 points
	Len3   float64 `json:"len3"`   // up to this length 3 points, above it 4
	Hole   float64 `json:"hole"`   // openings up to this size 2 points, above it 4
}

// Step is the length in metres that cannot count more than four points.
func (s Scale) Step() float64 {
	if s.Metric {
		return 1
	}
	return Yard
}

// AreaUnit names the area that the result refers to.
func (s Scale) AreaUnit() string {
	if s.Metric {
		return "100 m²"
	}
	return "100 yd²"
}

// StepName names the length that cannot count more than four points.
func (s Scale) StepName() string {
	if s.Metric {
		return "metre"
	}
	return "yard"
}

// Points is the score of one defect by its length, or of a hole by the size
// of its opening.
func (s Scale) Points(hole bool, lengthMM float64) int64 {
	switch {
	case hole && lengthMM <= s.Hole:
		return 2
	case hole:
		return MaxPoints
	case lengthMM <= s.Len1:
		return 1
	case lengthMM <= s.Len2:
		return 2
	case lengthMM <= s.Len3:
		return 3
	}
	return MaxPoints
}

// Mark is a defect for the calculation.
type Mark struct {
	At     float64 // metres from the start of the roll
	Until  float64 // end of a defect that runs along the roll, or 0
	Points int64
}

// zone returns the number of the yard or metre in which a position lies.
func (s Scale) zone(at float64) int { return int(math.Floor(at/s.Step() + 1e-9)) }

// Zones adds up the points for every yard or metre. A defect that runs from one
// place to another counts four points in each of them. No yard or metre counts
// more than four, however many defects it has.
func (s Scale) Zones(marks []Mark) map[int]int64 {
	out := map[int]int64{}
	for _, m := range marks {
		first := s.zone(m.At)
		if m.Until <= m.At {
			out[first] = min(MaxPoints, out[first]+m.Points)
			continue
		}
		// An end exactly on a line belongs to the yard before it.
		last := max(first, int(math.Ceil(m.Until/s.Step()-1e-9))-1)
		for z := first; z <= last; z++ {
			out[z] = MaxPoints
		}
	}
	return out
}

// Total is the sum of all zones.
func Total(zones map[int]int64) int64 {
	n := int64(0)
	for _, p := range zones {
		n += p
	}
	return n
}

// Area is length × width in units of 100 yd² or 100 m².
func (s Scale) Area(lengthM, widthCM float64) float64 {
	return lengthM / s.Step() * (widthCM / 100 / s.Step()) / 100
}

// Rate is points ÷ area, that is points × 100 ÷ (length × width). In inches and
// yards this is the well-known points × 3600 ÷ (inches × yards).
func Rate(points int64, area float64) float64 {
	if area <= 0 {
		return 0
	}
	return float64(points) / area
}

// Percent is part ÷ whole × 100, or 0 without a whole.
func Percent(part, whole float64) float64 {
	if whole == 0 {
		return 0
	}
	return part / whole * 100
}

// SampleSize is how many of n rolls to inspect for a percentage, rounded up. At
// least one.
func SampleSize(n int, pct float64) int {
	if n == 0 {
		return 0
	}
	return min(n, max(1, int(math.Ceil(float64(n)*pct/100-1e-9))))
}

// Repeat finds a regular distance between defects of one type, which points to
// a roller or another turning part of a machine. It needs at least four defects
// and reports the middle distance if three quarters of the distances lie within
// 5 % of it.
func Repeat(positions []float64) (every float64, ok bool) {
	if len(positions) < 4 {
		return 0, false
	}
	p := append([]float64(nil), positions...)
	sort.Float64s(p)
	gaps := make([]float64, 0, len(p)-1)
	for i := 1; i < len(p); i++ {
		gaps = append(gaps, p[i]-p[i-1])
	}
	sorted := append([]float64(nil), gaps...)
	sort.Float64s(sorted)
	middle := sorted[len(sorted)/2]
	if middle <= 0 {
		return 0, false
	}
	near := 0
	for _, g := range gaps {
		if math.Abs(g-middle) <= middle*0.05 {
			near++
		}
	}
	return middle, near*4 >= len(gaps)*3
}

// SameLine finds at least four defects at the same distance from the edge,
// within 1 cm of their middle value, which points to one needle or one yarn. It
// reports the middle value if three quarters of the defects lie there.
func SameLine(across []float64) (cm float64, ok bool) {
	if len(across) < 4 {
		return 0, false
	}
	p := append([]float64(nil), across...)
	sort.Float64s(p)
	middle := p[len(p)/2]
	near := 0
	for _, a := range p {
		if math.Abs(a-middle) <= 1 {
			near++
		}
	}
	return middle, near*4 >= len(p)*3
}

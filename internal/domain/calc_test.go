package domain

import (
	"math"
	"testing"
)

func near(a, b, tolerance float64) bool { return math.Abs(a-b) <= tolerance }

var inches = Scale{Len1: 76.2, Len2: 152.4, Len3: 228.6, Hole: 25.4} // 3, 6, 9 and 1 inch

var metric = Scale{Metric: true, Len1: 75, Len2: 150, Len3: 230, Hole: 25}

func TestPointsOfOneDefect(t *testing.T) {
	for _, c := range []struct {
		hole bool
		mm   float64
		want int64
	}{
		{false, 0, 1}, {false, 76.2, 1}, {false, 76.3, 2}, {false, 152.4, 2}, {false, 153, 3}, {false, 228.6, 3}, {false, 229, 4}, {false, 5000, 4},
		{true, 0, 2}, {true, 25.4, 2}, {true, 26, 4},
	} {
		if got := inches.Points(c.hole, c.mm); got != c.want {
			t.Errorf("hole %v, %g mm: %d points, want %d", c.hole, c.mm, got, c.want)
		}
	}
}

func TestRateInYards(t *testing.T) {
	// 100 yards × 60 inches, 30 points: 30 × 3600 ÷ (60 × 100) = 18.
	area := inches.Area(100*Yard, 60*2.54)
	if !near(area, 1.666666667, 1e-6) { // 100 yd × 1.6667 yd = 166.67 yd²
		t.Errorf("area = %v", area)
	}
	if v := Rate(30, area); !near(v, 18, 1e-9) {
		t.Errorf("rate = %v, want 18", v)
	}
	// 120 yards × 58 inches, 45 points: 162000 ÷ 6960 = 23.2759.
	if v := Rate(45, inches.Area(120*Yard, 58*2.54)); !near(v, 23.2759, 1e-4) {
		t.Errorf("rate = %v, want 23.2759", v)
	}
}

func TestRateInMetres(t *testing.T) {
	// 120 m × 1.50 m = 180 m². 27 points × 100 ÷ 180 = 15.
	if v := Rate(27, metric.Area(120, 150)); !near(v, 15, 1e-9) {
		t.Errorf("rate = %v, want 15", v)
	}
	if v := Rate(5, 0); v != 0 {
		t.Errorf("rate without an area = %v", v)
	}
}

func TestNoMetreCountsMoreThanFour(t *testing.T) {
	z := metric.Zones([]Mark{
		{At: 10.1, Points: 3}, {At: 10.9, Points: 3}, // the same metre: 6, counted as 4
		{At: 11.0, Points: 2}, // the next metre
		{At: 50.5, Points: 1},
	})
	if z[10] != 4 || z[11] != 2 || z[50] != 1 || Total(z) != 7 {
		t.Errorf("zones = %v, total %d, want 7", z, Total(z))
	}
	// 0.90 m lies in the first yard, 0.92 m in the second.
	if z := inches.Zones([]Mark{{At: 0.90, Points: 4}, {At: 0.92, Points: 4}}); Total(z) != 8 {
		t.Errorf("yards = %v", z)
	}
}

func TestRunningDefect(t *testing.T) {
	// From 20.5 to 23.2 m it touches metres 20, 21, 22 and 23: 4 × 4 = 16.
	z := metric.Zones([]Mark{{At: 20.5, Until: 23.2, Points: 4}, {At: 21.3, Points: 2}})
	if Total(z) != 16 {
		t.Errorf("zones = %v", z)
	}
	// From 5 to 8 m it covers metres 5, 6 and 7 only: 12.
	if z := metric.Zones([]Mark{{At: 5, Until: 8, Points: 4}}); Total(z) != 12 {
		t.Errorf("zones = %v", z)
	}
	// Two yards from the start: 8 points.
	if z := inches.Zones([]Mark{{At: 0, Until: 2 * Yard, Points: 4}}); Total(z) != 8 {
		t.Errorf("yards = %v", z)
	}
}

func TestSampleSize(t *testing.T) {
	for _, c := range []struct {
		n    int
		pct  float64
		want int
	}{{0, 10, 0}, {3, 10, 1}, {20, 10, 2}, {21, 10, 3}, {8, 100, 8}, {8, 0, 1}} {
		if got := SampleSize(c.n, c.pct); got != c.want {
			t.Errorf("%d rolls at %g %%: %d, want %d", c.n, c.pct, got, c.want)
		}
	}
}

func TestPatterns(t *testing.T) {
	// Distances 0.64, 0.64, 0.65, 0.63 and one gap of 12.
	if v, ok := Repeat([]float64{2, 2.64, 3.28, 3.93, 4.56, 16.56}); !ok || !near(v, 0.64, 1e-9) {
		t.Errorf("repeat = %v %v", v, ok)
	}
	if _, ok := Repeat([]float64{1, 4, 5, 20, 22}); ok {
		t.Error("irregular defects were taken for a repeat")
	}
	if v, ok := SameLine([]float64{42, 42.5, 41.6, 42.2, 110}); !ok || !near(v, 42.2, 1e-9) {
		t.Errorf("line = %v %v", v, ok)
	}
	if _, ok := SameLine([]float64{10, 60, 90, 120}); ok {
		t.Error("scattered defects were taken for a line")
	}
}

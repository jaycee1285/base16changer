package scheme

import (
	"math"
	"testing"
)

// near reports whether got is within tol of want.
func near(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

func TestCIE76Basics(t *testing.T) {
	if d := CIE76("#000000", "#000000"); d != 0 {
		t.Fatalf("identical colours: got %v, want 0", d)
	}
	// L*=100 for white, 0 for black; a*=b*=0 for both -> distance 100.
	if d := CIE76("#ffffff", "#000000"); !near(d, 100, 0.01) {
		t.Fatalf("white vs black CIE76: got %v, want ~100", d)
	}
	if d := CIE76("nothex", "#000000"); !math.IsNaN(d) {
		t.Fatalf("bad hex: got %v, want NaN", d)
	}
}

func TestCIEDE2000Basics(t *testing.T) {
	if d := CIEDE2000("#123456", "#123456"); d != 0 {
		t.Fatalf("identical colours: got %v, want 0", d)
	}
	if d := CIEDE2000("#ffffff", "#000000"); !near(d, 100, 0.5) {
		t.Fatalf("white vs black dE00: got %v, want ~100", d)
	}
}

// The DimArch Sage palette calibrated the two-metric rule against pairs with
// a known human verdict. Those pairs are the fixtures here: if this math
// drifts, these move.
func TestDistinguishabilityCalibration(t *testing.T) {
	cases := []struct {
		name         string
		a, b         string
		wantDistinct bool
		want76       float64 // approximate, from the palette's own notes
		want00       float64
	}{
		// "clearly different" — accepted colours
		{"sage vs lichen", "#7fb89e", "#91b06d", true, 23.8, 13.1},
		{"cinnamon vs clay", "#c46b45", "#d96c6c", true, 20.0, 13.3},
		// "these blend" — the collisions the rule exists to catch
		{"directory vs old branch (sage.base vs sage.soft)", "#7fb89e", "#98c2af", false, 8.2, 5.1},
		{"directory vs old patina base", "#7fb89e", "#7fb8b4", false, 12.2, 8.3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d76 := CIE76(c.a, c.b)
			d00 := CIEDE2000(c.a, c.b)
			if got := Distinct(c.a, c.b); got != c.wantDistinct {
				t.Errorf("Distinct(%s,%s) = %v, want %v (dE76 %.1f, dE00 %.1f)",
					c.a, c.b, got, c.wantDistinct, d76, d00)
			}
			if !near(d76, c.want76, 2.0) {
				t.Errorf("CIE76 = %.2f, palette notes ~%.1f", d76, c.want76)
			}
			if !near(d00, c.want00, 2.0) {
				t.Errorf("CIEDE2000 = %.2f, palette notes ~%.1f", d00, c.want00)
			}
		})
	}
}

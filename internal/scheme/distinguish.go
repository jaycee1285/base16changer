package scheme

// Perceptual colour-difference math (CIE76 + CIEDE2000) and the two-metric
// "distinguishability" rule.
//
// WCAG contrast (contrast.go) answers "can I read this foreground on that
// background". It says nothing about "can I tell these two marks apart" —
// two accent slots can both clear AA on the background and still be the same
// colour to the eye. That is a different question and needs a different
// metric.
//
// The rule and its thresholds are ported from the DimArch Sage palette's
// measured _distinguishability section (distilled in
// ~/repos/dz/dimarch-theming-learnings.md). Two colours that mark DIFFERENT
// entities and can sit side by side must clear BOTH:
//
//	CIE76 >= 18  AND  CIEDE2000 >= 9
//
// Both, not either: CIE76 is the blunter of the two about hue, dE00 about
// lightness, and each alone lets its own class of collision through. The
// thresholds were calibrated against pairs with a known human verdict:
//
//	worst "they blend"   directory vs branch   CIE76  8.2 / dE00  5.1
//	                     archive vs audio      CIE76  6.1 / dE00  4.5
//	best  "distinct"     sage vs lichen        CIE76 23.8 / dE00 13.1
//	                     cinnamon vs clay      CIE76 20.0 / dE00 13.3
//
// Hue degrees are NOT a metric here: sage->patina was 23 deg apart at dE00
// 8.3 (indistinguishable) while cinnamon->ochre is 17 deg apart at dE00 21.7
// (obviously different).

import (
	"math"
	"strconv"
	"strings"
)

// Distinguishability thresholds. See the package doc above.
const (
	CIE76Min     = 18.0
	CIEDE2000Min = 9.0
)

type labColor struct{ L, A, B float64 }

// rgbFloat parses "#rrggbb" / "rrggbb" (an optional trailing alpha pair is
// ignored) into 0-255 float channels.
func rgbFloat(hex string) (r, g, b float64, ok bool) {
	s := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hex)), "#")
	if len(s) < 6 {
		return 0, 0, 0, false
	}
	s = s[:6]
	ri, e1 := strconv.ParseUint(s[0:2], 16, 8)
	gi, e2 := strconv.ParseUint(s[2:4], 16, 8)
	bi, e3 := strconv.ParseUint(s[4:6], 16, 8)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, 0, 0, false
	}
	return float64(ri), float64(gi), float64(bi), true
}

// toLab converts an sRGB hex string to CIELAB (D65 reference white).
func toLab(hex string) (labColor, bool) {
	r, g, b, ok := rgbFloat(hex)
	if !ok {
		return labColor{}, false
	}
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	rl, gl, bl := lin(r), lin(g), lin(b)

	// linear sRGB -> XYZ, normalised by the D65 white point
	x := (rl*0.4124564 + gl*0.3575761 + bl*0.1804375) / 0.95047
	y := (rl*0.2126729 + gl*0.7151522 + bl*0.0721750) / 1.00000
	z := (rl*0.0193339 + gl*0.1191920 + bl*0.9503041) / 1.08883

	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116.0
	}
	fx, fy, fz := f(x), f(y), f(z)
	return labColor{
		L: 116*fy - 16,
		A: 500 * (fx - fy),
		B: 200 * (fy - fz),
	}, true
}

// CIE76 is the plain Euclidean distance between two colours in CIELAB.
// Returns NaN if either hex is invalid.
func CIE76(hexA, hexB string) float64 {
	a, ok1 := toLab(hexA)
	b, ok2 := toLab(hexB)
	if !ok1 || !ok2 {
		return math.NaN()
	}
	dl, da, db := a.L-b.L, a.A-b.A, a.B-b.B
	return math.Sqrt(dl*dl + da*da + db*db)
}

// CIEDE2000 is the CIE 2000 colour-difference formula (kL=kC=kH=1).
// Reference: Sharma, Wu & Dalal (2005). Returns NaN if either hex is invalid.
func CIEDE2000(hexA, hexB string) float64 {
	l1, ok1 := toLab(hexA)
	l2, ok2 := toLab(hexB)
	if !ok1 || !ok2 {
		return math.NaN()
	}

	const d2r = math.Pi / 180
	r2d := 180 / math.Pi

	c1 := math.Hypot(l1.A, l1.B)
	c2 := math.Hypot(l2.A, l2.B)
	cbar := (c1 + c2) / 2
	cbar7 := math.Pow(cbar, 7)
	g := 0.5 * (1 - math.Sqrt(cbar7/(cbar7+math.Pow(25, 7))))

	a1p := (1 + g) * l1.A
	a2p := (1 + g) * l2.A
	c1p := math.Hypot(a1p, l1.B)
	c2p := math.Hypot(a2p, l2.B)

	h1p := math.Atan2(l1.B, a1p) * r2d
	if h1p < 0 {
		h1p += 360
	}
	h2p := math.Atan2(l2.B, a2p) * r2d
	if h2p < 0 {
		h2p += 360
	}

	dLp := l2.L - l1.L
	dCp := c2p - c1p

	var dhp float64
	switch {
	case c1p*c2p == 0:
		dhp = 0
	case math.Abs(h2p-h1p) <= 180:
		dhp = h2p - h1p
	case h2p-h1p > 180:
		dhp = h2p - h1p - 360
	default:
		dhp = h2p - h1p + 360
	}
	dHp := 2 * math.Sqrt(c1p*c2p) * math.Sin((dhp/2)*d2r)

	Lbp := (l1.L + l2.L) / 2
	Cbp := (c1p + c2p) / 2

	var hbp float64
	switch {
	case c1p*c2p == 0:
		hbp = h1p + h2p
	case math.Abs(h1p-h2p) <= 180:
		hbp = (h1p + h2p) / 2
	case h1p+h2p < 360:
		hbp = (h1p + h2p + 360) / 2
	default:
		hbp = (h1p + h2p - 360) / 2
	}

	t := 1 -
		0.17*math.Cos((hbp-30)*d2r) +
		0.24*math.Cos((2*hbp)*d2r) +
		0.32*math.Cos((3*hbp+6)*d2r) -
		0.20*math.Cos((4*hbp-63)*d2r)

	dTheta := 30 * math.Exp(-math.Pow((hbp-275)/25, 2))
	Cbp7 := math.Pow(Cbp, 7)
	Rc := 2 * math.Sqrt(Cbp7/(Cbp7+math.Pow(25, 7)))
	Sl := 1 + (0.015*math.Pow(Lbp-50, 2))/math.Sqrt(20+math.Pow(Lbp-50, 2))
	Sc := 1 + 0.045*Cbp
	Sh := 1 + 0.015*Cbp*t
	Rt := -math.Sin((2*dTheta)*d2r) * Rc

	return math.Sqrt(
		math.Pow(dLp/Sl, 2) +
			math.Pow(dCp/Sc, 2) +
			math.Pow(dHp/Sh, 2) +
			Rt*(dCp/Sc)*(dHp/Sh),
	)
}

// Distinct reports whether two colours clear BOTH distinguishability
// thresholds — i.e. whether they can safely mark two different entities that
// may appear side by side. Invalid hex counts as not-distinct.
func Distinct(hexA, hexB string) bool {
	d76 := CIE76(hexA, hexB)
	d00 := CIEDE2000(hexA, hexB)
	if math.IsNaN(d76) || math.IsNaN(d00) {
		return false
	}
	return d76 >= CIE76Min && d00 >= CIEDE2000Min
}

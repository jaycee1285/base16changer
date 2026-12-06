package scheme

import (
	"fmt"
	"math"
)

// EditorMap derives readable editor foregrounds without changing the source
// palette or the colors used by other targets. Both editor formats use it.
func (s *Base16) EditorMap() (map[string]string, error) {
	p := s.Palette
	colors := []string{p.Base00, p.Base01, p.Base02, p.Base03, p.Base04, p.Base05, p.Base06, p.Base07,
		p.Base08, p.Base09, p.Base0A, p.Base0B, p.Base0C, p.Base0D, p.Base0E, p.Base0F}
	for i, color := range colors {
		if math.IsNaN(ContrastRatio(color, color)) {
			return nil, fmt.Errorf("editor palette base%02X is not a six-digit color: %q", i, color)
		}
	}
	// Prefer the scheme's normal text, then its other foreground slots. Only
	// use black/white if the palette itself has no readable foreground.
	candidates := append([]string{p.Base05, p.Base07, p.Base06, p.Base04, p.Base03}, colors...)
	candidates = append(candidates, "000000", "ffffff")
	choose := func(preferred string, backgrounds ...string) (string, error) {
		for _, candidate := range append([]string{preferred}, candidates...) {
			ok := true
			for _, bg := range backgrounds {
				ratio := ContrastRatio(candidate, bg)
				if math.IsNaN(ratio) || ratio < AAThreshold {
					ok = false
					break
				}
			}
			if ok {
				return candidate, nil
			}
		}
		return "", fmt.Errorf("no editor foreground meets %.1f:1 against %v", AAThreshold, backgrounds)
	}
	fg, err := choose(p.Base05, p.Base00, p.Base01)
	if err != nil {
		return nil, err
	}
	selectionFg, err := choose(fg, p.Base02)
	if err != nil {
		return nil, err
	}
	m := s.ToMap()
	m["editor-foreground-hex"] = fg
	m["editor-selection-foreground-hex"] = selectionFg
	for i := 8; i < len(colors); i++ {
		color := colors[i]
		if MinRatio(color, p.Base00, p.Base01) < AAThreshold {
			color = fg
		}
		m[fmt.Sprintf("base%02X-aa-hex", i)] = color
	}
	return m, nil
}

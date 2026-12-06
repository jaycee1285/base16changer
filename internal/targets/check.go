package targets

// Render-layer audit: does the colour a target actually receives hold up?
//
// This checks the tokens base16changer EXPOSES through scheme.ToMap() — the
// same map every mustache template is rendered against — so it covers every
// target that is a straight template render:
//
//	kitty · fuzzel · mako · sidebery · librewolf · openbox/labWC themerc
//
// It also renders and checks the generated tmTheme and GtkSourceView XML.
//
// It does NOT cover GTK. The GTK theme is compiled Orchis SCSS; base16changer
// steers ~10 accent variables and a relabelled neutral ramp, and sassc
// computes every other colour (mix/transparentize/gradients) at build time.
// Auditing that means compiling the SCSS and parsing the emitted CSS against
// an Orchis-specific selector map — a separate effort, tracked in
// TASKBOARD-WCAG.md.
//
// Two questions are asked:
//
//   - contrast  — can a foreground be read on its background? WCAG AA, 4.5:1,
//     matching the repo-wide policy (no large-text or UI carve-outs).
//   - distinct  — can two marks that appear side by side and mean DIFFERENT
//     things be told apart? scheme.Distinct(): CIE76 >= 18 AND dE00 >= 9.
//     WCAG contrast cannot answer this — two accents can both clear AA on the
//     background and still be one colour to the eye.
//
// The pair tables below mirror the templates in templates.go and the derived
// tokens in scheme/parse.go. If a template's colour mapping changes, the
// matching row here has to move with it — the same discipline the DimArch
// component map enforces (see ~/repos/dz/dimarch-theming-learnings.md).

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/jaycee1285/base16changer/internal/scheme"
)

// Finding is one failed check.
type Finding struct {
	Target string  // "openbox", "kitty", ...
	Rule   string  // "contrast", "distinct", "fallback-exhausted"
	Label  string  // human description of the pair
	A, B   string  // the two hex values (fg,bg for contrast; the pair for distinct)
	Got76  float64 // distinct only
	Got00  float64 // distinct only
	GotCR  float64 // contrast only
}

func (f Finding) String() string {
	switch f.Rule {
	case "render":
		return fmt.Sprintf("%s render: %s", f.Target, f.Label)
	case "distinct":
		return fmt.Sprintf("%-9s %-18s %-42s dE76 %5.1f / dE00 %4.1f  (want >=%.0f / >=%.0f)  %s vs %s",
			f.Target, f.Rule, f.Label, f.Got76, f.Got00, scheme.CIE76Min, scheme.CIEDE2000Min, f.A, f.B)
	default:
		return fmt.Sprintf("%-9s %-18s %-42s %5.2f          (want >=%.1f)          %s on %s",
			f.Target, f.Rule, f.Label, f.GotCR, scheme.AAThreshold, f.A, f.B)
	}
}

// Report is the audit result for one scheme.
type Report struct {
	Scheme   string
	Variant  string
	Findings []Finding
}

func (r *Report) Failed() bool { return len(r.Findings) > 0 }

type contrastRow struct{ target, label, fgKey, bgKey string }
type distinctRow struct{ target, label, aKey, bKey string }

// contrastRows: foreground/background pairs that a rendered config puts on
// screen together. Keys are scheme.ToMap() keys.
var contrastRows = []contrastRow{
	// kitty — kittyTemplate
	{"kitty", "foreground on background", "base05-hex", "base00-hex"},
	{"kitty", "selection fg on selection bg", "base02-hex", "base05-hex"},
	{"kitty", "url_color on background", "base04-hex", "base00-hex"},
	{"kitty", "inactive tab label on tab bar", "base05-hex", "base01-hex"},

	// fuzzel — fuzzelTemplate
	{"fuzzel", "text on background", "base05-hex", "base01-hex"},
	{"fuzzel", "selection-text on selection", "base05-hex", "fuzzel-selection-hex"},
	{"fuzzel", "match highlight on background", "accent-hex", "base01-hex"},

	// mako — makoTemplate
	{"mako", "text on background", "base05-hex", "base01-hex"},

	// sidebery — sideberyTemplate. Only the activated tab is checked: the
	// normal (background) tab uses base04, which the base16 spec defines as a
	// deliberately dim "status-bar" foreground — the equivalent of DimArch's
	// `dim` tier, which is exempt from AA text contrast by design. Holding it
	// to 4.5:1 would fire on almost every scheme and teach nothing.
	{"sidebery", "activated tab fg on activated bg", "base05-hex", "base00-hex"},

	// librewolf — librewolfTemplate, private-window override block
	{"librewolf", "private urlbar text on field bg", "accent-hex", "base00-hex"},
	{"librewolf", "private toolbar text on toolbar", "accent-hex", "base01-hex"},

	// openbox — openboxTemplate + scheme.openboxColors(). These fg tokens are
	// already the output of bestContrast(): if one still fails AA, the
	// fallback walk was exhausted and the shipped config carries a colour
	// nothing can read. Reported as "fallback-exhausted" so it is not
	// mistaken for a raw mapping mistake.
	{"openbox", "active title label on title bar", "openbox-title-fg-hex", "base01-hex"},
	{"openbox", "menu item text on menu bg", "openbox-bg-fg-hex", "base00-hex"},
	{"openbox", "active menu item on hover bg", "openbox-hover-fg-hex", "base02-hex"},
	{"openbox", "pressed-button glyph on accent", "openbox-selected-fg-hex", "accent-hex"},
	{"openbox", "close-button glyph on destructive", "openbox-destructive-fg-hex", "base08-hex"},
}

// distinctRows: pairs that mark different entities and can appear together,
// so they must be tellable apart (not just individually legible).
var distinctRows = []distinctRow{
	// openbox — the focus signal. If the active and inactive window borders
	// collide, you cannot see which window has focus.
	{"openbox", "focused vs unfocused border", "accent-hex", "base02-hex"},
}

// kittyAnsiChromatic is the 6 chromatic ANSI slots kitty emits (color1-6 /
// color9-14). The DimArch rule's domain explicitly includes "ANSI slots
// within their group" — every pair among these must be distinct, or the
// terminal nominally has N colours and effectively fewer (the classic
// blue==cyan / green==cyan collapse).
var kittyAnsiChromatic = []struct{ name, key string }{
	{"red", "base08-hex"}, {"green", "base0B-hex"}, {"yellow", "base0A-hex"},
	{"blue", "base0D-hex"}, {"magenta", "base0E-hex"}, {"cyan", "base0C-hex"},
}

// Audit runs the render-layer checks for one parsed scheme.
func Audit(s *scheme.Base16) *Report {
	m := s.ToMap()
	r := &Report{Scheme: s.Name, Variant: strings.TrimSpace(s.Variant), Findings: auditEditors(s)}

	hx := func(key string) string {
		v := strings.TrimSpace(m[key])
		if v == "" {
			return ""
		}
		return "#" + strings.TrimPrefix(v, "#")
	}

	for _, row := range contrastRows {
		fg, bg := hx(row.fgKey), hx(row.bgKey)
		if fg == "" || bg == "" {
			continue
		}
		cr := scheme.ContrastRatio(fg, bg)
		if math.IsNaN(cr) || cr >= scheme.AAThreshold {
			continue
		}
		// "fallback-exhausted" = a value that already went through a
		// contrast-aware picker and still failed, so the shipped config
		// carries something unreadable and nothing currently says so:
		//   - openbox-*-fg-hex : output of scheme.bestContrast()
		//   - accent on base00/base01 : output of scheme.promoteAccent()
		rule := "contrast"
		switch {
		case strings.HasPrefix(row.fgKey, "openbox-"):
			rule = "fallback-exhausted"
		case row.fgKey == "accent-hex" && (row.bgKey == "base00-hex" || row.bgKey == "base01-hex"):
			rule = "fallback-exhausted"
		}
		r.Findings = append(r.Findings, Finding{
			Target: row.target, Rule: rule, Label: row.label,
			A: fg, B: bg, GotCR: cr,
		})
	}

	for _, row := range distinctRows {
		a, b := hx(row.aKey), hx(row.bKey)
		if a == "" || b == "" || scheme.Distinct(a, b) {
			continue
		}
		r.Findings = append(r.Findings, Finding{
			Target: row.target, Rule: "distinct", Label: row.label,
			A: a, B: b,
			Got76: scheme.CIE76(a, b), Got00: scheme.CIEDE2000(a, b),
		})
	}

	for i := 0; i < len(kittyAnsiChromatic); i++ {
		for j := i + 1; j < len(kittyAnsiChromatic); j++ {
			a, b := hx(kittyAnsiChromatic[i].key), hx(kittyAnsiChromatic[j].key)
			if a == "" || b == "" || scheme.Distinct(a, b) {
				continue
			}
			r.Findings = append(r.Findings, Finding{
				Target: "kitty", Rule: "distinct",
				Label: fmt.Sprintf("ansi %s vs %s", kittyAnsiChromatic[i].name, kittyAnsiChromatic[j].name),
				A:     a, B: b,
				Got76: scheme.CIE76(a, b), Got00: scheme.CIEDE2000(a, b),
			})
		}
	}

	sort.SliceStable(r.Findings, func(i, j int) bool {
		if r.Findings[i].Target != r.Findings[j].Target {
			return r.Findings[i].Target < r.Findings[j].Target
		}
		return r.Findings[i].Rule < r.Findings[j].Rule
	})
	return r
}

package targets

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/jaycee1285/base16changer/internal/gtksourceview"
	"github.com/jaycee1285/base16changer/internal/scheme"
)

func editorRenderError(target string, err error) []Finding {
	return []Finding{{Target: target, Rule: "render", Label: err.Error()}}
}

func editorPair(target, label, fg, bg string) []Finding {
	ratio := scheme.ContrastRatio(fg, bg)
	if math.IsNaN(ratio) {
		return editorRenderError(target, fmt.Errorf("%s: invalid color pair %q on %q", label, fg, bg))
	}
	if ratio >= scheme.AAThreshold {
		return nil
	}
	return []Finding{{Target: target, Rule: "contrast", Label: label, A: fg, B: bg, GotCR: ratio}}
}

// Check the XML that is actually written, including its alias resolution and
// explicitly overridden backgrounds, rather than a parallel palette table.
func auditGtkSourceview(content string) []Finding {
	const target = "gtksourceview"
	type color struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	}
	type style struct {
		Name string `xml:"name,attr"`
		FG   string `xml:"foreground,attr"`
		BG   string `xml:"background,attr"`
	}
	var doc struct {
		XMLName xml.Name `xml:"style-scheme"`
		Colors  []color  `xml:"color"`
		Styles  []style  `xml:"style"`
	}
	if err := xml.Unmarshal([]byte(content), &doc); err != nil {
		return editorRenderError(target, err)
	}
	colors := make(map[string]string)
	styles := make(map[string]style)
	for _, c := range doc.Colors {
		colors[c.Name] = c.Value
	}
	for _, s := range doc.Styles {
		styles[s.Name] = s
	}
	resolve := func(value string) string {
		if c, ok := colors[value]; ok {
			return c
		}
		return value
	}
	bg := resolve(styles["text"].BG)
	line := resolve(styles["current-line"].BG)
	fg := resolve(styles["text"].FG)
	findings := editorPair(target, "default on current-line", fg, line)
	for _, s := range doc.Styles {
		if s.FG == "" {
			continue
		}
		fg, ownBG := resolve(s.FG), resolve(s.BG)
		if ownBG != "" && ownBG != "#rgba(0,0,0,0)" {
			findings = append(findings, editorPair(target, s.Name+" on background", fg, ownBG)...)
		} else {
			findings = append(findings, editorPair(target, s.Name+" on view", fg, bg)...)
			findings = append(findings, editorPair(target, s.Name+" on current-line", fg, line)...)
		}
	}
	return findings
}

func auditTmTheme(content string) []Finding {
	const target = "tmtheme"
	decoder := xml.NewDecoder(strings.NewReader(content))
	var stack []map[string]string
	var keys []string
	type rule struct {
		name     string
		settings map[string]string
	}
	var rules []rule
	var globals map[string]string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return editorRenderError(target, err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "dict":
				stack = append(stack, make(map[string]string))
				keys = append(keys, "")
			case "key", "string":
				var value string
				if err := decoder.DecodeElement(&value, &token); err != nil {
					return editorRenderError(target, err)
				}
				if len(stack) == 0 {
					continue
				}
				i := len(stack) - 1
				if token.Name.Local == "key" {
					keys[i] = value
				} else {
					stack[i][keys[i]] = value
				}
			}
		case xml.EndElement:
			if token.Name.Local != "dict" {
				continue
			}
			i := len(stack) - 1
			settings := stack[i]
			stack, keys = stack[:i], keys[:i]
			if settings["foreground"] == "" && settings["background"] == "" {
				continue
			}
			name := "default"
			if i > 0 && stack[i-1]["scope"] != "" {
				name = stack[i-1]["scope"]
			} else if globals == nil {
				globals = settings
			}
			rules = append(rules, rule{name, settings})
		}
	}
	if globals == nil {
		return editorRenderError(target, fmt.Errorf("missing global settings"))
	}
	var findings []Finding
	for _, rule := range rules {
		fg, bg := rule.settings["foreground"], rule.settings["background"]
		if fg == "" {
			fg = globals["foreground"]
		}
		if bg == "" {
			bg = globals["background"]
		}
		findings = append(findings, editorPair(target, rule.name+" on background", fg, bg)...)
		if rule.name == "default" || rule.settings["background"] == "" {
			findings = append(findings, editorPair(target, rule.name+" on current-line", fg, globals["lineHighlight"])...)
		}
	}
	findings = append(findings, editorPair(target, "selection foreground", globals["selectionForeground"], globals["selection"])...)
	return findings
}

func editorContrastError(findings []Finding) error {
	var errs []error
	for _, f := range findings {
		errs = append(errs, errors.New(f.String()))
	}
	return errors.Join(errs...)
}

func auditEditors(s *scheme.Base16) []Finding {
	var findings []Finding
	tm, err := renderSyntectTheme(s)
	if err != nil {
		findings = append(findings, editorRenderError("tmtheme", err)...)
	} else {
		findings = append(findings, auditTmTheme(tm)...)
	}
	gtk, err := gtksourceview.RenderV5Current(s)
	if err != nil {
		findings = append(findings, editorRenderError("gtksourceview", err)...)
	} else {
		findings = append(findings, auditGtkSourceview(gtk)...)
	}
	return findings
}

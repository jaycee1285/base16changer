package targets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/jaycee1285/base16changer/internal/scheme"
)

// active.json must match the shape Fokus publishes and DayLight reads.
func TestApplyActiveJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	themes := filepath.Join(home, "syncthing", "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &scheme.Base16{Name: "gruvbox-material-dark-hard", Accent: "fbf1c7", Palette: scheme.Colors{
		Base00: "202020", Base01: "2a2827", Base02: "504945", Base03: "5a524c", Base04: "bdae93",
		Base05: "ddc7a1", Base06: "ebdbb2", Base07: "fbf1c7", Base08: "ea6962", Base09: "e78a4e",
		Base0A: "d8a657", Base0B: "a9b665", Base0C: "89b482", Base0D: "7daea3", Base0E: "d3869b", Base0F: "bd6f3e",
	}}
	if err := applyActiveJSON(&Config{DarkMode: true}, s); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(themes, "active.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Mode   string            `json:"mode"`
		SetBy  string            `json:"setBy"`
		Colors map[string]string `json:"colors"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"background": "#202020", "foreground": "#ddc7a1", "accent": "#fbf1c7",
		"color4": "#7daea3", "color1": "#ea6962", "color15": "#fbf1c7", "variant": "dark",
	}
	for k, v := range want {
		if doc.Colors[k] != v {
			t.Errorf("colors[%s] = %q, want %q", k, doc.Colors[k], v)
		}
	}
	if doc.Mode != "dark" || doc.SetBy != "base16changer" {
		t.Errorf("mode/setBy = %q/%q", doc.Mode, doc.SetBy)
	}
}

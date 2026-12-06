package targets

import (
	"github.com/jaycee1285/base16changer/internal/scheme"
	"strings"
	"testing"
)

func TestGeneratedTmThemeContrast(t *testing.T) {
	s := &scheme.Base16{Name: "Test & Scheme", Author: "Author & Co", Palette: scheme.Colors{
		Base00: "f4f1e8", Base01: "e3e2d7", Base02: "d2d2c7", Base03: "7d6c49",
		Base04: "65714b", Base05: "4a5642", Base06: "6c7563", Base07: "6b5642",
		Base08: "ad3e3e", Base09: "9d4e35", Base0A: "885a2a", Base0B: "566945",
		Base0C: "426b5f", Base0D: "506677", Base0E: "895270", Base0F: "985034",
	}}
	got, err := renderSyntectTheme(s)
	if err != nil {
		t.Fatal(err)
	}
	if findings := auditTmTheme(got); len(findings) != 0 {
		t.Fatalf("%v", findings)
	}
	if !strings.Contains(got, "Test &amp; Scheme") {
		t.Fatal("scheme metadata not escaped")
	}
	// The output audit must catch an unreadable fallback, too.
	if len(auditTmTheme(strings.ReplaceAll(got, "#4a5642", "#f4f1e8"))) == 0 {
		t.Fatal("unreadable foreground passed output audit")
	}
}

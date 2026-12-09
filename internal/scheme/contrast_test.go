package scheme

import (
	"os"
	"path/filepath"
	"testing"
)

// Accent policy (changed 2026-12-09 to match FokusLauncher's SyncedTheme rule):
// an explicit `accent:` is used verbatim, however it scores; the implicit
// base0D fallback swaps to the best-contrast chromatic slot only when it fails
// 3:1 on base00/base01. These tests pin both halves of that contract.

const flexokiLike = `system: "base16"
name: "Flexoki Light"
variant: "light"
accent: "ad8301"
palette:
  base00: "#FFFCF0"
  base01: "#F2F0E5"
  base02: "#E6E4D9"
  base03: "#CECDC3"
  base04: "#9F9D96"
  base05: "#403E3C"
  base06: "#282726"
  base07: "#100F0F"
  base08: "#AF3029"
  base09: "#BC5215"
  base0A: "#AD8301"
  base0B: "#66800B"
  base0C: "#24837B"
  base0D: "#205EA6"
  base0E: "#5E409D"
  base0F: "#A02F6F"
`

// Full Flexoki palette, no accent field: base0D blue passes 3:1, stays.
const flexokiNoAccent = `system: "base16"
name: "Flexoki Implicit"
variant: "light"
palette:
  base00: "#FFFCF0"
  base01: "#F2F0E5"
  base02: "#E6E4D9"
  base03: "#CECDC3"
  base04: "#9F9D96"
  base05: "#403E3C"
  base06: "#282726"
  base07: "#100F0F"
  base08: "#AF3029"
  base09: "#BC5215"
  base0A: "#AD8301"
  base0B: "#66800B"
  base0C: "#24837B"
  base0D: "#205EA6"
  base0E: "#5E409D"
  base0F: "#A02F6F"
`

// Same palette shape but base0D pale enough to fail 3:1 on base01.
const implicitFailing = `system: "base16"
name: "Implicit Failing"
variant: "light"
palette:
  base00: "#FFF8F0"
  base01: "#F2EFE8"
  base02: "#E6E4D9"
  base03: "#CECDC3"
  base04: "#9F9D96"
  base05: "#403E3C"
  base06: "#282726"
  base07: "#100F0F"
  base08: "#AF3029"
  base09: "#BC5215"
  base0A: "#AD8301"
  base0B: "#66800B"
  base0C: "#24837B"
  base0D: "#B0A89A"
  base0E: "#5E409D"
  base0F: "#A02F6F"
`

func parseString(t *testing.T, content string) *Base16 {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scheme.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestExplicitAccentIsUsedVerbatim(t *testing.T) {
	s := parseString(t, flexokiLike)
	// Mustard is 3.39:1 on base00 and 3.05:1 on base01: passes 3:1, fails the
	// old 4.5 gate. The explicit field must win.
	if got := s.ToMap()["accent-hex"]; got != "ad8301" {
		t.Fatalf("explicit accent replaced: got %q, want ad8301", got)
	}
}

func TestImplicitBase0DPassing3to1Stays(t *testing.T) {
	// Assert through ToMap(), the seam the renderer actually uses (Accent
	// stays empty and ToMap falls back to base0D).
	s := parseString(t, flexokiNoAccent)
	if got := s.ToMap()["accent-hex"]; got != "205ea6" {
		t.Fatalf("implicit passing base0D swapped: got %q, want 205ea6", got)
	}
}

func TestImplicitFailingBase0DSwaps(t *testing.T) {
	s := parseString(t, implicitFailing)
	// base0D #B0A89A fails 3:1 on base01; best-contrast chromatic slot is
	// base0E purple (highest worst-case ratio across base00/base01).
	if got := s.ToMap()["accent-hex"]; got != "5e409d" {
		t.Fatalf("implicit failing base0D not swapped: got %q, want 5e409d", got)
	}
}

func TestPromoteAccentThresholdIs3to1(t *testing.T) {
	p := Colors{Base00: "FFFCF0", Base01: "F2F0E5", Base08: "AF3029", Base0E: "5E409D"}
	// 3.05:1 minimum — above the swap threshold, below AA: must not swap.
	newAccent, _, replaced := promoteAccent("AD8301", p)
	if replaced || newAccent != "AD8301" {
		t.Fatalf("3:1-passing accent swapped: got %s (replaced=%v)", newAccent, replaced)
	}
}

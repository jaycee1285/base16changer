package ui

import (
	"bytes"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jaycee1285/base16changer/internal/scheme"
	"github.com/jaycee1285/base16changer/internal/targets"
)

func TestSchemePicker(t *testing.T) {
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("TMUX", "")
	m := New(&targets.Config{})
	var output bytes.Buffer
	m.preview.out = &output
	update := func(msg tea.Msg) { next, _ := m.Update(msg); m = next.(Model) }
	key := func(k tea.KeyType) { update(tea.KeyMsg{Type: k}) }
	typeText := func(s string) { update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	update(tea.WindowSizeMsg{Width: 87, Height: 22})
	palettes := map[string]*scheme.Base16{}
	for _, v := range []string{"dark", "light"} {
		s := &scheme.Base16{Variant: v}
		s.Palette.Base00 = "112233"
		s.Palette.Base01 = "222222"
		s.Palette.Base02 = "333333"
		s.Palette.Base03 = "444444"
		s.Palette.Base04 = "555555"
		s.Palette.Base05 = "666666"
		s.Palette.Base06 = "777777"
		s.Palette.Base07 = "888888"
		s.Palette.Base08 = "999999"
		s.Palette.Base09 = "aaaaaa"
		s.Palette.Base0A = "bbbbbb"
		s.Palette.Base0B = "cccccc"
		s.Palette.Base0C = "dddddd"
		s.Palette.Base0D = "eeeeee"
		s.Palette.Base0E = "ffffff"
		s.Palette.Base0F = "000000"
		if v == "light" {
			s.Palette.Base00 = "ffccaa"
		}
		palettes["pine-"+v] = s
	}
	update(dataLoadedMsg{schemes: []string{"pine-dark", "pine-light", "other"}, palettes: palettes})
	key(tea.KeyEnter)
	typeText("/")
	for _, r := range "adqpx" {
		typeText(string(r))
	}
	if m.query != "adqpx" || m.applying || m.selected.ModeManual || output.Len() != 0 || len(m.lists[tabSchemes].Items()) != 0 {
		t.Fatal(m.View())
	}
	key(tea.KeyEsc)
	if m.editing || m.query != "adqpx" {
		t.Fatal(m.View())
	}
	typeText("x")
	typeText("/pne")
	if len(m.lists[tabSchemes].Items()) != 2 {
		t.Fatal(m.View())
	}
	key(tea.KeyTab)
	key(tea.KeyTab)
	if !strings.Contains(m.View(), "pine-light") || strings.Contains(m.View(), "pine-dark") || lipgloss.Height(m.View()) > 22 {
		t.Fatal(lipgloss.Height(m.View()), m.View())
	}
	key(tea.KeyTab)
	key(tea.KeyEnter)
	typeText("p")
	key(tea.KeyDown)
	if m.selected.Scheme != "pine-dark" {
		t.Fatal(m.selected)
	}
	key(tea.KeyEsc)
	if m.preview.active || m.query != "pne" {
		t.Fatal(m.View())
	}
	key(tea.KeyTab)
	typeText("x")
	if m.query != "" || m.variant != 1 || len(m.lists[tabSchemes].Items()) != 1 {
		t.Fatal(m.View())
	}
	m.RestorePreview()
	out := output.String()
	if strings.Count(out, "]30001") != 1 || strings.Count(out, "]30101") != 1 || strings.Count(out, "]4;") != 44 || !strings.Contains(out, "]11;#112233") || !strings.Contains(out, "]11;#ffccaa") {
		t.Fatalf("%q", out)
	}
}

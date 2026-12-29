package ui

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/jaycee1285/base16changer/internal/scheme"
)

var variants = [...]string{"All", "Dark", "Light"}

func (m *Model) filterSchemes() {
	names := m.schemes
	if m.variant != 0 {
		names = nil
		for _, name := range m.schemes {
			if s := m.palettes[name]; s != nil && s.IsLightVariant() == (m.variant == 2) {
				names = append(names, name)
			}
		}
	}
	if m.query != "" {
		matches := list.DefaultFilter(m.query, names)
		filtered := make([]string, 0, len(matches))
		for _, match := range matches {
			filtered = append(filtered, names[match.Index])
		}
		names = filtered
	}
	l := rebuildList(m.lists[tabSchemes], names)
	l.ResetSelected()
	m.lists[tabSchemes] = l
	m.refreshPreview()
}

func (m *Model) schemeKey(msg tea.KeyMsg) bool {
	k := msg.String()
	// Bubble Tea can deliver the slash and query together.
	if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
		text := string(msg.Runes)
		if !m.editing && strings.HasPrefix(text, "/") {
			m.editing = true
			text = strings.TrimPrefix(text, "/")
		}
		if m.editing {
			m.query += strings.Map(func(r rune) rune {
				if r < 32 || r == 127 {
					return -1
				}
				return r
			}, text)
			m.filterSchemes()
			return true
		}
	}
	switch k {
	case "tab":
		m.variant = (m.variant + 1) % len(variants)
	case "esc":
		if !m.preview.active && !m.editing {
			return false
		}
		m.RestorePreview()
		m.editing = false
		return true
	case "x":
		if m.query == "" {
			return true
		}
		m.query = ""
	case "ctrl+p", "p":
		if m.preview.active {
			m.RestorePreview()
			return true
		}
		if m.applying {
			return true
		}
		if os.Getenv("TMUX") != "" || (os.Getenv("TERM") != "xterm-kitty" && os.Getenv("KITTY_WINDOW_ID") == "") {
			m.status = "Preview requires a direct Kitty window"
			return true
		}
		m.preview.active = true
		m.refreshPreview()
		return true
	case "enter":
		m.editing = false
		return false
	case "backspace", "ctrl+u":
		if !m.editing {
			return false
		}
		r := []rune(m.query)
		if k == "ctrl+u" {
			m.query = ""
		} else if len(r) > 0 {
			m.query = string(r[:len(r)-1])
		}
	case "left":
		if m.editing {
			m.editing = false
			return true
		}
		m.RestorePreview()
		return false
	default:
		return false
	}
	m.filterSchemes()
	return true
}

// Shared across Bubble Tea model copies so runTUI can restore on signal exits too.
type terminalPreview struct {
	out           io.Writer
	active, saved bool
}

func (m Model) RestorePreview() {
	if m.preview.saved {
		io.WriteString(m.preview.out, "\033]30101\033\\")
	}
	m.preview.saved = false
	m.preview.active = false
}

func (m *Model) refreshPreview() {
	if !m.preview.active {
		return
	}
	it, ok := m.lists[tabSchemes].SelectedItem().(item)
	if !ok || m.palettes[it.title] == nil {
		m.RestorePreview()
		m.status = "No scheme to preview"
		return
	}
	colors, err := terminalColors(m.palettes[it.title])
	if err != nil {
		m.RestorePreview()
		m.status = err.Error()
		return
	}
	if !m.preview.saved {
		colors = "\033]30001\033\\" + colors
		m.preview.saved = true
	}
	io.WriteString(m.preview.out, colors)
}

// Use theme.sh's apply_theme OSC protocol with the same slots as kittyTemplate.
func terminalColors(s *scheme.Base16) (string, error) {
	p := s.Palette
	slots := []string{p.Base00, p.Base08, p.Base0B, p.Base0A, p.Base0D, p.Base0E, p.Base0C, p.Base05,
		p.Base03, p.Base08, p.Base0B, p.Base0A, p.Base0D, p.Base0E, p.Base0C, p.Base07,
		p.Base09, p.Base0F, p.Base01, p.Base02, p.Base04, p.Base06}
	var b strings.Builder
	for i, c := range slots {
		if _, err := hex.DecodeString(c); len(c) != 6 || err != nil {
			return "", fmt.Errorf("Invalid preview color %d", i)
		}
		fmt.Fprintf(&b, "\033]4;%d;#%s\a", i, c)
	}
	fmt.Fprintf(&b, "\033]10;#%s\a\033]11;#%s\a\033]12;#%s\a", p.Base05, p.Base00, p.Base05)
	return b.String(), nil
}

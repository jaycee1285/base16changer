package targets

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jaycee1285/base16changer/internal/scheme"
	"github.com/jaycee1285/base16changer/internal/template"
	"golang.org/x/sys/unix"
)

// DesktopTheme uses the phone's v1 theme contract, with optional source metadata.
// Other machines may read this snapshot, but only its named machine publishes it.
type DesktopTheme struct {
	Version   int               `json:"version"`
	Name      string            `json:"name"`
	File      string            `json:"file"`
	Source    string            `json:"source,omitempty"`
	Mode      string            `json:"mode"`
	UpdatedAt string            `json:"updatedAt"`
	SetBy     string            `json:"setBy"`
	Wallpaper *string           `json:"wallpaper"`
	Colors    map[string]string `json:"colors"`
}

type BrowserTheme struct {
	Colors     map[string]string `json:"colors"`
	Properties map[string]string `json:"properties"`
}

// BrowserPayload is consumed by the chrome loader and base16-accent extension.
// Both CSS strings are generated from one validated snapshot, never parsed from
// a stylesheet: normal/private selectors retain their original scopes.
type BrowserPayload struct {
	Version      int          `json:"version"`
	Name         string       `json:"name"`
	Mode         string       `json:"mode"`
	ChromeCSS    string       `json:"chromeCSS"`
	SideberyCSS  string       `json:"sideberyCSS"`
	Theme        BrowserTheme `json:"theme"`
	PrivateTheme BrowserTheme `json:"privateTheme"`
}

func machineName() string {
	host, _ := os.Hostname()
	host = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.ToLower(host))
	if host == "" {
		return "desktop"
	}
	return host
}

func defaultDesktopThemePath(home string) string {
	if path := os.Getenv("BASE16_THEME_FILE"); path != "" {
		return path
	}
	return filepath.Join(home, "syncthing", "theme-"+machineName()+".json")
}

func themeMode(s *scheme.Base16) string {
	mode := strings.ToLower(strings.TrimSpace(s.Variant))
	if mode == "light" || mode == "dark" {
		return mode
	}
	if s.IsLightVariant() {
		return "light"
	}
	return "dark"
}

func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func validateScheme(s *scheme.Base16) error {
	if s == nil {
		return errors.New("missing scheme")
	}
	for i := 0; i < 16; i++ {
		key := fmt.Sprintf("base%02x", i)
		if !validHex(s.Palette.Hex(key)) {
			return fmt.Errorf("invalid %s: expected six hex digits", key)
		}
	}
	if s.Accent != "" && !validHex("#"+s.Accent) {
		return errors.New("invalid accent: expected six hex digits")
	}
	return nil
}

func makeDesktopTheme(cfg *Config, s *scheme.Base16) (DesktopTheme, error) {
	if err := validateScheme(s); err != nil {
		return DesktopTheme{}, err
	}
	m := s.ToMap()
	mode := themeMode(s)
	colors := map[string]string{
		"variant": mode, "background": "#" + m["base00-hex"],
		"foreground": "#" + m["base05-hex"], "surface": "#" + m["base01-hex"],
		"surfaceVariant": "#" + m["base02-hex"], "accent": "#" + m["accent-hex"],
	}
	for i := 0; i < 16; i++ {
		key := fmt.Sprintf("base%02x", i)
		colors[key] = strings.ToLower(s.Palette.Hex(key))
	}
	ansi := []int{0, 8, 11, 10, 13, 14, 12, 5, 3, 8, 11, 10, 13, 14, 12, 7}
	for i, base := range ansi {
		colors[fmt.Sprintf("color%d", i)] = colors[fmt.Sprintf("base%02x", base)]
	}
	source := cfg.SelectedScheme
	if source != "" && filepath.Ext(source) == "" {
		if resolved, err := FindScheme(source); err == nil {
			source = resolved
		}
	}
	file := filepath.Base(source)
	if source == "" {
		file = m["scheme-slug"] + ".yaml"
	}
	var wallpaper *string
	if cfg.Wallpaper != "" {
		value := cfg.Wallpaper
		wallpaper = &value
	}
	return DesktopTheme{
		Version: 1, Name: s.Name, File: file, Source: source, Mode: mode,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		SetBy:     "base16changer@" + machineName(), Wallpaper: wallpaper, Colors: colors,
	}, nil
}

// PublishDesktopTheme atomically replaces only this desktop's snapshot.
func PublishDesktopTheme(cfg *Config, s *scheme.Base16) error {
	if cfg.DesktopThemeJSON == "" {
		return nil
	}
	theme, err := makeDesktopTheme(cfg, s)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(theme, "", "  ")
	if err != nil {
		return err
	}
	if cfg.DryRun {
		logf(cfg, "  Would write desktop theme: %s\n", cfg.DesktopThemeJSON)
		return nil
	}
	return atomicThemeWrite(cfg.DesktopThemeJSON, append(data, '\n'))
}

func atomicThemeWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".base16-theme-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0644); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	if d, err := os.Open(dir); err == nil {
		defer d.Close()
		return d.Sync()
	}
	return nil
}

// ApplyBrowser is deliberately limited to browser outputs for isolated proofs.
func ApplyBrowser(cfg *Config, s *scheme.Base16) error {
	if err := validateScheme(s); err != nil {
		return err
	}
	for _, apply := range []func(*Config, *scheme.Base16) error{applyLibrewolf, applyFirefoxAccent, applySidebery} {
		if err := apply(cfg, s); err != nil {
			return err
		}
	}
	return PublishDesktopTheme(cfg, s)
}

func schemeFromDesktopTheme(t DesktopTheme) (*scheme.Base16, error) {
	if t.Version != 1 || t.Mode != "light" && t.Mode != "dark" {
		return nil, errors.New("expected theme version 1 and mode light/dark")
	}
	for i := 0; i < 16; i++ {
		key := fmt.Sprintf("base%02x", i)
		if !validHex(t.Colors[key]) {
			return nil, fmt.Errorf("invalid snapshot color %s", key)
		}
	}
	accent := t.Colors["accent"]
	if accent == "" {
		accent = t.Colors["base0d"]
	}
	if !validHex(accent) {
		return nil, errors.New("invalid snapshot accent")
	}
	c := func(key string) string { return strings.ToLower(strings.TrimPrefix(t.Colors[key], "#")) }
	return &scheme.Base16{
		Name: t.Name, Variant: t.Mode, Accent: strings.TrimPrefix(accent, "#"),
		Palette: scheme.Colors{
			Base00: c("base00"), Base01: c("base01"), Base02: c("base02"), Base03: c("base03"),
			Base04: c("base04"), Base05: c("base05"), Base06: c("base06"), Base07: c("base07"),
			Base08: c("base08"), Base09: c("base09"), Base0A: c("base0a"), Base0B: c("base0b"),
			Base0C: c("base0c"), Base0D: c("base0d"), Base0E: c("base0e"), Base0F: c("base0f"),
		},
	}, nil
}

func browserPayload(t DesktopTheme) (BrowserPayload, error) {
	s, err := schemeFromDesktopTheme(t)
	if err != nil {
		return BrowserPayload{}, err
	}
	m := s.ToMap()
	chromeCSS, err := template.RenderString(librewolfTemplate, m)
	if err != nil {
		return BrowserPayload{}, err
	}
	// Extra specificity makes refreshed root/private values beat the startup
	// copy without discarding selector context. Direct normal rules read those
	// live values; literal private rules also gain this specificity.
	chromeCSS = strings.ReplaceAll(chromeCSS, ":root", ":root:not(#base16-live-inactive)")
	sideberyCSS, err := template.RenderString(sideberyTemplate, m)
	if err != nil {
		return BrowserPayload{}, err
	}
	sideberyCSS = strings.ReplaceAll(sideberyCSS, "#root.root", "#root.Sidebar")
	color := func(base string) string { return "#" + m[base+"-hex"] }
	role := map[string]string{
		"frame": "base00", "frame_inactive": "base01", "tab_background_text": "base05",
		"toolbar": "base01", "toolbar_text": "base05", "toolbar_top_separator": "base03",
		"toolbar_bottom_separator": "base03", "toolbar_vertical_separator": "base03",
		"toolbar_field": "base00", "toolbar_field_text": "base05", "toolbar_field_border": "base05",
		"toolbar_field_border_focus": "accent", "toolbar_field_focus": "base00",
		"toolbar_field_text_focus": "base05", "toolbar_field_highlight": "accent",
		"toolbar_field_highlight_text": "base00", "icons": "base05", "icons_attention": "base0A",
		"button_background_hover": "base02", "button_background_active": "base02",
		"tab_selected": "base00", "tab_text": "base05", "tab_line": "accent", "tab_loading": "accent",
		"tab_background_separator": "base03", "popup": "base01", "popup_text": "base05",
		"popup_border": "base05", "popup_highlight": "base02", "popup_highlight_text": "base05",
		"sidebar": "base00", "sidebar_text": "base05", "sidebar_border": "base05",
		"sidebar_highlight": "base02", "sidebar_highlight_text": "base05",
	}
	colors := make(map[string]string, len(role))
	for key, base := range role {
		colors[key] = color(base)
	}
	priv := map[string]string{}
	for key, value := range colors {
		priv[key] = value
	}
	// Preserve the established private-window fallback against Firefox's forced
	// dark chrome. The privileged CSS path independently preserves scheme colors.
	fg := privateAccent(m)
	for _, key := range []string{"tab_background_text", "toolbar_text", "toolbar_field_text", "toolbar_field_text_focus", "tab_text", "popup_text", "tab_line", "tab_loading", "icons"} {
		priv[key] = fg
	}
	priv["frame"], priv["frame_inactive"] = "#1c1b22", "#1c1b22"
	priv["toolbar"] = "#2b2a33"
	priv["toolbar_field"], priv["toolbar_field_focus"], priv["popup"] = "#42414d", "#42414d", "#1c1b22"
	return BrowserPayload{
		Version: 1, Name: t.Name, Mode: t.Mode, ChromeCSS: chromeCSS, SideberyCSS: sideberyCSS,
		Theme:        BrowserTheme{Colors: colors, Properties: map[string]string{"color_scheme": t.Mode, "content_color_scheme": t.Mode}},
		PrivateTheme: BrowserTheme{Colors: priv, Properties: map[string]string{"color_scheme": "dark", "content_color_scheme": t.Mode}},
	}, nil
}

func privateAccent(m map[string]string) string {
	best := "#" + m["accent-hex"]
	const field, chrome = "#42414d", "#1c1b22"
	bestMin := scheme.MinRatio(best, field, chrome)
	if bestMin >= scheme.AAThreshold {
		return best
	}
	for _, key := range []string{"base07", "base06", "base05", "base0A", "base0B", "base0C", "base0D", "base0E"} {
		candidate := "#" + m[key+"-hex"]
		if ratio := scheme.MinRatio(candidate, field, chrome); ratio > bestMin {
			best, bestMin = candidate, ratio
		}
	}
	return best
}

func readBrowserPayload(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var theme DesktopTheme
	if err := json.Unmarshal(data, &theme); err != nil {
		return nil, err
	}
	payload, err := browserPayload(theme)
	if err != nil {
		return nil, err
	}
	return json.Marshal(payload)
}

func writeBrowserMessage(out io.Writer, data []byte, native bool) error {
	var frame bytes.Buffer
	if native {
		if len(data) > 1024*1024 {
			return errors.New("browser payload exceeds native messaging limit")
		}
		var length [4]byte
		binary.NativeEndian.PutUint32(length[:], uint32(len(data)))
		frame.Write(length[:])
	} else {
		data = append(data, '\n')
	}
	frame.Write(data)
	_, err := io.Copy(out, &frame)
	return err
}

// WatchBrowser streams initial/current valid state and retains the last good
// palette on malformed or missing files. The parent directory is watched so
// atomic replacement keeps working. stdin EOF ties the child to its browser.
func WatchBrowser(ctx context.Context, path string, input io.Reader, out, diagnostics io.Writer, native bool) error {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, input)
		close(done)
	}()
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	dir, name := filepath.Dir(path), filepath.Base(path)
	wd := -1
	var last []byte
	var lastError string
	dirty := true
	reload := func() error {
		data, err := readBrowserPayload(path)
		if err != nil {
			if message := err.Error(); message != lastError {
				fmt.Fprintf(diagnostics, "base16 browser: retaining last palette: %s\n", message)
				lastError = message
			}
			return nil
		}
		lastError = ""
		if bytes.Equal(data, last) {
			return nil
		}
		if err := writeBrowserMessage(out, data, native); err != nil {
			return err
		}
		last = data
		return nil
	}
	buf := make([]byte, 64*1024)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-done:
			return nil
		default:
		}
		if wd == -1 {
			wd, err = unix.InotifyAddWatch(fd, dir, unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO|unix.IN_CREATE|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF)
			if err == nil {
				dirty = true // armed before reading: catch changes while reconnecting
			}
		}
		if dirty {
			if err := reload(); err != nil {
				return err
			}
			dirty = false
		}
		_, err = unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 200)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		n, err := unix.Read(fd, buf)
		if err == unix.EAGAIN {
			continue
		}
		if err != nil {
			return err
		}
		for offset := 0; offset+unix.SizeofInotifyEvent <= n; {
			mask := binary.NativeEndian.Uint32(buf[offset+4 : offset+8])
			length := int(binary.NativeEndian.Uint32(buf[offset+12 : offset+16]))
			end := offset + unix.SizeofInotifyEvent + length
			if end > n {
				break
			}
			eventName := strings.TrimRight(string(buf[offset+unix.SizeofInotifyEvent:end]), "\x00")
			if mask&(unix.IN_IGNORED|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF) != 0 {
				if wd != -1 {
					_, _ = unix.InotifyRmWatch(fd, uint32(wd))
				}
				wd, dirty = -1, true
			}
			if eventName == name || mask&unix.IN_Q_OVERFLOW != 0 {
				dirty = true
			}
			offset = end
		}
	}
}

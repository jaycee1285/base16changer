package targets

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jaycee1285/base16changer/internal/scheme"
)

func browserFixture() *scheme.Base16 {
	return &scheme.Base16{
		Name: "Test café", Variant: "light", Accent: "9e1d40",
		Palette: scheme.Colors{
			Base00: "fafafa", Base01: "ededed", Base02: "dddddd", Base03: "888888",
			Base04: "555555", Base05: "222222", Base06: "111111", Base07: "ffffff",
			Base08: "b51d29", Base09: "a34f1b", Base0A: "9d720a", Base0B: "347c1b",
			Base0C: "257a7d", Base0D: "235eb5", Base0E: "8736a5", Base0F: "845027",
		},
	}
}

func TestDesktopThemeContractAndAtomicPublish(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BASE16_THEME_FILE", "")
	defaultPath := defaultDesktopThemePath(home)
	if defaultPath != filepath.Join(home, "syncthing", "theme-"+machineName()+".json") {
		t.Fatalf("unexpected per-machine path %s", defaultPath)
	}
	t.Setenv("BASE16_THEME_FILE", filepath.Join(home, "test-override.json"))
	if got := defaultDesktopThemePath(home); got != os.Getenv("BASE16_THEME_FILE") {
		t.Fatalf("environment override ignored: %s", got)
	}
	phone := filepath.Join(home, "syncthing", "themes", "active.json")
	if err := os.MkdirAll(filepath.Dir(phone), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(phone, []byte("phone remains separate"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{DesktopThemeJSON: defaultPath, SelectedScheme: "/themes/test.yaml"}
	if err := PublishDesktopTheme(cfg, browserFixture()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(defaultPath)
	if err != nil {
		t.Fatal(err)
	}
	var published DesktopTheme
	if err := json.Unmarshal(data, &published); err != nil {
		t.Fatal(err)
	}
	if published.Version != 1 || published.Mode != "light" || published.File != "test.yaml" || published.Source != "/themes/test.yaml" || published.Wallpaper != nil {
		t.Fatalf("wrong phone-compatible metadata: %#v", published)
	}
	if !strings.HasPrefix(published.SetBy, "base16changer@") {
		t.Fatalf("missing publisher identity: %q", published.SetBy)
	}
	if _, err := time.Parse(time.RFC3339Nano, published.UpdatedAt); err != nil {
		t.Fatalf("bad timestamp: %v", err)
	}
	for _, pair := range [][2]string{{"accent", "#9e1d40"}, {"base0a", "#9d720a"}, {"base0f", "#845027"}, {"color1", "#b51d29"}, {"color4", "#235eb5"}, {"color8", "#888888"}, {"color15", "#ffffff"}} {
		if got := published.Colors[pair[0]]; got != pair[1] {
			t.Errorf("%s = %s, want %s", pair[0], got, pair[1])
		}
	}
	if _, exists := published.Colors["base0A"]; exists {
		t.Error("base16 keys must use phone's lowercase spelling")
	}
	if got, _ := os.ReadFile(phone); string(got) != "phone remains separate" {
		t.Error("desktop publisher changed phone theme")
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(defaultPath), ".base16-theme-*"))
	if len(files) != 0 {
		t.Fatalf("temporary files left behind: %v", files)
	}
	before := append([]byte(nil), data...)
	cfg.DryRun = true
	s := browserFixture()
	s.Name = "Dry run"
	if err := PublishDesktopTheme(cfg, s); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(defaultPath); !bytes.Equal(before, after) {
		t.Error("dry run wrote snapshot")
	}
}

func TestBrowserPayloadPreservesScopesAndUsesThemeAPIColors(t *testing.T) {
	snapshot, err := makeDesktopTheme(&Config{}, browserFixture())
	if err != nil {
		t.Fatal(err)
	}
	payload, err := browserPayload(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.ChromeCSS, ":root:not(#base16-live-inactive)[privatebrowsingmode=\"temporary\"] #urlbar") || !strings.Contains(payload.ChromeCSS, "--mm-accent: #9e1d40;") {
		t.Fatal("chrome overlay lost private scope or explicit accent")
	}
	if !strings.Contains(payload.SideberyCSS, "#root.Sidebar {") || strings.Contains(payload.SideberyCSS, "#root.root") {
		t.Fatal("Sidebery palette does not target actual fork root")
	}
	if payload.Theme.Colors["tab_line"] != "#9e1d40" || payload.Theme.Properties["color_scheme"] != "light" {
		t.Fatalf("incorrect theme mapping: %#v", payload.Theme)
	}
	for key, value := range payload.Theme.Colors {
		if !validHex(value) {
			t.Errorf("%s is not a valid Theme API hex color: %s", key, value)
		}
	}
	fg := payload.PrivateTheme.Colors["toolbar_field_text"]
	if ratio := scheme.MinRatio(fg, "#42414d", "#1c1b22"); ratio < scheme.AAThreshold {
		t.Errorf("private-window fallback %s fails established contrast surfaces: %v", fg, ratio)
	}
	delete(snapshot.Colors, "base0f")
	if _, err := browserPayload(snapshot); err == nil {
		t.Error("malformed snapshot accepted")
	}
}

func TestBrowserNativeFrameCountsUTF8Bytes(t *testing.T) {
	data := []byte(`{"name":"café"}`)
	var framed bytes.Buffer
	if err := writeBrowserMessage(&framed, data, true); err != nil {
		t.Fatal(err)
	}
	length := binary.NativeEndian.Uint32(framed.Bytes()[:4])
	if int(length) != len(data) || !bytes.Equal(framed.Bytes()[4:], data) {
		t.Fatalf("wrong native frame length/payload: %v", framed.Bytes())
	}
}

type payloadChannel chan BrowserPayload

func (c payloadChannel) Write(data []byte) (int, error) {
	var payload BrowserPayload
	if err := json.Unmarshal(bytes.TrimSpace(data), &payload); err != nil {
		return 0, err
	}
	c <- payload
	return len(data), nil
}

func receivePayload(t *testing.T, c payloadChannel, name string) {
	t.Helper()
	select {
	case payload := <-c:
		if payload.Name != name {
			t.Fatalf("got palette %q, want %q", payload.Name, name)
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("timed out waiting for %q", name)
	}
}

func TestBrowserWatcherAtomicReplacementRecoveryAndParentEOF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme-zed.json")
	cfg := &Config{DesktopThemeJSON: path}
	s := browserFixture()
	if err := PublishDesktopTheme(cfg, s); err != nil {
		t.Fatal(err)
	}
	input, parent := io.Pipe()
	defer input.Close()
	defer parent.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(payloadChannel, 8)
	done := make(chan error, 1)
	go func() { done <- WatchBrowser(ctx, path, input, out, io.Discard, false) }()
	receivePayload(t, out, s.Name)
	if err := atomicThemeWrite(path, []byte("{broken")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-out:
		t.Fatal("watcher replaced last good palette with malformed input")
	case <-time.After(250 * time.Millisecond):
	}
	s.Name = "Recovered"
	s.Palette.Base00 = "f0eeee"
	if err := PublishDesktopTheme(cfg, s); err != nil {
		t.Fatal(err)
	}
	receivePayload(t, out, "Recovered")
	// A metadata-only rewrite must not repaint every window.
	if err := PublishDesktopTheme(cfg, s); err != nil {
		t.Fatal(err)
	}
	select {
	case <-out:
		t.Fatal("unchanged palette emitted twice")
	case <-time.After(250 * time.Millisecond):
	}
	parent.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("watcher survived browser stdin EOF")
	}
}

func TestBrowserWatcherMissingDirectoryThenDirectWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-yet-created", "theme-zed.json")
	input, parent := io.Pipe()
	defer input.Close()
	defer parent.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(payloadChannel, 8)
	done := make(chan error, 1)
	go func() { done <- WatchBrowser(ctx, path, input, out, io.Discard, false) }()
	if err := PublishDesktopTheme(&Config{DesktopThemeJSON: path}, browserFixture()); err != nil {
		t.Fatal(err)
	}
	receivePayload(t, out, "Test café")
	snapshot, _ := makeDesktopTheme(&Config{}, browserFixture())
	snapshot.Name = "Direct close-write"
	data, _ := json.Marshal(snapshot)
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	receivePayload(t, out, snapshot.Name)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("watcher ignored cancellation")
	}
}

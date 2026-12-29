package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jaycee1285/base16changer/internal/scheme"
	"github.com/jaycee1285/base16changer/internal/targets"
	"github.com/jaycee1285/base16changer/internal/ui"
)

func main() {
	var (
		schemeName     string
		schemePath     string
		schemesDir     string
		iconTheme      string
		wallpaper      string
		darkMode       bool
		listFlag       bool
		listIcons      bool
		listWallpapers bool
		dryRun         bool
		checkFlag      bool
		restartBar     bool
		themeFile      string
		browserOnly    bool
		browserWatch   bool
		browserHost    bool
	)

	flag.StringVar(&schemeName, "scheme", "", "Name of the scheme (e.g., gruvbox-dark-medium)")
	flag.StringVar(&schemePath, "path", "", "Direct path to scheme YAML file")
	flag.StringVar(&schemesDir, "schemes-dir", "", "Directory containing scheme YAML files")
	flag.StringVar(&iconTheme, "icon", "", "Icon theme to apply")
	flag.StringVar(&wallpaper, "wallpaper", "", "Wallpaper filename or path to recolor and apply")
	flag.BoolVar(&darkMode, "dark", false, "Use dark theme variant (Orchis-Dark-Compact)")
	flag.BoolVar(&listFlag, "list", false, "List available schemes")
	flag.BoolVar(&listIcons, "list-icons", false, "List available icon themes")
	flag.BoolVar(&listWallpapers, "list-wallpapers", false, "List available wallpapers")
	flag.BoolVar(&dryRun, "dry-run", false, "Show what would be done without making changes")
	flag.BoolVar(&checkFlag, "check", false, "Audit the render-layer tokens (contrast + distinguishability) for one scheme, or all schemes if none is named. Exits non-zero on any failure.")
	flag.BoolVar(&restartBar, "restart-bar", false, "Kill and relaunch ferritebar after apply (only needed for ferritebar builds older than 2026-11-26, which cannot reload a theme in place)")
	flag.StringVar(&themeFile, "theme-file", "", "Desktop theme snapshot (default BASE16_THEME_FILE or ~/syncthing/theme-<hostname>.json)")
	flag.BoolVar(&browserOnly, "browser-only", false, "Write browser CSS/accent and desktop snapshot only; do not change other desktop targets")
	flag.BoolVar(&browserWatch, "browser-watch", false, "Stream live browser palettes as JSON lines until stdin closes")
	flag.BoolVar(&browserHost, "browser-host", false, "Stream live browser palettes using native messaging framing until stdin closes")
	flag.Parse()

	// Also accept scheme name as positional arg
	if schemeName == "" && len(flag.Args()) > 0 {
		schemeName = flag.Args()[0]
	}

	cfg := targets.DefaultConfig()
	cfg.DryRun = dryRun
	cfg.RestartFerritebar = restartBar
	cfg.DarkMode = darkMode
	cfg.IconTheme = iconTheme
	cfg.Wallpaper = wallpaper
	cfg.BrowserOnly = browserOnly
	if themeFile != "" {
		cfg.DesktopThemeJSON = themeFile
	}
	if browserWatch || browserHost {
		if browserWatch && browserHost {
			fmt.Fprintln(os.Stderr, "choose -browser-watch or -browser-host")
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := targets.WatchBrowser(ctx, cfg.DesktopThemeJSON, os.Stdin, os.Stdout, os.Stderr, browserHost); err != nil {
			fmt.Fprintln(os.Stderr, "base16 browser:", err)
			os.Exit(1)
		}
		return
	}
	if schemesDir != "" {
		cfg.SchemesDir = schemesDir
	}

	// Handle list commands
	if listFlag {
		if schemesDir != "" {
			listSchemesFromDir(schemesDir)
		} else {
			listAllSchemes()
		}
		return
	}
	if listIcons {
		listIconThemes()
		return
	}
	if listWallpapers {
		listWallpaperFiles()
		return
	}
	if checkFlag {
		runCheck(cfg, schemeName, schemePath)
		return
	}

	// If no scheme specified, launch TUI
	if schemeName == "" && schemePath == "" {
		if browserOnly {
			fmt.Fprintln(os.Stderr, "-browser-only requires -path or a scheme name")
			os.Exit(2)
		}
		runTUI(cfg)
		return
	}

	// CLI mode
	runCLI(cfg, schemeName, schemePath)
}

func runTUI(cfg *targets.Config) {
	cfg.Quiet = true
	m := ui.New(cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	m.RestorePreview()
	if err != nil {
		fmt.Fprintln(os.Stderr, "base16changer error:", err)
		os.Exit(1)
	}
}

func runCLI(cfg *targets.Config, schemeName, schemePath string) {
	cfg.SelectedScheme = schemeName

	// Resolve scheme path
	var schemeFile string
	var err error
	if schemePath != "" {
		schemeFile = schemePath
	} else if cfg.SchemesDir != "" {
		// Try both extensions
		for _, ext := range []string{".yaml", ".yml"} {
			path := filepath.Join(cfg.SchemesDir, schemeName+ext)
			if _, err := os.Stat(path); err == nil {
				schemeFile = path
				break
			}
		}
		if schemeFile == "" {
			schemeFile = filepath.Join(cfg.SchemesDir, schemeName+".yaml") // fallback for error msg
		}
	} else {
		// Search standard locations
		schemeFile, err = targets.FindScheme(schemeName)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			fmt.Fprintf(os.Stderr, "Searched: %v\n", targets.SchemesDirs())
			os.Exit(1)
		}
	}

	// Parse scheme
	cfg.SelectedScheme = schemeFile
	s, err := scheme.Parse(schemeFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Auto-derive Orchis variant unless -dark was passed explicitly. Gogh
	// .yml files often leave variant blank, so fall back to palette luminance.
	if !cfg.DarkMode && (strings.EqualFold(strings.TrimSpace(s.Variant), "dark") || !s.IsLightVariant()) {
		cfg.DarkMode = true
	}

	// Apply
	if err := targets.Apply(cfg, s); err != nil {
		fmt.Fprintf(os.Stderr, "Error applying scheme: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nDone!")
}

func runCheck(cfg *targets.Config, schemeName, schemePath string) {
	// One scheme named (by --path, --scheme, or positional): detailed report.
	if schemePath != "" || schemeName != "" {
		file := schemePath
		if file == "" {
			var err error
			if cfg.SchemesDir != "" {
				for _, ext := range []string{".yaml", ".yml"} {
					p := filepath.Join(cfg.SchemesDir, schemeName+ext)
					if _, statErr := os.Stat(p); statErr == nil {
						file = p
						break
					}
				}
			}
			if file == "" {
				file, err = targets.FindScheme(schemeName)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Error: %v\n", err)
					os.Exit(1)
				}
			}
		}
		s, err := scheme.Parse(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		rep := targets.Audit(s)
		printCheckReport(rep)
		if rep.Failed() {
			os.Exit(1)
		}
		return
	}

	// No scheme named: sweep every scheme found, one line each. Honour
	// --schemes-dir if it was given, else the standard search paths.
	var names []string
	resolve := targets.FindScheme
	if cfg.SchemesDir != "" {
		names, _ = targets.ScanSchemesDir(cfg.SchemesDir)
		resolve = func(n string) (string, error) {
			for _, ext := range []string{".yaml", ".yml"} {
				p := filepath.Join(cfg.SchemesDir, n+ext)
				if _, err := os.Stat(p); err == nil {
					return p, nil
				}
			}
			return "", fmt.Errorf("not found in %s", cfg.SchemesDir)
		}
	} else {
		names = targets.ScanAllSchemes()
	}
	var failed, errored int
	for _, name := range names {
		file, err := resolve(name)
		if err != nil {
			continue
		}
		s, err := scheme.Parse(file)
		if err != nil {
			fmt.Printf("  %-38s ERROR  %v\n", name, err)
			errored++
			continue
		}
		rep := targets.Audit(s)
		if rep.Failed() {
			failed++
			fmt.Printf("  %-38s FAIL   %d finding(s)\n", name, len(rep.Findings))
		} else {
			fmt.Printf("  %-38s ok\n", name)
		}
	}
	fmt.Printf("\n%d scheme(s): %d clean, %d with findings, %d unreadable\n",
		len(names), len(names)-failed-errored, failed, errored)
	fmt.Println("(GTK/Orchis is not covered — see TASKBOARD-WCAG.md. Low-chroma schemes")
	fmt.Println(" will report ANSI-slot collisions that may be intentional.)")
	if failed > 0 || errored > 0 {
		os.Exit(1)
	}
}

func printCheckReport(rep *targets.Report) {
	variant := rep.Variant
	if variant == "" {
		variant = "?"
	}
	fmt.Printf("CHECK  %s  (%s)\n", rep.Scheme, variant)
	if !rep.Failed() {
		fmt.Println("  no findings across kitty · fuzzel · mako · sidebery · librewolf · openbox · tmTheme · GtkSourceView")
		return
	}
	for _, f := range rep.Findings {
		fmt.Printf("  %s\n", f.String())
	}
	fmt.Printf("\n  %d finding(s). GTK/Orchis not covered (see TASKBOARD-WCAG.md).\n", len(rep.Findings))
}

func listAllSchemes() {
	schemes := targets.ScanAllSchemes()
	fmt.Printf("Available schemes (from %v):\n\n", targets.SchemesDirs())
	printColumns(schemes, 3)
	fmt.Printf("\nTotal: %d schemes\n", len(schemes))
}

func listSchemesFromDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading schemes directory: %v\n", err)
		fmt.Fprintf(os.Stderr, "Expected: %s\n", dir)
		os.Exit(1)
	}

	fmt.Printf("Available schemes in %s:\n\n", dir)

	var schemes []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".yaml") {
			schemes = append(schemes, strings.TrimSuffix(name, ".yaml"))
		} else if strings.HasSuffix(name, ".yml") {
			schemes = append(schemes, strings.TrimSuffix(name, ".yml"))
		}
	}

	printColumns(schemes, 3)
	fmt.Printf("\nTotal: %d schemes\n", len(schemes))
}

func listIconThemes() {
	icons := targets.ScanIconThemes()
	fmt.Println("Available icon themes:")
	fmt.Println()
	printColumns(icons, 3)
	fmt.Printf("\nTotal: %d icon themes\n", len(icons))
}

func listWallpaperFiles() {
	walls := targets.ScanWallpapers()
	fmt.Printf("Available wallpapers in %s:\n\n", strings.Join(targets.WallpaperDirs(), ", "))
	printColumns(walls, 2)
	fmt.Printf("\nTotal: %d wallpapers\n", len(walls))
}

func printColumns(items []string, cols int) {
	for i, s := range items {
		fmt.Printf("%-35s", s)
		if (i+1)%cols == 0 {
			fmt.Println()
		}
	}
	if len(items)%cols != 0 {
		fmt.Println()
	}
}

package targets

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
)

// Replace only the root theme/name text, preserving all other rc.xml content,
// including comments, font names, attributes, and compositor-specific settings.
func setRcTheme(content []byte, theme string) ([]byte, error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	var path []string
	var start, end int64
	var found bool
	for {
		before := decoder.InputOffset()
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			path = append(path, token.Name.Local)
			if len(path) == 3 && path[1] == "theme" && path[2] == "name" {
				if found {
					return nil, fmt.Errorf("multiple theme/name entries")
				}
				start = decoder.InputOffset()
			}
		case xml.EndElement:
			if len(path) == 3 && path[1] == "theme" && path[2] == "name" {
				end, found = before, true
			}
			path = path[:len(path)-1]
		}
	}
	if !found {
		return nil, fmt.Errorf("missing theme/name entry")
	}
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(theme)); err != nil {
		return nil, err
	}
	result := append([]byte(nil), content[:start]...)
	result = append(result, escaped.Bytes()...)
	result = append(result, content[end:]...)
	return result, nil
}

func updateCompositorRcXml(cfg *Config, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	updated, err := setRcTheme(content, cfg.GtkThemeName)
	if err != nil {
		return fmt.Errorf("update %s: %w", path, err)
	}
	if cfg.DryRun {
		logf(cfg, "  Would set theme to %s in: %s\n", cfg.GtkThemeName, path)
		return nil
	}
	if bytes.Equal(content, updated) {
		return nil
	}
	return os.WriteFile(path, updated, 0644)
}

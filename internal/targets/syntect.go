package targets

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/jaycee1285/base16changer/internal/scheme"
)

// renderSyntectTheme generates the selected palette directly. A pre-existing
// tmTheme is never required and cannot leave an older scheme active.
func renderSyntectTheme(s *scheme.Base16) (string, error) {
	m, err := s.EditorMap()
	if err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString(xml.Header + "<plist version=\"1.0\">\n<dict>\n")
	entry := func(key, value string) {
		fmt.Fprintf(&out, "<key>%s</key><string>", key)
		_ = xml.EscapeText(&out, []byte(value))
		out.WriteString("</string>\n")
	}
	entry("name", s.Name)
	entry("author", s.Author)
	out.WriteString("<key>settings</key><array>\n<dict><key>settings</key><dict>\n")
	for _, setting := range []struct{ key, token string }{
		{"background", "base00-hex"},
		{"foreground", "editor-foreground-hex"},
		{"caret", "editor-foreground-hex"},
		{"selection", "base02-hex"},
		{"selectionForeground", "editor-selection-foreground-hex"},
		{"lineHighlight", "base01-hex"},
		{"invisibles", "editor-foreground-hex"},
	} {
		entry(setting.key, "#"+m[setting.token])
	}
	out.WriteString("</dict></dict>\n")
	for _, rule := range []struct{ name, scope, token, font string }{
		{"Comments", "comment, punctuation.definition.comment", "editor-foreground-hex", ""},
		{"Punctuation", "punctuation.definition.string, punctuation.definition.variable, punctuation.definition.parameters, punctuation.definition.array", "editor-foreground-hex", ""},
		{"Operators", "keyword.operator", "editor-foreground-hex", ""},
		{"Keywords", "keyword, storage", "base0E-aa-hex", ""},
		{"Variables", "variable", "base08-aa-hex", ""},
		{"Functions", "entity.name.function", "base0D-aa-hex", ""},
		{"Classes", "entity.name.type, entity.other.inherited-class", "base0A-aa-hex", ""},
		{"Methods", "meta.function-call", "base0D-aa-hex", ""},
		{"Support", "support", "base0C-aa-hex", ""},
		{"Strings", "string", "base0B-aa-hex", ""},
		{"Numbers", "constant.numeric", "base09-aa-hex", ""},
		{"Constants", "constant.language, constant.character, constant.other", "base09-aa-hex", ""},
		{"Tags", "entity.name.tag", "base08-aa-hex", ""},
		{"Attributes", "entity.other.attribute-name", "base09-aa-hex", ""},
		{"Attribute IDs", "entity.other.attribute-name.id", "base0D-aa-hex", ""},
		{"Selector", "meta.selector", "base0E-aa-hex", ""},
		{"Headings", "markup.heading, entity.name.section", "base0D-aa-hex", "bold"},
		{"Bold", "markup.bold", "base0A-aa-hex", "bold"},
		{"Italic", "markup.italic", "base0E-aa-hex", "italic"},
		{"Code", "markup.raw, markup.inline.raw", "base0B-aa-hex", ""},
		{"Link Text", "markup.underline.link, markup.link", "base0D-aa-hex", "underline"},
		{"Link URL", "string.other.link", "base0C-aa-hex", ""},
		{"Lists", "markup.list", "editor-foreground-hex", ""},
		{"Quotes", "markup.quote", "base0A-aa-hex", ""},
		{"Separator", "meta.separator", "base0F-aa-hex", ""},
		{"Inserted", "markup.inserted", "base0B-aa-hex", ""},
		{"Deleted", "markup.deleted", "base08-aa-hex", ""},
		{"Changed", "markup.changed", "base0E-aa-hex", ""},
		{"Regular Expressions", "string.regexp", "base0B-aa-hex", ""},
		{"Escape Characters", "constant.character.escape", "base0C-aa-hex", ""},
		{"Embedded", "punctuation.section.embedded, variable.interpolation", "base0F-aa-hex", ""},
		{"Invalid", "invalid.illegal", "base08-aa-hex", "underline"},
	} {
		out.WriteString("<dict>\n")
		entry("name", rule.name)
		entry("scope", rule.scope)
		out.WriteString("<key>settings</key><dict>\n")
		entry("foreground", "#"+m[rule.token])
		if rule.font != "" {
			entry("fontStyle", rule.font)
		}
		out.WriteString("</dict></dict>\n")
	}
	out.WriteString("</array>\n</dict>\n</plist>\n")
	return out.String(), nil
}

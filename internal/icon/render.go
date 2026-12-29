package icon

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"unicode/utf8"
)

// Variant selects one of the three workspace icon SVG shapes.
type Variant string

const (
	VariantTab      Variant = "tab"
	VariantApp      Variant = "app"
	VariantMaskable Variant = "maskable"
)

const (
	iconCanvasSize = 64
	markViewSize   = 100
	glyphScale     = "scale(0.390625)" // Phosphor glyphs use 256x256 coordinates.
	fontStack      = `system-ui, -apple-system, "Segoe UI", "PingFang SC", "Noto Sans CJK SC", "Noto Sans SC", sans-serif`
)

type variantLayout struct {
	box    int
	radius bool
}

func layoutFor(variant Variant) (variantLayout, bool) {
	switch variant {
	case VariantTab:
		return variantLayout{box: 42, radius: true}, true
	case VariantApp:
		return variantLayout{box: 42}, true
	case VariantMaskable:
		return variantLayout{box: 36}, true
	default:
		return variantLayout{}, false
	}
}

func svgFileFor(variant Variant) string {
	return string(variant) + ".svg"
}

// RenderSVG renders one SVG variant for id. The background comes from
// id.Color, the mark ink is picked by InkFor, and text marks are XML-escaped
// and left for the browser's system font stack to render.
func RenderSVG(id Identity, variant Variant) ([]byte, error) {
	layout, ok := layoutFor(variant)
	if !ok {
		return nil, fmt.Errorf("icon: unknown variant %q", variant)
	}
	mark, err := renderMark(id.Mark, InkFor(id.Color.Value))
	if err != nil {
		return nil, err
	}

	var b bytes.Buffer
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64">`)
	b.WriteString(`<rect width="64" height="64"`)
	if layout.radius {
		b.WriteString(` rx="14"`)
	}
	b.WriteString(` fill="`)
	xmlEscape(&b, id.Color.Value)
	b.WriteString(`"/>`)
	offset := (iconCanvasSize - layout.box) / 2
	fmt.Fprintf(&b, `<svg x="%d" y="%d" width="%d" height="%d" viewBox="0 0 %d %d" overflow="hidden">`,
		offset, offset, layout.box, layout.box, markViewSize, markViewSize)
	b.WriteString(mark)
	b.WriteString(`</svg></svg>`)
	return b.Bytes(), nil
}

func renderMark(mark Mark, ink string) (string, error) {
	switch mark.Kind {
	case MarkGlyph:
		path, ok := glyphPath(mark.Value)
		if !ok {
			return "", fmt.Errorf("icon: unknown glyph %q", mark.Value)
		}
		var b bytes.Buffer
		b.WriteString(`<path d="`)
		xmlEscape(&b, path)
		b.WriteString(`" transform="`)
		b.WriteString(glyphScale)
		b.WriteString(`" fill="`)
		xmlEscape(&b, ink)
		b.WriteString(`"/>`)
		return b.String(), nil
	case MarkText:
		size := "42"
		if utf8.RuneCountInString(mark.Value) == 1 {
			size = "66"
		}
		var b bytes.Buffer
		b.WriteString(`<text x="50" y="50" text-anchor="middle" dominant-baseline="central" font-family="`)
		xmlEscape(&b, fontStack)
		b.WriteString(`" font-size="`)
		b.WriteString(size)
		b.WriteString(`" font-weight="700" fill="`)
		xmlEscape(&b, ink)
		b.WriteString(`">`)
		xmlEscape(&b, mark.Value)
		b.WriteString(`</text>`)
		return b.String(), nil
	default:
		return "", fmt.Errorf("icon: unknown mark kind %q", mark.Kind)
	}
}

func glyphPath(id string) (string, bool) {
	for _, glyph := range catalogGlyphs {
		if glyph.ID == id {
			return glyph.Path, true
		}
	}
	return "", false
}

func xmlEscape(b *bytes.Buffer, value string) {
	// xml.EscapeText only fails when the writer fails, which bytes.Buffer never does.
	_ = xml.EscapeText(b, []byte(value))
}

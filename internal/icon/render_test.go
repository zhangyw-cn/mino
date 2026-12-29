package icon_test

import (
	"encoding/xml"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/icon"
)

func testIdentity(mark icon.Mark) icon.Identity {
	return icon.Identity{
		Version: "0123456789abcdef",
		Mode:    icon.ModeCustom,
		Color:   icon.Color{ID: "indigo", Label: "靛蓝", Value: "#3730A3"},
		Mark:    mark,
	}
}

func testIdentityWithVersion(id icon.Identity, version string) icon.Identity {
	id.Version = version
	return id
}

func mustRender(t *testing.T, id icon.Identity, variant icon.Variant) []byte {
	t.Helper()
	body, err := icon.RenderSVG(id, variant)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestRenderSVGVariants(t *testing.T) {
	id := testIdentity(icon.Mark{Kind: "glyph", Value: "terminal-window"})
	for _, tc := range []struct {
		variant icon.Variant
		box     int
		radius  bool
	}{
		{icon.VariantTab, 42, true},
		{icon.VariantApp, 42, false},
		{icon.VariantMaskable, 36, false},
	} {
		body := string(mustRender(t, id, tc.variant))
		offset := (64 - tc.box) / 2
		mark := fmt.Sprintf(`<svg x="%d" y="%d" width="%d" height="%d" viewBox="0 0 100 100"`, offset, offset, tc.box, tc.box)
		if !strings.Contains(body, mark) || !strings.Contains(body, `viewBox="0 0 64 64"`) {
			t.Fatalf("%s body = %s", tc.variant, body)
		}
		if got := strings.Contains(body, `rx="14"`); got != tc.radius {
			t.Fatalf("%s rounded=%v", tc.variant, got)
		}
	}
	if _, err := icon.RenderSVG(id, icon.Variant("nope")); err == nil {
		t.Fatal("invalid variant must fail")
	}
}

func TestRenderSVGEscapesTextAndStaysXML(t *testing.T) {
	id := testIdentity(icon.Mark{Kind: "text", Value: `A<&`})
	body := string(mustRender(t, id, icon.VariantApp))
	if strings.Contains(body, `A<&`) {
		t.Fatal("raw XML characters leaked into SVG")
	}
	if !strings.Contains(body, `A&lt;&amp;`) {
		t.Fatalf("escaped text missing: %s", body)
	}
	var parsed any
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("invalid XML: %v", err)
	}
}

type parsedSVG struct {
	Rects []struct {
		Width  string `xml:"width,attr"`
		Height string `xml:"height,attr"`
		RX     string `xml:"rx,attr"`
		Fill   string `xml:"fill,attr"`
	} `xml:"http://www.w3.org/2000/svg rect"`
	Mark struct {
		X        string `xml:"x,attr"`
		Y        string `xml:"y,attr"`
		Width    string `xml:"width,attr"`
		Height   string `xml:"height,attr"`
		ViewBox  string `xml:"viewBox,attr"`
		Overflow string `xml:"overflow,attr"`
		Path     *struct {
			D         string `xml:"d,attr"`
			Transform string `xml:"transform,attr"`
			Fill      string `xml:"fill,attr"`
		} `xml:"http://www.w3.org/2000/svg path"`
		Text *struct {
			X          string `xml:"x,attr"`
			Y          string `xml:"y,attr"`
			Anchor     string `xml:"text-anchor,attr"`
			Baseline   string `xml:"dominant-baseline,attr"`
			FontFamily string `xml:"font-family,attr"`
			FontSize   string `xml:"font-size,attr"`
			FontWeight string `xml:"font-weight,attr"`
			Fill       string `xml:"fill,attr"`
			Value      string `xml:",chardata"`
		} `xml:"http://www.w3.org/2000/svg text"`
	} `xml:"http://www.w3.org/2000/svg svg"`
}

func parseSVG(t *testing.T, body string) parsedSVG {
	t.Helper()
	var doc parsedSVG
	if err := xml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("invalid XML: %v\n%s", err, body)
	}
	return doc
}

func TestRenderSVGUsesOneBackgroundAndContrastingMark(t *testing.T) {
	for _, color := range []icon.Color{
		{ID: "night", Label: "夜墨", Value: "#1F2937"},
		{ID: "ivory", Label: "米白", Value: "#F5F1E8"},
	} {
		id := testIdentity(icon.Mark{Kind: icon.MarkGlyph, Value: "terminal-window"})
		id.Color = color
		body := string(mustRender(t, id, icon.VariantApp))
		doc := parseSVG(t, body)
		if len(doc.Rects) != 1 {
			t.Fatalf("rect count = %d, body = %s", len(doc.Rects), body)
		}
		rect := doc.Rects[0]
		if rect.Width != "64" || rect.Height != "64" || rect.RX != "" || rect.Fill != color.Value {
			t.Fatalf("background = %+v", rect)
		}
		if doc.Mark.X != "11" || doc.Mark.Y != "11" || doc.Mark.Width != "42" || doc.Mark.Height != "42" ||
			doc.Mark.ViewBox != "0 0 100 100" || doc.Mark.Overflow != "hidden" {
			t.Fatalf("mark viewport = %+v", doc.Mark)
		}
		if doc.Mark.Path == nil || doc.Mark.Text != nil {
			t.Fatalf("mark content = %+v", doc.Mark)
		}
		wantInk := icon.InkFor(color.Value)
		if doc.Mark.Path.Fill != wantInk || doc.Mark.Path.Transform != "scale(0.390625)" || doc.Mark.Path.D == "" {
			t.Fatalf("path = %+v, want ink %s", doc.Mark.Path, wantInk)
		}
		for _, forbidden := range []string{"<circle", "<image", "<linearGradient", "<radialGradient", "<filter", "stroke"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("unexpected %q in %s", forbidden, body)
			}
		}
	}
}

func TestRenderSVGTextUsesSystemFontAndDistinctSizes(t *testing.T) {
	const stack = `system-ui, -apple-system, "Segoe UI", "PingFang SC", "Noto Sans CJK SC", "Noto Sans SC", sans-serif`
	for _, tc := range []struct {
		text string
		size string
	}{
		{"M", "66"},
		{"M1", "42"},
	} {
		body := string(mustRender(t, testIdentity(icon.Mark{Kind: icon.MarkText, Value: tc.text}), icon.VariantApp))
		doc := parseSVG(t, body)
		if len(doc.Rects) != 1 || doc.Mark.Path != nil || doc.Mark.Text == nil {
			t.Fatalf("%q svg shape = %+v", tc.text, doc)
		}
		text := doc.Mark.Text
		if text.X != "50" || text.Y != "50" || text.Anchor != "middle" || text.Baseline != "central" {
			t.Fatalf("%q text positioning = %+v", tc.text, text)
		}
		if text.FontFamily != stack || text.FontSize != tc.size || text.FontWeight != "700" {
			t.Fatalf("%q text style = %+v", tc.text, text)
		}
		if text.Value != tc.text {
			t.Fatalf("%q text value = %q", tc.text, text.Value)
		}
		if text.Fill != icon.InkFor("#3730A3") {
			t.Fatalf("%q text ink = %q", tc.text, text.Fill)
		}
	}
}

func TestRenderSVGMaskableMarkFitsSafeZone(t *testing.T) {
	body := string(mustRender(t, testIdentity(icon.Mark{Kind: icon.MarkText, Value: "M1"}), icon.VariantMaskable))
	doc := parseSVG(t, body)
	if doc.Mark.Overflow != "hidden" {
		t.Fatalf("mark viewport does not clip: %+v", doc.Mark)
	}
	x := mustAtoi(t, doc.Mark.X)
	y := mustAtoi(t, doc.Mark.Y)
	w := mustAtoi(t, doc.Mark.Width)
	h := mustAtoi(t, doc.Mark.Height)
	center := 64 / 2
	if x+w/2 != center || y+h/2 != center {
		t.Fatalf("mark box (%d,%d,%d,%d) is not centered", x, y, w, h)
	}
	// The W3C maskable safe zone is a centered circle of radius 2/5 of the
	// canvas, so the farthest corner of the mark box must stay inside it.
	safeRadius := 64 * 2.0 / 5.0
	for _, corner := range [][2]int{{x, y}, {x + w, y}, {x, y + h}, {x + w, y + h}} {
		dx := float64(corner[0] - center)
		dy := float64(corner[1] - center)
		if dist := math.Hypot(dx, dy); dist > safeRadius {
			t.Fatalf("mark corner (%d,%d) is %.3f from center, safe radius %.1f", corner[0], corner[1], dist, safeRadius)
		}
	}
}

func TestRenderSVGRejectsUnknownGlyphsAndMarkKinds(t *testing.T) {
	for _, mark := range []icon.Mark{
		{Kind: icon.MarkGlyph, Value: "not-a-glyph"},
		{Kind: "nope", Value: "x"},
	} {
		if _, err := icon.RenderSVG(testIdentity(mark), icon.VariantApp); err == nil {
			t.Fatalf("mark %+v accepted", mark)
		}
	}
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil {
		t.Fatalf("attribute %q is not an integer", s)
	}
	return n
}

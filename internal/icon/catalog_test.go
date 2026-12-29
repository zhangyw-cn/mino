package icon_test

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/zhangyw-cn/mino/internal/icon"
)

func TestCatalogMatchesSpec(t *testing.T) {
	cat := icon.CatalogData()
	if len(cat.Colors) != 12 || len(cat.Glyphs) != 36 {
		t.Fatalf("colors=%d glyphs=%d", len(cat.Colors), len(cat.Glyphs))
	}
	seenColors, seenGlyphs := map[string]bool{}, map[string]bool{}
	for _, c := range cat.Colors {
		if c.ID == "" || c.Label == "" || !strings.HasPrefix(c.Value, "#") || seenColors[c.ID] {
			t.Fatalf("bad color %+v", c)
		}
		seenColors[c.ID] = true
		if got := contrast(c.Value, icon.InkFor(c.Value)); got < 7 {
			t.Fatalf("%s contrast %.2f", c.ID, got)
		}
	}
	for _, g := range cat.Glyphs {
		if g.ID == "" || g.Label == "" || !strings.HasPrefix(g.Path, "M") || seenGlyphs[g.ID] {
			t.Fatalf("bad glyph %+v", g)
		}
		seenGlyphs[g.ID] = true
	}
}

func TestCatalogMatchesApprovedPalette(t *testing.T) {
	want := []icon.Color{
		{ID: "night", Label: "夜墨", Value: "#1F2937"},
		{ID: "indigo", Label: "靛蓝", Value: "#3730A3"},
		{ID: "teal", Label: "石青", Value: "#155E75"},
		{ID: "pine", Label: "松绿", Value: "#166534"},
		{ID: "ochre", Label: "赭石", Value: "#92400E"},
		{ID: "brick", Label: "砖红", Value: "#991B1B"},
		{ID: "plum", Label: "梅紫", Value: "#6B21A8"},
		{ID: "rose", Label: "玫红", Value: "#9F1239"},
		{ID: "ivory", Label: "米白", Value: "#F5F1E8"},
		{ID: "mist", Label: "雾蓝", Value: "#DCEBFA"},
		{ID: "mint", Label: "嫩绿", Value: "#DDF2E4"},
		{ID: "apricot", Label: "杏黄", Value: "#FDE7C7"},
	}
	got := icon.CatalogData().Colors
	if len(got) != len(want) {
		t.Fatalf("colors=%d", len(got))
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("color[%d] = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestCatalogMatchesApprovedGlyphIDs(t *testing.T) {
	want := []string{
		"terminal-window", "code", "folder-simple", "file-text", "notebook", "books",
		"database", "hard-drives", "cloud", "globe", "link", "browser",
		"calendar", "clock", "map-pin", "compass", "flag", "bookmark-simple",
		"star", "heart", "house", "wrench", "paint-brush", "camera",
		"music-note", "book-open", "flask", "lightbulb", "rocket-launch", "puzzle-piece",
		"game-controller", "coffee", "plant", "mountains", "moon", "magnifying-glass",
	}
	got := icon.CatalogData().Glyphs
	if len(got) != len(want) {
		t.Fatalf("glyphs=%d", len(got))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("glyph[%d] = %q, want %q", i, got[i].ID, id)
		}
		if got[i].Label == "" || got[i].Path == "" {
			t.Fatalf("glyph %q = %+v", id, got[i])
		}
		if !hasHan(got[i].Label) {
			t.Fatalf("glyph %q label %q is not Chinese", id, got[i].Label)
		}
	}
}

func TestCatalogDataReturnsCopies(t *testing.T) {
	first := icon.CatalogData()
	first.Colors[0].Label = "changed"
	first.Glyphs[0].Label = "changed"
	second := icon.CatalogData()
	if second.Colors[0].Label == "changed" || second.Glyphs[0].Label == "changed" {
		t.Fatal("CatalogData aliases its static catalog")
	}
}

func TestCatalogJSONUsesLowercaseAPIKeyNames(t *testing.T) {
	data, err := json.Marshal(icon.CatalogData())
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"colors", "glyphs"} {
		if _, ok := top[key]; !ok {
			t.Fatalf("catalog JSON key %q missing: %s", key, data)
		}
	}
	var colors []map[string]json.RawMessage
	if err := json.Unmarshal(top["colors"], &colors); err != nil {
		t.Fatal(err)
	}
	if len(colors) != 12 {
		t.Fatalf("colors=%d", len(colors))
	}
	for _, c := range colors {
		for _, key := range []string{"id", "label", "value"} {
			if _, ok := c[key]; !ok {
				t.Fatalf("color key %q missing: %v", key, c)
			}
		}
	}
	var glyphs []map[string]json.RawMessage
	if err := json.Unmarshal(top["glyphs"], &glyphs); err != nil {
		t.Fatal(err)
	}
	if len(glyphs) != 36 {
		t.Fatalf("glyphs=%d", len(glyphs))
	}
	for _, g := range glyphs {
		for _, key := range []string{"id", "label", "path"} {
			if _, ok := g[key]; !ok {
				t.Fatalf("glyph key %q missing: %v", key, g)
			}
		}
	}
}

func TestValidColorAndGlyphOnlyAcceptCatalogIDs(t *testing.T) {
	cat := icon.CatalogData()
	for _, c := range cat.Colors {
		if !icon.ValidColor(c.ID) {
			t.Fatalf("ValidColor(%q) = false", c.ID)
		}
		if icon.ValidColor(c.ID + "x") {
			t.Fatalf("ValidColor(%q) = true", c.ID+"x")
		}
	}
	for _, g := range cat.Glyphs {
		if !icon.ValidGlyph(g.ID) {
			t.Fatalf("ValidGlyph(%q) = false", g.ID)
		}
		if icon.ValidGlyph(g.ID + "x") {
			t.Fatalf("ValidGlyph(%q) = true", g.ID+"x")
		}
	}
	for _, invalid := range []string{"", "nope", "INDIGO"} {
		if icon.ValidColor(invalid) || icon.ValidGlyph(invalid) {
			t.Fatalf("invalid id %q accepted", invalid)
		}
	}
}

func TestValidVersionRequiresSixteenLowercaseHexChars(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    bool
	}{
		{"0000000000000000", true},
		{"0123456789abcdef", true},
		{"ffffffffffffffff", true},
		{"", false},
		{"0123456789abcde", false},
		{"0123456789abcdef0", false},
		{"0123456789ABCDEF", false},
		{"0123456789abcdeg", false},
		{"0123456789abcde ", false},
		{" 0123456789abcde", false},
	} {
		if got := icon.ValidVersion(tc.version); got != tc.want {
			t.Fatalf("ValidVersion(%q)=%v, want %v", tc.version, got, tc.want)
		}
	}
}

func TestInkForUsesTheHigherContrastInk(t *testing.T) {
	for _, tc := range []struct {
		background string
		want       string
	}{
		{"#1F2937", "#FFFFFF"},
		{"#3730A3", "#FFFFFF"},
		{"#155E75", "#FFFFFF"},
		{"#166534", "#FFFFFF"},
		{"#92400E", "#FFFFFF"},
		{"#991B1B", "#FFFFFF"},
		{"#6B21A8", "#FFFFFF"},
		{"#9F1239", "#FFFFFF"},
		{"#F5F1E8", "#111827"},
		{"#DCEBFA", "#111827"},
		{"#DDF2E4", "#111827"},
		{"#FDE7C7", "#111827"},
	} {
		if got := icon.InkFor(tc.background); got != tc.want {
			t.Fatalf("InkFor(%q)=%q, want %q", tc.background, got, tc.want)
		}
	}
}

func TestValidTextOnlyAllowsOneOrTwoLettersOrNumbers(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"M", true}, {"人员", true}, {"A1", true},
		{"", false}, {"M ", false}, {"A+B", false}, {"A<", false}, {"🙂", false},
		{"e\u0301", false}, {"ABC", false},
	} {
		if got := icon.ValidText(tc.text); got != tc.want {
			t.Fatalf("ValidText(%q)=%v, want %v", tc.text, got, tc.want)
		}
	}
}

func hasHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func contrast(a, b string) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relativeLuminance(hex string) float64 {
	if len(hex) != 7 || hex[0] != '#' {
		panic("bad test color " + hex)
	}
	v, err := strconv.ParseUint(hex[1:], 16, 24)
	if err != nil {
		panic("bad test color " + hex)
	}
	linear := func(channel uint64) float64 {
		c := float64(channel) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	r := linear((v >> 16) & 0xff)
	g := linear((v >> 8) & 0xff)
	b := linear(v & 0xff)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

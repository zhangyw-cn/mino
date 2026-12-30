package icon

import (
	"encoding/binary"
	"testing"
)

func TestAutoColorSeedUsesOnlyCanonicalRootAndRunningName(t *testing.T) {
	root := t.TempDir()
	name := "demo"
	seed := hashFields(canonicalRoot(root), name)
	want := catalogColors[binary.BigEndian.Uint64(seed[:8])%uint64(len(catalogColors))]
	if got := Resolve(root, name, Recipe{Mode: ModeAuto}).Color; got != want {
		t.Fatalf("auto color = %+v, want %+v", got, want)
	}
}

func TestAutoFallbackGlyphSeedUsesOnlyTheRunningName(t *testing.T) {
	for _, name := range []string{"🙂", "---", "  "} {
		seed := hashFields(name)
		want := catalogGlyphs[binary.BigEndian.Uint64(seed[:8])%uint64(len(catalogGlyphs))]
		for _, root := range []string{t.TempDir(), t.TempDir()} {
			got := Resolve(root, name, Recipe{Mode: ModeAuto}).Mark
			if got != (Mark{Kind: MarkGlyph, Value: want.ID}) {
				t.Fatalf("name %q root %q mark = %+v, want %q", name, root, got, want.ID)
			}
		}
	}
}

func TestVersionForChangesWithLayoutRevision(t *testing.T) {
	root := t.TempDir()
	for _, recipe := range []Recipe{
		{Mode: ModeAuto},
		{Mode: ModeCustom, Color: "indigo", Glyph: "terminal-window"},
		{Mode: ModeCustom, Color: "ivory", Text: "M1"},
	} {
		id := Resolve(root, "demo", recipe)
		if got := versionFor(id, LayoutRevision); got != id.Version {
			t.Fatalf("recipe %+v: versionFor current revision = %q, want %q", recipe, got, id.Version)
		}
		got := versionFor(id, "icon-v2")
		if got == id.Version {
			t.Fatalf("recipe %+v: version did not change with revision", recipe)
		}
		if !ValidVersion(got) {
			t.Fatalf("recipe %+v: versionFor = %q", recipe, got)
		}
	}
}

package icon

import "testing"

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

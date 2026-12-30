package icon_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/zhangyw-cn/mino/internal/icon"
)

func TestAutoIdentityUsesUpToTwoInitials(t *testing.T) {
	root := t.TempDir()
	got := icon.Resolve(root, "my apps", icon.Recipe{Mode: "auto"})
	if got.Mode != "auto" || got.Mark != (icon.Mark{Kind: "text", Value: "MY"}) {
		t.Fatalf("got %+v", got)
	}
	if got := icon.Resolve(root, "我的项目", icon.Recipe{Mode: "auto"}); got.Mark.Value != "我的" {
		t.Fatalf("cjk mark = %q", got.Mark.Value)
	}
	if got := icon.Resolve(root, "🙂", icon.Recipe{Mode: "auto"}); got.Mark.Kind != "glyph" {
		t.Fatalf("fallback mark = %+v", got.Mark)
	}
}

func TestAutoMarkSkipsCharactersThatAreNotLettersOrNumbers(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name string
		mark string
	}{
		{"  my-apps", "MY"},
		{"a🙂b", "AB"},
		{"123", "12"},
		{"x", "X"},
		{"我的项目", "我的"},
	} {
		got := icon.Resolve(root, tc.name, icon.Recipe{Mode: "auto"}).Mark
		if got != (icon.Mark{Kind: icon.MarkText, Value: tc.mark}) {
			t.Fatalf("%q mark = %+v, want %q", tc.name, got, tc.mark)
		}
	}
}

func TestAutoIdentityFallsBackToAValidGlyph(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"🙂", "---", "  "} {
		got := icon.Resolve(root, name, icon.Recipe{})
		if got.Mode != icon.ModeAuto || got.Mark.Kind != icon.MarkGlyph ||
			!icon.ValidGlyph(got.Mark.Value) || !icon.ValidColor(got.Color.ID) ||
			!icon.ValidVersion(got.Version) {
			t.Fatalf("%q identity = %+v", name, got)
		}
	}
}

func TestAutoFallbackGlyphDoesNotDependOnRoot(t *testing.T) {
	first := icon.Resolve(t.TempDir(), "🙂", icon.Recipe{Mode: icon.ModeAuto})
	second := icon.Resolve(t.TempDir(), "🙂", icon.Recipe{Mode: icon.ModeAuto})
	if first.Mark.Kind != icon.MarkGlyph {
		t.Fatalf("mark = %+v", first.Mark)
	}
	if first.Mark != second.Mark {
		t.Fatalf("fallback glyph changed with root: %+v != %+v", first.Mark, second.Mark)
	}
}

func TestAutoColorAndVersionFollowRootAndName(t *testing.T) {
	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	first := icon.Resolve(firstRoot, "demo", icon.Recipe{Mode: "auto"})
	same := icon.Resolve(firstRoot, "demo", icon.Recipe{Mode: "auto"})
	if first != same {
		t.Fatal("auto identity must be stable")
	}
	if otherRoot := icon.Resolve(secondRoot, "demo", icon.Recipe{Mode: "auto"}); otherRoot.Version == first.Version {
		t.Fatal("root must affect auto version")
	}
	if otherName := icon.Resolve(firstRoot, "other", icon.Recipe{Mode: "auto"}); otherName.Version == first.Version {
		t.Fatal("name must affect auto version")
	}
}

func TestAutoIdentityCanonicalizesRoot(t *testing.T) {
	root := t.TempDir()
	want := icon.Resolve(root, "demo", icon.Recipe{Mode: "auto"})
	dirty := filepath.Join(root, ".", "missing", "..")
	if got := icon.Resolve(dirty, "demo", icon.Recipe{Mode: "auto"}); got != want {
		t.Fatalf("unclean root identity = %+v, want %+v", got, want)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err == nil {
		if got := icon.Resolve(link, "demo", icon.Recipe{Mode: "auto"}); got != want {
			t.Fatalf("symlink root identity = %+v, want %+v", got, want)
		}
	}
}

func TestCustomIdentityUsesTheRecipeAndIgnoresRootAndName(t *testing.T) {
	root := t.TempDir()
	got := icon.Resolve(root, "demo", icon.Recipe{Mode: icon.ModeCustom, Color: "indigo", Glyph: "terminal-window"})
	if got.Mode != icon.ModeCustom || got.Color.ID != "indigo" ||
		got.Mark != (icon.Mark{Kind: icon.MarkGlyph, Value: "terminal-window"}) ||
		!icon.ValidVersion(got.Version) {
		t.Fatalf("custom = %+v", got)
	}
	if other := icon.Resolve(t.TempDir(), "other", icon.Recipe{Mode: icon.ModeCustom, Color: "indigo", Glyph: "terminal-window"}); other != got {
		t.Fatalf("custom identity depends on root/name: %+v != %+v", other, got)
	}
	text := icon.Resolve(root, "demo", icon.Recipe{Mode: icon.ModeCustom, Color: "ivory", Text: "m1"})
	if text.Color.ID != "ivory" || text.Mark != (icon.Mark{Kind: icon.MarkText, Value: "m1"}) {
		t.Fatalf("custom text = %+v", text)
	}
	if text.Version == got.Version {
		t.Fatal("resolved color and mark must affect custom version")
	}
}

func TestInvalidRecipeFallsBackToAuto(t *testing.T) {
	root := t.TempDir()
	automatic := icon.Resolve(root, "demo", icon.Recipe{Mode: icon.ModeAuto})
	recipes := []icon.Recipe{
		{},
		{Mode: "unknown", Color: "indigo", Glyph: "terminal-window"},
		{Mode: icon.ModeCustom, Color: "nope", Glyph: "terminal-window"},
		{Mode: icon.ModeCustom, Color: "indigo", Glyph: "nope"},
		{Mode: icon.ModeCustom, Color: "indigo", Glyph: "terminal-window", Text: "M"},
		{Mode: icon.ModeCustom, Color: "indigo"},
		{Mode: icon.ModeCustom, Color: "indigo", Text: "A<"},
		{Mode: icon.ModeCustom, Color: "indigo", Text: "ABC"},
		{Mode: icon.ModeAuto, Color: "indigo", Glyph: "terminal-window"},
	}
	for _, recipe := range recipes {
		if got := icon.Resolve(root, "demo", recipe); got != automatic {
			t.Fatalf("recipe %+v resolved to %+v, want auto %+v", recipe, got, automatic)
		}
	}
}

func TestMarkJSONUsesLowercaseAPIKeyNames(t *testing.T) {
	data, err := json.Marshal(icon.Mark{Kind: icon.MarkText, Value: "MY"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got["kind"] != "text" || got["value"] != "MY" {
		t.Fatalf("mark JSON = %s", data)
	}
}

func TestVersionsAreStableAndNameChangesAreVersioned(t *testing.T) {
	root := t.TempDir()
	auto := icon.Resolve(root, "demo", icon.Recipe{Mode: "auto"})
	if auto != icon.Resolve(root, "demo", icon.Recipe{Mode: "auto"}) {
		t.Fatal("auto identity must be stable")
	}
	if other := icon.Resolve(root, "other", icon.Recipe{Mode: "auto"}); other.Version == auto.Version {
		t.Fatal("name must affect auto version")
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(auto.Version) {
		t.Fatalf("version = %q", auto.Version)
	}
	custom := icon.Resolve(root, "demo", icon.Recipe{Mode: "custom", Color: "indigo", Glyph: "terminal-window"})
	if custom.Version == auto.Version || custom.Mode != "custom" {
		t.Fatalf("custom = %+v", custom)
	}
	bad := icon.Resolve(root, "demo", icon.Recipe{Mode: "custom", Color: "nope", Glyph: "terminal-window"})
	if bad.Mode != "auto" || bad.Version != auto.Version {
		t.Fatalf("invalid custom must fall back to auto: %+v", bad)
	}
}

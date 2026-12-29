package server

import (
	"html"
	"strings"
	"testing"
)

func TestManifestHrefIgnoresRasterOrder(t *testing.T) {
	version := "0123456789abcdef"
	a := manifestHref("demo", version, []string{"app-192.png", "tab-32.png", "maskable-512.png"})
	b := manifestHref("demo", version, []string{"maskable-512.png", "app-192.png", "tab-32.png"})
	if a != b {
		t.Fatalf("manifestHref depends on raster order: %q != %q", a, b)
	}

	rasters := []string{"maskable-512.png", "app-180.png"}
	_ = manifestHref("demo", version, rasters)
	if strings.Join(rasters, ",") != "maskable-512.png,app-180.png" {
		t.Fatalf("manifestHref mutated its input: %v", rasters)
	}

	if manifestHref("demo", version, []string{"app-180.png"}) == manifestHref("demo", version, nil) {
		t.Fatal("manifestHref did not change when a raster was added")
	}
	if manifestHref("renamed", version, nil) == manifestHref("demo", version, nil) {
		t.Fatal("manifestHref did not change when the running name changed")
	}
	if manifestHref("demo", "fedcba9876543210", nil) == manifestHref("demo", version, nil) {
		t.Fatal("manifestHref did not change when the icon version changed")
	}
}

func TestIconHeadLinksEscapeAttributeValues(t *testing.T) {
	state := iconState{
		Version:      `v" onclick="x`,
		Rasters:      []string{"tab-32.png", "app-180.png"},
		ManifestHref: `"><script>alert(1)</script>`,
	}
	links := iconHeadLinks(state)
	if strings.Contains(links, `" onclick="`) || strings.Contains(links, "<script>") {
		t.Fatalf("iconHeadLinks did not escape attribute values: %s", links)
	}
	for _, file := range []string{"tab.svg", "tab-32.png", "app-180.png"} {
		want := `href="` + html.EscapeString("/icons/"+state.Version+"/"+file) + `"`
		if !strings.Contains(links, want) {
			t.Fatalf("escaped href for %s missing: got %s, want %s", file, links, want)
		}
	}
	if want := `href="` + html.EscapeString(state.ManifestHref) + `"`; !strings.Contains(links, want) {
		t.Fatalf("escaped manifest href missing: got %s, want %s", links, want)
	}
}

func TestInjectIconHeadTargetsFirstHead(t *testing.T) {
	page := []byte("<head></head><head></head>")
	got := string(injectIconHead(page, `<link rel="icon" data-mino-icon>`))
	want := `<head><link rel="icon" data-mino-icon></head><head></head>`
	if got != want {
		t.Fatalf("injectIconHead = %q, want %q", got, want)
	}
	if got := string(injectIconHead([]byte("<body></body>"), "<link>")); got != "<body></body>" {
		t.Fatalf("injectIconHead without </head> = %q", got)
	}
}

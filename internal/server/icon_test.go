package server_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/icon"
)

type iconStateBody struct {
	Version      string    `json:"version"`
	Mode         string    `json:"mode"`
	Color        string    `json:"color"`
	Mark         icon.Mark `json:"mark"`
	Rasters      []string  `json:"rasters"`
	ManifestHref string    `json:"manifestHref"`
}

func getIconState(t *testing.T, ts *httptest.Server) iconStateBody {
	t.Helper()
	res, err := http.Get(ts.URL + "/api/icon")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/api/icon status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("/api/icon Content-Type = %q", ct)
	}
	var state iconStateBody
	if err := json.NewDecoder(res.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func patchConfig(t *testing.T, ts *httptest.Server, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}

func getConfigRawIcon(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	res, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/api/config status = %d", res.StatusCode)
	}
	var body struct {
		Icon json.RawMessage `json:"icon"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(body.Icon))
}

func TestIconStateAndConfig(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	state := getIconState(t, ts)
	if state.Mode != "auto" || state.Mark != (icon.Mark{Kind: "text", Value: "DE"}) ||
		!regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(state.Version) ||
		!regexp.MustCompile(`^/manifest\.webmanifest\?v=[0-9a-f]{16}$`).MatchString(state.ManifestHref) {
		t.Fatalf("auto state = %+v", state)
	}
	if state.Color == "" {
		t.Fatal("auto state has no color")
	}
	if state.Rasters == nil || len(state.Rasters) != 0 {
		t.Fatalf("auto rasters = %#v, want an empty array", state.Rasters)
	}
	before := state

	status, body := patchConfig(t, ts, `{"icon":{"mode":"custom","color":"indigo","glyph":"terminal-window"}}`)
	if status != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", status, body)
	}
	var cfg struct {
		Icon struct{ Mode, Color, Glyph string } `json:"icon"`
	}
	if err := json.Unmarshal(body, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Icon.Mode != "custom" || cfg.Icon.Color != "indigo" || cfg.Icon.Glyph != "terminal-window" {
		t.Fatalf("config icon = %+v", cfg.Icon)
	}

	state = getIconState(t, ts)
	if state.Mode != "custom" || state.Color != "indigo" ||
		state.Mark != (icon.Mark{Kind: "glyph", Value: "terminal-window"}) || state.Version == before.Version {
		t.Fatalf("custom state = %+v", state)
	}
	if state.Rasters == nil || len(state.Rasters) != 0 {
		t.Fatalf("custom rasters = %#v, want an empty array", state.Rasters)
	}
	if state.ManifestHref == before.ManifestHref {
		t.Fatalf("manifest href did not change with the icon version: %q", state.ManifestHref)
	}
}

func TestIconStateKeepsRunningNameAfterNameSave(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()
	before := getIconState(t, ts)
	status, body := patchConfig(t, ts, `{"name":"renamed"}`)
	if status != http.StatusOK {
		t.Fatalf("name patch status = %d, body = %s", status, body)
	}
	after := getIconState(t, ts)
	if after.Version != before.Version {
		t.Fatalf("icon version changed before restart: %s -> %s", before.Version, after.Version)
	}
	if after.ManifestHref != before.ManifestHref {
		t.Fatalf("manifest href changed before restart: %s -> %s", before.ManifestHref, after.ManifestHref)
	}
	_, manifest := getManifest(t, ts)
	if manifest.Name != "demo" || manifest.ShortName != "demo" {
		t.Fatalf("manifest name after save = %q/%q, want running name demo", manifest.Name, manifest.ShortName)
	}
}

func TestIconOptions(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/icon/options")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/api/icon/options status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("/api/icon/options Content-Type = %q", ct)
	}
	var cat icon.Catalog
	if err := json.NewDecoder(res.Body).Decode(&cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Colors) != 12 {
		t.Fatalf("colors = %d, want 12", len(cat.Colors))
	}
	if len(cat.Glyphs) != 36 {
		t.Fatalf("glyphs = %d, want 36", len(cat.Glyphs))
	}
	for _, color := range cat.Colors {
		if color.ID == "" || color.Label == "" {
			t.Fatalf("color missing id or label: %+v", color)
		}
	}
	for _, glyph := range cat.Glyphs {
		if glyph.ID == "" || glyph.Label == "" {
			t.Fatalf("glyph missing id or label: %+v", glyph)
		}
		if glyph.Path == "" {
			t.Fatalf("glyph %q has an empty path", glyph.ID)
		}
	}
}

func TestIconPreview(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()
	preview := func(query string) (*http.Response, string) {
		t.Helper()
		res, err := http.Get(ts.URL + "/api/icon/preview.svg?" + query)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return res, string(body)
	}

	res, body := preview("mode=auto&variant=tab")
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("auto preview status/type = %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("preview Cache-Control = %q", res.Header.Get("Cache-Control"))
	}
	if !strings.HasPrefix(body, "<svg") {
		t.Fatalf("auto preview body = %q", body)
	}

	res, body = preview("color=indigo&glyph=terminal-window&variant=app")
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("custom preview status/type = %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(body, "<svg") || !strings.Contains(body, `fill="#3730A3"`) {
		t.Fatalf("custom preview body = %q", body)
	}

	res, body = preview("mode=custom&color=rose&text=AB&variant=maskable")
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("text preview status/type = %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(body, "<svg") || !strings.Contains(body, `>AB</text>`) {
		t.Fatalf("text preview body = %q", body)
	}

	for _, query := range []string{
		"mode=custom&color=indigo&text=A%3C%26&variant=tab",
		"mode=auto&variant=huge",
		"mode=auto",
		"mode=custom&color=nope&glyph=terminal-window&variant=tab",
		"mode=custom&color=indigo&glyph=terminal-window&text=AB&variant=tab",
		"mode=custom&color=indigo&variant=tab",
		"mode=custom&color=indigo&glyph=nope&variant=tab",
		"mode=custom&color=indigo&text=ABC&variant=tab",
		"mode=nope&color=indigo&glyph=terminal-window&variant=tab",
	} {
		res, body = preview(query)
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, body = %q", query, res.StatusCode, body)
		}
		if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("%s: Content-Type = %q", query, ct)
		}
		if strings.Contains(body, "A<&") || strings.Contains(body, "A<") {
			t.Fatalf("%s: error body echoed raw input: %q", query, body)
		}
	}

	if _, err := os.Stat(filepath.Join(root, ".mino", "icon")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote the icon store: %v", err)
	}
}

func TestIconConfigAutoAndInvalidPatch(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	if got := getConfigRawIcon(t, ts); got != `{"mode":"auto"}` {
		t.Fatalf("initial config icon = %s, want {\"mode\":\"auto\"}", got)
	}

	status, body := patchConfig(t, ts, `{"icon":{"mode":"custom","color":"indigo","glyph":"nope"}}`)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid icon patch status = %d, body = %s", status, body)
	}
	var failure struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &failure); err != nil {
		t.Fatal(err)
	}
	if failure.Error != "图标图形无效" {
		t.Fatalf("invalid icon patch error = %q", failure.Error)
	}
	if got := getConfigRawIcon(t, ts); got != `{"mode":"auto"}` {
		t.Fatalf("config icon after rejected patch = %s, want {\"mode\":\"auto\"}", got)
	}
}

func TestIconConfigShapes(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	status, body := patchConfig(t, ts, `{"icon":{"mode":"custom","color":"rose","text":"AB"}}`)
	if status != http.StatusOK {
		t.Fatalf("text icon patch status = %d, body = %s", status, body)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	iconBody, ok := got["icon"].(map[string]any)
	if !ok {
		t.Fatalf("config icon is not an object: %s", body)
	}
	if iconBody["mode"] != "custom" || iconBody["color"] != "rose" || iconBody["text"] != "AB" {
		t.Fatalf("text icon shape = %v", iconBody)
	}
	if _, ok := iconBody["glyph"]; ok {
		t.Fatalf("text icon includes glyph: %v", iconBody)
	}

	status, body = patchConfig(t, ts, `{"icon":{"mode":"auto"}}`)
	if status != http.StatusOK {
		t.Fatalf("auto icon patch status = %d, body = %s", status, body)
	}
	got = nil
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	iconBody, ok = got["icon"].(map[string]any)
	if !ok {
		t.Fatalf("config icon is not an object: %s", body)
	}
	if len(iconBody) != 1 || iconBody["mode"] != "auto" {
		t.Fatalf("auto icon shape = %v", iconBody)
	}
	if state := getIconState(t, ts); state.Mode != "auto" {
		t.Fatalf("state after auto patch = %+v", state)
	}
}

func TestIconStateErrorIsJSON(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()

	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("port = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(ts.URL + "/api/icon")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("/api/icon status = %d, want 500", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("/api/icon Content-Type = %q", ct)
	}
	var failure struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&failure); err != nil {
		t.Fatal(err)
	}
	if failure.Error == "" {
		t.Fatal("/api/icon error body has no message")
	}
}

type manifestIconBody struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type manifestBody struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	ShortName string             `json:"short_name"`
	StartURL  string             `json:"start_url"`
	Scope     string             `json:"scope"`
	Display   string             `json:"display"`
	Icons     []manifestIconBody `json:"icons"`
}

func getManifest(t *testing.T, ts *httptest.Server) (http.Header, manifestBody) {
	t.Helper()
	res, err := http.Get(ts.URL + "/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/manifest.webmanifest status = %d", res.StatusCode)
	}
	header := res.Header.Clone()
	var manifest manifestBody
	if err := json.NewDecoder(res.Body).Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	return header, manifest
}

func manifestIconFor(icons []manifestIconBody, version, file, purpose string) (manifestIconBody, bool) {
	for _, icon := range icons {
		if icon.Src == "/icons/"+version+"/"+file && icon.Purpose == purpose {
			return icon, true
		}
	}
	return manifestIconBody{}, false
}

func hasManifestIcon(icons []manifestIconBody, version, file, purpose string) bool {
	_, ok := manifestIconFor(icons, version, file, purpose)
	return ok
}

func requireManifestIcon(t *testing.T, icons []manifestIconBody, version, file, sizes, typ, purpose string) {
	t.Helper()
	icon, ok := manifestIconFor(icons, version, file, purpose)
	if !ok {
		t.Fatalf("manifest missing %s (%s): %+v", file, purpose, icons)
	}
	if icon.Sizes != sizes || icon.Type != typ {
		t.Fatalf("manifest icon %s = %+v, want sizes %q type %q", file, icon, sizes, typ)
	}
}

func pngAt(t *testing.T, size int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func putIcon(t *testing.T, ts *httptest.Server, version, file string, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/icon/"+version+"/"+file, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func uploadRaster(t *testing.T, ts *httptest.Server, version, file string, data []byte) {
	t.Helper()
	res := putIcon(t, ts, version, file, data)
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("upload %s status = %d, body = %s", file, res.StatusCode, body)
	}
}

func getPageBody(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	res, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("/ status = %d", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestManifestAndHeadFollowRasterPresence(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()
	state := getIconState(t, ts)

	header, manifest := getManifest(t, ts)
	if ct := header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("manifest Content-Type = %q", ct)
	}
	if cc := header.Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("manifest Cache-Control = %q", cc)
	}
	if manifest.ID != "/" || manifest.Name != "demo" || manifest.ShortName != "demo" ||
		manifest.StartURL != "/" || manifest.Scope != "/" || manifest.Display != "standalone" {
		t.Fatalf("manifest fields = %+v", manifest)
	}
	requireManifestIcon(t, manifest.Icons, state.Version, "app.svg", "any", "image/svg+xml", "any")
	requireManifestIcon(t, manifest.Icons, state.Version, "maskable.svg", "any", "image/svg+xml", "maskable")
	if len(manifest.Icons) != 2 {
		t.Fatalf("initial manifest icons = %+v, want only the two SVGs", manifest.Icons)
	}

	page := getPageBody(t, ts)
	headEnd := strings.Index(page, "</head>")
	if headEnd < 0 {
		t.Fatal("index has no </head>")
	}
	if !strings.Contains(page, `rel="manifest"`) || !strings.Contains(page, `href="`+state.ManifestHref+`"`) {
		t.Fatalf("head manifest link missing: %s", page)
	}
	if !strings.Contains(page, `href="/icons/`+state.Version+`/tab.svg" data-mino-icon>`) {
		t.Fatalf("head SVG favicon missing: %s", page)
	}
	if strings.Contains(page, "tab-32.png") || strings.Contains(page, "app-180.png") {
		t.Fatalf("head lists PNGs before they exist: %s", page)
	}
	if got := strings.Count(page, "data-mino-icon"); got != 2 {
		t.Fatalf("initial data-mino-icon count = %d, want 2", got)
	}
	firstTag := strings.Index(page, "data-mino-icon")
	if firstTag < 0 || firstTag > headEnd {
		t.Fatalf("icon tags were not injected before the first </head>: %s", page)
	}

	beforeVersion := state.Version
	beforeHref := state.ManifestHref
	uploadRaster(t, ts, state.Version, "app-192.png", pngAt(t, 192))
	uploadRaster(t, ts, state.Version, "app-512.png", pngAt(t, 512))
	uploadRaster(t, ts, state.Version, "maskable-192.png", pngAt(t, 192))
	uploadRaster(t, ts, state.Version, "maskable-512.png", pngAt(t, 512))
	uploadRaster(t, ts, state.Version, "tab-32.png", pngAt(t, 32))
	uploadRaster(t, ts, state.Version, "app-180.png", pngAt(t, 180))

	state = getIconState(t, ts)
	if state.Version != beforeVersion {
		t.Fatalf("uploading rasters changed the icon version: %s -> %s", beforeVersion, state.Version)
	}
	if state.ManifestHref == beforeHref {
		t.Fatalf("manifestHref did not change after PNG uploads: %q", state.ManifestHref)
	}
	wantRasters := "tab-32.png,app-180.png,app-192.png,app-512.png,maskable-192.png,maskable-512.png"
	if got := strings.Join(state.Rasters, ","); got != wantRasters {
		t.Fatalf("rasters after uploads = %q, want %q", got, wantRasters)
	}

	header, manifest = getManifest(t, ts)
	if ct := header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("manifest Content-Type after uploads = %q", ct)
	}
	requireManifestIcon(t, manifest.Icons, state.Version, "app-192.png", "192x192", "image/png", "any")
	requireManifestIcon(t, manifest.Icons, state.Version, "app-512.png", "512x512", "image/png", "any")
	requireManifestIcon(t, manifest.Icons, state.Version, "maskable-192.png", "192x192", "image/png", "maskable")
	requireManifestIcon(t, manifest.Icons, state.Version, "maskable-512.png", "512x512", "image/png", "maskable")
	if hasManifestIcon(manifest.Icons, state.Version, "tab-32.png", "any") ||
		hasManifestIcon(manifest.Icons, state.Version, "app-180.png", "any") {
		t.Fatalf("manifest lists non-install PNGs: %+v", manifest.Icons)
	}
	if len(manifest.Icons) != 6 {
		t.Fatalf("manifest icon count = %d, want 6: %+v", len(manifest.Icons), manifest.Icons)
	}

	page = getPageBody(t, ts)
	for _, fragment := range []string{
		`<link rel="icon" type="image/svg+xml" href="/icons/` + state.Version + `/tab.svg" data-mino-icon>`,
		`<link rel="icon" type="image/png" sizes="32x32" href="/icons/` + state.Version + `/tab-32.png" data-mino-icon>`,
		`<link rel="apple-touch-icon" sizes="180x180" href="/icons/` + state.Version + `/app-180.png" data-mino-icon>`,
		`<link rel="manifest" href="` + state.ManifestHref + `" data-mino-icon>`,
	} {
		if !strings.Contains(page, fragment) {
			t.Fatalf("head missing %s: %s", fragment, page)
		}
	}
	if got := strings.Count(page, "data-mino-icon"); got != 4 {
		t.Fatalf("data-mino-icon count after uploads = %d, want 4", got)
	}
}

func TestIconAssetsAndVersionChecks(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()
	first := getIconState(t, ts)

	for _, file := range []string{"tab.svg", "app.svg", "maskable.svg"} {
		res, err := http.Get(ts.URL + "/icons/" + first.Version + "/" + file)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d", file, res.StatusCode)
		}
		if ct := res.Header.Get("Content-Type"); ct != "image/svg+xml" {
			t.Fatalf("%s Content-Type = %q", file, ct)
		}
		if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
			t.Fatalf("%s Cache-Control = %q", file, cc)
		}
		if nosniff := res.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
			t.Fatalf("%s X-Content-Type-Options = %q", file, nosniff)
		}
		if !bytes.HasPrefix(body, []byte("<svg")) {
			t.Fatalf("%s body = %q", file, body)
		}
	}

	res, err := http.Get(ts.URL + "/icons/" + first.Version + "/tab-32.png")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("missing raster status = %d, want 404", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); strings.Contains(cc, "immutable") || strings.Contains(cc, "31536000") {
		t.Fatalf("missing raster Cache-Control = %q, want no long cache", cc)
	}

	for _, path := range []string{
		"/icons/not-a-version/tab.svg",
		"/icons/0000000000000000/tab.svg",
		"/icons/" + first.Version + "/evil.png",
		"/icons/" + first.Version + "/app-192.svg",
	} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404", path, res.StatusCode)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", "0000000000000000")); !os.IsNotExist(err) {
		t.Fatalf("GET created a directory for a non-current version: %v", err)
	}

	png192 := pngAt(t, 192)
	uploadRaster(t, ts, first.Version, "app-192.png", png192)
	res, err = http.Get(ts.URL + "/icons/" + first.Version + "/app-192.png")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("png status = %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("png Content-Type = %q", ct)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("png Cache-Control = %q", cc)
	}
	if nosniff := res.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("png X-Content-Type-Options = %q", nosniff)
	}
	if !bytes.Equal(body, png192) {
		t.Fatal("served PNG bytes differ from the uploaded bytes")
	}

	afterUpload := getIconState(t, ts)
	if got := strings.Join(afterUpload.Rasters, ","); got != "app-192.png" {
		t.Fatalf("rasters after upload = %q, want app-192.png", got)
	}
	if afterUpload.ManifestHref == first.ManifestHref {
		t.Fatal("manifestHref did not change when a PNG appeared")
	}

	status, patchBody := patchConfig(t, ts, `{"icon":{"mode":"custom","color":"indigo","glyph":"terminal-window"}}`)
	if status != http.StatusOK {
		t.Fatalf("icon patch status = %d, body = %s", status, patchBody)
	}
	next := icon.Resolve(root, "demo", icon.Recipe{Mode: icon.ModeCustom, Color: "indigo", Glyph: "terminal-window"})
	if next.Version == first.Version {
		t.Fatal("custom icon resolved to the previous version")
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", next.Version)); !os.IsNotExist(err) {
		t.Fatalf("new version directory exists before its SVG is requested: %v", err)
	}
	res, err = http.Get(ts.URL + "/icons/" + next.Version + "/tab.svg")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("on-demand current SVG status = %d, want 200", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", next.Version, "tab.svg")); err != nil {
		t.Fatalf("on-demand request did not prepare the current SVG: %v", err)
	}
	second := getIconState(t, ts)
	if second.Version != next.Version {
		t.Fatalf("second version = %q, want %q", second.Version, next.Version)
	}

	res, err = http.Get(ts.URL + "/icons/" + first.Version + "/app-192.png")
	if err != nil {
		t.Fatal(err)
	}
	body, err = io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || !bytes.Equal(body, png192) {
		t.Fatalf("old asset status/bytes = %d, equal=%v", res.StatusCode, bytes.Equal(body, png192))
	}

	res = putIcon(t, ts, first.Version, "app-512.png", pngAt(t, 512))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale upload status = %d, want 409", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", first.Version, "app-512.png")); !os.IsNotExist(err) {
		t.Fatalf("stale upload wrote a file: %v", err)
	}

	staleVersion := "0000000000000000"
	if staleVersion == first.Version || staleVersion == second.Version {
		staleVersion = "1111111111111111"
	}
	res = putIcon(t, ts, staleVersion, "app-192.png", pngAt(t, 192))
	res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("unprepared version upload status = %d, want 409", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", staleVersion)); !os.IsNotExist(err) {
		t.Fatalf("rejected upload created the %s directory: %v", staleVersion, err)
	}

	res = putIcon(t, ts, second.Version, "app-192.png", pngAt(t, 512))
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong-dimension upload status = %d, want 400", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", second.Version, "app-192.png")); !os.IsNotExist(err) {
		t.Fatalf("wrong-dimension upload wrote a file: %v", err)
	}
}

func TestIconUploadValidation(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()
	state := getIconState(t, ts)
	target := filepath.Join(root, ".mino", "icon", state.Version, "app-192.png")

	req, err := http.NewRequest(http.MethodPut, ts.URL+"/api/icon/"+state.Version+"/app-192.png", strings.NewReader("not a png"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "image/png")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-PNG upload status = %d, want 400", res.StatusCode)
	}

	for _, file := range []string{"evil.png", "tab.svg", "app-192.PNG"} {
		res = putIcon(t, ts, state.Version, file, pngAt(t, 192))
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("PUT %s status = %d, want 404", file, res.StatusCode)
		}
	}
	res = putIcon(t, ts, "not-a-version", "app-192.png", pngAt(t, 192))
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("PUT with malformed version status = %d, want 404", res.StatusCode)
	}

	big := bytes.Repeat([]byte{0xAA}, (1<<20)+1)
	res = putIcon(t, ts, state.Version, "app-192.png", big)
	res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status = %d, want 413", res.StatusCode)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("rejected uploads wrote %s: %v", target, err)
	}

	req, err = http.NewRequest(http.MethodPut, ts.URL+"/api/icon/"+state.Version+"/app-192.png", bytes.NewReader(pngAt(t, 192)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "image/svg+xml")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("valid upload with misleading Content-Type status = %d, want 204", res.StatusCode)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("accepted upload did not write %s: %v", target, err)
	}
}

func TestIconHeadDegradesWhenStateFails(t *testing.T) {
	_, ts, root := newTestServer(t)
	defer ts.Close()

	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("port = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	page := getPageBody(t, ts)
	if !strings.Contains(page, `id="root"`) {
		t.Fatalf("index lost its app mount when icon state failed: %s", page)
	}
	if strings.Contains(page, "data-mino-icon") {
		t.Fatalf("failed icon state still injected icon tags: %s", page)
	}
	if strings.Contains(page, "/icons/") || strings.Contains(page, `rel="manifest"`) {
		t.Fatalf("failed icon state injected icon links: %s", page)
	}

	res, err := http.Get(ts.URL + "/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("manifest status with broken config = %d, want 500", res.StatusCode)
	}
}

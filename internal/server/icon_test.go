package server_test

import (
	"encoding/json"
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

func mustIconVersion(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	return getIconState(t, ts).Version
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
	before := mustIconVersion(t, ts)
	status, body := patchConfig(t, ts, `{"name":"renamed"}`)
	if status != http.StatusOK {
		t.Fatalf("name patch status = %d, body = %s", status, body)
	}
	if after := mustIconVersion(t, ts); after != before {
		t.Fatalf("icon version changed before restart: %s -> %s", before, after)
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

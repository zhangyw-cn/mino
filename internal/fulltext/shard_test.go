package fulltext

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestShardRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	want := Shard{Rel: "docs/a.md", SHA: "abc", Renderer: "markdown-gfm-v3", Truncated: true, Lines: []string{"一", "二"}}
	if err := store.Store(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Load = %+v", got)
	}
	if got[0].Version != shardVersion || got[0].Rel != want.Rel || got[0].SHA != want.SHA {
		t.Fatalf("shard = %+v", got[0])
	}
	if got[0].Renderer != want.Renderer {
		t.Fatalf("renderer = %q, want %q", got[0].Renderer, want.Renderer)
	}
	if got[0].Truncated != want.Truncated {
		t.Fatalf("truncated = %v, want %v", got[0].Truncated, want.Truncated)
	}
	if !slices.Equal(got[0].Lines, want.Lines) {
		t.Fatalf("lines = %v", got[0].Lines)
	}
}

func TestShardJSONNames(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	want := Shard{Rel: "docs/a.md", SHA: "abc", Renderer: "markdown-gfm-v3", Truncated: true, Lines: []string{"x"}}
	if err := store.Store(want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(store.pathFor("docs/a.md"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "rel", "sha", "renderer", "truncated", "lines"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("shard JSON missing %q; got %v", key, raw)
		}
	}
}

func TestShardPathNormalized(t *testing.T) {
	store := NewShardStore(t.TempDir())
	if a, b := store.pathFor("docs/a.md"), store.pathFor("./docs/a.md"); a != b {
		t.Fatalf("pathFor(\"docs/a.md\") = %q, pathFor(\"./docs/a.md\") = %q", a, b)
	}
}

func TestShardFileMode(t *testing.T) {
	store := NewShardStore(t.TempDir())
	if err := store.Store(Shard{Rel: "a.md", SHA: "s", Lines: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(store.pathFor("a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o644 {
		t.Fatalf("shard mode = %o, want 644", got)
	}
}

func TestShardStoresNormalizedRel(t *testing.T) {
	store := NewShardStore(t.TempDir())
	if err := store.Store(Shard{Rel: "./docs//a.md", SHA: "s", Lines: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(store.pathFor("docs/a.md"))
	if err != nil {
		t.Fatalf("shard not written under the normalized key: %v", err)
	}
	var raw struct {
		Rel string `json:"rel"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw.Rel != "docs/a.md" {
		t.Fatalf("stored rel = %q, want docs/a.md", raw.Rel)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 || loaded[0].Rel != "docs/a.md" {
		t.Fatalf("Load = %+v, want one shard with rel docs/a.md", loaded)
	}
}

func TestShardLoadDeletesStaleAndEmptyRel(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)

	// A shard written by a newer version of the tool.
	if err := store.Store(Shard{Rel: "a.md", SHA: "s", Lines: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	aPath := store.pathFor("a.md")
	if err := os.WriteFile(aPath, []byte(`{"version":2,"rel":"a.md","sha":"s","lines":["x"]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// A shard with no document path.
	if err := store.Store(Shard{Rel: "b.md", SHA: "s", Lines: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	bPath := store.pathFor("b.md")
	if err := os.WriteFile(bPath, []byte(`{"version":1,"rel":"","sha":"s","lines":["x"]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("stale shards survived: %+v", got)
	}
	for _, p := range []string{aPath, bPath} {
		if _, statErr := os.Stat(p); !os.IsNotExist(statErr) {
			t.Fatalf("shard file %q was not removed", p)
		}
	}
}

func TestShardDirUnderMino(t *testing.T) {
	root := t.TempDir()
	if dir := NewShardStore(root).Dir(); dir != filepath.Join(root, ".mino", "index", "fulltext") {
		t.Fatalf("Dir = %q", dir)
	}
}

func TestShardLoadMissingDir(t *testing.T) {
	got, err := NewShardStore(t.TempDir()).Load()
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Load = %+v", got)
	}
}

func TestShardLoadDropsBrokenFile(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	if err := store.Store(Shard{Rel: "a.md", SHA: "s", Lines: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	path := store.pathFor("a.md")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("broken shard survived: %+v", got)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatal("broken shard file was not removed")
	}
}

func TestShardRemoveAndClear(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	if err := store.Store(Shard{Rel: "a.md", SHA: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove("a.md"); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Load(); len(got) != 0 {
		t.Fatalf("Load = %+v", got)
	}
	if err := store.Remove("a.md"); err != nil {
		t.Fatalf("removing a missing shard must not fail: %v", err)
	}
	if err := store.Store(Shard{Rel: "b.md", SHA: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Dir()); !os.IsNotExist(err) {
		t.Fatal("Clear left the directory behind")
	}
}

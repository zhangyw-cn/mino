package fulltext

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestShardRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	want := Shard{Rel: "docs/a.md", SHA: "abc", Renderer: "markdown-gfm-v3", Lines: []string{"一", "二"}}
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
	if !slices.Equal(got[0].Lines, want.Lines) {
		t.Fatalf("lines = %v", got[0].Lines)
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

package fulltext_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

// The service under test hard-codes a 250ms debounce; the test mirrors it so
// the timing assertion below names the same number the implementation uses.
const (
	debounce = 250 * time.Millisecond
	guard    = 60 * time.Millisecond
)

// mdDocV1 is the markdown document every stack starts with.
const mdDocV1 = "# 文档标题\n\n全文搜索支持预先扫描。\n"

// htmlDoc is the HTML document every stack starts with.
const htmlDoc = `<h1>页面标题</h1><script>hidden()</script>`

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

type stack struct {
	root string
	cat  *catalog.Catalog
	pre  *prerender.Service
	svc  *fulltext.Service
}

func newStack(t *testing.T) *stack {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "page.html", htmlDoc)
	writeFile(t, root, "doc.md", mdDocV1)
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	pre.Warm()
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)
	return &stack{root: root, cat: cat, pre: pre, svc: svc}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// consistently fails as soon as cond holds during the observation window. It
// asserts that something does not happen, so a slower machine can only make it
// wait longer, never fail harder.
func consistently(t *testing.T, what string, window time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		if cond() {
			t.Fatalf("%s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *stack) enable() {
	s.svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
}

// removePrerenderCache empties prerender's HTML cache. Tests that count renders
// need it: a warm cache serves pre.HTML without calling the renderer, so a
// rebuild would be invisible in the count and a freshness test would pass even
// with the guard removed.
func removePrerenderCache(t *testing.T, root string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, ".mino", "cache", "html")); err != nil {
		t.Fatal(err)
	}
}

// shardPath is where the store keeps rel's shard.
func shardPath(root, rel string) string {
	k := sha256.Sum256([]byte(rel))
	key := hex.EncodeToString(k[:])
	return filepath.Join(root, ".mino", "index", "fulltext", key[:2], key+".json")
}

func TestServiceDisabledByDefault(t *testing.T) {
	s := newStack(t)
	got := s.svc.Query("标题")
	if got.Enabled || len(got.Files) != 0 {
		t.Fatalf("Result = %+v", got)
	}
	if got.Total != 0 {
		t.Fatalf("Total = %d, want 0 while disabled", got.Total)
	}
}

func TestServiceBuildsProgressively(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "both documents indexed", func() bool {
		return s.svc.Query("").Indexed == 2
	})
	got := s.svc.Query("全文搜索")
	if !got.Enabled || len(got.Files) != 1 || got.Files[0].Path != "doc.md" {
		t.Fatalf("Result = %+v", got)
	}
	if got.Total != 2 {
		t.Fatalf("Total = %d, want 2", got.Total)
	}
}

func TestServiceIndexesHTMLExtractOnly(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "html indexed", func() bool { return s.svc.Query("").Indexed == 2 })
	if got := s.svc.Query("页面标题"); len(got.Files) != 1 {
		t.Fatalf("visible text missing: %+v", got)
	}
	if got := s.svc.Query("hidden"); len(got.Files) != 0 {
		t.Fatalf("script text was indexed: %+v", got)
	}
}

func TestServicePicksUpChanges(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	writeFile(t, s.root, "doc.md", "# 文档标题\n\n新的内容。\n")
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	eventually(t, "new text indexed", func() bool {
		return len(s.svc.Query("新的内容").Files) == 1
	})
	if got := s.svc.Query("预先扫描"); len(got.Files) != 0 {
		t.Fatalf("stale text still indexed: %+v", got)
	}
}

func TestServiceDropsRemovedFiles(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
	eventually(t, "removal applied", func() bool { return s.svc.Query("").Indexed == 1 })
	if got := s.svc.Query("全文搜索"); len(got.Files) != 0 {
		t.Fatalf("removed document still searchable: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(s.root, ".mino", "index", "fulltext")); err != nil {
		t.Fatalf("shard directory missing while enabled: %v", err)
	}
}

func TestServiceDisableClearsEverything(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	s.svc.Configure(fulltext.Settings{})
	got := s.svc.Query("全文搜索")
	if got.Enabled || len(got.Files) != 0 {
		t.Fatalf("Result = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(s.root, ".mino", "index", "fulltext")); !os.IsNotExist(err) {
		t.Fatalf("index directory survived disabling: %v", err)
	}
}

func TestServiceIgnoresEventsWhileDisabled(t *testing.T) {
	s := newStack(t)
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	if got := s.svc.Query("全文搜索"); len(got.Files) != 0 {
		t.Fatalf("Result = %+v", got)
	}
}

func TestServiceQueryAfterCloseIsSafe(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	s.svc.Close()
	if got := s.svc.Query("全文搜索"); got.Enabled {
		t.Fatalf("Result = %+v", got)
	}
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
}

// volatileRenderer reports a fresh ID on every call, which defeats prerender's
// per-source cache. That makes Render run once per rebuild, so a render count
// is a faithful count of rebuilds — the only way to observe from outside
// whether the debounce really coalesced several events into one rebuild.
type volatileRenderer struct {
	inner *prerender.MarkdownRenderer

	mu    sync.Mutex
	gen   int
	calls map[[32]byte]int
	last  time.Time
}

func newVolatileRenderer() *volatileRenderer {
	return &volatileRenderer{inner: prerender.NewMarkdownRenderer(), calls: make(map[[32]byte]int)}
}

func (v *volatileRenderer) ID() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.gen++
	return "volatile-" + strconv.Itoa(v.gen)
}

func (v *volatileRenderer) CanHandle(rel string) bool { return catalog.IsMarkdown(rel) }

func (v *volatileRenderer) Render(src []byte) (string, error) {
	v.mu.Lock()
	v.calls[sha256.Sum256(src)]++
	v.last = time.Now()
	v.mu.Unlock()
	return v.inner.Render(src)
}

func (v *volatileRenderer) count(src string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.calls[sha256.Sum256([]byte(src))]
}

// lastRender is when Render was last entered for src (zero if never).
func (v *volatileRenderer) lastRender(src string) time.Time {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.last
}

// --- tests beyond the brief: byte caps, debounce, markdown freshness ---

// countingRenderer is the markdown renderer with a swappable ID that counts how
// often each source is rendered.
type countingRenderer struct {
	inner *prerender.MarkdownRenderer

	mu    sync.Mutex
	id    string
	calls map[[32]byte]int
	last  time.Time
}

func newCountingRenderer(id string) *countingRenderer {
	return &countingRenderer{
		inner: prerender.NewMarkdownRenderer(),
		id:    id,
		calls: make(map[[32]byte]int),
	}
}

func (c *countingRenderer) ID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.id
}

func (c *countingRenderer) setID(id string) {
	c.mu.Lock()
	c.id = id
	c.mu.Unlock()
}

func (c *countingRenderer) CanHandle(rel string) bool { return catalog.IsMarkdown(rel) }

func (c *countingRenderer) Render(src []byte) (string, error) {
	c.mu.Lock()
	c.calls[sha256.Sum256(src)]++
	c.last = time.Now()
	c.mu.Unlock()
	return c.inner.Render(src)
}

func (c *countingRenderer) count(src string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[sha256.Sum256([]byte(src))]
}

// lastRender is when Render was last entered for src (zero if never).
func (c *countingRenderer) lastRender(src string) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.calls[sha256.Sum256([]byte(src))] == 0 {
		return time.Time{}
	}
	return c.last
}

// newCountingStack is newStack with the counting renderer installed.
func newCountingStack(t *testing.T) (*stack, *countingRenderer) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "page.html", htmlDoc)
	writeFile(t, root, "doc.md", mdDocV1)
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	ren := newCountingRenderer("markdown-test-v1")
	pre := prerender.NewService(root, cat, prerender.NewRegistry(ren), 1)
	pre.Warm()
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)
	return &stack{root: root, cat: cat, pre: pre, svc: svc}, ren
}

func TestServiceTruncatesOversizedHTML(t *testing.T) {
	root := t.TempDir()
	var body strings.Builder
	body.WriteString("<h1>开头文本</h1>\n")
	for body.Len() < 32<<10 {
		body.WriteString("<p>填充段落用来撑大文件。</p>\n")
	}
	body.WriteString("<p>结尾文本</p>\n")
	writeFile(t, root, "big.html", body.String())

	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 2048, MaxTotalBytes: 8 << 20})
	eventually(t, "oversized document indexed", func() bool { return svc.Query("").Indexed == 1 })

	got := svc.Query("开头文本")
	if len(got.Files) != 1 {
		t.Fatalf("head text missing: %+v", got)
	}
	if !got.Files[0].Truncated {
		t.Fatalf("Truncated = false for a document over MaxFileBytes")
	}
	if got := svc.Query("结尾文本"); len(got.Files) != 0 {
		t.Fatalf("text beyond the cap was indexed: %+v", got)
	}
}

func TestServiceCapsTotalBytes(t *testing.T) {
	root := t.TempDir()
	paragraph := strings.Repeat("这是一段足够长的正文内容。", 40)
	writeFile(t, root, "a.html", "<p>甲文档"+paragraph+"</p>")
	writeFile(t, root, "b.html", "<p>乙文档"+paragraph+"</p>")

	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	// Each document fits alone; together they do not.
	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 1 << 20, MaxTotalBytes: 2500})
	eventually(t, "total cap hit", func() bool {
		got := svc.Query("")
		return got.Capped && got.Indexed == 1
	})
	if got := svc.Query(""); got.Total != 2 {
		t.Fatalf("Total = %d, want 2", got.Total)
	}
}

// TestServiceBuildingSettlesWithUnindexableDocument pins that Building means
// "work outstanding", not "indexed < total". A document the total cap rejects
// can never be indexed, so indexed < total would stay true forever.
func TestServiceBuildingSettlesWithUnindexableDocument(t *testing.T) {
	root := t.TempDir()
	paragraph := strings.Repeat("这是一段足够长的正文内容。", 40)
	writeFile(t, root, "small.html", "<p>小文档</p>")
	writeFile(t, root, "huge.html", "<p>大文档"+paragraph+"</p>")

	cat := catalog.New(root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	// The cap has room for one document; the other is permanently rejected.
	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 1 << 20, MaxTotalBytes: 64})
	eventually(t, "the cap settled", func() bool {
		return svc.Query("").Capped
	})
	eventually(t, "building cleared despite the rejected document", func() bool {
		got := svc.Query("")
		return !got.Building && got.Indexed == 1 && got.Total == 2
	})
	// It must stay clear, not just flicker off.
	consistently(t, "Building came back with nothing left to do", 300*time.Millisecond, func() bool {
		return svc.Query("").Building
	})
}

// TestServiceCappedClearsWhenLimitsGrow pins that Capped is derived from the
// skipped set: raising the cap and re-indexing the rejects must clear it.
func TestServiceCappedClearsWhenLimitsGrow(t *testing.T) {
	root := t.TempDir()
	paragraph := strings.Repeat("这是一段足够长的正文内容。", 40)
	writeFile(t, root, "a.html", "<p>甲文档"+paragraph+"</p>")
	writeFile(t, root, "b.html", "<p>乙文档"+paragraph+"</p>")

	cat := catalog.New(root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 1 << 20, MaxTotalBytes: 2500})
	eventually(t, "total cap hit", func() bool { return svc.Query("").Capped })

	// Raising the cap re-queues the skipped paths; once both fit, nothing is
	// being held back and Capped must go false.
	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20})
	eventually(t, "cap lifted and both indexed", func() bool {
		got := svc.Query("")
		return got.Indexed == 2 && !got.Capped && !got.Building
	})
}

func TestServiceRemovalIsSynchronous(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	// No eventually: the removal must be applied before HandleEvents returns,
	// never deferred behind the debounce window.
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
	got := s.svc.Query("")
	if got.Indexed != 1 {
		t.Fatalf("Indexed = %d right after removal, want 1", got.Indexed)
	}
	if files := s.svc.Query("全文搜索").Files; len(files) != 0 {
		t.Fatalf("removed document still searchable: %+v", files)
	}

	// The shard is gone from disk too, not just from memory.
	k := sha256.Sum256([]byte("doc.md"))
	shard := filepath.Join(s.root, ".mino", "index", "fulltext", hex.EncodeToString(k[:])[:2], hex.EncodeToString(k[:])+".json")
	if _, err := os.Stat(shard); !os.IsNotExist(err) {
		t.Fatalf("shard for the removed document still on disk: %v", err)
	}
}

func TestServiceBuildingFlag(t *testing.T) {
	s := newStack(t)
	if got := s.svc.Query(""); got.Building {
		t.Fatalf("Building = true while disabled: %+v", got)
	}
	s.enable()
	eventually(t, "build finished", func() bool { return s.svc.Query("").Indexed == 2 })
	got := s.svc.Query("")
	if got.Building {
		t.Fatalf("Building = true with Indexed == Total: %+v", got)
	}

	// The watcher updates the catalog before delivering the batch, so Total
	// shrinks with the deletion and Building must not stay stuck on at 2/1.
	if err := os.Remove(filepath.Join(s.root, "doc.md")); err != nil {
		t.Fatal(err)
	}
	s.cat.ApplyFSChange(filepath.Join(s.root, "doc.md"), true)
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
	got = s.svc.Query("")
	if got.Building || got.Indexed != 1 || got.Total != 1 {
		t.Fatalf("Result = %+v, want not building with Indexed 1 / Total 1", got)
	}
}

// TestServiceChangedBatchSkipsRecount pins the Finding 5 gate: a batch with no
// add and no remove must not recount the catalog. catalog.Paths() sorts every
// path while holding the catalog's read lock, so recounting per batch stalls the
// watcher for a number that cannot have changed.
//
// It observes the gate by leaving the catalog one path ahead of what the
// service has been told (a catalog update whose event was never delivered) and
// then sending a change-only batch: with the gate Total keeps its old value,
// without it Total is silently recomputed from the catalog.
func TestServiceChangedBatchSkipsRecount(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if got := s.svc.Query("").Total; got != 2 {
		t.Fatalf("Total = %d, want 2", got)
	}

	// Grow the catalog without delivering the matching event.
	writeFile(t, s.root, "extra.md", "# 额外\n\n尚未通知的文档。\n")
	if err := s.cat.Scan(); err != nil {
		t.Fatal(err)
	}

	// A change-only batch: nothing was added or removed as far as this batch
	// says, so Total must not be recomputed.
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	consistently(t, "a change-only batch recounted the catalog", 400*time.Millisecond, func() bool {
		return s.svc.Query("").Total != 2
	})

	// An added event does recount, which is the other half of the gate.
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventAdded, Path: "extra.md"}})
	eventually(t, "Total follows an add", func() bool { return s.svc.Query("").Total == 3 })
}
func TestServiceRebuildsWhenRendererChanges(t *testing.T) {
	s, ren := newCountingStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if n := ren.count(mdDocV1); n != 1 {
		t.Fatalf("initial renders = %d, want 1", n)
	}

	// prerender answers from its own cache, so a rebuild would be invisible in
	// the render count unless the cache is cold.
	removePrerenderCache(t, s.root)

	ren.setID("markdown-test-v2")
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	eventually(t, "re-rendered under the new renderer", func() bool { return ren.count(mdDocV1) == 2 })
	if got := s.svc.Query("全文搜索"); len(got.Files) != 1 || got.Files[0].Path != "doc.md" {
		t.Fatalf("Result = %+v", got)
	}
}
func TestServiceTotalFollowsCatalog(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	writeFile(t, s.root, "extra.md", "# 额外\n\n新加的一篇文档。\n")
	if err := s.cat.Scan(); err != nil {
		t.Fatal(err)
	}
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventAdded, Path: "extra.md"}})
	if got := s.svc.Query("").Total; got != 3 {
		t.Fatalf("Total = %d after adding a document, want 3", got)
	}
	eventually(t, "added document indexed", func() bool {
		got := s.svc.Query("")
		return got.Indexed == 3 && !got.Building
	})
}

// TestServiceReloadsShardsAfterRestart pins shard reuse. The restart is served
// by a prerender whose renderer cannot render at all, so the document can only
// be searchable if it came from the shard: a rebuild would have to call Render
// and would then fail.
func TestServiceReloadsShardsAfterRestart(t *testing.T) {
	s, ren := newCountingStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if n := ren.count(mdDocV1); n != 1 {
		t.Fatalf("initial renders = %d, want 1", n)
	}
	s.svc.Close()

	// Empty the render cache too: a warm cache would answer pre.HTML without
	// ever calling the renderer, and the test would prove nothing.
	removePrerenderCache(t, s.root)

	broken := &failingRenderer{id: "markdown-test-v1"}
	cat := catalog.New(s.root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(s.root, cat, prerender.NewRegistry(broken), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(s.root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
	eventually(t, "shards reloaded", func() bool { return svc.Query("").Indexed == 2 })
	if got := svc.Query("全文搜索"); len(got.Files) != 1 || got.Files[0].Path != "doc.md" {
		t.Fatalf("Result = %+v", got)
	}
	if n := broken.count(); n != 0 {
		t.Fatalf("renders after restart = %d, want 0 (the shard must be reused, not rebuilt)", n)
	}
}

// failingRenderer refuses to render anything and counts the attempts, so a test
// can tell "served from the shard" apart from "rebuilt".
type failingRenderer struct {
	id string

	mu    sync.Mutex
	calls int
}

func (f *failingRenderer) ID() string                { return f.id }
func (f *failingRenderer) CanHandle(rel string) bool { return catalog.IsMarkdown(rel) }

func (f *failingRenderer) Render([]byte) (string, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	return "", errors.New("renderer unavailable")
}

func (f *failingRenderer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func mustMatcher(t *testing.T) *ignore.Matcher {
	t.Helper()
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestServiceConcurrentWork drives the public surface from several goroutines
// so the race detector sees the real access pattern.
func TestServiceConcurrentWork(t *testing.T) {
	s := newStack(t)
	s.enable()

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch i {
				case 0, 1:
					s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
				case 2:
					s.svc.Query("全文搜索")
				case 3:
					s.svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
				}
				time.Sleep(time.Millisecond)
			}
		}(i)
	}
	eventually(t, "build settles", func() bool { return s.svc.Query("").Indexed == 2 })
	close(stop)
	wg.Wait()
}

// TestServiceConcurrentRebuildAndRemove hammers one path with edits and events
// while the workers are busy, then checks that the last write is what is
// searchable. This is the case the per-rel lock exists for: without it a
// rebuild that read the file before an edit can land after it and put stale
// text back, or a removal can be overwritten by an in-flight rebuild.
func TestServiceConcurrentRebuildAndRemove(t *testing.T) {
	s, _ := newCountingStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	// Distinct, single-token bodies so a stale one is unmistakable.
	for i := 0; i < 20; i++ {
		writeFile(t, s.root, "doc.md", "# 文档标题\n\n版本"+strings.Repeat("甲", i+1)+"内容。\n")
		s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
		time.Sleep(2 * time.Millisecond)
	}
	const finalBody = "# 文档标题\n\n最终版本乙乙乙内容。\n"
	writeFile(t, s.root, "doc.md", finalBody)
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})

	eventually(t, "final text indexed", func() bool {
		return len(s.svc.Query("最终版本").Files) == 1
	})
	// Give any in-flight stale rebuild every chance to clobber the good entry.
	consistently(t, "a stale version overwrote the final one", 500*time.Millisecond, func() bool {
		return len(s.svc.Query("最终版本").Files) != 1
	})
	// The last document wins: its text is there and no earlier body's text is.
	for _, body := range []string{"版本甲", "版本甲甲甲甲", "版本甲甲甲甲甲甲甲甲甲甲"} {
		if got := s.svc.Query(body); len(got.Files) != 0 {
			t.Fatalf("stale body %q still indexed: %+v", body, got)
		}
	}

	// The shard on disk carries the fingerprint of the last build. A stale
	// rebuild that landed after the good one would have written the older SHA,
	// so this pins the write order, not just the in-memory result.
	sum := sha256.Sum256([]byte(finalBody))
	shard := readShard(t, s.root, "doc.md")
	if shard.SHA != hex.EncodeToString(sum[:]) {
		t.Fatalf("shard SHA = %s, want the final body's %s", shard.SHA, hex.EncodeToString(sum[:]))
	}
}

// readShard loads the on-disk shard for rel.
func readShard(t *testing.T, root, rel string) fulltext.Shard {
	t.Helper()
	data, err := os.ReadFile(shardPath(root, rel))
	if err != nil {
		t.Fatalf("read shard: %v", err)
	}
	var sh fulltext.Shard
	if err := json.Unmarshal(data, &sh); err != nil {
		t.Fatalf("decode shard: %v", err)
	}
	return sh
}

// TestServiceRemovalBeatsInFlightRebuild pins that a rebuild already in flight
// when the removal arrives does not put the document back. The renderer blocks
// inside Render until the removal has been applied, which makes the
// interleaving deterministic.
//
// Scope note: prerender.HTML re-checks the catalog after rendering, so on the
// Markdown path a removal that lands before the render returns is caught there.
// This test pins the end-to-end invariant (no entry, no shard, Total follows the
// catalog); TestServiceRemovalDuringExtract pins the window that only the
// full-text per-rel lock can cover.
func TestServiceRemovalBeatsInFlightRebuild(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc.md", mdDocV1)
	writeFile(t, root, "keep.md", "# 保留\n\n另一篇文档。\n")
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}

	ren := &blockingRenderer{inner: prerender.NewMarkdownRenderer(), entered: make(chan struct{}, 1), release: make(chan struct{})}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(ren), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
	eventually(t, "initial build", func() bool { return svc.Query("").Indexed == 2 })

	// Arm the block only now: the initial build must not be the render that
	// stalls, and the edit forces a real re-render rather than a freshness skip.
	const edited = "# 文档标题\n\n改写后的内容丙丙丙。\n"
	ren.arm()
	writeFile(t, root, "doc.md", edited)
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})

	select {
	case <-ren.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the rebuild to enter Render")
	}
	removePath(t, root, "doc.md")
	cat.ApplyFSChange(filepath.Join(root, "doc.md"), true)
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})

	// Total follows the catalog immediately, and the surviving document stays.
	if got := svc.Query(""); got.Total != 1 || got.Indexed != 1 {
		t.Fatalf("Result = %+v right after removal, want Indexed 1 / Total 1", got)
	}
	close(ren.release)

	// The rebuild now finishes and tries to store the document. It must not.
	consistently(t, "the in-flight rebuild resurrected a removed document", 700*time.Millisecond, func() bool {
		got := svc.Query("")
		return got.Indexed != 1 || len(svc.Query("改写后的内容").Files) != 0
	})
	if _, err := os.Stat(shardPath(root, "doc.md")); !os.IsNotExist(err) {
		t.Fatalf("removed document left a shard on disk: %v", err)
	}
	if got := svc.Query("另一篇文档"); len(got.Files) != 1 {
		t.Fatalf("surviving document lost: %+v", got)
	}
}

// TestServiceRemovalDuringExtract covers the window only the full-text layer can
// close. prerender.HTML re-checks the catalog after rendering, so it catches a
// removal that lands during Render; once HTML has been returned and Extract is
// running over it, nothing re-checks, and the store step used to put the
// document (and its shard) back permanently.
//
// The interleaving is deterministic rather than timing-based. A probe call to
// pre.HTML blocks on prerender's per-rel lock, which the rebuild holds until its
// render returns; the probe therefore unblocks at the exact moment the rebuild
// runs its post-render check and starts Extract. The removal is delivered then,
// with Extract over a multi-megabyte document keeping the window open for orders
// of magnitude longer than delivering the event takes.
func TestServiceRemovalDuringExtract(t *testing.T) {
	root := t.TempDir()
	// Big enough that Extract dominates the rebuild and the window is wide.
	big := "# 文档标题\n\n" + strings.Repeat("一行用来撑大渲染结果与提取耗时的正文内容。\n\n", 20000)
	writeFile(t, root, "doc.md", big)

	cat := catalog.New(root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	ren := &blockingRenderer{inner: prerender.NewMarkdownRenderer(), entered: make(chan struct{}, 1), release: make(chan struct{})}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(ren), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 32 << 20, MaxTotalBytes: 128 << 20})
	eventually(t, "initial build", func() bool { return svc.Query("").Indexed == 1 })

	// Force a re-render: change the source, and let prerender serve from a cold
	// cache so the rebuild really re-renders.
	edited := big + "改写的尾部内容丁丁丁。\n"
	writeFile(t, root, "doc.md", edited)
	removePrerenderCache(t, root)
	ren.arm()
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})

	select {
	case <-ren.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the rebuild to enter Render")
	}

	// The rebuild now holds prerender's lock for doc.md. The probe can only
	// return once that render has been handed back to the full-text layer.
	probe := make(chan struct{})
	go func() {
		defer close(probe)
		_, _ = pre.HTML("doc.md")
	}()
	close(ren.release)
	select {
	case <-probe:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the rebuild to leave prerender")
	}

	// The rebuild is now past its post-render check and inside Extract. Remove
	// the document and deliver the event while it is.
	removePath(t, root, "doc.md")
	cat.ApplyFSChange(filepath.Join(root, "doc.md"), true)
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})

	// Wait for the rebuild to finish, then inspect the outcome: nothing may have
	// been put back, in memory or on disk.
	eventually(t, "the rebuild settled", func() bool { return !svc.Query("").Building })
	if got := svc.Query(""); got.Indexed != 0 || got.Total != 0 {
		t.Fatalf("Result = %+v, want Indexed 0 / Total 0", got)
	}
	if files := svc.Query("改写的尾部内容").Files; len(files) != 0 {
		t.Fatalf("a removal during Extract was undone: %+v", files)
	}
	if _, err := os.Stat(shardPath(root, "doc.md")); !os.IsNotExist(err) {
		t.Fatalf("removed document left a shard on disk: %v", err)
	}
}

// TestServiceWarmDoesNotResurrectRemovedShard pins the third writer into the
// index: warm. drop and store1 are serialized by the per-rel lock, but warm used
// to Upsert shards without it, so a removal that landed after warm's catalog
// snapshot (or after isFresh read the file) was simply overwritten: the entry
// came back for a path the catalog no longer had, nothing would ever drop it
// again, and Indexed ended up above Total until restart.
//
// The interleaving is deterministic. A gating renderer parks the warm pass
// inside isFresh for doc.md — after the source has been hashed, so the
// freshness check is already known to pass, and before the Upsert commits. The
// removal is delivered there and the pass is only released once the removal is
// known to have either finished (no lock: the defect) or parked on the per-rel
// lock (fixed). The single timed element below only distinguishes those two
// cases; no assertion depends on it, and with the fix the drop physically
// cannot complete while warm holds the lock.
func TestServiceWarmDoesNotResurrectRemovedShard(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc.md", mdDocV1)
	writeFile(t, root, "keep.md", "# 保留\n\n另一篇文档。\n")

	cat := catalog.New(root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}

	ren := &gatingRenderer{
		inner:   prerender.NewMarkdownRenderer(),
		parkOn:  "doc.md",
		parked:  make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(ren), 1)
	t.Cleanup(pre.Close)

	// First generation: builds both documents so their shards exist on disk.
	first := fulltext.NewService(root, cat, pre)
	t.Cleanup(first.Close)
	first.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
	eventually(t, "initial build", func() bool { return first.Query("").Indexed == 2 })
	first.Close()

	// Second generation warms from the shards those builds left behind, and its
	// warm pass is the one that parks.
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)
	ren.arm()
	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})

	select {
	case <-ren.parked:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for the warm pass to reach isFresh")
	}

	// The pass has read and hashed doc.md but has not committed it yet. Remove
	// it: the catalog edit is immediate, the event drops the entry and shard.
	removePath(t, root, "doc.md")
	cat.ApplyFSChange(filepath.Join(root, "doc.md"), true)
	dropDone := make(chan struct{})
	go func() {
		defer close(dropDone)
		svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
	}()

	// With warm holding the per-rel lock the drop cannot finish; without it the
	// drop runs to completion here, which is what lets warm overwrite it. The
	// outcome below does not depend on this branch: releasing warm either way
	// leaves the same invariant to check.
	select {
	case <-dropDone:
	case <-time.After(500 * time.Millisecond):
	}
	close(ren.release)
	<-dropDone
	eventually(t, "warm pass settled", func() bool { return !svc.Query("").Building })

	got := svc.Query("")
	if got.Indexed > got.Total {
		t.Fatalf("Indexed = %d, Total = %d: warm resurrected a removed document", got.Indexed, got.Total)
	}
	if files := svc.Query("全文搜索").Files; len(files) != 0 {
		t.Fatalf("a removed document is searchable again: %+v", files)
	}
	if _, err := os.Stat(shardPath(root, "doc.md")); !os.IsNotExist(err) {
		t.Fatalf("removed document left a shard on disk: %v", err)
	}
	if got := svc.Query("另一篇文档"); len(got.Files) != 1 {
		t.Fatalf("surviving document lost: %+v", got)
	}
}

// gatingRenderer parks the caller inside CanHandle for one path. prerender
// consults the registry from fulltext's isFresh, so parking here holds the warm
// pass exactly between "the source was read and hashed" and "the entry is
// committed".
type gatingRenderer struct {
	inner   *prerender.MarkdownRenderer
	parkOn  string
	parked  chan struct{}
	release chan struct{}

	mu    sync.Mutex
	armed bool
	hit   bool
}

func (g *gatingRenderer) ID() string { return g.inner.ID() }

func (g *gatingRenderer) arm() {
	g.mu.Lock()
	g.armed = true
	g.mu.Unlock()
}

func (g *gatingRenderer) CanHandle(rel string) bool {
	g.mu.Lock()
	if g.armed && !g.hit && rel == g.parkOn {
		g.hit = true
		g.mu.Unlock()
		g.parked <- struct{}{}
		<-g.release
		return true
	}
	g.mu.Unlock()
	return catalog.IsMarkdown(rel)
}

func (g *gatingRenderer) Render(src []byte) (string, error) { return g.inner.Render(src) }

// blockingRenderer blocks Render once, after arm, until release is closed.
type blockingRenderer struct {
	inner   *prerender.MarkdownRenderer
	entered chan struct{}
	release chan struct{}

	mu   sync.Mutex
	once bool
	hit  bool
}

func (b *blockingRenderer) ID() string                { return "markdown-blocking-v1" }
func (b *blockingRenderer) CanHandle(rel string) bool { return catalog.IsMarkdown(rel) }

func (b *blockingRenderer) arm() {
	b.mu.Lock()
	b.once = true
	b.mu.Unlock()
}

func (b *blockingRenderer) Render(src []byte) (string, error) {
	b.mu.Lock()
	if b.once && !b.hit {
		b.hit = true
		b.mu.Unlock()
		b.entered <- struct{}{}
		<-b.release
	} else {
		b.mu.Unlock()
	}
	return b.inner.Render(src)
}

// removePath deletes rel and fails the test if it cannot.
func removePath(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Fatal(err)
	}
}

// TestServiceConcurrentConfigure flips the switch from several goroutines while
// queriying, to exercise start/stop against each other.
func TestServiceConcurrentConfigure(t *testing.T) {
	s := newStack(t)

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch i % 3 {
				case 0:
					s.svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
				case 1:
					s.svc.Configure(fulltext.Settings{})
				default:
					s.svc.Query("全文搜索")
				}
				time.Sleep(time.Millisecond)
			}
		}(i)
	}
	time.Sleep(300 * time.Millisecond)
	close(stop)
	wg.Wait()

	// Whatever state the race left us in, a clean enable must still converge.
	s.enable()
	eventually(t, "index rebuilt after the flapping", func() bool {
		return s.svc.Query("").Indexed == 2
	})
	if got := s.svc.Query("全文搜索"); len(got.Files) != 1 {
		t.Fatalf("Result = %+v", got)
	}
}

func TestServiceDebouncesEvents(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc.md", mdDocV1)
	cat := catalog.New(root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	ren := newVolatileRenderer()
	pre := prerender.NewService(root, cat, prerender.NewRegistry(ren), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
	eventually(t, "initial build", func() bool { return svc.Query("").Indexed == 1 })
	if n := ren.count(mdDocV1); n != 1 {
		t.Fatalf("initial renders = %d, want 1", n)
	}

	const edited = "# 文档标题\n\n防抖之后的内容。\n"
	writeFile(t, root, "doc.md", edited)
	first := time.Now()
	for i := 0; i < 4; i++ {
		svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	}
	// Four events for the same path inside one window must produce exactly one
	// rebuild. The volatile renderer defeats prerender's cache, so the render
	// count is the rebuild count.
	eventually(t, "debounced rebuild", func() bool { return ren.count(edited) >= 1 })
	if at := ren.lastRender(edited); at.Sub(first) < debounce-guard {
		t.Fatalf("rebuild started after %v, before the %v debounce window", at.Sub(first), debounce)
	}
	if n := ren.count(edited); n != 1 {
		t.Fatalf("renders = %d, want exactly 1 for four events inside the window", n)
	}
	consistently(t, "rebuild ran more than once", 400*time.Millisecond, func() bool {
		return ren.count(edited) > 1
	})
	if got := svc.Query("防抖之后"); len(got.Files) != 1 {
		t.Fatalf("Result = %+v", got)
	}
}

func TestServiceMarkdownFreshness(t *testing.T) {
	s, ren := newCountingStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if n := ren.count(mdDocV1); n != 1 {
		t.Fatalf("initial renders = %d, want 1", n)
	}

	// Drop prerender's HTML cache. With a warm cache, pre.HTML answers without
	// invoking the renderer, so a rebuild that wrongly calls pre.HTML would be
	// invisible in the render count and this test would pass with the freshness
	// guard deleted. Without the cache, any pre.HTML call must render, so the
	// count is a faithful count of freshness misses.
	removePrerenderCache(t, s.root)

	// A sentinel: once its new text is searchable the debounced flush has run.
	const sentinel = "# 哨兵\n\n第二次内容。\n"
	writeFile(t, s.root, "sentinel.md", sentinel)
	if err := s.cat.Scan(); err != nil {
		t.Fatal(err)
	}
	s.svc.HandleEvents([]catalog.Event{
		{Kind: catalog.EventAdded, Path: "sentinel.md"},
		{Kind: catalog.EventChanged, Path: "doc.md"},
	})
	eventually(t, "sentinel indexed", func() bool {
		return len(s.svc.Query("第二次内容").Files) == 1
	})
	consistently(t, "unchanged markdown was re-rendered", 400*time.Millisecond, func() bool {
		return ren.count(mdDocV1) > 1
	})
	if got := s.svc.Query("全文搜索"); len(got.Files) != 1 {
		t.Fatalf("unchanged document lost: %+v", got)
	}

	// A new renderer ID invalidates the stored fingerprint.
	ren.setID("markdown-test-v2")
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	eventually(t, "rebuilt for the new renderer", func() bool { return ren.count(mdDocV1) == 2 })
}

// TestServiceMarkdownFingerprintCoversWholeSource pins that the Markdown
// fingerprint is taken over the whole source, not over the prefix that
// MaxFileBytes caps. An edit past the cap must be visible to the freshness
// check, otherwise the stale text stays searchable forever.
func TestServiceMarkdownFingerprintCoversWholeSource(t *testing.T) {
	root := t.TempDir()
	const cap = 1024
	body := "# 文档标题\n\n头部内容。\n" + strings.Repeat("填充段落用来越过字节上限。\n", 120) + "尾部旧标记\n"
	if len(body) <= cap {
		t.Fatalf("fixture is only %d bytes, it must exceed the %d byte cap", len(body), cap)
	}
	writeFile(t, root, "doc.md", body)

	cat := catalog.New(root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: cap, MaxTotalBytes: 64 << 20})
	eventually(t, "indexed", func() bool { return svc.Query("").Indexed == 1 })

	sum := sha256.Sum256([]byte(body))
	if got := readShard(t, root, "doc.md").SHA; got != hex.EncodeToString(sum[:]) {
		t.Fatalf("shard SHA = %s, want the whole source's %s", got, hex.EncodeToString(sum[:]))
	}

	// Change only the tail, which sits past MaxFileBytes.
	newBody := body[:len(body)-len("尾部旧标记\n")] + "尾部新标记\n"
	if newBody[:cap] != body[:cap] {
		t.Fatal("fixture is wrong: the edit must leave the capped prefix untouched")
	}
	writeFile(t, root, "doc.md", newBody)
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})

	newSum := sha256.Sum256([]byte(newBody))
	eventually(t, "the tail edit reached the fingerprint", func() bool {
		return readShard(t, root, "doc.md").SHA == hex.EncodeToString(newSum[:])
	})
}

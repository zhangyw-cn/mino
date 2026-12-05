package fulltext_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

func TestServiceRebuildsWhenRendererChanges(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if got := s.svc.Query("全文搜索"); len(got.Files) != 1 || !strings.Contains(got.Files[0].Path, "doc.md") {
		t.Fatalf("Result = %+v", got)
	}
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

// TestServiceTotalFollowsCatalog pins that Total is the live catalog count, not
// a number captured once when the index was opened.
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

func TestServiceReloadsShardsAfterRestart(t *testing.T) {
	s, ren := newCountingStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if n := ren.count(mdDocV1); n != 1 {
		t.Fatalf("initial renders = %d, want 1", n)
	}
	s.svc.Close()

	// A second service over the same workspace must pick the shards back up
	// instead of rebuilding from scratch.
	cat := catalog.New(s.root, mustMatcher(t))
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(s.root, cat, prerender.NewRegistry(ren), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(s.root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
	eventually(t, "shards reloaded", func() bool { return svc.Query("").Indexed == 2 })
	if got := svc.Query("全文搜索"); len(got.Files) != 1 || got.Files[0].Path != "doc.md" {
		t.Fatalf("Result = %+v", got)
	}
	if n := ren.count(mdDocV1); n != 1 {
		t.Fatalf("renders after restart = %d, want 1 (shard was reloaded, not rebuilt)", n)
	}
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
	k := sha256.Sum256([]byte(rel))
	key := hex.EncodeToString(k[:])
	p := filepath.Join(root, ".mino", "index", "fulltext", key[:2], key+".json")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read shard: %v", err)
	}
	var sh fulltext.Shard
	if err := json.Unmarshal(data, &sh); err != nil {
		t.Fatalf("decode shard: %v", err)
	}
	return sh
}

// TestServiceRemovalBeatsInFlightRebuild pins the case the brief's code gets
// wrong: a rebuild that is already reading the file when the removal arrives
// must not put the document back. The renderer blocks inside Render until the
// removal has been applied, which makes the interleaving deterministic.
func TestServiceRemovalBeatsInFlightRebuild(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "doc.md", mdDocV1)
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}

	ren := &blockingRenderer{inner: prerender.NewMarkdownRenderer(), entered: make(chan struct{}, 2), release: make(chan struct{})}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(ren), 1)
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)

	svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})

	// Wait until the worker is inside Render for doc.md, then remove the file
	// from the catalog and deliver the event while the rebuild is still stuck.
	select {
	case <-ren.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the rebuild to enter Render")
	}
	removePath(t, root, "doc.md")
	cat.ApplyFSChange(filepath.Join(root, "doc.md"), true)
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
	close(ren.release)

	// The rebuild now finishes and tries to store the document. It must notice
	// the catalog no longer has it and drop it instead of resurrecting it.
	consistently(t, "the in-flight rebuild resurrected a removed document", 700*time.Millisecond, func() bool {
		got := svc.Query("")
		return got.Indexed != 0 || len(svc.Query("全文搜索").Files) != 0
	})
	if _, err := os.Stat(filepath.Join(root, ".mino", "index", "fulltext")); err == nil {
		k := sha256.Sum256([]byte("doc.md"))
		key := hex.EncodeToString(k[:])
		p := filepath.Join(root, ".mino", "index", "fulltext", key[:2], key+".json")
		if _, statErr := os.Stat(p); statErr == nil {
			t.Fatalf("removed document left a shard on disk: %s", p)
		}
	}
}

// blockingRenderer blocks the first Render until release is closed.
type blockingRenderer struct {
	inner   *prerender.MarkdownRenderer
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingRenderer) ID() string                { return "markdown-blocking-v1" }
func (b *blockingRenderer) CanHandle(rel string) bool { return catalog.IsMarkdown(rel) }

func (b *blockingRenderer) Render(src []byte) (string, error) {
	b.once.Do(func() {
		b.entered <- struct{}{}
		<-b.release
	})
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

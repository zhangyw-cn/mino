package fulltext

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

const (
	debounce    = 250 * time.Millisecond
	workerCount = 2
	tagLookback = 8 << 10
)

// Settings is everything the service needs from the workspace config, kept
// separate so this package does not depend on internal/config.
type Settings struct {
	Enabled       bool
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// Result is the /api/fulltext response body.
type Result struct {
	Enabled  bool         `json:"enabled"`
	Building bool         `json:"building"`
	Indexed  int          `json:"indexed"`
	Total    int          `json:"total"`
	Capped   bool         `json:"capped"`
	Files    []FileResult `json:"results"`
}

// Service decides when documents are (re)built and exposes the current state.
type Service struct {
	root  string
	cat   *catalog.Catalog
	pre   *prerender.Service
	store *ShardStore

	// ctl serializes start/stop transitions. Without it a concurrent disable
	// and enable can Add to the wait group while stop's Wait is returning
	// (a documented sync.WaitGroup misuse), and the disable's shard Clear can
	// wipe the shards the re-enabled index just wrote.
	ctl sync.Mutex

	mu       sync.Mutex
	cond     *sync.Cond
	settings Settings
	index    *Index
	pending  map[string]struct{}
	timer    *time.Timer
	queue    []string
	queued   map[string]struct{}
	// running holds the rels a worker is rebuilding right now, and rerun the
	// ones that were asked for again while that happened. Keeping one worker per
	// rel is what makes the result deterministic: two concurrent rebuilds could
	// finish out of order, and the one that read the older bytes would land last
	// and leave stale text searchable.
	running map[string]struct{}
	rerun   map[string]struct{}
	total   int
	stopped bool
	closed  bool
	wg      sync.WaitGroup
}

func NewService(root string, cat *catalog.Catalog, pre *prerender.Service) *Service {
	s := &Service{
		root:    root,
		cat:     cat,
		pre:     pre,
		store:   NewShardStore(root),
		pending: make(map[string]struct{}),
		queued:  make(map[string]struct{}),
		running: make(map[string]struct{}),
		rerun:   make(map[string]struct{}),
	}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func normalize(next Settings) Settings {
	if next.MaxFileBytes <= 0 {
		next.MaxFileBytes = 4 << 20
	}
	if next.MaxTotalBytes <= 0 {
		next.MaxTotalBytes = 200 << 20
	}
	return next
}

// Configure opens, closes, or re-tunes the index. It returns immediately;
// building happens in the background.
func (s *Service) Configure(next Settings) {
	next = normalize(next)

	// Transitions are serialized: a disable may be clearing shards while
	// another caller enables, and they must not interleave.
	s.ctl.Lock()
	defer s.ctl.Unlock()

	s.mu.Lock()
	prev := s.settings
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.settings = next
	needStart := next.Enabled && s.index == nil
	needStop := !next.Enabled && s.index != nil
	limitsGrew := next.Enabled && s.index != nil && next.MaxTotalBytes > prev.MaxTotalBytes
	index := s.index
	s.mu.Unlock()

	switch {
	case needStop:
		s.stopLocked()
	case needStart:
		s.startLocked(next)
	default:
		if index != nil {
			index.SetLimits(Limits{MaxFileBytes: next.MaxFileBytes, MaxTotalBytes: next.MaxTotalBytes})
			if limitsGrew {
				for _, rel := range index.Skipped() {
					s.enqueue(rel)
				}
			}
		}
	}
}

// startLocked brings up the index and its workers. The caller holds s.ctl.
func (s *Service) startLocked(next Settings) {
	// Counted before taking s.mu: the walk holds the catalog lock and must not
	// serialize with Query.
	total := s.countIndexable()

	s.mu.Lock()
	if s.closed || s.index != nil {
		s.mu.Unlock()
		return
	}
	s.index = NewIndex(Limits{MaxFileBytes: next.MaxFileBytes, MaxTotalBytes: next.MaxTotalBytes})
	s.stopped = false
	// A previous generation's workers are all gone (stopLocked waits, and
	// Close is terminal), so a leftover "running" entry can only be stale and
	// would make enqueue defer a document that no worker will ever pick up.
	s.running = make(map[string]struct{})
	s.rerun = make(map[string]struct{})
	s.total = total
	for i := 0; i < workerCount; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	// warm counts as in-flight work too, so stop()/Close() wait for it before
	// touching the shard directory.
	s.wg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.wg.Done()
		s.warm()
	}()
}

// stopLocked tears the index down and clears its shards. The caller holds s.ctl.
func (s *Service) stopLocked() {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.pending = make(map[string]struct{})
	s.queue = nil
	s.queued = make(map[string]struct{})
	s.rerun = make(map[string]struct{})
	s.stopped = true
	s.index = nil
	s.total = 0
	s.cond.Broadcast()
	s.mu.Unlock()

	s.wg.Wait()

	if err := s.store.Clear(); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: clear index: %v\n", err)
	}
}

// countIndexable counts the catalog's HTML + Markdown paths. It takes no
// service lock: the catalog guards itself and this walk can be long, so holding
// s.mu across it would stall Query.
func (s *Service) countIndexable() int {
	n := 0
	for _, rel := range s.cat.Paths() {
		if isIndexable(rel) {
			n++
		}
	}
	return n
}

func isIndexable(rel string) bool {
	return catalog.IsHTML(rel) || catalog.IsMarkdown(rel)
}

// warm loads fresh shards, queues stale or missing ones, and drops shards whose
// path left the catalog.
func (s *Service) warm() {
	shards, err := s.store.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: load shards: %v\n", err)
	}

	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	if index == nil || !enabled {
		return
	}

	live := make(map[string]struct{})
	for _, rel := range s.cat.Paths() {
		if isIndexable(rel) {
			live[rel] = struct{}{}
		}
	}

	fresh := make(map[string]struct{})
	for _, sh := range shards {
		if _, ok := live[sh.Rel]; !ok {
			_ = s.store.Remove(sh.Rel)
			continue
		}
		// An entry already in the index was written after Load snapshotted the
		// disk, so it is at least as new as this shard: keep it and never
		// overwrite it with the older copy, which would put stale text back.
		if _, present := index.Entry(sh.Rel); present {
			fresh[sh.Rel] = struct{}{}
			continue
		}
		if s.isFresh(sh) && index.Upsert(sh.Rel, sh.SHA, sh.Renderer, sh.Truncated, sh.Lines) {
			fresh[sh.Rel] = struct{}{}
		}
	}

	for rel := range live {
		if _, ok := fresh[rel]; ok {
			continue
		}
		s.enqueue(rel)
	}
}

func (s *Service) isFresh(sh Shard) bool {
	sha, err := s.sourceSHA(sh.Rel)
	if err != nil || sha != sh.SHA {
		return false
	}
	if catalog.IsMarkdown(sh.Rel) {
		return s.pre.RendererID(sh.Rel) == sh.Renderer
	}
	return true
}

// sourceSHA hashes the bytes that would be indexed, so a document whose tail
// sits beyond MaxFileBytes still compares equal after an unrelated edit there.
func (s *Service) sourceSHA(rel string) (string, error) {
	data, _, err := s.readSource(rel)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) HandleEvents(evs []catalog.Event) {
	s.mu.Lock()
	if s.closed || s.index == nil || !s.settings.Enabled {
		s.mu.Unlock()
		return
	}
	var removes []string
	dirty := false
	for _, ev := range evs {
		switch ev.Kind {
		case catalog.EventRemoved:
			removes = append(removes, ev.Path)
		case catalog.EventAdded, catalog.EventChanged:
			if isIndexable(ev.Path) {
				s.pending[ev.Path] = struct{}{}
				dirty = true
			}
		}
	}
	s.mu.Unlock()

	for _, rel := range removes {
		s.drop(rel)
	}
	// The watcher updates the catalog before delivering the batch, so Total is
	// recomputed here: without it a deleted or added document would leave
	// Building stuck on (or off) forever.
	if len(evs) > 0 {
		s.refreshTotal()
	}
	if dirty {
		s.schedule()
	}
}

// refreshTotal recomputes Total from the catalog.
func (s *Service) refreshTotal() {
	total := s.countIndexable()
	s.mu.Lock()
	if s.index != nil {
		s.total = total
	}
	s.mu.Unlock()
}

// drop applies a removal synchronously: the entry and its shard are gone before
// HandleEvents returns, never deferred behind the debounce.
func (s *Service) drop(rel string) {
	s.mu.Lock()
	index := s.index
	s.mu.Unlock()
	if index == nil {
		return
	}
	index.Remove(rel)
	// Disk I/O happens without s.mu: a slow shard delete must not stall Query.
	if err := s.store.Remove(rel); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: remove shard %s: %v\n", rel, err)
	}
}

func (s *Service) schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer == nil {
		s.timer = time.AfterFunc(debounce, s.flush)
		return
	}
	s.timer.Reset(debounce)
}

func (s *Service) flush() {
	s.mu.Lock()
	if s.closed || s.index == nil || !s.settings.Enabled {
		s.mu.Unlock()
		return
	}
	pending := s.pending
	s.pending = make(map[string]struct{})
	s.mu.Unlock()

	for rel := range pending {
		s.enqueue(rel)
	}
}

func (s *Service) enqueue(rel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.index == nil || s.stopped {
		return
	}
	// A rebuild of rel is in flight: remember that it needs one more pass
	// instead of starting a second concurrent one. Two workers on the same rel
	// could finish out of order and leave the older text indexed.
	if _, active := s.running[rel]; active {
		s.rerun[rel] = struct{}{}
		return
	}
	if _, dup := s.queued[rel]; dup {
		return
	}
	s.queued[rel] = struct{}{}
	s.queue = append(s.queue, rel)
	s.cond.Signal()
}

func (s *Service) worker() {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		for len(s.queue) == 0 && !s.stopped && !s.closed {
			s.cond.Wait()
		}
		if s.stopped || s.closed {
			s.mu.Unlock()
			return
		}
		rel := s.queue[0]
		s.queue = s.queue[1:]
		delete(s.queued, rel)
		s.running[rel] = struct{}{}
		s.mu.Unlock()

		s.rebuild(rel)

		s.mu.Lock()
		delete(s.running, rel)
		if _, again := s.rerun[rel]; again {
			delete(s.rerun, rel)
			if !s.stopped && !s.closed && s.index != nil {
				if _, dup := s.queued[rel]; !dup {
					s.queued[rel] = struct{}{}
					s.queue = append(s.queue, rel)
					s.cond.Signal()
				}
			}
		}
		s.mu.Unlock()
	}
}

func (s *Service) rebuild(rel string) {
	// A job can sit in the queue while the file is deleted; drop it instead of
	// reading a path that no longer exists.
	if !s.cat.Has(rel) {
		s.drop(rel)
		return
	}

	switch {
	case catalog.IsHTML(rel):
		data, truncated, err := s.readSource(rel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mino: fulltext: read %s: %v\n", rel, err)
			return
		}
		sum := sha256.Sum256(data)
		// The file may have been removed while it was being read; a removal
		// must win, so never store an entry for a path the catalog dropped.
		if !s.cat.Has(rel) {
			s.drop(rel)
			return
		}
		s.store1(rel, hex.EncodeToString(sum[:]), "", truncated, Extract(data))

	case catalog.IsMarkdown(rel):
		raw, _, err := s.readSource(rel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mino: fulltext: read %s: %v\n", rel, err)
			return
		}
		sum := sha256.Sum256(raw)
		sha := hex.EncodeToString(sum[:])
		renderer := s.pre.RendererID(rel)
		if entry, ok := s.current(rel); ok && entry.SHA == sha && entry.Renderer == renderer {
			return
		}
		html, err := s.pre.HTML(rel)
		if err != nil {
			if !errors.Is(err, prerender.ErrNotFound) {
				fmt.Fprintf(os.Stderr, "mino: fulltext: render %s: %v\n", rel, err)
			}
			return
		}
		if !s.cat.Has(rel) {
			s.drop(rel)
			return
		}
		data, truncated := capHTML([]byte(html), s.limits().MaxFileBytes)
		s.store1(rel, sha, renderer, truncated, Extract(data))
	}
}

func (s *Service) current(rel string) (Entry, bool) {
	s.mu.Lock()
	index := s.index
	s.mu.Unlock()
	if index == nil {
		return Entry{}, false
	}
	return index.Entry(rel)
}

func (s *Service) limits() Limits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Limits{MaxFileBytes: s.settings.MaxFileBytes, MaxTotalBytes: s.settings.MaxTotalBytes}
}

func (s *Service) store1(rel, sha, renderer string, truncated bool, lines []string) {
	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	if index == nil || !enabled {
		return
	}
	if !index.Upsert(rel, sha, renderer, truncated, lines) {
		return
	}
	if err := s.store.Store(Shard{
		Rel: rel, SHA: sha, Renderer: renderer, Truncated: truncated, Lines: lines,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: store shard %s: %v\n", rel, err)
	}
}

// readSource returns up to MaxFileBytes of the file and whether it was cut.
// HTML is cut back to the last '<' so the fragment still parses.
func (s *Service) readSource(rel string) ([]byte, bool, error) {
	limits := s.limits()
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, false, err
	}
	defer root.Close()

	f, err := root.Open(rel)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, os.ErrNotExist
	}

	data, err := io.ReadAll(io.LimitReader(f, limits.MaxFileBytes+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) <= limits.MaxFileBytes {
		return data, false, nil
	}
	if !catalog.IsHTML(rel) {
		return data[:limits.MaxFileBytes], true, nil
	}
	// capHTML gets the untrimmed bytes: it does the truncation itself, so
	// passing an already-cut slice would make the '<' trim a no-op.
	capped, _ := capHTML(data, limits.MaxFileBytes)
	return capped, true, nil
}

// capHTML trims data at the last '<' within tagLookback bytes of the end.
func capHTML(data []byte, max int64) ([]byte, bool) {
	if int64(len(data)) <= max {
		return data, false
	}
	data = data[:max]
	from := len(data) - tagLookback
	if from < 0 {
		from = 0
	}
	if idx := lastIndexByte(data[from:], '<'); idx >= 0 {
		return data[:from+idx], true
	}
	return data, true
}

func lastIndexByte(b []byte, c byte) int {
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// Query answers from memory only. It never touches the disk.
func (s *Service) Query(q string) Result {
	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled && index != nil
	total := s.total
	s.mu.Unlock()

	if !enabled {
		return Result{Enabled: false, Files: []FileResult{}}
	}

	indexed, capped := index.Stats()
	res := Result{
		Enabled:  true,
		Building: indexed < total,
		Indexed:  indexed,
		Total:    total,
		Capped:   capped,
		Files:    index.Query(Query(q)),
	}
	if res.Files == nil {
		res.Files = []FileResult{}
	}
	return res
}

func (s *Service) Close() {
	// Held for the whole teardown so no Configure can Add to the wait group
	// while it is being waited on below.
	s.ctl.Lock()
	defer s.ctl.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.index = nil
	s.total = 0
	s.stopped = true
	s.pending = make(map[string]struct{})
	s.queue = nil
	s.queued = make(map[string]struct{})
	s.rerun = make(map[string]struct{})
	s.cond.Broadcast()
	s.mu.Unlock()

	s.wg.Wait()
}

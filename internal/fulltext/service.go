package fulltext

import (
	"context"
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

// relLock is one document's serialization point. The refcount lets the map
// shrink again, so a workspace with many paths does not leak a mutex per path.
type relLock struct {
	mu   sync.Mutex
	refs int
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

	// relLocks serializes the "is it still in the catalog?" check with the store
	// step, so a removal cannot be undone by a rebuild that started earlier.
	// lockRel must never be taken while holding s.mu; see lockRel.
	locksMu  sync.Mutex
	relLocks map[string]*relLock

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
	// building reports that work is still outstanding. It is deliberately not
	// "indexed < total": a document rejected by the total cap, or one prerender
	// cannot render, would pin it on forever.
	building bool
	warmDone bool
	stopped  bool
	closed   bool
	wg       sync.WaitGroup
}

func NewService(root string, cat *catalog.Catalog, pre *prerender.Service) *Service {
	s := &Service{
		root:     root,
		cat:      cat,
		pre:      pre,
		store:    NewShardStore(root),
		pending:  make(map[string]struct{}),
		queued:   make(map[string]struct{}),
		running:  make(map[string]struct{}),
		rerun:    make(map[string]struct{}),
		relLocks: make(map[string]*relLock),
	}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// lockRel acquires the per-rel mutex and returns its release func. It mirrors
// prerender's helper so the two services serialize a path the same way.
//
// The rel mutex is always the outermost one: s.mu is only ever taken inside a
// rel lock, never around it, which is what keeps the two from deadlocking.
func (s *Service) lockRel(rel string) func() {
	s.locksMu.Lock()
	l := s.relLocks[rel]
	if l == nil {
		l = &relLock{}
		s.relLocks[rel] = l
	}
	l.refs++
	s.locksMu.Unlock()

	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		s.locksMu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(s.relLocks, rel)
		}
		s.locksMu.Unlock()
	}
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
	fileGrew := next.Enabled && s.index != nil && next.MaxFileBytes > prev.MaxFileBytes
	index := s.index
	s.mu.Unlock()

	switch {
	case needStop:
		s.stopLocked()
	case needStart:
		s.startLocked(next)
	case !next.Enabled:
		// Started disabled, or already stopped: a previous run may have left
		// shards behind. Closing the feature deletes them.
		_ = s.store.Clear()
	default:
		if index != nil {
			index.SetLimits(Limits{MaxFileBytes: next.MaxFileBytes, MaxTotalBytes: next.MaxTotalBytes})
			if limitsGrew {
				for _, rel := range index.Skipped() {
					s.enqueue(rel)
				}
			}
			if fileGrew {
				for _, rel := range index.Truncated() {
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
	s.building = true
	s.warmDone = false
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
	s.building = false
	s.warmDone = false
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
	shards, err := s.store.load(func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.closed || s.stopped
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: load shards: %v\n", err)
	}

	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	if index == nil || !enabled {
		// Nothing to warm for this generation, so warm is done by definition.
		s.mu.Lock()
		s.warmDone = true
		s.mu.Unlock()
		s.markIdle()
		return
	}

	live := make(map[string]struct{})
	for _, rel := range s.cat.Paths() {
		if isIndexable(rel) {
			live[rel] = struct{}{}
		}
	}

	fresh := make(map[string]struct{})
	gone := make(map[string]struct{})
	for _, sh := range shards {
		switch s.warmShard(index, sh) {
		case shardFresh:
			fresh[sh.Rel] = struct{}{}
		case shardGone:
			gone[sh.Rel] = struct{}{}
		}
	}

	for rel := range live {
		if _, ok := fresh[rel]; ok {
			continue
		}
		// The path left the catalog while this pass was running: it is not a
		// document to rebuild, and re-queueing it would only make a worker call
		// drop again for a shard that is already gone.
		if _, ok := gone[rel]; ok {
			continue
		}
		s.enqueue(rel)
	}

	s.mu.Lock()
	s.warmDone = true
	s.mu.Unlock()
	s.markIdle()
}

// shardOutcome is what warm decided to do with one on-disk shard.
type shardOutcome int

const (
	// shardPending means the shard is neither indexed nor confirmed fresh, so
	// the path must be rebuilt.
	shardPending shardOutcome = iota
	// shardFresh means the shard's text is in the index, from disk or already.
	shardFresh
	// shardGone means the shard's path has left the catalog; shard and any
	// entry are gone and the path must not be rebuilt.
	shardGone
)

// warmShard loads one on-disk shard into index and reports whether its text is
// now in the index, so warm knows not to queue it for a rebuild.
//
// The whole decision runs under the per-rel lock because warm is a third writer
// into s.index, alongside drop and store1. Without it a removal that lands
// after the catalog snapshot was taken (or after isFresh read the file) but
// before Upsert commits would delete the entry and the shard, and this loop
// would put the entry straight back. The path is no longer in the catalog by
// then, so nothing would ever drop it again: the deleted document would stay
// searchable until restart, with Indexed above Total.
//
// lockRel is the outermost lock here, as everywhere: s.mu is only taken inside
// it, briefly, and released before the file I/O and the index write.
func (s *Service) warmShard(index *Index, sh Shard) shardOutcome {
	unlock := s.lockRel(sh.Rel)
	defer unlock()

	// live is a snapshot taken before the loop; the catalog may have moved on
	// since. Re-checking under the lock is what makes the removal win: either
	// it landed before (and this shard is dropped) or it lands after (and it
	// deletes whatever the write below committed).
	if !s.cat.Has(sh.Rel) {
		index.Remove(sh.Rel)
		if err := s.store.Remove(sh.Rel); err != nil {
			fmt.Fprintf(os.Stderr, "mino: fulltext: remove shard %s: %v\n", sh.Rel, err)
		}
		return shardGone
	}

	// A reconfigure may have replaced the generation this run started with.
	// The shards belong to the old one, so stop touching them rather than
	// writing into an index nobody is reading any more.
	s.mu.Lock()
	current := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	if current == nil || current != index || !enabled {
		return shardPending
	}

	// An entry already in the index was written after Load snapshotted the
	// disk, so it is at least as new as this shard: keep it and never
	// overwrite it with the older copy, which would put stale text back.
	if _, present := index.Entry(sh.Rel); present {
		return shardFresh
	}
	// isFresh reads the file, so it must be inside the lock as well: a drop
	// between the freshness check and the Upsert is the same lost-update
	// window as a drop between the catalog check and the Upsert.
	if !s.isFresh(sh) || !index.Upsert(sh.Rel, sh.SHA, sh.Renderer, sh.Truncated, sh.Lines) {
		return shardPending
	}
	return shardFresh
}

// markIdle clears Building once no work is outstanding. Callers invoke it after
// finishing a unit of work; it is cheap and idempotent, so calling it while
// work remains is harmless.
func (s *Service) markIdle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 && len(s.running) == 0 && len(s.rerun) == 0 && len(s.pending) == 0 && s.warmDone {
		s.building = false
	}
}

func (s *Service) isFresh(sh Shard) bool {
	sha, err := s.sourceSHA(sh.Rel)
	if err != nil || sha != sh.SHA {
		return false
	}
	// A truncated shard built under a smaller file cap is stale once the cap
	// grows. A missing file_bytes (shards from before that field) is treated
	// as stale so the tail gets indexed on the next start.
	if sh.Truncated && sh.FileBytes < s.limits().MaxFileBytes {
		return false
	}
	if catalog.IsMarkdown(sh.Rel) {
		return s.pre.RendererID(sh.Rel) == sh.Renderer
	}
	return true
}

// sourceSHA returns the freshness fingerprint a shard is verified against.
//
// Markdown is hashed in full, because its stored SHA comes from hashSource, so
// the restart check must compute the same value. HTML is fingerprinted over the
// bytes that were indexed: the cap is the document's own limit there, so only
// the text inside it can change the index.
func (s *Service) sourceSHA(rel string) (string, error) {
	if catalog.IsMarkdown(rel) {
		return s.hashSource(rel)
	}
	data, _, err := s.readSource(rel)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// HandleEvents applies a watcher batch. Removals land synchronously; edits are
// debounced.
func (s *Service) HandleEvents(evs []catalog.Event) {
	s.mu.Lock()
	if s.closed || s.index == nil || !s.settings.Enabled {
		s.mu.Unlock()
		return
	}
	var removes []string
	dirty := false
	// Only an add or a remove can change how many indexable paths exist, so
	// only then is recounting the catalog worth its cost: Paths() sorts the
	// whole catalog while holding its read lock, which blocks the watcher.
	recount := false
	for _, ev := range evs {
		switch ev.Kind {
		case catalog.EventRemoved:
			removes = append(removes, ev.Path)
			if isIndexable(ev.Path) {
				recount = true
			}
		case catalog.EventAdded, catalog.EventChanged:
			if isIndexable(ev.Path) {
				s.pending[ev.Path] = struct{}{}
				dirty = true
				// A queued edit is outstanding work even though it is still
				// waiting behind the debounce.
				s.building = true
				if ev.Kind == catalog.EventAdded {
					recount = true
				}
			}
		}
	}
	s.mu.Unlock()

	for _, rel := range removes {
		s.drop(rel)
	}
	// The watcher updates the catalog before delivering the batch, so the
	// recount sees the new state: without it a deleted or added document would
	// leave Total stale forever.
	if recount {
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
//
// The per-rel lock is what makes a removal win against a rebuild that is already
// in flight: rebuild holds the same lock across its catalog re-check and its
// store step, so either the removal lands first (and the rebuild's check fails)
// or the rebuild lands first (and this removal deletes what it wrote).
func (s *Service) drop(rel string) {
	unlock := s.lockRel(rel)
	defer unlock()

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
	// Removing a document frees budget. Paths skipped for the total cap get
	// another chance; enqueue dedups against work already queued.
	for _, skipped := range index.Skipped() {
		s.enqueue(skipped)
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
	// The batch is moved into the queue under the lock flush already holds: if
	// the pending set were emptied and the lock released first, a worker could
	// finish its last job and see no outstanding work while these paths still
	// waited to be queued.
	for rel := range pending {
		s.enqueueLocked(rel)
	}
	s.mu.Unlock()

	s.markIdle()
}

func (s *Service) enqueue(rel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enqueueLocked(rel)
}

// enqueueLocked queues rel for a rebuild. The caller holds s.mu.
func (s *Service) enqueueLocked(rel string) {
	if s.closed || s.index == nil || s.stopped {
		return
	}
	// A rebuild of rel is in flight: remember that it needs one more pass
	// instead of starting a second concurrent one. Two workers on the same rel
	// could finish out of order and leave the older text indexed.
	if _, active := s.running[rel]; active {
		s.rerun[rel] = struct{}{}
		s.building = true
		return
	}
	if _, dup := s.queued[rel]; dup {
		return
	}
	s.queued[rel] = struct{}{}
	s.queue = append(s.queue, rel)
	s.building = true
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

		// Building means "work outstanding", so it is recomputed after the
		// bookkeeping above rather than from Indexed < Total.
		s.markIdle()
	}
}

func (s *Service) rebuild(rel string) {
	// A job can sit in the queue while the file is deleted; drop it instead of
	// reading a path that no longer exists.
	index := s.indexPtr()
	if index == nil {
		return
	}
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
		// store1 re-checks under the per-rel lock, which is what actually makes
		// this safe; the check here only avoids the wasted store.
		if !s.cat.Has(rel) {
			s.drop(rel)
			return
		}
		s.store1(index, rel, hex.EncodeToString(sum[:]), "", truncated, Extract(data))

	case catalog.IsMarkdown(rel):
		// The fingerprint covers the whole source, not the capped prefix:
		// MaxFileBytes bounds the rendered HTML for Markdown, so hashing only
		// the first MaxFileBytes would make every edit past the cap invisible
		// and leave stale text searchable.
		sha, err := s.hashSource(rel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mino: fulltext: hash %s: %v\n", rel, err)
			return
		}
		renderer := s.pre.RendererID(rel)
		if entry, ok := index.Entry(rel); ok && entry.SHA == sha && entry.Renderer == renderer && !entry.Truncated {
			return
		}
		html, err := s.pre.HTML(rel)
		if err != nil {
			if errors.Is(err, prerender.ErrNotFound) {
				s.drop(rel)
				return
			}
			fmt.Fprintf(os.Stderr, "mino: fulltext: render %s: %v\n", rel, err)
			return
		}
		// The source may have changed between the hash and the render. Hash
		// again and, when it moved, render once more so the stored fingerprint
		// describes the HTML we keep.
		if again, err := s.hashSource(rel); err == nil && again != sha {
			sha = again
			html, err = s.pre.HTML(rel)
			if err != nil {
				if errors.Is(err, prerender.ErrNotFound) {
					s.drop(rel)
					return
				}
				fmt.Fprintf(os.Stderr, "mino: fulltext: render %s: %v\n", rel, err)
				return
			}
		}
		if !s.cat.Has(rel) {
			s.drop(rel)
			return
		}
		data, truncated := capHTML([]byte(html), s.limits().MaxFileBytes)
		s.store1(index, rel, sha, renderer, truncated, Extract(data))
	}
}

// indexPtr returns the current index generation, or nil while disabled.
func (s *Service) indexPtr() *Index {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.index
}

func (s *Service) limits() Limits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Limits{MaxFileBytes: s.settings.MaxFileBytes, MaxTotalBytes: s.settings.MaxTotalBytes}
}

// store1 commits a finished rebuild. index is the generation the caller read
// the source under.
//
// The per-rel lock makes the catalog re-check and the write one atomic step with
// respect to drop: a removal either happens before (and this returns without
// storing) or after (and it deletes what was just written). The old checks in
// rebuild avoid wasted work; this one is the guarantee.
func (s *Service) store1(index *Index, rel, sha, renderer string, truncated bool, lines []string) {
	unlock := s.lockRel(rel)
	defer unlock()

	s.mu.Lock()
	current := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	// A reconfigure may have torn this generation down while the rebuild ran;
	// storing into the replacement's name would put back a document the new
	// generation has not validated.
	if current == nil || current != index || !enabled {
		return
	}
	if !s.cat.Has(rel) {
		return
	}
	if !index.Upsert(rel, sha, renderer, truncated, lines) {
		// The previous entry was dropped so it would not stay searchable past
		// the cap. The shard must go with it, or the next start loads it back.
		_ = s.store.Remove(rel)
		return
	}
	if err := s.store.Store(Shard{
		Rel: rel, SHA: sha, Renderer: renderer, Truncated: truncated,
		FileBytes: s.limits().MaxFileBytes, Lines: lines,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: store shard %s: %v\n", rel, err)
	}
}

// hashSource hashes the whole file without loading it into memory. Markdown
// fingerprints must cover the entire source: the byte cap applies to the
// rendered HTML, and a tail edit past the cap would otherwise be invisible.
// A source above prerender.MaxSourceBytes can never be rendered, so it is
// reported as unrenderable instead of being hashed.
func (s *Service) hashSource(rel string) (string, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return "", err
	}
	defer root.Close()

	f, err := root.Open(rel)
	if err != nil {
		return "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", os.ErrNotExist
	}
	if info.Size() > prerender.MaxSourceBytes {
		return "", fmt.Errorf("source exceeds prerender limit (%d > %d)", info.Size(), int64(prerender.MaxSourceBytes))
	}

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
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

// Enabled reports whether the index is on, without scanning it. /api/meta uses
// this so a long query cannot stall the status read.
func (s *Service) Enabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Enabled && s.index != nil
}

// Query answers from memory only. It never touches the disk.
func (s *Service) Query(q string) Result {
	return s.QueryContext(context.Background(), q)
}

// QueryContext is Query that stops between documents when ctx is cancelled.
func (s *Service) QueryContext(ctx context.Context, q string) Result {
	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled && index != nil
	total := s.total
	building := s.building
	s.mu.Unlock()

	if !enabled {
		return Result{Enabled: false, Files: []FileResult{}}
	}

	indexed, capped := index.Stats()
	res := Result{
		Enabled:  true,
		Building: building,
		Indexed:  indexed,
		Total:    total,
		Capped:   capped,
		Files:    index.query(ctx, Query(trimQuery(q))),
	}
	if res.Files == nil {
		res.Files = []FileResult{}
	}
	return res
}

func trimQuery(q string) string {
	rs := []rune(q)
	if len(rs) <= maxQueryRunes {
		return q
	}
	return string(rs[:maxQueryRunes])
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
	s.building = false
	s.warmDone = false
	s.stopped = true
	s.pending = make(map[string]struct{})
	s.queue = nil
	s.queued = make(map[string]struct{})
	s.rerun = make(map[string]struct{})
	s.cond.Broadcast()
	s.mu.Unlock()

	s.wg.Wait()
}

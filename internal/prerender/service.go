package prerender

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
)

var (
	// ErrNotFound means rel is not a cataloged, renderable source (map to 404).
	ErrNotFound = errors.New("prerender: not found")
	// ErrRender means the source exists but rendering or reading it failed (map to 500).
	ErrRender = errors.New("prerender: render failed")
)

// MaxSourceBytes caps a single source file loaded for rendering.
const MaxSourceBytes = 16 << 20 // 16 MiB

// Service keeps the HTML cache warm and serves rendered HTML with a
// synchronous fallback when the cache is missing or stale.
type Service struct {
	root        string
	cat         *catalog.Catalog
	reg         *Registry
	cache       *Cache
	workerCount int

	mu      sync.Mutex
	cond    *sync.Cond
	queue   []string
	pending map[string]struct{}
	closed  bool
	wg      sync.WaitGroup

	// relLocks serializes read→render→Store and Cache.Remove per rel.
	locksMu  sync.Mutex
	relLocks map[string]*relLock

	storeFailMu     sync.Mutex
	storeFailLogged map[string]time.Time
}

type relLock struct {
	mu   sync.Mutex
	refs int
}

// lockRel acquires the per-rel mutex and returns its release func.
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

func NewService(workspaceRoot string, cat *catalog.Catalog, reg *Registry, workers int) *Service {
	if workers < 1 {
		workers = 2
	}
	s := &Service{
		root:            workspaceRoot,
		cat:             cat,
		reg:             reg,
		cache:           NewCache(workspaceRoot),
		workerCount:     workers,
		pending:         make(map[string]struct{}),
		relLocks:        make(map[string]*relLock),
		storeFailLogged: make(map[string]time.Time),
	}
	s.cond = sync.NewCond(&s.mu)
	for i := 0; i < workers; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	return s
}

// Warm ensures every renderable cataloged file has a fresh cache entry, using
// the worker pool, then drops orphan cache shards. Safe to run concurrently
// with Close (Close waits for it and stops it early).
func (s *Service) Warm() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()

	sem := make(chan struct{}, s.workerCount)
	var jobs sync.WaitGroup
	for _, rel := range s.cat.Paths() {
		if s.isClosed() {
			break
		}
		if s.reg.For(rel) == nil {
			continue
		}
		jobs.Add(1)
		sem <- struct{}{}
		go func(rel string) {
			defer jobs.Done()
			defer func() { <-sem }()
			if _, err := s.HTML(rel); err != nil && !errors.Is(err, ErrNotFound) {
				fmt.Fprintf(os.Stderr, "mino: prerender: warm %s: %v\n", rel, err)
			}
		}(rel)
	}
	jobs.Wait()
	if !s.isClosed() {
		s.sweepOrphans()
	}
}

func (s *Service) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// HandleEvents drops cache for removed paths and queues async rebuilds for
// added/changed renderable paths. Removals run asynchronously so the watcher
// callback is not blocked on per-rel render locks.
func (s *Service) HandleEvents(evs []catalog.Event) {
	for _, ev := range evs {
		switch ev.Kind {
		case catalog.EventRemoved:
			rel := ev.Path
			go s.removeCache(rel)
		case catalog.EventAdded, catalog.EventChanged:
			if s.reg.For(ev.Path) != nil {
				s.enqueue(ev.Path)
			}
		}
	}
}

// removeCache drops the cache entry for rel, serialized with in-flight renders.
func (s *Service) removeCache(rel string) {
	unlock := s.lockRel(rel)
	defer unlock()
	if err := s.cache.Remove(rel); err != nil {
		fmt.Fprintf(os.Stderr, "mino: prerender: remove cache %s: %v\n", rel, err)
	}
}

// RendererID returns the ID of the renderer that handles rel, or "" when no
// renderer claims it. Callers use it to tell whether a cached rendering is
// still produced by the current renderer.
//
// rel is expected to be a normalized catalog path. Unlike HTML, this does not
// normalize rel or check the catalog, so it answers purely from the path
// extension; the full-text index holds normalized catalog paths already.
func (s *Service) RendererID(rel string) string {
	ren := s.reg.For(rel)
	if ren == nil {
		return ""
	}
	return ren.ID()
}

// HTML returns the rendered HTML for rel. Errors wrap ErrNotFound or ErrRender.
func (s *Service) HTML(rel string) (string, error) {
	original := rel
	rel, err := catalog.NormalizeRel(rel)
	if err != nil || rel == "" {
		return "", fmt.Errorf("%w: %q", ErrNotFound, original)
	}
	if !s.cat.Has(rel) {
		return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
	}
	ren := s.reg.For(rel)
	if ren == nil {
		return "", fmt.Errorf("%w: no renderer for %s", ErrNotFound, rel)
	}

	unlock := s.lockRel(rel)
	defer unlock()
	if !s.cat.Has(rel) { // removed while waiting for the lock
		return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
	}

	src, info, err := s.readSource(rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if rmErr := s.cache.Remove(rel); rmErr != nil {
				fmt.Fprintf(os.Stderr, "mino: prerender: remove cache %s: %v\n", rel, rmErr)
			}
			return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
		}
		if errors.Is(err, errTooLarge) {
			return "", fmt.Errorf("%w: %s: %v", ErrRender, rel, err)
		}
		return "", fmt.Errorf("%w: read %s: %v", ErrRender, rel, err)
	}

	if html, meta, ok, loadErr := s.cache.Load(rel); loadErr != nil {
		fmt.Fprintf(os.Stderr, "mino: prerender: load cache %s: %v\n", rel, loadErr)
	} else if ok && Fresh(meta, ren.ID(), src) {
		return html, nil
	}

	html, err := ren.Render(src)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrRender, rel, err)
	}
	if err := s.cache.Store(rel, ren.ID(), info, src, html); err != nil {
		s.logStoreFail(rel, err)
	}
	// A removal may have landed while rendering; never leave an orphan entry.
	if !s.cat.Has(rel) {
		if err := s.cache.Remove(rel); err != nil {
			fmt.Fprintf(os.Stderr, "mino: prerender: remove orphan cache %s: %v\n", rel, err)
		}
		return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
	}
	return html, nil
}

func (s *Service) logStoreFail(rel string, err error) {
	s.storeFailMu.Lock()
	defer s.storeFailMu.Unlock()
	if t, ok := s.storeFailLogged[rel]; ok && time.Since(t) < time.Minute {
		return
	}
	s.storeFailLogged[rel] = time.Now()
	fmt.Fprintf(os.Stderr, "mino: prerender: store cache %s: %v\n", rel, err)
}

// Close stops the workers, discarding queued jobs and waiting for in-flight ones.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.queue = nil
	s.pending = make(map[string]struct{})
	s.cond.Broadcast()
	s.mu.Unlock()
	s.wg.Wait()
}

var errTooLarge = errors.New("source exceeds size limit")

func (s *Service) readSource(rel string) ([]byte, os.FileInfo, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()

	f, err := root.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, os.ErrNotExist
	}
	if info.Size() > MaxSourceBytes {
		return nil, nil, fmt.Errorf("%w (%d > %d)", errTooLarge, info.Size(), MaxSourceBytes)
	}
	src, err := io.ReadAll(io.LimitReader(f, MaxSourceBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(src)) > MaxSourceBytes {
		return nil, nil, fmt.Errorf("%w (%d > %d)", errTooLarge, len(src), MaxSourceBytes)
	}
	return src, info, nil
}

func (s *Service) enqueue(rel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if _, dup := s.pending[rel]; dup {
		return
	}
	s.pending[rel] = struct{}{}
	s.queue = append(s.queue, rel)
	s.cond.Signal()
}

func (s *Service) worker() {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		for len(s.queue) == 0 && !s.closed {
			s.cond.Wait()
		}
		if s.closed {
			s.mu.Unlock()
			return
		}
		rel := s.queue[0]
		s.queue = s.queue[1:]
		delete(s.pending, rel)
		s.mu.Unlock()

		if _, err := s.HTML(rel); err != nil && !errors.Is(err, ErrNotFound) {
			fmt.Fprintf(os.Stderr, "mino: prerender: rebuild %s: %v\n", rel, err)
		}
	}
}

// sweepOrphans removes cache shards whose meta.Rel is not a current
// renderable catalog path (e.g. deleted while mino was not running).
func (s *Service) sweepOrphans() {
	live := make(map[string]struct{})
	for _, rel := range s.cat.Paths() {
		if s.reg.For(rel) != nil {
			live[rel] = struct{}{}
		}
	}
	root := s.cache.Dir()
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".meta.json") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var meta Meta
		if json.Unmarshal(data, &meta) != nil || meta.Rel == "" {
			base := strings.TrimSuffix(path, ".meta.json")
			_ = os.Remove(path)
			_ = os.Remove(base + ".html")
			return nil
		}
		if _, ok := live[meta.Rel]; ok {
			return nil
		}
		_ = s.cache.Remove(meta.Rel)
		return nil
	})
}

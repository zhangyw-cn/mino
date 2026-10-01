package prerender

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"sync"

	"github.com/zhangyw-cn/mino/internal/catalog"
)

var (
	// ErrNotFound means rel is not a cataloged, renderable source (map to 404).
	ErrNotFound = errors.New("prerender: not found")
	// ErrRender means the source exists but rendering or reading it failed (map to 500).
	ErrRender = errors.New("prerender: render failed")
)

// Service keeps the HTML cache warm and serves rendered HTML with a
// synchronous fallback when the cache is missing or stale.
type Service struct {
	root  string
	cat   *catalog.Catalog
	reg   *Registry
	cache *Cache

	mu      sync.Mutex
	cond    *sync.Cond
	queue   []string
	pending map[string]struct{}
	closed  bool
	wg      sync.WaitGroup

	// relLocks serializes read→render→Store and Cache.Remove per rel.
	locksMu  sync.Mutex
	relLocks map[string]*relLock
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
		root:     workspaceRoot,
		cat:      cat,
		reg:      reg,
		cache:    NewCache(workspaceRoot),
		pending:  make(map[string]struct{}),
		relLocks: make(map[string]*relLock),
	}
	s.cond = sync.NewCond(&s.mu)
	for i := 0; i < workers; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	return s
}

// Warm ensures every renderable cataloged file has a fresh cache entry. It is
// safe to run concurrently: Close waits for it and stops it early.
func (s *Service) Warm() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()

	for _, rel := range s.cat.Paths() {
		if s.isClosed() {
			return
		}
		if s.reg.For(rel) == nil {
			continue
		}
		if _, err := s.HTML(rel); err != nil && !errors.Is(err, ErrNotFound) {
			log.Printf("prerender: warm %s: %v", rel, err)
		}
	}
}

func (s *Service) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// HandleEvents drops cache for removed paths and queues async rebuilds for
// added/changed renderable paths.
func (s *Service) HandleEvents(evs []catalog.Event) {
	for _, ev := range evs {
		switch ev.Kind {
		case catalog.EventRemoved:
			s.removeCache(ev.Path)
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
		log.Printf("prerender: remove cache %s: %v", rel, err)
	}
}

// HTML returns the rendered HTML for rel. Errors wrap ErrNotFound or ErrRender.
func (s *Service) HTML(rel string) (string, error) {
	rel, err := catalog.NormalizeRel(rel)
	if err != nil || rel == "" {
		return "", fmt.Errorf("%w: %q", ErrNotFound, rel)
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
				log.Printf("prerender: remove cache %s: %v", rel, rmErr)
			}
			return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
		}
		return "", fmt.Errorf("%w: read %s: %v", ErrRender, rel, err)
	}

	if html, meta, ok, loadErr := s.cache.Load(rel); loadErr != nil {
		log.Printf("prerender: load cache %s: %v", rel, loadErr)
	} else if ok && Fresh(meta, ren.ID(), info, src) {
		return html, nil
	}

	html, err := ren.Render(src)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrRender, rel, err)
	}
	if err := s.cache.Store(rel, ren.ID(), info, src, html); err != nil {
		log.Printf("prerender: store cache %s: %v", rel, err)
	}
	// A removal may have landed while rendering; never leave an orphan entry.
	if !s.cat.Has(rel) {
		if err := s.cache.Remove(rel); err != nil {
			log.Printf("prerender: remove orphan cache %s: %v", rel, err)
		}
		return "", fmt.Errorf("%w: %s", ErrNotFound, rel)
	}
	return html, nil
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
	src, err := io.ReadAll(f)
	if err != nil {
		return nil, nil, err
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
			log.Printf("prerender: rebuild %s: %v", rel, err)
		}
	}
}

package prerender

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Meta describes a cached HTML fragment and its source fingerprint.
type Meta struct {
	Rel           string    `json:"rel"`
	Renderer      string    `json:"renderer"`
	SourceMtimeNs int64     `json:"source_mtime_ns"`
	SourceSize    int64     `json:"source_size"`
	SourceSHA256  string    `json:"source_sha256"`
	BuiltAt       time.Time `json:"built_at"`
}

// Cache stores pre-rendered HTML under <root>/.mino/cache/html/.
type Cache struct {
	root string
	dir  string
}

func NewCache(root string) *Cache {
	return &Cache{
		root: root,
		dir:  filepath.Join(root, ".mino", "cache", "html"),
	}
}

func (c *Cache) Dir() string { return c.dir }

func (c *Cache) PathsFor(rel string) (htmlPath, metaPath string) {
	key := cacheKey(rel)
	shard := key[:2]
	base := filepath.Join(c.dir, shard, key)
	return base + ".html", base + ".meta.json"
}

func (c *Cache) Load(rel string) (html string, meta Meta, ok bool, err error) {
	htmlPath, metaPath := c.PathsFor(rel)
	htmlBytes, err := os.ReadFile(htmlPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", Meta{}, false, nil
		}
		return "", Meta{}, false, err
	}
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			_ = os.Remove(htmlPath) // drop orphan html without meta
			return "", Meta{}, false, nil
		}
		return "", Meta{}, false, err
	}
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		_ = os.Remove(htmlPath)
		_ = os.Remove(metaPath)
		return "", Meta{}, false, nil
	}
	return string(htmlBytes), meta, true, nil
}

func (c *Cache) Store(rel string, rendererID string, srcInfo os.FileInfo, src []byte, html string) error {
	htmlPath, metaPath := c.PathsFor(rel)
	if err := os.MkdirAll(filepath.Dir(htmlPath), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(htmlPath, []byte(html), 0o644); err != nil {
		return err
	}
	sum := sha256.Sum256(src)
	meta := Meta{
		Rel:           normalizeCacheRel(rel),
		Renderer:      rendererID,
		SourceMtimeNs: srcInfo.ModTime().UnixNano(),
		SourceSize:    srcInfo.Size(),
		SourceSHA256:  hex.EncodeToString(sum[:]),
		BuiltAt:       time.Now().UTC(),
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return writeFileAtomic(metaPath, metaBytes, 0o644)
}

func (c *Cache) Remove(rel string) error {
	htmlPath, metaPath := c.PathsFor(rel)
	var errs []error
	for _, p := range []string{htmlPath, metaPath} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Fresh reports whether meta matches the current renderer and source content.
// Content is compared by SHA-256 only (not mtime/size), so coarse filesystem
// clocks cannot serve stale HTML after same-size edits.
func Fresh(meta Meta, rendererID string, src []byte) bool {
	if meta.Renderer != rendererID {
		return false
	}
	sum := sha256.Sum256(src)
	return meta.SourceSHA256 == hex.EncodeToString(sum[:])
}

func cacheKey(rel string) string {
	h := sha256.Sum256([]byte(normalizeCacheRel(rel)))
	return hex.EncodeToString(h[:])
}

func normalizeCacheRel(rel string) string {
	if runtime.GOOS == "windows" {
		rel = strings.ReplaceAll(rel, `\`, "/")
	}
	rel = path.Clean(rel)
	if rel == "." {
		return ""
	}
	return rel
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".mino-cache-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename cache file: %w", err)
	}
	return nil
}

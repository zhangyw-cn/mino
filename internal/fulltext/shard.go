package fulltext

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const shardVersion = 1

// Shard is one document's on-disk form.
type Shard struct {
	Version   int      `json:"version"`
	Rel       string   `json:"rel"`
	SHA       string   `json:"sha"`
	Renderer  string   `json:"renderer"`
	Truncated bool     `json:"truncated"`
	Lines     []string `json:"lines"`
}

// ShardStore keeps one JSON file per document under
// <root>/.mino/index/fulltext/<k[:2]>/<k>.json with k = sha256(rel).
type ShardStore struct {
	dir string
}

func NewShardStore(root string) *ShardStore {
	return &ShardStore{dir: filepath.Join(root, ".mino", "index", "fulltext")}
}

func (s *ShardStore) Dir() string { return s.dir }

// normalizeShardRel mirrors prerender's normalizeCacheRel so the same document
// always maps to one key, whether it arrives as "docs/a.md" or "./docs/a.md".
func normalizeShardRel(rel string) string {
	if runtime.GOOS == "windows" {
		rel = strings.ReplaceAll(rel, `\`, "/")
	}
	rel = path.Clean(rel)
	if rel == "." {
		return ""
	}
	return rel
}

func shardKey(rel string) string {
	sum := sha256.Sum256([]byte(normalizeShardRel(rel)))
	return hex.EncodeToString(sum[:])
}

func (s *ShardStore) pathFor(rel string) string {
	k := shardKey(rel)
	return filepath.Join(s.dir, k[:2], k+".json")
}

func (s *ShardStore) Store(sh Shard) error {
	sh.Version = shardVersion
	sh.Rel = normalizeShardRel(sh.Rel)
	p := s.pathFor(sh.Rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(sh)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".shard-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, p); err != nil {
		return fmt.Errorf("rename shard file: %w", err)
	}
	return nil
}

func (s *ShardStore) Remove(rel string) error {
	err := os.Remove(s.pathFor(rel))
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *ShardStore) Clear() error {
	err := os.RemoveAll(s.dir)
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

// Load reads every shard, deleting files that are unreadable or carry another
// version. A missing directory is not an error.
func (s *ShardStore) Load() ([]Shard, error) {
	if _, err := os.Stat(s.dir); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]Shard, 0, 16)
	err := filepath.WalkDir(s.dir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d == nil || d.IsDir() || filepath.Ext(p) != ".json" {
			return nil
		}
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return nil
		}
		var sh Shard
		if json.Unmarshal(data, &sh) != nil || sh.Version != shardVersion || sh.Rel == "" {
			_ = os.Remove(p)
			return nil
		}
		out = append(out, sh)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
	"github.com/bmatcuk/doublestar/v4"
)

// Defaults for the three full-text index keys.
const (
	DefaultFulltextMaxFileBytes  int64 = 4 << 20   // 4 MiB
	DefaultFulltextMaxTotalBytes int64 = 200 << 20 // 200 MiB
)

const (
	minFulltextMaxFileBytes  int64 = 65536
	maxFulltextMaxFileBytes  int64 = 268435456
	minFulltextMaxTotalBytes int64 = 1048576
	maxFulltextMaxTotalBytes int64 = 4294967296
)

type Config struct {
	Name         string   `toml:"name"`
	Port         int      `toml:"port"`
	Host         string   `toml:"host"`
	Ignore       []string `toml:"ignore"`
	PreviewWidth string   `toml:"preview_width"`

	FulltextIndex         bool  `toml:"fulltext_index"`
	FulltextMaxFileBytes  int64 `toml:"fulltext_max_file_bytes"`
	FulltextMaxTotalBytes int64 `toml:"fulltext_max_total_bytes"`
}

type Patch struct {
	Name         *string
	Port         *int
	Host         *string
	Ignore       *[]string
	PreviewWidth *string

	FulltextIndex         *bool
	FulltextMaxFileBytes  *int64
	FulltextMaxTotalBytes *int64
}

type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func fieldError(message string) error {
	return &Error{Status: 400, Message: message}
}

var applyMu sync.Mutex

// loadGap runs after a missing config file is observed and before the default
// file is written. applyLocked runs after Apply takes the same lock. Both stay
// nil outside tests.
var loadGap func()
var applyLocked func()

func Apply(root string, patch Patch) (Config, error) {
	applyMu.Lock()
	defer applyMu.Unlock()
	if applyLocked != nil {
		applyLocked()
	}

	if patch.Name == nil && patch.Port == nil && patch.Host == nil && patch.Ignore == nil &&
		patch.PreviewWidth == nil && patch.FulltextIndex == nil &&
		patch.FulltextMaxFileBytes == nil && patch.FulltextMaxTotalBytes == nil {
		return Config{}, fieldError("没有要保存的字段")
	}
	cfg, err := load(root)
	if err != nil {
		return Config{}, &Error{Status: 500, Message: "无法读取配置"}
	}
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return Config{}, fieldError("名称不能为空")
		}
		cfg.Name = name
	}
	if patch.Port != nil {
		if *patch.Port < 0 || *patch.Port > 65535 {
			return Config{}, fieldError("端口须为 0 到 65535 的整数")
		}
		cfg.Port = *patch.Port
	}
	if patch.Host != nil {
		host := strings.TrimSpace(*patch.Host)
		if host == "" {
			return Config{}, fieldError("监听地址不能为空")
		}
		cfg.Host = host
	}
	if patch.Ignore != nil {
		cleaned := make([]string, 0, len(*patch.Ignore))
		for _, line := range *patch.Ignore {
			pattern := strings.TrimSpace(line)
			if pattern == "" {
				continue
			}
			if !doublestar.ValidatePattern(pattern) {
				return Config{}, fieldError(fmt.Sprintf("第 %d 条不是合法的 glob：%s", len(cleaned)+1, pattern))
			}
			cleaned = append(cleaned, pattern)
		}
		cfg.Ignore = cleaned
	}
	if patch.PreviewWidth != nil {
		switch *patch.PreviewWidth {
		case "standard", "wide", "full":
			cfg.PreviewWidth = *patch.PreviewWidth
		default:
			return Config{}, fieldError("预览宽度无效")
		}
	}
	if patch.FulltextIndex != nil {
		cfg.FulltextIndex = *patch.FulltextIndex
	}
	if patch.FulltextMaxFileBytes != nil {
		v := *patch.FulltextMaxFileBytes
		if v < minFulltextMaxFileBytes || v > maxFulltextMaxFileBytes {
			return Config{}, fieldError("单文件索引上限须为 65536 到 268435456 的整数")
		}
		cfg.FulltextMaxFileBytes = v
	}
	if patch.FulltextMaxTotalBytes != nil {
		v := *patch.FulltextMaxTotalBytes
		if v < minFulltextMaxTotalBytes || v > maxFulltextMaxTotalBytes {
			return Config{}, fieldError("索引总量上限须为 1048576 到 4294967296 的整数")
		}
		cfg.FulltextMaxTotalBytes = v
	}
	if err := save(root, cfg); err != nil {
		return Config{}, &Error{Status: 500, Message: "无法写入配置"}
	}
	return cfg, nil
}

func save(root string, cfg Config) error {
	dir := filepath.Join(root, ".mino")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	final := filepath.Join(dir, "config.toml")
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func defaultConfig(root string) Config {
	return Config{
		Name:         filepath.Base(root),
		Port:         0,
		Host:         "127.0.0.1",
		Ignore:       nil,
		PreviewWidth: "wide",

		FulltextIndex:         false,
		FulltextMaxFileBytes:  DefaultFulltextMaxFileBytes,
		FulltextMaxTotalBytes: DefaultFulltextMaxTotalBytes,
	}
}

func Load(root string) (Config, error) {
	applyMu.Lock()
	defer applyMu.Unlock()
	return load(root)
}

func load(root string) (Config, error) {
	dir := filepath.Join(root, ".mino")
	path := filepath.Join(dir, "config.toml")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if loadGap != nil {
			loadGap()
		}
		cfg := defaultConfig(root)
		if err := save(root, cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	} else if err != nil {
		return Config{}, err
	}

	var cfg Config
	meta, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	_ = meta
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	if cfg.Name == "" {
		cfg.Name = filepath.Base(root)
	}
	switch cfg.PreviewWidth {
	case "standard", "wide", "full":
	default:
		cfg.PreviewWidth = "wide"
	}
	if cfg.FulltextMaxFileBytes < minFulltextMaxFileBytes || cfg.FulltextMaxFileBytes > maxFulltextMaxFileBytes {
		cfg.FulltextMaxFileBytes = DefaultFulltextMaxFileBytes
	}
	if cfg.FulltextMaxTotalBytes < minFulltextMaxTotalBytes || cfg.FulltextMaxTotalBytes > maxFulltextMaxTotalBytes {
		cfg.FulltextMaxTotalBytes = DefaultFulltextMaxTotalBytes
	}
	return cfg, nil
}

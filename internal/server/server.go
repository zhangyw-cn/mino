package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/zhangyw-cn/mino/internal/asset"
	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/config"
	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/httpcall"
	"github.com/zhangyw-cn/mino/internal/icon"
	"github.com/zhangyw-cn/mino/internal/prerender"
	"github.com/zhangyw-cn/mino/internal/ui"
)

// loopbackHosts are always accepted regardless of the configured listen host.
var loopbackHosts = []string{"127.0.0.1", "localhost", "[::1]", "::1"}

type Server struct {
	root      string
	cfgName   string
	cat       *catalog.Catalog
	hub       *Hub
	pre       *prerender.Service
	ft        *fulltext.Service
	mdViewer  *template.Template
	iconStore *icon.Store

	mu           sync.RWMutex
	configMu     sync.Mutex
	watchEnabled bool
	allowedHosts map[string]struct{}
	httpClient   *http.Client
}

func New(root string, cfgName string, host string, cat *catalog.Catalog, hub *Hub, pre *prerender.Service) *Server {
	if hub == nil {
		hub = NewHub()
	}
	s := &Server{
		root:       root,
		cfgName:    cfgName,
		cat:        cat,
		hub:        hub,
		pre:        pre,
		mdViewer:   template.Must(template.ParseFS(ui.FS, "viewer_template.html")),
		iconStore:  icon.NewStore(root),
		httpClient: httpcall.UpstreamClient(),
	}
	s.SetConfiguredHost(host)
	return s
}

// SetConfiguredHost allows requests addressed to the configured listen host in
// addition to the loopback names, blocking DNS rebinding from other names.
func (s *Server) SetConfiguredHost(host string) {
	allowed := make(map[string]struct{}, len(loopbackHosts)+1)
	for _, name := range loopbackHosts {
		allowed[name] = struct{}{}
	}
	if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
		allowed[host] = struct{}{}
		allowed[strings.Trim(host, "[]")] = struct{}{}
	}
	s.mu.Lock()
	s.allowedHosts = allowed
	s.mu.Unlock()
}

func (s *Server) hostAllowed(requestHost string) bool {
	hostname := requestHost
	if host, _, err := net.SplitHostPort(requestHost); err == nil {
		hostname = host
	}
	hostname = strings.ToLower(strings.Trim(hostname, "[]"))
	s.mu.RLock()
	_, ok := s.allowedHosts[hostname]
	s.mu.RUnlock()
	return ok
}

func (s *Server) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hostAllowed(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tree", s.treeHandler)
	mux.HandleFunc("GET /api/search", s.searchHandler)
	mux.Handle("GET /api/events", s.hub)
	mux.HandleFunc("GET /api/meta", s.metaHandler)
	mux.HandleFunc("GET /api/fulltext", s.fulltextHandler)
	mux.HandleFunc("GET /api/config", s.getConfig)
	mux.HandleFunc("PATCH /api/config", s.patchConfig)
	mux.HandleFunc("GET /api/icon", s.iconHandler)
	mux.HandleFunc("GET /api/icon/options", s.iconOptionsHandler)
	mux.HandleFunc("GET /api/icon/preview.svg", s.iconPreviewHandler)
	mux.HandleFunc("GET /manifest.webmanifest", s.manifestHandler)
	mux.HandleFunc("GET /icons/{version}/{file}", s.iconAssetHandler)
	mux.HandleFunc("PUT /api/icon/{version}/{file}", s.iconRasterHandler)
	mux.HandleFunc("GET /api/dev/llm/settings", s.getLLMSettings)
	mux.HandleFunc("PUT /api/dev/llm/settings", s.putLLMSettings)
	mux.HandleFunc("POST /api/dev/llm/chat", s.postLLMChat)
	mux.HandleFunc("POST /api/dev/http/fetch", s.postHTTPFetch)
	mux.HandleFunc("GET /api/dev/resource/sdk/http.js", s.httpSDK)
	mux.HandleFunc("GET /api/dev/resource/sdk/llm.js", s.llmSDK)
	mux.HandleFunc("GET /api/raw/", s.rawHandler)
	mux.HandleFunc("GET /api/html/", s.htmlHandler)
	mux.HandleFunc("GET /apps/", s.appsHandler)
	mux.HandleFunc("GET /assets/", s.distAssetHandler)
	mux.HandleFunc("GET /{$}", s.indexHandler)
	return s.checkHost(mux)
}

func (s *Server) SetWatchEnabled(enabled bool) {
	s.mu.Lock()
	s.watchEnabled = enabled
	s.mu.Unlock()
}

// SetFulltext wires the full-text index. Passing nil disables /api/fulltext,
// which then answers as if the feature were turned off.
func (s *Server) SetFulltext(ft *fulltext.Service) {
	s.mu.Lock()
	s.ft = ft
	s.mu.Unlock()
}

func (s *Server) fulltext() *fulltext.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ft
}

// fulltextEnabled reports the live switch state. A wired service that was
// never configured, or was configured off, reports false: /api/meta's
// "fulltext" field mirrors fulltext_index, not the presence of the service.
func (s *Server) fulltextEnabled() bool {
	ft := s.fulltext()
	return ft != nil && ft.Enabled()
}

func (s *Server) treeHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, treeResponse(s.cat.Tree()))
}

func (s *Server) searchHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, struct {
		Results []string `json:"results"`
	}{Results: s.cat.Search(r.URL.Query().Get("q"))})
}

func (s *Server) metaHandler(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	enabled := s.watchEnabled
	s.mu.RUnlock()
	writeJSON(w, struct {
		Name         string `json:"name"`
		WatchEnabled bool   `json:"watchEnabled"`
		Fulltext     bool   `json:"fulltext"`
	}{
		Name:         s.cfgName,
		WatchEnabled: enabled,
		Fulltext:     s.fulltextEnabled(),
	})
}

func (s *Server) fulltextHandler(w http.ResponseWriter, r *http.Request) {
	ft := s.fulltext()
	if ft == nil {
		writeJSON(w, fulltext.Result{Enabled: false, Files: []fulltext.FileResult{}})
		return
	}
	if err := r.Context().Err(); err != nil {
		return
	}
	writeJSON(w, ft.QueryContext(r.Context(), r.URL.Query().Get("q")))
}

type configJSON struct {
	Name         string   `json:"name"`
	Port         int      `json:"port"`
	Host         string   `json:"host"`
	Ignore       []string `json:"ignore"`
	PreviewWidth string   `json:"previewWidth"`

	FulltextIndex         bool  `json:"fulltextIndex"`
	FulltextMaxFileBytes  int64 `json:"fulltextMaxFileBytes"`
	FulltextMaxTotalBytes int64 `json:"fulltextMaxTotalBytes"`

	Icon iconConfigJSON `json:"icon"`
}

type iconConfigJSON struct {
	Mode  string `json:"mode"`
	Color string `json:"color,omitempty"`
	Glyph string `json:"glyph,omitempty"`
	Text  string `json:"text,omitempty"`
}

func configBody(cfg config.Config) configJSON {
	ignore := cfg.Ignore
	if ignore == nil {
		ignore = []string{}
	}
	iconConfig := iconConfigJSON{Mode: icon.ModeAuto}
	if cfg.Icon != nil {
		iconConfig = iconConfigJSON{
			Mode:  icon.ModeCustom,
			Color: cfg.Icon.Color,
			Glyph: cfg.Icon.Glyph,
			Text:  cfg.Icon.Text,
		}
	}
	return configJSON{
		Name:         cfg.Name,
		Port:         cfg.Port,
		Host:         cfg.Host,
		Ignore:       ignore,
		PreviewWidth: cfg.PreviewWidth,

		FulltextIndex:         cfg.FulltextIndex,
		FulltextMaxFileBytes:  cfg.FulltextMaxFileBytes,
		FulltextMaxTotalBytes: cfg.FulltextMaxTotalBytes,

		Icon: iconConfig,
	}
}

func writeConfigError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error string `json:"error"`
	}{Error: message})
}

func (s *Server) getConfig(w http.ResponseWriter, _ *http.Request) {
	cfg, err := config.Load(s.root)
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法读取配置")
		return
	}
	writeJSON(w, configBody(cfg))
}

func (s *Server) patchConfig(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name         *string   `json:"name"`
		Port         *int      `json:"port"`
		Host         *string   `json:"host"`
		Ignore       *[]string `json:"ignore"`
		PreviewWidth *string   `json:"previewWidth"`

		FulltextIndex         *bool  `json:"fulltextIndex"`
		FulltextMaxFileBytes  *int64 `json:"fulltextMaxFileBytes"`
		FulltextMaxTotalBytes *int64 `json:"fulltextMaxTotalBytes"`

		Icon *config.IconPatch `json:"icon"`
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&body); err != nil {
		if errors.Is(err, io.EOF) {
			writeConfigError(w, http.StatusBadRequest, "没有要保存的字段")
			return
		}
		writeConfigError(w, http.StatusBadRequest, "请求无效")
		return
	}
	// Apply and Configure share one lock so two overlapping saves cannot leave
	// the file saying the index is off while the running service has it on.
	s.configMu.Lock()
	defer s.configMu.Unlock()
	cfg, err := config.Apply(s.root, config.Patch{
		Name:         body.Name,
		Port:         body.Port,
		Host:         body.Host,
		Ignore:       body.Ignore,
		PreviewWidth: body.PreviewWidth,

		FulltextIndex:         body.FulltextIndex,
		FulltextMaxFileBytes:  body.FulltextMaxFileBytes,
		FulltextMaxTotalBytes: body.FulltextMaxTotalBytes,

		Icon: body.Icon,
	})
	if err != nil {
		var cerr *config.Error
		if errors.As(err, &cerr) {
			writeConfigError(w, cerr.Status, cerr.Message)
			return
		}
		writeConfigError(w, http.StatusInternalServerError, "无法读取配置")
		return
	}
	if ft := s.fulltext(); ft != nil {
		ft.Configure(fulltext.Settings{
			Enabled:       cfg.FulltextIndex,
			MaxFileBytes:  cfg.FulltextMaxFileBytes,
			MaxTotalBytes: cfg.FulltextMaxTotalBytes,
		})
	}
	writeJSON(w, configBody(cfg))
}

func (s *Server) appsHandler(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.URL.Path, "/apps/")
	rel, err := catalog.NormalizeRel(raw)
	if err != nil || rel == "" {
		http.NotFound(w, r)
		return
	}
	if s.cat.Has(rel) {
		switch {
		case catalog.IsHTML(rel):
			s.serveAppFile(w, r, rel)
		case catalog.IsMarkdown(rel):
			s.serveMarkdownViewer(w, r, rel)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if asset.Allowed(rel, s.cat.Ignored) {
		s.serveAssetFile(w, r, rel)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) statRegularRel(rel string) (os.FileInfo, error) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	file, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	return info, nil
}

func (s *Server) serveAppFile(w http.ResponseWriter, r *http.Request, rel string) {
	s.serveRegularFile(w, r, rel, "")
}

func (s *Server) serveAssetFile(w http.ResponseWriter, r *http.Request, rel string) {
	s.serveRegularFile(w, r, rel, "no-store")
}

func (s *Server) serveRegularFile(w http.ResponseWriter, r *http.Request, rel string, cacheControl string) {
	root, err := os.OpenRoot(s.root)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()

	file, err := root.Open(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if cacheControl != "" {
		w.Header().Set("Cache-Control", cacheControl)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, rel, info.ModTime(), file)
}

func (s *Server) serveMarkdownViewer(w http.ResponseWriter, r *http.Request, rel string) {
	if _, err := s.statRegularRel(rel); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = s.mdViewer.Execute(w, struct{ Path string }{Path: rel})
}

func (s *Server) rawHandler(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.URL.Path, "/api/raw/")
	rel, err := catalog.NormalizeRel(raw)
	if err != nil || rel == "" || !catalog.IsMarkdown(rel) || !s.cat.Has(rel) {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()

	file, err := root.Open(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, file)
}

func (s *Server) htmlHandler(w http.ResponseWriter, r *http.Request) {
	if s.pre == nil {
		http.NotFound(w, r)
		return
	}
	raw := strings.TrimPrefix(r.URL.Path, "/api/html/")
	html, err := s.pre.HTML(raw)
	switch {
	case err == nil:
	case errors.Is(err, prerender.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.Is(err, prerender.ErrRender):
		http.Error(w, "render failed", http.StatusInternalServerError)
		return
	default:
		http.Error(w, "render failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, html)
}

func (s *Server) distAssetHandler(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	cleaned := path.Clean("/" + name)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || strings.Contains(cleaned, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := ui.FS.ReadFile("dist/" + cleaned)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", distContentType(cleaned))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func distContentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	default:
		return "application/octet-stream"
	}
}

func (s *Server) indexHandler(w http.ResponseWriter, r *http.Request) {
	data, err := ui.FS.ReadFile("dist/index.html")
	if err != nil {
		http.Error(w, "embedded UI unavailable", http.StatusInternalServerError)
		return
	}
	if state, stateErr := s.workspaceIconState(); stateErr == nil {
		data = injectIconHead(data, iconHeadLinks(state))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func injectIconHead(page []byte, links string) []byte {
	idx := bytes.Index(page, []byte("</head>"))
	if idx < 0 {
		return page
	}
	injected := make([]byte, 0, len(page)+len(links))
	injected = append(injected, page[:idx]...)
	injected = append(injected, links...)
	injected = append(injected, page[idx:]...)
	return injected
}

type treeNode struct {
	Name     string      `json:"name"`
	Path     string      `json:"path"`
	Type     string      `json:"type"`
	Children []*treeNode `json:"children"`
}

func treeResponse(node *catalog.Node) *treeNode {
	if node == nil {
		return nil
	}
	result := &treeNode{
		Name: node.Name,
		Path: node.Path,
		Type: node.Type,
	}
	for _, child := range node.Children {
		result.Children = append(result.Children, treeResponse(child))
	}
	return result
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

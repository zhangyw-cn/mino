package server

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/zhangyw-cn/mino/internal/config"
	"github.com/zhangyw-cn/mino/internal/icon"
)

// iconState is the current effective workspace icon returned by GET /api/icon.
// The manifest and head-injection handlers reuse the same state.
type iconState struct {
	Version      string    `json:"version"`
	Mode         string    `json:"mode"`
	Color        string    `json:"color"`
	Mark         icon.Mark `json:"mark"`
	Rasters      []string  `json:"rasters"`
	ManifestHref string    `json:"manifestHref"`
}

// workspaceIconState loads the stored icon choice, resolves it with the
// running workspace name, and makes sure the current version's SVGs exist.
func (s *Server) workspaceIconState() (iconState, error) {
	cfg, err := config.Load(s.root)
	if err != nil {
		return iconState{}, err
	}
	recipe := icon.Recipe{Mode: icon.ModeAuto}
	if cfg.Icon != nil {
		recipe = icon.Recipe{
			Mode:  icon.ModeCustom,
			Color: cfg.Icon.Color,
			Glyph: cfg.Icon.Glyph,
			Text:  cfg.Icon.Text,
		}
	}
	id := icon.Resolve(s.root, s.cfgName, recipe)
	if err := s.iconStore.Prepare(id); err != nil {
		return iconState{}, err
	}
	rasters := s.iconStore.Rasters(id.Version)
	if rasters == nil {
		rasters = []string{}
	}
	return iconState{
		Version:      id.Version,
		Mode:         id.Mode,
		Color:        id.Color.ID,
		Mark:         id.Mark,
		Rasters:      rasters,
		ManifestHref: manifestHref(s.cfgName, id.Version, rasters),
	}, nil
}

// manifestHref versions the manifest URL by the running name, the icon
// version, and the sorted raster names, so adding a PNG changes the URL.
func manifestHref(name, version string, rasters []string) string {
	files := append([]string(nil), rasters...)
	sort.Strings(files)
	fields := make([]string, 0, 2+len(files))
	fields = append(fields, name, version)
	fields = append(fields, files...)

	h := sha256.New()
	var size [8]byte
	for _, field := range fields {
		binary.BigEndian.PutUint64(size[:], uint64(len(field)))
		h.Write(size[:])
		h.Write([]byte(field))
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return "/manifest.webmanifest?v=" + hex.EncodeToString(sum[:8])
}

func (s *Server) iconHandler(w http.ResponseWriter, _ *http.Request) {
	state, err := s.workspaceIconState()
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法读取图标")
		return
	}
	writeJSON(w, state)
}

func (s *Server) iconOptionsHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, icon.CatalogData())
}

// iconPreviewRecipe validates unsaved draft parameters with the same rules as
// PATCH /api/config. A missing mode is treated as custom to match the draft
// query shape that omits it.
func iconPreviewRecipe(r *http.Request) (icon.Recipe, error) {
	query := r.URL.Query()
	switch query.Get("mode") {
	case icon.ModeAuto:
		return icon.Recipe{Mode: icon.ModeAuto}, nil
	case "", icon.ModeCustom:
	default:
		return icon.Recipe{}, errors.New("图标模式无效")
	}
	color := query.Get("color")
	if !icon.ValidColor(color) {
		return icon.Recipe{}, errors.New("图标颜色无效")
	}
	glyph := query.Get("glyph")
	text := query.Get("text")
	if (glyph == "") == (text == "") {
		return icon.Recipe{}, errors.New("图标标记须为图形或文字之一")
	}
	if glyph != "" {
		if !icon.ValidGlyph(glyph) {
			return icon.Recipe{}, errors.New("图标图形无效")
		}
	} else if !icon.ValidText(text) {
		return icon.Recipe{}, errors.New("图标文字须为 1–2 个字母或数字")
	}
	return icon.Recipe{Mode: icon.ModeCustom, Color: color, Glyph: glyph, Text: text}, nil
}

func validIconVariant(variant icon.Variant) bool {
	switch variant {
	case icon.VariantTab, icon.VariantApp, icon.VariantMaskable:
		return true
	default:
		return false
	}
}

func (s *Server) iconPreviewHandler(w http.ResponseWriter, r *http.Request) {
	recipe, err := iconPreviewRecipe(r)
	if err != nil {
		writeConfigError(w, http.StatusBadRequest, err.Error())
		return
	}
	variant := icon.Variant(r.URL.Query().Get("variant"))
	if !validIconVariant(variant) {
		writeConfigError(w, http.StatusBadRequest, "图标变体无效")
		return
	}
	id := icon.Resolve(s.root, s.cfgName, recipe)
	svg, err := icon.RenderSVG(id, variant)
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法生成图标预览")
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(svg)
}

const (
	iconAssetCacheControl = "public, max-age=31536000, immutable"
	iconRasterBodyLimit   = 1 << 20
)

var errIconVersionStale = errors.New("icon: version is no longer current")

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type webManifest struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	ShortName string         `json:"short_name"`
	StartURL  string         `json:"start_url"`
	Scope     string         `json:"scope"`
	Display   string         `json:"display"`
	Icons     []manifestIcon `json:"icons"`
}

func manifestFor(name string, state iconState) webManifest {
	icons := []manifestIcon{
		{Src: "/icons/" + state.Version + "/app.svg", Sizes: "any", Type: "image/svg+xml", Purpose: "any"},
		{Src: "/icons/" + state.Version + "/maskable.svg", Sizes: "any", Type: "image/svg+xml", Purpose: "maskable"},
	}
	present := make(map[string]struct{}, len(state.Rasters))
	for _, raster := range state.Rasters {
		present[raster] = struct{}{}
	}
	for _, spec := range icon.RasterSpecs() {
		if _, ok := present[spec.File]; !ok {
			continue
		}
		// Only the install sizes belong in the manifest; tab-32 and app-180
		// are page-only icons.
		if spec.Size != 192 && spec.Size != 512 {
			continue
		}
		purpose := ""
		switch spec.Variant {
		case icon.VariantApp:
			purpose = "any"
		case icon.VariantMaskable:
			purpose = "maskable"
		default:
			continue
		}
		icons = append(icons, manifestIcon{
			Src:     "/icons/" + state.Version + "/" + spec.File,
			Sizes:   strconv.Itoa(spec.Size) + "x" + strconv.Itoa(spec.Size),
			Type:    "image/png",
			Purpose: purpose,
		})
	}
	return webManifest{
		ID:        "/",
		Name:      name,
		ShortName: name,
		StartURL:  "/",
		Scope:     "/",
		Display:   "standalone",
		Icons:     icons,
	}
}

func (s *Server) manifestHandler(w http.ResponseWriter, _ *http.Request) {
	state, err := s.workspaceIconState()
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法读取图标")
		return
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(manifestFor(s.cfgName, state))
}

func iconAssetContentType(file string) string {
	if strings.HasSuffix(file, ".svg") {
		return "image/svg+xml"
	}
	return "image/png"
}

func iconAssetNotFound(w http.ResponseWriter, r *http.Request) {
	// A missing icon must not be cached: the browser retries after it uploads
	// the PNG and the manifest URL changes.
	w.Header().Set("Cache-Control", "no-store")
	http.NotFound(w, r)
}

func (s *Server) iconAssetHandler(w http.ResponseWriter, r *http.Request) {
	version := r.PathValue("version")
	file := r.PathValue("file")
	data, err := s.iconStore.Read(version, file)
	if err != nil {
		if !icon.ValidVersion(version) {
			iconAssetNotFound(w, r)
			return
		}
		// The current version's SVGs are generated on demand. Old versions are
		// never prepared here, but their already-written files stay readable.
		state, stateErr := s.workspaceIconState()
		if stateErr != nil || state.Version != version {
			iconAssetNotFound(w, r)
			return
		}
		data, err = s.iconStore.Read(version, file)
		if err != nil {
			iconAssetNotFound(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", iconAssetContentType(file))
	w.Header().Set("Cache-Control", iconAssetCacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func allowedRasterFile(file string) bool {
	for _, spec := range icon.RasterSpecs() {
		if spec.File == file {
			return true
		}
	}
	return false
}

func (s *Server) iconRasterHandler(w http.ResponseWriter, r *http.Request) {
	version := r.PathValue("version")
	file := r.PathValue("file")
	if !icon.ValidVersion(version) {
		http.NotFound(w, r)
		return
	}
	// Gate on the current version before Store.WriteRaster: the store accepts
	// any valid version and would create a directory for a stale one.
	state, err := s.workspaceIconState()
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法读取图标")
		return
	}
	if state.Version != version {
		writeConfigError(w, http.StatusConflict, "图标版本已过期")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, iconRasterBodyLimit)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeConfigError(w, http.StatusRequestEntityTooLarge, "图标文件过大")
			return
		}
		writeConfigError(w, http.StatusBadRequest, "无法读取请求")
		return
	}
	if !allowedRasterFile(file) {
		http.NotFound(w, r)
		return
	}
	if err := icon.ValidateRaster(file, data); err != nil {
		writeConfigError(w, http.StatusBadRequest, "PNG 图标无效")
		return
	}
	err = s.writeIconRaster(version, file, data)
	if errors.Is(err, errIconVersionStale) {
		writeConfigError(w, http.StatusConflict, "图标版本已过期")
		return
	}
	if err != nil {
		writeConfigError(w, http.StatusInternalServerError, "无法保存图标")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeIconRaster re-checks the current version under the config lock so a
// concurrent icon save cannot make this upload land in a now-stale version.
func (s *Server) writeIconRaster(version, file string, data []byte) error {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	state, err := s.workspaceIconState()
	if err != nil {
		return err
	}
	if state.Version != version {
		return errIconVersionStale
	}
	return s.iconStore.WriteRaster(version, file, data)
}

// iconHeadLinks returns the icon links injected into the first </head> of the
// served index. The PNG links appear only for files that exist.
func iconHeadLinks(state iconState) string {
	href := func(file string) string {
		return html.EscapeString("/icons/" + state.Version + "/" + file)
	}
	var b strings.Builder
	b.WriteString(`<link rel="icon" type="image/svg+xml" href="` + href("tab.svg") + `" data-mino-icon>`)
	if hasRaster(state.Rasters, "tab-32.png") {
		b.WriteString(`<link rel="icon" type="image/png" sizes="32x32" href="` + href("tab-32.png") + `" data-mino-icon>`)
	}
	if hasRaster(state.Rasters, "app-180.png") {
		b.WriteString(`<link rel="apple-touch-icon" sizes="180x180" href="` + href("app-180.png") + `" data-mino-icon>`)
	}
	b.WriteString(`<link rel="manifest" href="` + html.EscapeString(state.ManifestHref) + `" data-mino-icon>`)
	return b.String()
}

func hasRaster(rasters []string, file string) bool {
	for _, raster := range rasters {
		if raster == file {
			return true
		}
	}
	return false
}

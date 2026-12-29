package server

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"sort"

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

package icon

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"path/filepath"
	"unicode"
)

const (
	ModeAuto       = "auto"
	ModeCustom     = "custom"
	MarkGlyph      = "glyph"
	MarkText       = "text"
	LayoutRevision = "icon-v1"
)

// Recipe is the stored icon choice. An empty, invalid, or non-custom recipe
// resolves to the automatic identity.
type Recipe struct {
	Mode  string
	Color string
	Glyph string
	Text  string
}

// Mark is either a built-in glyph id or one or two letters or numbers.
type Mark struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Identity is a resolved workspace icon. The unexported fields retain the
// automatic identity's root and running name so versionFor can rebuild its
// content version for a different layout revision.
type Identity struct {
	Version string
	Mode    string
	Color   Color
	Mark    Mark

	autoRoot string
	autoName string
}

// ValidText reports whether text is one or two Unicode letters or numbers,
// without normalization, whitespace, combining marks, or other symbols.
func ValidText(text string) bool {
	count := 0
	for _, r := range text {
		if count == 2 || (!unicode.IsLetter(r) && !unicode.IsNumber(r)) {
			return false
		}
		count++
	}
	return count > 0
}

// Resolve turns a recipe into the identity actually used. Custom recipes that
// are incomplete or contain an unknown color, glyph, or text fall back to the
// automatic identity for root and runningName.
func Resolve(root, runningName string, recipe Recipe) Identity {
	if recipe.Mode == ModeCustom && validCustomRecipe(recipe) {
		color := colorByID(recipe.Color)
		mark := Mark{Kind: MarkText, Value: recipe.Text}
		if recipe.Glyph != "" {
			mark = Mark{Kind: MarkGlyph, Value: recipe.Glyph}
		}
		id := Identity{Mode: ModeCustom, Color: color, Mark: mark}
		id.Version = versionFor(id, LayoutRevision)
		return id
	}
	return resolveAuto(root, runningName)
}

func validCustomRecipe(recipe Recipe) bool {
	if !ValidColor(recipe.Color) {
		return false
	}
	if recipe.Glyph != "" && recipe.Text != "" {
		return false
	}
	if recipe.Glyph != "" {
		return ValidGlyph(recipe.Glyph)
	}
	return recipe.Text != "" && ValidText(recipe.Text)
}

func colorByID(id string) Color {
	for _, c := range catalogColors {
		if c.ID == id {
			return c
		}
	}
	return Color{}
}

func resolveAuto(root, runningName string) Identity {
	canonical := canonicalRoot(root)
	colorSeed := hashFields(canonical, runningName)
	color := catalogColors[binary.BigEndian.Uint64(colorSeed[:8])%uint64(len(catalogColors))]
	nameSeed := hashFields(runningName)
	id := Identity{
		Mode:     ModeAuto,
		Color:    color,
		Mark:     autoMark(runningName, nameSeed),
		autoRoot: canonical,
		autoName: runningName,
	}
	id.Version = versionFor(id, LayoutRevision)
	return id
}

func autoMark(runningName string, nameSeed [sha256.Size]byte) Mark {
	runes := make([]rune, 0, 2)
	for _, r := range runningName {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			continue
		}
		runes = append(runes, unicode.ToUpper(r))
		if len(runes) == 2 {
			break
		}
	}
	if len(runes) > 0 {
		return Mark{Kind: MarkText, Value: string(runes)}
	}
	glyph := catalogGlyphs[binary.BigEndian.Uint64(nameSeed[:8])%uint64(len(catalogGlyphs))]
	return Mark{Kind: MarkGlyph, Value: glyph.ID}
}

func canonicalRoot(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = filepath.Clean(root)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// versionFor computes the content-addressed icon version for revision. It is
// separate from Resolve so a layout revision change can be shown to change the
// version of the same resolved identity.
func versionFor(id Identity, revision string) string {
	fields := []string{
		revision,
		id.Mode,
		id.Color.ID,
		id.Color.Value,
		id.Mark.Kind,
		id.Mark.Value,
	}
	if id.Mode == ModeAuto {
		fields = append(fields, id.autoRoot, id.autoName)
	}
	sum := hashFields(fields...)
	return hex.EncodeToString(sum[:8])
}

func hashFields(fields ...string) [sha256.Size]byte {
	h := sha256.New()
	var size [8]byte
	for _, field := range fields {
		binary.BigEndian.PutUint64(size[:], uint64(len(field)))
		h.Write(size[:])
		h.Write([]byte(field))
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

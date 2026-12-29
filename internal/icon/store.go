package icon

import (
	"bytes"
	"fmt"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
)

// RasterSpec describes one browser-generated PNG for an icon version.
type RasterSpec struct {
	File    string
	Variant Variant
	Size    int
}

var rasterSpecs = [...]RasterSpec{
	{File: "tab-32.png", Variant: VariantTab, Size: 32},
	{File: "app-180.png", Variant: VariantApp, Size: 180},
	{File: "app-192.png", Variant: VariantApp, Size: 192},
	{File: "app-512.png", Variant: VariantApp, Size: 512},
	{File: "maskable-192.png", Variant: VariantMaskable, Size: 192},
	{File: "maskable-512.png", Variant: VariantMaskable, Size: 512},
}

var svgVariants = [...]Variant{VariantTab, VariantApp, VariantMaskable}

// RasterSpecs returns the fixed PNG table in manifest order.
func RasterSpecs() []RasterSpec {
	return append([]RasterSpec(nil), rasterSpecs[:]...)
}

// ValidateRaster reports whether file is an approved PNG name and data is a
// PNG with the required square dimensions.
func ValidateRaster(file string, data []byte) error {
	spec, ok := findRasterSpec(file)
	if !ok {
		return fmt.Errorf("icon: unknown raster %q", file)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("icon: raster %s: %w", file, err)
	}
	if cfg.Width != spec.Size || cfg.Height != spec.Size {
		return fmt.Errorf("icon: raster %s is %dx%d, want %dx%d", file, cfg.Width, cfg.Height, spec.Size, spec.Size)
	}
	return nil
}

func findRasterSpec(file string) (RasterSpec, bool) {
	for _, spec := range rasterSpecs {
		if spec.File == file {
			return spec, true
		}
	}
	return RasterSpec{}, false
}

func allowedAsset(file string) bool {
	for _, variant := range svgVariants {
		if file == svgFileFor(variant) {
			return true
		}
	}
	_, ok := findRasterSpec(file)
	return ok
}

// Store keeps versioned icon assets under <root>/.mino/icon/<version>/.
type Store struct {
	root string
}

// NewStore returns a Store rooted at a workspace directory.
func NewStore(root string) *Store {
	return &Store{root: root}
}

const iconRootDir = ".mino/icon"

func (s *Store) versionDir(version string) string {
	return filepath.Join(s.root, ".mino", "icon", version)
}

// Prepare atomically writes the three SVG variants for id and keeps existing
// PNGs and older version directories.
func (s *Store) Prepare(id Identity) error {
	if !ValidVersion(id.Version) {
		return fmt.Errorf("icon: invalid version %q", id.Version)
	}
	rendered := make(map[Variant][]byte, len(svgVariants))
	for _, variant := range svgVariants {
		body, err := RenderSVG(id, variant)
		if err != nil {
			return err
		}
		rendered[variant] = body
	}
	dir := s.versionDir(id.Version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, variant := range svgVariants {
		if err := writeFileAtomic(filepath.Join(dir, svgFileFor(variant)), rendered[variant]); err != nil {
			return err
		}
	}
	return nil
}

// Read returns one stored asset. It accepts only a valid version and the fixed
// SVG and PNG file names, and keeps access inside the workspace root.
func (s *Store) Read(version, file string) ([]byte, error) {
	if !ValidVersion(version) {
		return nil, fmt.Errorf("icon: invalid version %q", version)
	}
	if !allowedAsset(file) {
		return nil, fmt.Errorf("icon: unknown icon file %q", file)
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(path.Join(iconRootDir, version, file))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("icon: %s is not a regular file", file)
	}
	return io.ReadAll(f)
}

// Rasters reports the PNG files that exist for version in RasterSpecs order.
// It returns an empty slice when there are none or the version is invalid.
func (s *Store) Rasters(version string) []string {
	present := []string{}
	if !ValidVersion(version) {
		return present
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return present
	}
	defer root.Close()
	for _, spec := range rasterSpecs {
		f, err := root.Open(path.Join(iconRootDir, version, spec.File))
		if err != nil {
			continue
		}
		info, err := f.Stat()
		_ = f.Close()
		if err == nil && info.Mode().IsRegular() {
			present = append(present, spec.File)
		}
	}
	return present
}

// WriteRaster validates data against the fixed PNG table and atomically
// replaces the file for version.
func (s *Store) WriteRaster(version, file string, data []byte) error {
	if !ValidVersion(version) {
		return fmt.Errorf("icon: invalid version %q", version)
	}
	if err := ValidateRaster(file, data); err != nil {
		return err
	}
	dir := s.versionDir(version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, file), data)
}

func writeFileAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".icon-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, name); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

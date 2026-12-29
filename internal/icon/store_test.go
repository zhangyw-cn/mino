package icon_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/zhangyw-cn/mino/internal/icon"
)

func TestStorePreparesSVGsAndKeepsVersions(t *testing.T) {
	root := t.TempDir()
	first := testIdentity(icon.Mark{Kind: "glyph", Value: "terminal-window"})
	store := icon.NewStore(root)
	if err := store.Prepare(first); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"tab.svg", "app.svg", "maskable.svg"} {
		if _, err := store.Read(first.Version, file); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	if got := store.Rasters(first.Version); len(got) != 0 {
		t.Fatalf("rasters = %v", got)
	}

	data := pngAt(t, 192, 192)
	if err := store.WriteRaster(first.Version, "app-192.png", data); err != nil {
		t.Fatal(err)
	}
	if got := store.Rasters(first.Version); !reflect.DeepEqual(got, []string{"app-192.png"}) {
		t.Fatalf("rasters = %v", got)
	}

	second := testIdentityWithVersion(first, "fedcba9876543210")
	if err := store.Prepare(second); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Read(first.Version, "app.svg"); err != nil || len(got) == 0 {
		t.Fatalf("old version lost: %v", err)
	}
}

func TestStoreRejectsTraversalAndInvalidRasters(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	version := testIdentity(icon.Mark{Kind: "glyph", Value: "terminal-window"}).Version
	if _, err := store.Read("../x", "app.svg"); err == nil {
		t.Fatal("traversal must fail")
	}
	if _, err := store.Read(version, "../x.svg"); err == nil {
		t.Fatal("traversal must fail")
	}
	if err := store.WriteRaster(version, "app-192.png", []byte("nope")); err == nil {
		t.Fatal("bad png accepted")
	}
	if err := icon.ValidateRaster("app-192.png", pngAt(t, 192, 192)); err != nil {
		t.Fatal(err)
	}
	if err := icon.ValidateRaster("app-192.png", pngAt(t, 512, 512)); err == nil {
		t.Fatal("wrong size accepted")
	}
	if err := icon.ValidateRaster("maskable-512.png", pngAt(t, 512, 512)); err != nil {
		t.Fatal(err)
	}
	if err := icon.ValidateRaster("other.png", pngAt(t, 192, 192)); err == nil {
		t.Fatal("unknown file accepted")
	}
}

func TestStoreRejectsInvalidVersionsAndUnknownFiles(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	id := testIdentity(icon.Mark{Kind: icon.MarkGlyph, Value: "terminal-window"})
	for _, version := range []string{"", "../x", "0123456789ABCDEF", "0123456789abcde", "0123456789abcdef0", "0123456789abcdeg"} {
		if err := store.Prepare(testIdentityWithVersion(id, version)); err == nil {
			t.Fatalf("Prepare(%q) accepted", version)
		}
		if _, err := store.Read(version, "app.svg"); err == nil {
			t.Fatalf("Read(%q) accepted", version)
		}
		if got := store.Rasters(version); got == nil || len(got) != 0 {
			t.Fatalf("Rasters(%q) = %#v, want empty non-nil", version, got)
		}
		if err := store.WriteRaster(version, "app-192.png", pngAt(t, 192, 192)); err == nil {
			t.Fatalf("WriteRaster(%q) accepted", version)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon")); !os.IsNotExist(err) {
		t.Fatalf("invalid operations created the icon directory: %v", err)
	}
	if err := store.Prepare(id); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"", "other.svg", "tab-33.png", "app-192.png/../x", "../tab.svg", "app-192.jpg"} {
		if _, err := store.Read(id.Version, file); err == nil {
			t.Fatalf("Read(%q) accepted", file)
		}
	}
	if got := store.Rasters(id.Version); !reflect.DeepEqual(got, []string{}) {
		t.Fatalf("Rasters on a fresh version = %#v, want empty non-nil", got)
	}
}

func TestStoreRastersReturnExistingFilesInSpecOrder(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	id := testIdentity(icon.Mark{Kind: icon.MarkGlyph, Value: "terminal-window"})
	if err := store.Prepare(id); err != nil {
		t.Fatal(err)
	}
	sizes := make(map[string]int)
	for _, spec := range icon.RasterSpecs() {
		sizes[spec.File] = spec.Size
	}
	for _, name := range []string{"maskable-512.png", "app-192.png", "tab-32.png"} {
		if err := store.WriteRaster(id.Version, name, pngAt(t, sizes[name], sizes[name])); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"tab-32.png", "app-192.png", "maskable-512.png"}
	if got := store.Rasters(id.Version); !reflect.DeepEqual(got, want) {
		t.Fatalf("rasters = %v, want %v", got, want)
	}
	dir := filepath.Join(root, ".mino", "icon", id.Version)
	if err := os.WriteFile(filepath.Join(dir, "other.png"), pngAt(t, 192, 192), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := store.Rasters(id.Version); !reflect.DeepEqual(got, want) {
		t.Fatalf("stray file counted: %v", got)
	}
}

func TestStoreWriteRasterValidatesBeforeReplacing(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	id := testIdentity(icon.Mark{Kind: icon.MarkGlyph, Value: "terminal-window"})
	if err := store.Prepare(id); err != nil {
		t.Fatal(err)
	}
	good := pngAt(t, 192, 192)
	if err := store.WriteRaster(id.Version, "app-192.png", good); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{[]byte("not a png"), pngAt(t, 512, 512)} {
		if err := store.WriteRaster(id.Version, "app-192.png", data); err == nil {
			t.Fatal("invalid raster replaced the existing file")
		}
		got, err := store.Read(id.Version, "app-192.png")
		if err != nil || !bytes.Equal(got, good) {
			t.Fatalf("existing raster changed: %v", err)
		}
	}
}

func TestStorePrepareWritesRenderedSVGsWithoutTempFiles(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	id := testIdentity(icon.Mark{Kind: icon.MarkGlyph, Value: "terminal-window"})
	if err := store.Prepare(id); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		variant icon.Variant
		file    string
	}{
		{icon.VariantTab, "tab.svg"},
		{icon.VariantApp, "app.svg"},
		{icon.VariantMaskable, "maskable.svg"},
	} {
		want := mustRender(t, id, tc.variant)
		got, err := store.Read(id.Version, tc.file)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s differs from RenderSVG", tc.file)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, ".mino", "icon", id.Version))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	if want := []string{"app.svg", "maskable.svg", "tab.svg"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("files = %v, want %v", names, want)
	}
}

func TestStorePrepareRejectsUnrenderableIdentity(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	id := testIdentity(icon.Mark{Kind: icon.MarkGlyph, Value: "not-a-glyph"})
	if err := store.Prepare(id); err == nil {
		t.Fatal("unknown glyph accepted")
	}
	if _, err := os.Stat(filepath.Join(root, ".mino", "icon", id.Version)); !os.IsNotExist(err) {
		t.Fatalf("failed Prepare created a version directory: %v", err)
	}
}

func TestStoreRasterSpecsAreTheApprovedTable(t *testing.T) {
	want := []icon.RasterSpec{
		{File: "tab-32.png", Variant: icon.VariantTab, Size: 32},
		{File: "app-180.png", Variant: icon.VariantApp, Size: 180},
		{File: "app-192.png", Variant: icon.VariantApp, Size: 192},
		{File: "app-512.png", Variant: icon.VariantApp, Size: 512},
		{File: "maskable-192.png", Variant: icon.VariantMaskable, Size: 192},
		{File: "maskable-512.png", Variant: icon.VariantMaskable, Size: 512},
	}
	got := icon.RasterSpecs()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("specs = %+v, want %+v", got, want)
	}
	got[0].File = "mutated.png"
	if icon.RasterSpecs()[0].File != "tab-32.png" {
		t.Fatal("RasterSpecs must return a copy")
	}
}

func pngAt(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

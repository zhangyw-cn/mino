# Mino 工作区图标 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 每个 Mino 工作区在浏览器标签页和安装后的桌面/PWA 入口显示自己的图标；图标由 12 个底色、36 个内置图形或 1–2 个字母/数字组成，默认可直接用，设置里可改。

**Architecture:** Go 服务端根据「底色 + 标记」生成 `tab` / `app` / `maskable` 三个 SVG，按内容版本保存；浏览器显示 SVG、补生成 32/180/192/512 PNG 并上传，服务端生成 manifest 和页面 `<head>`。设置页复用工作区表单的保存，只允许在这套受限组件里组合。

**Tech Stack:** Go 1.24、`encoding/xml`、`image/png`；React 19、TypeScript、Vitest 3、jsdom 26；内置图标路径来自 Phosphor Icons 2.1.1 Fill（MIT）。

**Spec:** `docs/superpowers/specs/2026-12-29-workspace-icons-design.md`

## Global Constraints

- 图标只属于工作区，只管 Mino 自己的标签页和安装入口；不碰预览文件。只允许 spec 里的 12 色、36 个图形、1–2 个 Unicode 字母/数字。不加上传、自由绘图、任意颜色、装饰层。
- 每个 SVG 只有一块底色和一个居中标记；`tab` 是圆角方形，`app` 满铺方形，`maskable` 满铺并把标记放进 64 画布中央 36×36（W3C 安全圆的保守正方形）。标记颜色自动取 `#FFFFFF` / `#111827` 中对比度更高者。
- 标记文字由浏览器的系统字体渲染；服务端不引入字体或 SVG 栅格化库。文字只能含 `unicode.IsLetter` / `unicode.IsNumber`，1–2 个 Unicode 标量（组合符不算字母或数字）。
- 图标 URL 用内容版本：16 位小写十六进制，纳入 `icon-v1` 布局版本、模式、解析后的底色、标记；默认模式还纳入根目录绝对路径和**当前运行名称**。目录为 `.mino/icon/<version>/`，旧版本不清理。
- 资源文件固定为 `tab.svg`、`app.svg`、`maskable.svg`、`tab-32.png`、`app-180.png`、`app-192.png`、`app-512.png`、`maskable-192.png`、`maskable-512.png`。PNG 每张上限 1 MiB，PNG 尺寸由服务端用 `png.DecodeConfig` 校验。
- 图标配置保存后立即生效。名称仍是下次启动生效；默认图标使用运行中的名称，所以名称和默认图标在重启后一起变化。自定义图标不因名称变化。
- manifest：`id`、`start_url`、`scope` 为 `/`，`display` 为 `standalone`，名称用运行中的名称；SVG 图标始终列出，192/512 PNG 只在对应文件存在时列入。不注册 service worker，不支持离线。
- 已有端口策略不改；安装入口跨重启仍需固定端口，用文档说明。
- 不在 `.tsx`、`.css`、非测试 TS 中写颜色字面量，不给元素设置 `data-theme`。服务端色值通过 `/api/icon/options` 下发；新界面只用现有 token。
- 界面文案为简体中文。以下可访问名称和各处的提示文案是测试契约，按原文使用。
- 所有 Go 包改动后运行对应 `go test`；所有 Web 改动后运行 `cd web && npm test -- <文件>`。最终必须运行 `cd web && npm run build`，因为 `internal/ui/dist` 是提交进仓库的构建产物。新文件名和 API 字段要与此计划一致。

## Review Focus

1. **文字里的 XML 特殊字符**：`<`、`&` 等不能让服务端拼出非法或越权 SVG。Task 2 测 `RenderSVG` 转义，Task 4 测预览接口拒绝非法文字。
2. **浏览器安装所需的 PNG**：首次打开、图标变更、文件名缺失和上传完成后的 manifest 都不能引用不存在的 192/512 文件。Task 5 测服务端按存在与否列出，Task 6 测上传后刷新清单，Task 9 验证安装。
3. **图标版本在生成中被替换**：旧版本上传必须被拒，旧安装入口仍能读旧文件；客户端不能把旧版本的图片写进新版本，也不能循环重试。Task 5 测 409 与旧资源，Task 6/7 测客户端处理。
4. **maskable 安全区**：图形或两字符文字不能被圆角裁掉。Task 2 用标记视口的 36×36 尺寸和 SVG 解析固定它。
5. **名称保存但未重启**：标签页标题和默认图标必须继续用运行中的名称。Task 4 的 HTTP 测试固定它，Task 8 的说明文案提醒用户。

## File Structure

- `internal/icon/catalog.go`：12 色色板、36 个 Phosphor Fill 图形的 id/中文名/path、`CatalogData`、校验、`ValidVersion`。
- `internal/icon/identity.go`：`Recipe`、`Identity`、默认推导和版本；不导入 `config`。
- `internal/icon/render.go`：三个变体的 SVG。
- `internal/icon/store.go`：版本目录、SVG 准备、光栅文件读写和 PNG 校验。
- `internal/config/config.go`：新增 `Icon` / `Patch.Icon`，导入 `internal/icon` 做校验（无循环）。
- `internal/server/icon.go`：当前图标状态、`/api/icon*`、manifest、`/icons`、上传和 `<head>` 标签。
- `web/src/lib/api.ts`：图标类型、`fetchIconState`、`fetchIconCatalog`，配置响应里的 `icon`。
- `web/src/features/icons/icon-draft.ts`：图标草稿和纯函数（校验、随机、预览 URL、转 PATCH 数据）。
- `web/src/features/icons/icon-head.ts`：运行时重建 `<link>`。
- `web/src/features/icons/icon-raster.ts`：找出缺少的 PNG，取 SVG、canvas 转 PNG、上传。
- `web/src/features/icons/useWorkspaceIcon.ts`：取图标/选项、更新 `<head>`、补 PNG、保存后刷新。
- `web/src/features/icons/IconSettings.tsx`：设置 → 工作区 → 图标。
- `web/src/features/settings/SettingsSession.tsx`、`SettingsDetail.tsx`：草稿、保存请求和设置组接入。
- `web/src/app/WorkbenchApp.tsx`：使用图标 hook，保存带图标时刷新。
- `web/vite.config.ts`：开发服务器代理 `/icons` 与 `/manifest.webmanifest`。
- `THIRD_PARTY_NOTICES.md`：Phosphor 的 MIT 许可。
- `README.md`、`docs/config.md`：安装入口、固定端口、图标配置。

---

### Task 1: 图标目录与默认身份

**Files:**
- Create: `internal/icon/catalog.go`
- Create: `internal/icon/identity.go`
- Test: `internal/icon/catalog_test.go`
- Test: `internal/icon/identity_test.go`
- Test: `internal/icon/identity_internal_test.go`
- Create: `THIRD_PARTY_NOTICES.md`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `icon.Color{ID, Label, Value string}`、`icon.Glyph{ID, Label, Path string}`、`icon.Catalog{Colors []Color, Glyphs []Glyph}`
  - `icon.CatalogData() Catalog`、`icon.ValidColor(string) bool`、`icon.ValidGlyph(string) bool`、`icon.ValidText(string) bool`、`icon.ValidVersion(string) bool`
  - `icon.Recipe{Mode, Color, Glyph, Text string}`；`icon.Identity{Version, Mode string; Color Color; Mark Mark}`
  - `icon.Mark{Kind, Value string}`；常量 `ModeAuto = "auto"`、`ModeCustom = "custom"`、`MarkGlyph = "glyph"`、`MarkText = "text"`
  - `icon.Resolve(root, runningName string, recipe Recipe) Identity`、`icon.InkFor(background string) string`
  - `icon.LayoutRevision = "icon-v1"`；内部 `versionFor(..., revision string) string`

- [ ] **Step 1: Write the failing tests**

`internal/icon/catalog_test.go`:

```go
func TestCatalogMatchesSpec(t *testing.T) {
	cat := icon.CatalogData()
	if len(cat.Colors) != 12 || len(cat.Glyphs) != 36 {
		t.Fatalf("colors=%d glyphs=%d", len(cat.Colors), len(cat.Glyphs))
	}
	seenColors, seenGlyphs := map[string]bool{}, map[string]bool{}
	for _, c := range cat.Colors {
		if c.ID == "" || c.Label == "" || !strings.HasPrefix(c.Value, "#") || seenColors[c.ID] {
			t.Fatalf("bad color %+v", c)
		}
		seenColors[c.ID] = true
		if got := contrast(c.Value, icon.InkFor(c.Value)); got < 7 {
			t.Fatalf("%s contrast %.2f", c.ID, got)
		}
	}
	for _, g := range cat.Glyphs {
		if g.ID == "" || g.Label == "" || !strings.HasPrefix(g.Path, "M") || seenGlyphs[g.ID] {
			t.Fatalf("bad glyph %+v", g)
		}
		seenGlyphs[g.ID] = true
	}
}

func TestValidTextOnlyAllowsOneOrTwoLettersOrNumbers(t *testing.T) {
	for _, tc := range []struct{ text string; want bool }{
		{"M", true}, {"人员", true}, {"A1", true},
		{"", false}, {"M ", false}, {"A+B", false}, {"A<", false}, {"🙂", false},
		{"e\u0301", false}, {"ABC", false},
	} {
		if got := icon.ValidText(tc.text); got != tc.want {
			t.Fatalf("ValidText(%q)=%v, want %v", tc.text, got, tc.want)
		}
	}
}
```

`contrast` 是测试文件里的 WCAG 相对亮度函数；`InkFor` 的两种候选色固定为 `#FFFFFF`、`#111827`。

`internal/icon/identity_test.go`:

```go
func TestAutoIdentityUsesUpToTwoInitials(t *testing.T) {
	root := t.TempDir()
	got := icon.Resolve(root, "my apps", icon.Recipe{Mode: "auto"})
	if got.Mode != "auto" || got.Mark != (icon.Mark{Kind: "text", Value: "MY"}) {
		t.Fatalf("got %+v", got)
	}
	if got := icon.Resolve(root, "我的项目", icon.Recipe{Mode: "auto"}); got.Mark.Value != "我的" {
		t.Fatalf("cjk mark = %q", got.Mark.Value)
	}
	if got := icon.Resolve(root, "🙂", icon.Recipe{Mode: "auto"}); got.Mark.Kind != "glyph" {
		t.Fatalf("fallback mark = %+v", got.Mark)
	}
}

func TestVersionsAreStableAndNameChangesAreVersioned(t *testing.T) {
	root := t.TempDir()
	auto := icon.Resolve(root, "demo", icon.Recipe{Mode: "auto"})
	if auto != icon.Resolve(root, "demo", icon.Recipe{Mode: "auto"}) {
		t.Fatal("auto identity must be stable")
	}
	if other := icon.Resolve(root, "other", icon.Recipe{Mode: "auto"}); other.Version == auto.Version {
		t.Fatal("name must affect auto version")
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(auto.Version) {
		t.Fatalf("version = %q", auto.Version)
	}
	custom := icon.Resolve(root, "demo", icon.Recipe{Mode: "custom", Color: "indigo", Glyph: "terminal-window"})
	if custom.Version == auto.Version || custom.Mode != "custom" {
		t.Fatalf("custom = %+v", custom)
	}
	bad := icon.Resolve(root, "demo", icon.Recipe{Mode: "custom", Color: "nope", Glyph: "terminal-window"})
	if bad.Mode != "auto" || bad.Version != auto.Version {
		t.Fatalf("invalid custom must fall back to auto: %+v", bad)
	}
}
```

`internal/icon/identity_internal_test.go`（`package icon`）断言 `versionFor` 在布局版本变化时改变版本；`versionFor` 接受同一个已解析身份和 revision。

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/icon -run 'TestCatalogMatchesSpec|TestValidText|TestAutoIdentity|TestVersions'`
Expected: FAIL，包或函数不存在。

- [ ] **Step 3: Write minimal implementation**

- `catalog.go`：按 spec 的 12 色色板和 36 个 Phosphor 图形 id 填表。用 `npm pack @phosphor-icons/core@2.1.1` 取出所选 `assets/fill/<id>-fill.svg`，把 path 的 `d` 原样放进 Go 字符串；保留 256×256 的路径坐标。`Label` 用简短中文名，36 个都不为空。`CatalogData` 返回切片拷贝。`ValidVersion` 接受 `^[0-9a-f]{16}$`。
- 在根目录增加 `THIRD_PARTY_NOTICES.md`，写入上游包 `license` 的完整 MIT 文本与 `Copyright (c) 2023 Phosphor Icons`。不把 npm 包作为运行依赖。
- `identity.go`：`ValidText` 在未做正规化前，用 rune 数 1–2 且每个 rune 满足 `unicode.IsLetter` 或 `unicode.IsNumber`。`Resolve` 先检查 recipe；无模式或自定义不合法时使用 `ModeAuto`。默认模式从 `root` 的绝对路径、运行名称和布局版本算 SHA-256；前 8 字节选底色，后续字节在名称无字母/数字时选图形。初始标记取名称中前两个字母/数字，用 `unicode.ToUpper` 处理有大小写的字母。版本串把布局版本、解析后的模式/底色/标记、以及默认模式的路径和名称串起来，取 SHA-256 前 8 字节的 16 位小写十六进制。`InkFor` 对 `#FFFFFF` / `#111827` 选 WCAG 对比度更高者。
- `versionFor` 单独接收 revision 参数，供内部测试证明布局版本进入哈希。

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/icon`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/icon THIRD_PARTY_NOTICES.md
git commit -m "feat(icon): add the workspace icon catalog and identity"
```

---

### Task 2: SVG 渲染和版本化文件存储

**Files:**
- Create: `internal/icon/render.go`
- Create: `internal/icon/store.go`
- Test: `internal/icon/render_test.go`
- Test: `internal/icon/store_test.go`

**Interfaces:**
- Consumes: `icon.Identity`、`icon.Color`、`icon.Mark`、`icon.ValidVersion`。
- Produces:
  - `icon.Variant` 及常量 `VariantTab = "tab"`、`VariantApp = "app"`、`VariantMaskable = "maskable"`
  - `icon.RenderSVG(id Identity, variant Variant) ([]byte, error)`
  - `icon.RasterSpec{File string; Variant Variant; Size int}`、`icon.RasterSpecs() []RasterSpec`、`icon.ValidateRaster(file string, data []byte) error`
  - `icon.Store`、`icon.NewStore(root string) *Store`、`(*Store).Prepare(Identity) error`、`(*Store).Rasters(version string) []string`、`(*Store).Read(version, file string) ([]byte, error)`、`(*Store).WriteRaster(version, file string, data []byte) error`

- [ ] **Step 1: Write the failing tests**

`render_test.go` 至少包含：

```go
func TestRenderSVGVariants(t *testing.T) {
	id := testIdentity(icon.Mark{Kind: "glyph", Value: "terminal-window"})
	for _, tc := range []struct {
		variant icon.Variant
		box     int
		radius  bool
	}{
		{icon.VariantTab, 42, true},
		{icon.VariantApp, 42, false},
		{icon.VariantMaskable, 36, false},
	} {
		body := string(mustRender(t, id, tc.variant))
		offset := (64 - tc.box) / 2
		mark := fmt.Sprintf(`<svg x="%d" y="%d" width="%d" height="%d" viewBox="0 0 100 100"`, offset, offset, tc.box, tc.box)
		if !strings.Contains(body, mark) || !strings.Contains(body, `viewBox="0 0 64 64"`) {
			t.Fatalf("%s body = %s", tc.variant, body)
		}
		if got := strings.Contains(body, `rx="14"`); got != tc.radius {
			t.Fatalf("%s rounded=%v", tc.variant, got)
		}
	}
	if _, err := icon.RenderSVG(id, icon.Variant("nope")); err == nil {
		t.Fatal("invalid variant must fail")
	}
}

func TestRenderSVGEscapesTextAndStaysXML(t *testing.T) {
	id := testIdentity(icon.Mark{Kind: "text", Value: `A<&`})
	body := string(mustRender(t, id, icon.VariantApp))
	if strings.Contains(body, `A<&`) {
		t.Fatal("raw XML characters leaked into SVG")
	}
	var parsed any
	if err := xml.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatalf("invalid XML: %v", err)
	}
}
```

`store_test.go`:

```go
func TestStorePreparesSVGsAndKeepsVersions(t *testing.T) {
	root := t.TempDir()
	first := testIdentity(icon.Mark{Kind: "glyph", Value: "terminal-window"})
	store := icon.NewStore(root)
	if err := store.Prepare(first); err != nil { t.Fatal(err) }
	for _, file := range []string{"tab.svg", "app.svg", "maskable.svg"} {
		if _, err := store.Read(first.Version, file); err != nil { t.Fatalf("%s: %v", file, err) }
	}
	if got := store.Rasters(first.Version); len(got) != 0 { t.Fatalf("rasters = %v", got) }

	data := pngAt(t, 192, 192)
	if err := store.WriteRaster(first.Version, "app-192.png", data); err != nil { t.Fatal(err) }
	if got := store.Rasters(first.Version); !reflect.DeepEqual(got, []string{"app-192.png"}) {
		t.Fatalf("rasters = %v", got)
	}

	second := testIdentityWithVersion(first, "fedcba9876543210")
	if err := store.Prepare(second); err != nil { t.Fatal(err) }
	if got, err := store.Read(first.Version, "app.svg"); err != nil || len(got) == 0 {
		t.Fatalf("old version lost: %v", err)
	}
}

func TestStoreRejectsTraversalAndInvalidRasters(t *testing.T) {
	root := t.TempDir()
	store := icon.NewStore(root)
	version := testIdentity(icon.Mark{Kind: "glyph", Value: "terminal-window"}).Version
	if _, err := store.Read("../x", "app.svg"); err == nil { t.Fatal("traversal must fail") }
	if _, err := store.Read(version, "../x.svg"); err == nil { t.Fatal("traversal must fail") }
	if err := store.WriteRaster(version, "app-192.png", []byte("nope")); err == nil { t.Fatal("bad png accepted") }
	if err := icon.ValidateRaster("app-192.png", pngAt(t, 192, 192)); err != nil { t.Fatal(err) }
	if err := icon.ValidateRaster("app-192.png", pngAt(t, 512, 512)); err == nil { t.Fatal("wrong size accepted") }
	if err := icon.ValidateRaster("maskable-512.png", pngAt(t, 512, 512)); err != nil { t.Fatal(err) }
	if err := icon.ValidateRaster("other.png", pngAt(t, 192, 192)); err == nil { t.Fatal("unknown file accepted") }
}
```

`testIdentity` 用固定底色和 `Version` 构造身份；`pngAt` 用 `image.NewRGBA` + `png.Encode` 生成指定边长的合法 PNG。

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/icon -run 'TestRenderSVG|TestStore'`
Expected: FAIL。

- [ ] **Step 3: Write minimal implementation**

- `render.go`：根 SVG 为 `viewBox="0 0 64 64" width="64" height="64"`。先画底色矩形：`tab` 用 `rx="14"`，另两种不画圆角；再画一个嵌套的标记视口 `<svg x="..." y="..." width="box" height="box" viewBox="0 0 100 100" overflow="hidden">`。`tab`/`app` 的 `box=42`，`maskable` 的 `box=36`。图形用 `<path d="..." transform="scale(0.390625)" fill="ink">`；文字用 `text-anchor="middle"`、`dominant-baseline="central"`、粗体、单字和双字不同 `font-size`（从 66/42 起调），字体栈用 spec 里的那一串。所有文字节点经 `xml.EscapeText`/等价转义后写入。标记色由 `icon.InkFor` 取。
- `store.go`：目录 `.mino/icon/<version>/`；`Prepare` 原子写入三个 SVG（临时文件后 rename），`Read` 只允许三个 SVG 和 `RasterSpecs` 的六个固定 PNG 文件名，校验版本格式并用 `os.OpenRoot(根目录)` 或等价的路径约束防穿越；`Rasters` 按 `RasterSpecs` 顺序返回实际存在的 PNG 名（没有时返回空切片而非 nil）；`WriteRaster` 先调 `ValidateRaster`，再临时文件 + rename。`ValidateRaster` 读取 `png.DecodeConfig`，按 `RasterSpecs` 的文件名比较尺寸，未知文件名或非 PNG 返回错误。
- `RasterSpecs`：`tab-32.png`/tab/32、`app-180.png`/app/180、`app-192.png`/app/192、`app-512.png`/app/512、`maskable-192.png`/maskable/192、`maskable-512.png`/maskable/512。
- `tee` 不在本任务；`RenderSVG` 不校验文字能否包含 `<`，但必须总是转义。

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/icon`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/icon
git commit -m "feat(icon): render icon variants and store versioned assets"
```

---

### Task 3: 配置里的 `[icon]`

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`
- Test: `internal/config/icon_test.go`

**Interfaces:**
- Consumes: `icon.ValidColor`、`icon.ValidGlyph`、`icon.ValidText`。
- Produces: `config.IconSpec{Color, Glyph, Text string}`、`config.IconPatch{Mode, Color, Glyph, Text string}`；`Config.Icon *IconSpec`（TOML `[icon]`，nil 即默认）；`Patch.Icon *IconPatch`。

- [ ] **Step 1: Write the failing tests**

在 `icon_test.go` 加：

```go
func TestLoadIconSection(t *testing.T) {
	root := writeConfig(t, "name = \"demo\"\n[icon]\ncolor = \"indigo\"\nglyph = \"terminal-window\"\n")
	cfg, err := config.Load(root)
	if err != nil { t.Fatal(err) }
	if cfg.Icon == nil || cfg.Icon.Color != "indigo" || cfg.Icon.Glyph != "terminal-window" {
		t.Fatalf("icon = %+v", cfg.Icon)
	}

	bad := "name = \"demo\"\n[icon]\ncolor = \"indigo\"\nglyph = \"terminal-window\"\ntext = \"M\"\n"
	if err := os.WriteFile(filepath.Join(root, ".mino", "config.toml"), []byte(bad), 0o644); err != nil { t.Fatal(err) }
	cfg, err = config.Load(root)
	if err != nil { t.Fatal(err) }
	if cfg.Icon != nil { t.Fatalf("invalid icon must fall back: %+v", cfg.Icon) }
	after, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if string(after) != bad { t.Fatal("Load rewrote an invalid icon section") }
}

func TestApplyIcon(t *testing.T) {
	root := t.TempDir()
	glyph := config.IconPatch{Mode: "custom", Color: "indigo", Glyph: "terminal-window"}
	cfg, err := config.Apply(root, config.Patch{Icon: &glyph})
	if err != nil { t.Fatal(err) }
	if got := cfg.Icon; got == nil || got.Glyph != "terminal-window" || got.Color != "indigo" { t.Fatalf("icon = %+v", got) }
	body, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if !strings.Contains(string(body), "[icon]") || !strings.Contains(string(body), `glyph = "terminal-window"`) {
		t.Fatalf("config = %s", body)
	}
	reloaded, err := config.Load(root)
	if err != nil || reloaded.Icon == nil || *reloaded.Icon != *cfg.Icon { t.Fatalf("roundtrip: %+v %v", reloaded.Icon, err) }
	auto := config.IconPatch{Mode: "auto"}
	cfg, err = config.Apply(root, config.Patch{Icon: &auto})
	if err != nil || cfg.Icon != nil { t.Fatalf("auto: %+v %v", cfg.Icon, err) }
	body, _ = os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	if strings.Contains(string(body), "[icon]") { t.Fatalf("auto still writes icon table: %s", body) }
}

func TestApplyRejectsBadIcon(t *testing.T) {
	root := writeConfig(t, "name = \"demo\"\n")
	original, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
	for _, tc := range []struct{ patch config.IconPatch; want string }{
		{config.IconPatch{Mode: "nope"}, "图标模式无效"},
		{config.IconPatch{Mode: "custom", Color: "nope", Glyph: "terminal-window"}, "图标颜色无效"},
		{config.IconPatch{Mode: "custom", Color: "indigo", Glyph: "nope"}, "图标图形无效"},
		{config.IconPatch{Mode: "custom", Color: "indigo", Text: "A<"}, "图标文字须为 1–2 个字母或数字"},
		{config.IconPatch{Mode: "custom", Color: "indigo"}, "图标标记须为图形或文字之一"},
	} {
		var iconPatch config.IconPatch = tc.patch
		_, err := config.Apply(root, config.Patch{Icon: &iconPatch})
		var got *config.Error
		if !errors.As(err, &got) || got.Status != 400 || got.Message != tc.want {
			t.Fatalf("%+v: got %v want %q", tc.patch, err, tc.want)
		}
		after, _ := os.ReadFile(filepath.Join(root, ".mino", "config.toml"))
		if string(after) != string(original) { t.Fatal("failed apply rewrote config") }
	}
}
```

`internal/config/config.go` 还要补上 `Patch.Icon` 参与「没有要保存的字段」判断。

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config -run 'TestLoadIcon|TestApplyIcon|TestApplyRejectsBadIcon'`
Expected: FAIL。

- [ ] **Step 3: Write minimal implementation**

- 给 `Config` 加 `Icon *IconSpec`（`toml:"icon"`）和新的 TOML 类型；给 `Patch` 加 `Icon *IconPatch`。`IconPatch.Mode` 只接受 `auto` / `custom`。`custom` 要求合法颜色且 `Glyph`/`Text` 恰好一个。错误文案就是上面测试的四条加模式错误。
- `load` 读到不合法（颜色/图形/文字非法、两者都有或都空）的 `[icon]` 时把 `cfg.Icon=nil`，不改写原文件，不报错。合法内容原样保留。
- `Apply` 在写文件前验证；`auto` 清成 nil，`custom` 写成完整 `IconSpec`。`save` 继续用 TOML 编码；nil 时不能生成空 `[icon]` 表。现有字段、注释和未知字段的重写行为不变。
- `config` 导入 `internal/icon`；`icon` 不导入 `config`，避免循环。

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/config ./internal/icon`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/config
git commit -m "feat(config): store a validated workspace icon"
```

---

### Task 4: 服务端的当前图标、选项、预览和配置接口

**Files:**
- Modify: `internal/server/server.go`
- Create: `internal/server/icon.go`
- Test: `internal/server/icon_test.go`

**Interfaces:**
- Consumes: `icon` 包、`config.IconSpec`、`Server.cfgName`、`Server.root`。
- Produces:
  - 服务端内部状态 JSON：`{"version","mode","color","mark":{"kind","value"},"rasters":[],"manifestHref"}`；字段名固定。
  - `func (s *Server) workspaceIconState() (iconState, error)`（同包使用；Task 5 复用）。
  - `func manifestHref(name, version string, rasters []string) string`，返回 `/manifest.webmanifest?v=<16 hex>`。
  - 路由 `GET /api/icon`、`GET /api/icon/options`、`GET /api/icon/preview.svg`。
  - `/api/config` 的 `icon` 对象：`{"mode":"auto"}` 或 `{"mode":"custom","color":...,"glyph":...}` / `{"mode":"custom","color":...,"text":...}`。

- [ ] **Step 1: Write the failing tests**

在 `icon_test.go` 使用 `newTestServer`，加入以下断言（可拆成多个测试）：

```go
func TestIconStateAndConfig(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, _ := http.Get(ts.URL + "/api/icon")
	var state struct {
		Version string `json:"version"`
		Mode string `json:"mode"`
		Color string `json:"color"`
		Mark icon.Mark `json:"mark"`
		Rasters []string `json:"rasters"`
		ManifestHref string `json:"manifestHref"`
	}
	_ = json.NewDecoder(res.Body).Decode(&state)
	if state.Mode != "auto" || state.Mark != (icon.Mark{Kind: "text", Value: "DE"}) ||
		!regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(state.Version) ||
		!strings.HasPrefix(state.ManifestHref, "/manifest.webmanifest?v=") {
		t.Fatalf("auto state = %+v", state)
	}
	before := state

	patch := `{"icon":{"mode":"custom","color":"indigo","glyph":"terminal-window"}}`
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader(patch))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 { t.Fatalf("patch: %v %v", err, res) }
	var cfg struct {
		Icon struct{ Mode, Color, Glyph string } `json:"icon"`
	}
	_ = json.NewDecoder(res.Body).Decode(&cfg)
	if cfg.Icon.Mode != "custom" || cfg.Icon.Color != "indigo" || cfg.Icon.Glyph != "terminal-window" {
		t.Fatalf("config icon = %+v", cfg.Icon)
	}

	res, _ = http.Get(ts.URL + "/api/icon")
	_ = json.NewDecoder(res.Body).Decode(&state)
	if state.Mode != "custom" || state.Color != "indigo" ||
		state.Mark != (icon.Mark{Kind: "glyph", Value: "terminal-window"}) || state.Version == before.Version {
		t.Fatalf("custom state = %+v", state)
	}
}

func TestIconStateKeepsRunningNameAfterNameSave(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()
	before := mustIconVersion(t, ts)
	patch := `{"name":"renamed"}`
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader(patch))
	req.Header.Set("Content-Type", "application/json")
	res, _ := http.DefaultClient.Do(req)
	res.Body.Close()
	if after := mustIconVersion(t, ts); after != before {
		t.Fatalf("icon version changed before restart: %s -> %s", before, after)
	}
}
```

还要加：

- `/api/icon/options` 返回 `colors` 12 个、`glyphs` 36 个，且每个有 `id`/`label`；图形有非空 `path`。
- `GET /api/icon/preview.svg?mode=auto&variant=tab` 返回 `image/svg+xml`，正文是 SVG；自定义 `color=indigo&glyph=terminal-window&variant=app` 也返回 SVG。
- 预览 `text=A%3C%26` 返回 400，响应不含 `A<&`；无效 variant、无效颜色、同时给 glyph 和 text 返回 400。
- PATCH `{"icon":{"mode":"custom","color":"indigo","glyph":"nope"}}` 返回 400，随后 `GET /api/config` 的图标仍是 auto。
- 初次 `GET /api/config` 的 `icon` 是 `{"mode":"auto"}`。

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/server -run 'TestIconState|TestIcon'`
Expected: FAIL，路由不存在。

- [ ] **Step 3: Write minimal implementation**

- 在 `Server` 加 `iconStore *icon.Store`，`New` 用 `icon.NewStore(root)` 初始化。`workspaceIconState` 每次 `config.Load`，把 cfg.Icon 转成 `icon.Recipe`（nil 即 auto），用运行名称 `s.cfgName` 调 `icon.Resolve`，调 `iconStore.Prepare`，取 `Rasters`，算 `manifestHref(name, version, rasters)`。`manifestHref` 的版本哈希输入包含运行名称、图标版本和排序后的 raster 文件名。没有 PNG 时 `rasters` 必须是 JSON 的 `[]` 而不是 `null`。
- `GET /api/icon` 返回它；失败 500 `{"error":...}`，`Content-Type: application/json`。`/api/icon/options` 返回 `icon.CatalogData()`。`/api/icon/preview.svg` 对 auto 使用 `icon.Recipe{Mode:"auto"}`，否则验证 `mode=custom` 的查询参数后 `RenderSVG`；不读写 store，响应 `Cache-Control: no-store`。
- `PATCH /api/config` 的 JSON 增加可选 `icon`，解码到指向 `config.IconPatch` 的指针；`config.Apply` 的错误沿用现有 400/错误 JSON。`configBody` 始终写出 `icon` 对象（auto 时只有 mode）。注意不要用已保存的名字替换 `s.cfgName`。
- 路由放在现有 `/api/config` 附近；不要给预览接口做缓存。处理请求体时沿用现有 JSON 解码限制。

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/server -run 'TestIconState|TestIcon'`
Run: `go test ./internal/server`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/server
git commit -m "feat(server): expose workspace icon state and previews"
```

---

### Task 5: manifest、页面图标标签、资源和 PNG 上传

**Files:**
- Modify: `internal/server/server.go`
- Modify: `internal/server/icon.go`
- Test: `internal/server/icon_test.go`

**Interfaces:**
- Consumes: `workspaceIconState()`、`iconState`、`icon.Store`、`icon.ValidateRaster`、`icon.RasterSpecs`。
- Produces:
  - `GET /manifest.webmanifest`（`application/manifest+json`）。
  - `GET /icons/{version}/{file}`（读取固定文件名；版本化长缓存）。
  - `PUT /api/icon/{version}/{file}`（只收当前版本允许的 PNG，204；过期版本 409）。
  - `indexHandler` 在当前页面 `</head>` 前注入：
    - SVG favicon 始终有；
    - `tab-32.png` / `app-180.png` 只在对应文件存在时列出；
    - manifest 链接带 `manifestHref`。
- 所有标签带 `data-mino-icon`，便于客户端替换。

- [ ] **Step 1: Write the failing tests**

新增集成测试（用 `newTestServer` 的 root 和 HTTP 请求）：

```go
func TestManifestAndHeadFollowRasterPresence(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()
	state := iconState(t, ts) // GET /api/icon 并解 JSON

	res, _ := http.Get(ts.URL + "/manifest.webmanifest")
	var host struct {
		Name string `json:"name"`
		Icons []struct{ Src, Sizes, Type, Purpose string } `json:"icons"`
	}
	_ = json.NewDecoder(res.Body).Decode(&host)
	if host.Name != "demo" { t.Fatalf("manifest name = %q", host.Name) }
	if !hasManifestIcon(host.Icons, state.Version, "app.svg", "any") ||
		!hasManifestIcon(host.Icons, state.Version, "maskable.svg", "maskable") {
		t.Fatalf("svg icons missing: %+v", host.Icons)
	}
	if hasManifestIcon(host.Icons, state.Version, "app-192.png", "any") { t.Fatal("png listed before it exists") }

	uploadRaster(t, ts, state.Version, "app-192.png", pngAt(t, 192))
	uploadRaster(t, ts, state.Version, "app-512.png", pngAt(t, 512))
	uploadRaster(t, ts, state.Version, "maskable-192.png", pngAt(t, 192))
	uploadRaster(t, ts, state.Version, "maskable-512.png", pngAt(t, 512))
	uploadRaster(t, ts, state.Version, "app-180.png", pngAt(t, 180))

	res, _ = http.Get(ts.URL + "/manifest.webmanifest")
	_ = json.NewDecoder(res.Body).Decode(&host)
	if !hasManifestIcon(host.Icons, state.Version, "app-192.png", "any") ||
		!hasManifestIcon(host.Icons, state.Version, "app-512.png", "any") ||
		!hasManifestIcon(host.Icons, state.Version, "maskable-512.png", "maskable") {
		t.Fatalf("png icons missing: %+v", host.Icons)
	}

	page, _ := http.Get(ts.URL + "/")
	body, _ := io.ReadAll(page.Body)
	if !strings.Contains(string(body), `rel="manifest"`) ||
		!strings.Contains(string(body), `data-mino-icon`) ||
		!strings.Contains(string(body), "app-180.png") {
		t.Fatalf("head icon links missing: %s", body)
	}
}

func TestIconAssetsAndVersionChecks(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()
	first := iconState(t, ts)
	res, _ := http.Get(ts.URL + "/icons/" + first.Version + "/tab.svg")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("tab.svg status/type = %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	res.Body.Close()
	uploadRaster(t, ts, first.Version, "app-192.png", pngAt(t, 192))
	res, _ = http.Get(ts.URL + "/icons/" + first.Version + "/app-192.png")
	if res.StatusCode != 200 { t.Fatalf("png status = %d", res.StatusCode) }
	res.Body.Close()

	patch := `{"icon":{"mode":"custom","color":"indigo","glyph":"terminal-window"}}`
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/config", strings.NewReader(patch))
	req.Header.Set("Content-Type", "application/json")
	res, _ = http.DefaultClient.Do(req)
	res.Body.Close()
	second := iconState(t, ts)
	if second.Version == first.Version { t.Fatal("icon version did not change") }
	res, _ = http.Get(ts.URL + "/icons/" + first.Version + "/app-192.png")
	if res.StatusCode != 200 { t.Fatalf("old asset status = %d", res.StatusCode) }
	res.Body.Close()

	req, _ = http.NewRequest(http.MethodPut, ts.URL+"/api/icon/"+first.Version+"/app-512.png", bytes.NewReader(pngAt(t, 512)))
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != http.StatusConflict { t.Fatalf("stale upload status = %d", res.StatusCode) }
	res.Body.Close()
	req, _ = http.NewRequest(http.MethodPut, ts.URL+"/api/icon/"+second.Version+"/app-192.png", bytes.NewReader(pngAt(t, 512)))
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != http.StatusBadRequest { t.Fatalf("wrong-dimension upload status = %d", res.StatusCode) }
	res.Body.Close()
}
```

再覆盖：未知文件名/非法版本 GET 404；上传匿名 `PUT` 非 PNG 400；超过 1 MiB 的请求 413；`GET /api/icon` 的 `rasters` 在 PUT 成功后包含该文件；`manifestHref` 在 PNG 出现后改变。

还要加：`PATCH /api/config` 保存新名称后，未重启的 `GET /manifest.webmanifest` 和 `GET /api/icon` 仍使用运行中的 `demo` 名称；重启后的名称行为留给手动验证和现有的名称启动测试。

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/server -run 'TestManifest|TestIconAssets'`
Expected: FAIL。

- [ ] **Step 3: Write minimal implementation**

- 注册 `GET /manifest.webmanifest`、`GET /icons/{version}/{file}`、`PUT /api/icon/{version}/{file}`。用 Go 1.22+ 的 `r.PathValue`。
- manifest 使用运行名称、`id`/`start_url`/`scope` 为 `/`、`display` 为 `standalone`。SVG `app.svg`（any）和 `maskable.svg`（maskable）始终列出；`app-192/512`、`maskable-192/512` 仅在 `state.Rasters` 含该文件名时追加。响应 `application/manifest+json`、`Cache-Control: no-cache`。
- `iconAssetHandler`：先按 `store.Read` 读；失败且版本等于当前版本时调一次 `workspaceIconState`（它会 `Prepare`）再读。成功用 `image/svg+xml`/`image/png`、`Cache-Control: public, max-age=31536000, immutable`、`X-Content-Type-Options: nosniff`；缺失返回 404 并不加长缓存。
- `iconRasterHandler`：先校验版本格式，用 `workspaceIconState` 取当前版本；不相等 409。用 `http.MaxBytesReader` 限制 1 MiB，超限 413；文件不在固定 PNG 列表 404；`icon.ValidateRaster` 失败 400；`store.WriteRaster` 后 204。`Content-Type` 不信任客户端。
- `indexHandler` 取 `workspaceIconState`，失败时仍返回正常页面、只是不注入图标标签。成功时按当前状态构造以下标签（`manifestHref` 来自 state）并插到第一个 `</head>` 前：

```html
<link rel="icon" type="image/svg+xml" href="/icons/<version>/tab.svg" data-mino-icon>
<link rel="icon" type="image/png" sizes="32x32" href="/icons/<version>/tab-32.png" data-mino-icon>
<link rel="apple-touch-icon" sizes="180x180" href="/icons/<version>/app-180.png" data-mino-icon>
<link rel="manifest" href="<manifestHref>" data-mino-icon>
```

  `tab-32.png` 和 `app-180.png` 两个 PNG 链接只有在 state.Rasters 有对应文件时才输出；SVG favicon 和 manifest 链接始终有。属性值用 HTML 转义。

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/server -run 'TestManifest|TestIconAssets'`
Run: `go test ./internal/server`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/server
git commit -m "feat(server): serve the manifest and icon assets"
```

---

### Task 6: 前端图标 API、`<head>` 更新和 PNG 生成

**Files:**
- Modify: `web/src/lib/api.ts`
- Modify: `web/vite.config.ts`
- Create: `web/src/features/icons/icon-head.ts`
- Create: `web/src/features/icons/icon-raster.ts`
- Test: `web/src/lib/api.test.ts`
- Test: `web/src/features/icons/icon-head.test.ts`
- Test: `web/src/features/icons/icon-raster.test.ts`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`（只补 `workspace.icon` 类型夹具）

**Interfaces:**
- Consumes: 上面的 HTTP 接口。
- Produces:
  - `api.ts`：`IconColor`、`IconGlyph`、`IconCatalog`、`IconMark = {kind:"glyph"; value:string} | {kind:"text"; value:string}`、`IconState`、`WorkspaceIcon`、`fetchIconState(signal?)`、`fetchIconCatalog(signal?)`；`WorkspaceConfig` 新增必填 `icon: WorkspaceIcon`。
  - `icon-head.ts`：`setIconHead(icon: IconState): void`。
  - `icon-raster.ts`：`ICON_RASTER_JOBS`、`ensureIconRasters(icon, {fetchImpl?, render?, signal?}?): Promise<boolean>`。

- [ ] **Step 1: Write the failing tests**

`api.test.ts`：

```ts
it("parses icon state and catalog", async () => {
  // fetch 依次返回 IconState 和 IconCatalog
  await expect(fetchIconState()).resolves.toMatchObject({
    version: "0123456789abcdef", mode: "auto", color: "indigo",
    mark: { kind: "text", value: "DE" }, rasters: [],
  });
  await expect(fetchIconCatalog()).resolves.toMatchObject({ colors: [{ id: "indigo" }] });
});

it("defaults a config response without icon to auto", async () => {
  // 现有 config mock 不含 icon
  await expect(fetchConfig()).resolves.toMatchObject({ icon: { mode: "auto" } });
});
```

`icon-head.test.ts`：

```ts
afterEach(() => { document.head.querySelectorAll("link[data-mino-icon]").forEach((n) => n.remove()); });

it("replaces only its own icon links and adds PNGs that exist", () => {
  document.head.insertAdjacentHTML("beforeend", '<link rel="stylesheet" href="/app.css">');
  setIconHead({ ...iconState, rasters: ["tab-32.png", "app-180.png"] });
  expect(document.head.querySelector('link[rel="stylesheet"]')).not.toBeNull();
  expect(document.head.querySelectorAll('link[data-mino-icon]')).toHaveLength(4);
  expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]'))
    .toHaveAttribute("href", "/icons/0123456789abcdef/tab.svg");
  expect(document.head.querySelector('link[rel="manifest"]')).toHaveAttribute("href", iconState.manifestHref);
  setIconHead({ ...iconState, version: "fedcba9876543210", rasters: [] });
  expect(document.head.querySelectorAll('link[data-mino-icon]')).toHaveLength(2);
});
```

`icon-raster.test.ts`：

```ts
it("fetches only missing raster variants, renders the right sizes, and uploads", async () => {
  const calls: string[] = [];
  const fetchImpl = async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push(`${init?.method ?? "GET"} ${String(input)}`);
    if (String(input).endsWith(".svg")) return new Response("<svg/>");
    if (init?.method === "PUT") return new Response(null, { status: 204 });
    return new Response("no", { status: 404 });
  };
  const sizes: number[] = [];
  await ensureIconRasters(
    { ...iconState, rasters: ["tab-32.png", "app-192.png"] },
    { fetchImpl, render: async (_, size) => { sizes.push(size); return new Blob(["png"]); } },
  );
  expect(sizes.sort((a, b) => a - b)).toEqual([180, 192, 512, 512]); // tab 与 app-192 已存在
  expect(calls.some((call) => call === "PUT /api/icon/0123456789abcdef/app-180.png")).toBe(true);
  expect(calls.some((call) => call.startsWith("PUT /api/icon/0123456789abcdef/maskable-192.png"))).toBe(true);
});

it("returns false when an upload is rejected", async () => {
  // 一个 PUT 返回 409
  await expect(ensureIconRasters(iconState, { ... })).resolves.toBe(false);
});
```

`ICON_RASTER_JOBS` 必须与 Task 2 的六个 PNG 文件名和尺寸一一对应。其它断言：全部 raster 已在 `icon.rasters` 时不发请求；SVG 文本只取一次（同一变体的多个尺寸复用）；`fetch` 失败返回 false。

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && npm test -- src/lib/api.test.ts src/features/icons/icon-head.test.ts src/features/icons/icon-raster.test.ts`
Expected: FAIL。

- [ ] **Step 3: Write minimal implementation**

- `api.ts` 按计划头部的类型加解析/获取函数。`ConfigResponse.icon` 缺失或非法时，`toWorkspaceConfig` 使用 `{mode:"auto"}`；`icon` 进入 `patchConfig` 的 body 时由调用者自己负责是否带上。将 `WorkspaceConfig.icon` 设为必填，给现有类型夹具补 `{mode:"auto"}`。
- `icon-head.ts` 只删除/重建带 `data-mino-icon` 的 `<link>`，不动其他 head 节点；依次加 SVG favicon、按 `rasters` 加 32px favicon 与 180px apple-touch、`manifestHref` 的 manifest。都加 `data-mino-icon`。
- `icon-raster.ts` 定义：

```ts
export const ICON_RASTER_JOBS = [
  { file: "tab-32.png", variant: "tab", size: 32 },
  { file: "app-180.png", variant: "app", size: 180 },
  { file: "app-192.png", variant: "app", size: 192 },
  { file: "app-512.png", variant: "app", size: 512 },
  { file: "maskable-192.png", variant: "maskable", size: 192 },
  { file: "maskable-512.png", variant: "maskable", size: 512 },
] as const;
```

  用 `icon.rasters` 和这六个文件的差集决定任务；按 variant 分组，每次 `GET /icons/<version>/<variant>.svg`，默认 `render` 用 Image + canvas + `toBlob("image/png")`；每个缺的文件 `PUT /api/icon/<version>/<file>`。任何非 2xx 返回 false。允许注入 fetch/render/signal，测试不碰真实 canvas。`signal` 传到 fetch。
- `vite.config.ts` 的 `server.proxy` 增加 `/icons` 和 `/manifest.webmanifest`，目标仍是 `http://127.0.0.1:52341`。

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm test -- src/lib/api.test.ts src/features/icons/icon-head.test.ts src/features/icons/icon-raster.test.ts`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/api.ts web/src/lib/api.test.ts web/src/features/icons web/vite.config.ts web/src/features/settings/SettingsSession.test.tsx
git commit -m "feat(web): add icon API and raster preparation"
```

---

### Task 7: 页面加载时同步图标和 PNG

**Files:**
- Create: `web/src/features/icons/useWorkspaceIcon.ts`
- Test: `web/src/features/icons/useWorkspaceIcon.test.tsx`
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/app/WorkbenchApp.search.test.tsx`、`web/src/app/WorkbenchApp.settings.test.tsx`（补图标接口 stub）

**Interfaces:**
- Consumes: `fetchIconState`、`fetchIconCatalog`、`setIconHead`、`ensureIconRasters`。
- Produces:
  - `IconSettingsData = { current: IconState | null; catalog: IconCatalog | null; error: string | null; onRetry: () => void }`
  - `useWorkspaceIcon(): { data: IconSettingsData; refresh: () => Promise<void> }`
- `WorkbenchApp` 在挂载时调用 `useWorkspaceIcon()`；本任务还不把它接到设置页。

- [ ] **Step 1: Write the failing tests**

`useWorkspaceIcon.test.tsx` 至少覆盖：

```ts
it("loads state and catalog, then writes the head links", async () => {
  // fetch 返回一个 rasters 已齐全的 icon state 和 catalog
  const { result } = renderHook(() => useWorkspaceIcon());
  await waitFor(() => expect(result.current.data.current?.version).toBe(iconState.version));
  expect(result.current.data.catalog?.colors).toHaveLength(1);
  expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]'))
    .toHaveAttribute("href", "/icons/0123456789abcdef/tab.svg");
});

it("refresh updates links and a later fetch failure sets error", async () => {
  const { result } = renderHook(() => useWorkspaceIcon());
  await waitFor(() => expect(result.current.data.current?.version).toBe("0123456789abcdef"));
  // 让下一次 /api/icon 返回 v2
  await act(async () => { await result.current.refresh(); });
  expect(document.head.querySelector('link[rel="icon"][type="image/svg+xml"]'))
    .toHaveAttribute("href", "/icons/fedcba9876543210/tab.svg");
  // 让下一次 /api/icon 失败
  await act(async () => { await result.current.refresh(); });
  expect(result.current.data.error).not.toBeNull();
});
```

再加：初始请求失败时 `data.error` 非空、`data.current` 为 null；`onRetry` 会重试；缺少 raster 时（mock `ensureIconRasters` 返回 true）会重新取 `/api/icon` 并用第二次返回的 `rasters` 更新 manifest 链接。图标缺失的生成失败不阻塞（promise reject 后 error 仍为 null，页面仍渲染）。测试的 `beforeEach`/`afterEach` 清掉 `link[data-mino-icon]`，避免跨用例残留。

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && npm test -- src/features/icons/useWorkspaceIcon.test.tsx`
Expected: FAIL。

- [ ] **Step 3: Write minimal implementation**

- `useWorkspaceIcon` 用 `fetchIconState` / `fetchIconCatalog` 并行取得 `current`/`catalog`，失败设置 `error`。挂载和错误后的 `onRetry` 共用同一个加载函数，并用 `AbortController` 清理。
- 一个 effect 在每个 `current` 变化时调 `setIconHead(current)`；若六个 raster 未齐，调 `ensureIconRasters(current)`，成功后重新 `fetchIconState` 并替换 `current`；失败只忽略，不设置 `data.error`。effect 清理要 abort 并阻止过期结果写状态。
- `refresh` 只重新取 `/api/icon`；失败设置 `error`，不抛出。返回的 `IconSettingsData` 用当前值构造。
- `WorkbenchApp` 加一行 `useWorkspaceIcon();` 作为副作用使用；`noUnusedLocals` 下不能留未使用变量。更新现有 WorkbenchApp 测试的 fetch stub：`/api/icon` 返回一个六个 raster 都已存在的 state（避免在 jsdom 触发 canvas），`/api/icon/options` 返回 catalog。测试用的 `manifestHref` 用 `/manifest.webmanifest?v=test`。

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm test -- src/features/icons/useWorkspaceIcon.test.tsx src/app/WorkbenchApp.search.test.tsx src/app/WorkbenchApp.settings.test.tsx`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/icons/useWorkspaceIcon.ts web/src/features/icons/useWorkspaceIcon.test.tsx web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.search.test.tsx web/src/app/WorkbenchApp.settings.test.tsx
git commit -m "feat(web): load workspace icon state and prepare app icons"
```

---

### Task 8: 设置里的图标组合器

**Files:**
- Create: `web/src/features/icons/icon-draft.ts`
- Create: `web/src/features/icons/IconSettings.tsx`
- Test: `web/src/features/icons/icon-draft.test.ts`
- Modify: `web/src/features/settings/SettingsSession.tsx`
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: `IconState`、`IconCatalog`、`IconMark`、`WorkspaceIcon`、`useWorkspaceIcon`、`SettingsGroup`、现有设置输入样式。
- Produces:
  - `icon-draft.ts`：`IconDraft = {mode:"auto"} | {mode:"custom"; color:string; mark: IconMark}`；`iconDraftFromState(icon: IconState): IconDraft`、`isIconTextValid(text: string): boolean`、`toWorkspaceIcon(draft: IconDraft): WorkspaceIcon`、`iconPreviewHref(draft: IconDraft, variant: "tab" | "app"): string | null`、`shuffleIconDraft(draft: IconDraft, catalog: IconCatalog, random?: () => number): IconDraft`；导出 `ICON_TEXT_ERROR = "图标文字须为 1–2 个字母或数字"`。
  - `SettingsSession` 新 prop：`iconData: IconSettingsData`；`WorkspaceSave` 新增可选 `icon?: WorkspaceIcon`。上下文新增 `iconData`、`iconDraft`、`iconTextError`、`setIconAuto`、`setIconCustom`、`selectIconColor`、`selectIconGlyph`、`editIconText`、`shuffleIcon`。
- `IconSettings` 用上下文，不另存请求；无独立保存按钮。

- [ ] **Step 1: Write the failing tests**

`icon-draft.test.ts` 要覆盖：

```ts
it("accepts only one or two Unicode letters or numbers", () => {
  expect(isIconTextValid("M")).toBe(true);
  expect(isIconTextValid("人员")).toBe(true);
  expect(isIconTextValid("A1")).toBe(true);
  expect(isIconTextValid("A ")).toBe(false);
  expect(isIconTextValid("ABC")).toBe(false);
  expect(isIconTextValid("🙂")).toBe(false);
});

it("converts a custom glyph draft to the PATCH shape", () => {
  expect(toWorkspaceIcon({
    mode: "custom", color: "indigo", mark: { kind: "glyph", value: "terminal-window" },
  })).toEqual({ mode: "custom", color: "indigo", glyph: "terminal-window" });
  expect(toWorkspaceIcon({ mode: "auto" })).toEqual({ mode: "auto" });
});

it("a text draft keeps its text and only changes color when shuffled", () => {
  const got = shuffleIconDraft(
    { mode: "custom", color: "indigo", mark: { kind: "text", value: "M" } },
    catalog, () => 0,
  );
  expect(got.mode).toBe("custom");
  expect(got.mark).toEqual({ kind: "text", value: "M" });
  expect(got.color).not.toBe("indigo");
});
```

再加默认模式 shuffle 进入 custom/glyph、图形 draft 会换图形、预览 URL 对 auto 用 `mode=auto`、自定义 text 非法时 URL 为 null、`iconDraftFromState` 对 auto/custom 的映射。

`SettingsSession.test.tsx` 的 `SessionTree` 增加 `iconData` 默认值（current 是 auto、catalog 有至少两个颜色和两个图形）。测试：

- `getByRole("button", { name: "工作区" })` 后出现 title 为「图标」的 section，位置在「服务」之后；有模式和 caption。
- 从「跟随名称」直接点颜色「靛蓝」即进入自定义，再点图形「终端」、点保存后，`saves[0]` 带 `icon: {mode:"custom", color:"indigo", glyph:"terminal-window"}`；不编辑图标时保存不带 `icon`。另测模式单选「自定义」用当前生效的底色/标记填充草稿。
- 自定义文字输入 `A<` 或 `ABC` 时显示 `图标文字须为 1–2 个字母或数字`，保存被本地拒绝，`saves` 为空。
- 选择「换一个」和「恢复默认」不会在点击保存前调用 `onSave`；默认模式下点击换一个会进入 custom。
- 自定义之后再选「恢复默认」并保存，`saves[0]` 带 `icon: {mode:"auto"}`。
- caption 原文：
  - `保存后立即用于这个工作区的标签页和安装入口。名称的修改仍在重启后生效，跟随名称的图标也会一起更新。`
  - `已安装的桌面入口可能仍显示旧图标，移除后重新安装可以更新。`
- `iconData.error` 有值时显示 `无法读取图标设置` 和「重试」，点击重试调用 `onRetry`。
- 预览 `img` 的 `src` 随未保存的选择变化（custom 颜色/图形或文字）；16px、32px、桌面尺寸的预览标签存在。

`WorkbenchApp.settings.test.tsx` 增加一个保存图标的测试：图标接口先返回 v1，`PATCH /api/config` 带 `icon` 后，下一次 `GET /api/icon` 返回 v2；点击保存后 `link[rel="icon"][type="image/svg+xml"]` 的 href 变为 `/icons/v2/tab.svg`。测试 stub 的 `manifestHref` 和 rasters 都齐全，避免 canvas。

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd web && npm test -- src/features/icons/icon-draft.test.ts src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx`
Expected: FAIL。

- [ ] **Step 3: Write minimal implementation**

- 在 `SettingsSession` 里维护 `iconDraft` 和 `iconEdited`。`iconData.current` 到达且设置页可见且没编辑过图标时，用 `iconDraftFromState` 填充草稿；设置页关闭时清回 auto/未编辑。图标编辑不依赖其他字段的 `editedSinceSnapshot`；所有图标动作都设置 `editedSinceSnapshot=true`、`status=IDLE`、`iconEdited=true`。
- 进入自定义时用当前生效图标 seeding；`selectIconColor` 在当前 auto 时也转 custom 并保留当前标记；`selectIconGlyph` 同理换标记；`editIconText` 换成文字标记（空输入不会自己变合法）。当前标记是文字且不合法时，`iconTextError` 非空；保存先检查它并返回。保存期间 `iconEdited` 不因成功而清掉（等关闭设置再重新同步；这样刷新前的旧 `current` 不会覆盖刚保存的草稿）。
- `shuffleIconDraft` 从给定 catalog 里取选项；某类选项多于一个时避开当前值，避免「换一个」得到原样。图形随机时同时换底色和图形，文字随机时保留文字只换底色。
- `save()` 仅在 `iconEdited` 时把 `toWorkspaceIcon(iconDraft)` 放进 `WorkspaceSave.icon`。成功提示更新为：
  - idle：`保存后图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。`
  - saved：`已保存。图标和搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。`
  更新现有测试里这两条旧文案的断言；全文搜索的旧单独保存文案不再使用。
- `IconSettings` 用 `SettingsGroup title="图标"` 和现有输入控件。结构：大预览 + 16px/32px/桌面预览；两个模式单选「跟随名称」「自定义」；12 个色块按钮和 36 个图形按钮（色块用 `option.value` 作为背景，`aria-label` 是名称，图形按钮有 `aria-label`）；文字输入「图标文字」。按钮「换一个」「恢复默认」。后端错误显示 `无法读取图标设置` 和「重试」。`iconData.current` 或 catalog 未到时显示 `正在读取图标设置…` 并禁用编辑。控件在 auto 模式也显示：选中态取当前生效图标，点任一色块、图形或在文字框里输入都立即切到自定义；不会出现隐藏控件导致“点不了”。
  - 16px/32px 预览用 `variant=tab`，大预览用 `variant=app`；三个都从尚未保存的草稿取图，不依赖服务端已经保存了这个图标。
  - 色块、图形、换一个、恢复默认都必须是 `type="button"`，不能触发表单提交。色块和图形按钮用 `aria-pressed` 表示选中，预览图都用 `<img>`，alt 为对应大小/用途的标签。
  - 所有选择只写 `IconDraft`；保存按钮仍是工作区表单的「保存」。
  - 色块字面值只能从 API 数据来，不写颜色字面量。
- 在 `SettingsDetail` 工作区表单里把 `<IconSettings />` 放在 `服务` group 之后、`忽略规则` 之前。
- `WorkbenchApp` 解构 `useWorkspaceIcon()` 的 `data` 和 `refresh`，把 `data` 传给 `SettingsSession`；`saveWorkspace` 成功后，若 `body.icon` 存在就 `await refreshIcon()`。刷新失败不能让保存显示失败。

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd web && npm test -- src/features/icons src/features/settings/SettingsSession.test.tsx src/app/WorkbenchApp.settings.test.tsx`
Run: `cd web && npm test -- src/styles/no-raw-color.test.ts`
Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/icons web/src/features/settings web/src/app/WorkbenchApp.tsx web/src/app/WorkbenchApp.settings.test.tsx
git commit -m "feat(web): add the workspace icon composer"
```

---

### Task 9: 文档、构建产物和安装验证

**Files:**
- Modify: `README.md`
- Modify: `docs/config.md`
- Modify/build: `internal/ui/dist/**`

**Interfaces:**
- Consumes: 前面任务的最终行为。
- Produces: 可安装的构建产物和使用说明。

- [ ] **Step 1: Update the docs**

- README 的 Settings/Workbench 说明加图标入口（设置 → 工作区 → 图标）。新增「Install as app」小节，至少写明：
  - 给工作区在配置里设置固定端口并重启后，再在浏览器里安装；每个工作区是独立 origin 和桌面入口。
  - 图标由设置里的 12 色、36 个图形或 1–2 个字母/数字组合，默认取运行中名称的前 1–2 个字母/数字并按工作区选择底色；浏览器标签页立即使用新图标。
  - 第一次打开工作区时浏览器会补齐 192/512 等安装图标；安装图标没有出现时刷新页面再安装。
  - 已安装入口的图标是否更新由浏览器决定，可能需要移除后重新安装。
  - 不支持离线；本功能没有注册 service worker。
  - 旧的图标版本文件留在 `.mino/icon/`；想清理时可以删掉这个目录。
  - 保留「Mino does not open a browser for you」等现有约束。
- `docs/config.md` 增加 `[icon]`：无该表为默认；`color` 必须是内置色，`glyph`/`text` 二选一；文字为 1–2 个字母或数字；合法值保存后立即生效；手改成非法组合时启动不报错并退回 default；给出一个 glyph 和一个 text 的 TOML 例子。`color` 的 12 个 id 列出来。
- 不改已经批准的设计文档。

- [ ] **Step 2: Build and run the full checks**

Run: `cd web && npm test`
Run: `cd web && npm run build`
Run: `go test ./...`
Run: `git status --short`
Expected: web/Go tests PASS；构建更新了 `internal/ui/dist` 的哈希文件；没有未跟踪的临时文件。

- [ ] **Step 3: Verify by hand**

启动两个固定端口的工作区，例如：

```bash
go run ./cmd/mino serve ./example --port 52341
```

在浏览器中（有 Chrome 时）：

1. 确认标签页图标来自当前工作区；打开第二个不同名称、不同固定端口的工作区，确认图标能区分。
2. 打开「设置 → 工作区 → 图标」，检查大图、16px、32px、桌面预览。选一组图形并保存，确认当前标签页图标立即更换；只在改名称后保存时，确认标题和默认图标要等重启。
3. 在 DevTools 的 Application → Manifest 检查 `name`、`short_name`、192/512 PNG 和 maskable 图标都存在且无 404；确认页面 head 的 SVG favicon 和 manifest 链接存在。
4. 首次安装一个工作区为应用，确认桌面入口图标。保存新图标，再检查已安装入口；移除并重新安装，确认新图标。记录实际行为与文档是否一致。
5. 重启 Mino，确认固定端口下的安装入口和图标仍在。

如果当前环境不能安装桌面应用，不要声称验证过安装；在最终说明中写出未验证的条目和精确的手动步骤。

- [ ] **Step 4: Commit docs and build artifacts**

```bash
git add README.md docs/config.md internal/ui/dist
git commit -m "docs: document installable workspace icons"
```

- [ ] **Step 5: Final verification**

Run: `git status --short`
Expected: 工作树干净（除用户原有未跟踪文件）。

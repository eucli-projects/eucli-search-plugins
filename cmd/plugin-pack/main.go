package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type manifestDoc struct {
	ProtocolVersion  int             `json:"protocolVersion"`
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	Version          string          `json:"version"`
	Kind             string          `json:"kind"`
	Capabilities     []string        `json:"capabilities"`
	Modes            []string        `json:"modes"`
	CLICompatibility map[string]any  `json:"cliCompatibility,omitempty"`
	Binaries         []binaryTarget  `json:"binaries,omitempty"`
	StopTimeoutMs    int             `json:"stopTimeoutMs,omitempty"`
	Limits           map[string]int  `json:"limits"`
	Options          []optionSpecDoc `json:"options,omitempty"`
	Guide            string          `json:"guide,omitempty"`
}

type optionSpecDoc struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Scope       string   `json:"scope,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Default     string   `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
	Example     string   `json:"example,omitempty"`
}

type binaryTarget struct {
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
	Path   string `json:"path"`
}

type packedArtifact struct {
	PluginID string
	Manifest manifestDoc
	OS       string
	Arch     string
	ZipName  string
	ZipPath  string
	SHA256   string
	Size     int64
}

type registryIndex struct {
	SchemaVersion int             `json:"schemaVersion"`
	UpdatedAt     string          `json:"updatedAt"`
	Plugins       []registryEntry `json:"plugins"`
}

type registryEntry struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Kind          string            `json:"kind"`
	Capabilities  []string          `json:"capabilities"`
	Modes         []string          `json:"modes"`
	LatestVersion string            `json:"latestVersion"`
	Versions      []registryVersion `json:"versions"`
}

type registryVersion struct {
	Version          string             `json:"version"`
	ProtocolVersion  int                `json:"protocolVersion"`
	CLICompatibility map[string]any     `json:"cliCompatibility,omitempty"`
	PublishedAt      string             `json:"publishedAt"`
	Artifacts        []registryArtifact `json:"artifacts"`
}

type registryArtifact struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Format string `json:"format"`
}

var fixedZipModTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func main() {
	if len(os.Args) < 2 {
		_, _ = fmt.Fprintln(os.Stderr, "用法: plugin-pack <validate|pack|build-index|emit-specs> [选项]")
		os.Exit(2)
	}
	sub := os.Args[1]
	args := os.Args[2:]
	var err error
	switch sub {
	case "validate":
		err = cmdValidate(args)
	case "pack":
		err = cmdPack(args)
	case "build-index":
		err = cmdBuildIndex(args)
	case "emit-specs":
		err = cmdEmitSpecs(args)
	default:
		err = fmt.Errorf("未知子命令 %q", sub)
	}
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func cmdValidate(args []string) error {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	root := fs.String("root", ".", "插件仓库根目录")
	if err := fs.Parse(args); err != nil {
		return err
	}
	plugins, err := discoverPlugins(*root)
	if err != nil {
		return err
	}
	if len(plugins) == 0 {
		return fmt.Errorf("未在 %s/plugins 下发现任何插件", *root)
	}
	for _, p := range plugins {
		if err := validatePluginDir(p); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(os.Stdout, "[plugin-pack] validate OK: %d plugins verified\n", len(plugins))
	return nil
}

func cmdPack(args []string) error {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	root := fs.String("root", ".", "插件仓库根目录")
	outDir := fs.String("out", "dist/plugins", "输出目录")
	pluginFilter := fs.String("plugin", "", "仅打包指定插件 ID（留空打包全部）")
	currentOnly := fs.Bool("current-platform", false, "可执行插件仅构建当前平台")
	if err := fs.Parse(args); err != nil {
		return err
	}
	artifacts, err := packPlugins(*root, *outDir, strings.TrimSpace(*pluginFilter), *currentOnly)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(os.Stdout, "[plugin-pack] packed %d artifacts into %s\n", len(artifacts), *outDir)
	return nil
}

func cmdBuildIndex(args []string) error {
	fs := flag.NewFlagSet("build-index", flag.ContinueOnError)
	root := fs.String("root", ".", "插件仓库根目录")
	outDir := fs.String("out", "dist/plugins", "打包产物输出目录")
	indexPath := fs.String("index", "registry/index.json", "静态索引输出路径")
	urlTemplate := fs.String("url-template", "https://github.com/eucli-projects/eucli-search-plugins/releases/download/{id}-v{version}/{file}", "下载地址模板")
	pluginFilter := fs.String("plugin", "", "仅打包更新指定插件")
	currentOnly := fs.Bool("current-platform", false, "可执行插件仅构建当前平台")
	if err := fs.Parse(args); err != nil {
		return err
	}
	artifacts, err := packPlugins(*root, *outDir, strings.TrimSpace(*pluginFilter), *currentOnly)
	if err != nil {
		return err
	}
	if err := writeOrMergeIndex(*indexPath, *urlTemplate, artifacts, time.Now().UTC()); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(os.Stdout, "[plugin-pack] updated index %s with %d artifacts\n", *indexPath, len(artifacts))
	return nil
}

func discoverPlugins(root string) ([]string, error) {
	pluginsRoot := filepath.Join(root, "plugins")
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		return nil, fmt.Errorf("读取 plugins 目录失败: %w", err)
	}
	var dirs []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(pluginsRoot, entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
			dirs = append(dirs, dir)
		}
	}
	sort.Strings(dirs)
	return dirs, nil
}

func loadManifest(dir string) (manifestDoc, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return manifestDoc{}, err
	}
	var m manifestDoc
	if err := json.Unmarshal(raw, &m); err != nil {
		return manifestDoc{}, fmt.Errorf("%s/manifest.json 解析失败: %w", dir, err)
	}
	return m, nil
}

func validatePluginDir(dir string) error {
	m, err := loadManifest(dir)
	if err != nil {
		return err
	}
	if m.ProtocolVersion != 1 {
		return fmt.Errorf("插件 %q protocolVersion 必须为 1", m.ID)
	}
	if m.ID != filepath.Base(dir) {
		return fmt.Errorf("插件目录名 %q 与 manifest.id %q 不一致", filepath.Base(dir), m.ID)
	}
	if !isStrictSemver(m.Version) {
		return fmt.Errorf("插件 %q version %q 必须为严格三段式 SemVer（x.y.z）", m.ID, m.Version)
	}
	if len(m.Capabilities) == 0 || len(m.Modes) == 0 {
		return fmt.Errorf("插件 %q 缺少 capabilities 或 modes", m.ID)
	}
	if err := validatePluginOptionsAndGuide(dir, m); err != nil {
		return err
	}
	switch m.Kind {
	case "declarative":
		rawSpec, err := os.ReadFile(filepath.Join(dir, "spec.json"))
		if err != nil {
			return fmt.Errorf("声明式插件 %q 缺少 spec.json: %w", m.ID, err)
		}
		if err := validateDeclarativeSpec(m, rawSpec); err != nil {
			return err
		}
	case "executable":
		if len(m.Binaries) == 0 || m.StopTimeoutMs <= 0 {
			return fmt.Errorf("可执行插件 %q 必须声明 binaries 与 stopTimeoutMs > 0", m.ID)
		}
		if _, err := os.Stat(filepath.Join(dir, "main.go")); err != nil {
			return fmt.Errorf("可执行插件 %q 缺少 Go 入口 main.go", m.ID)
		}
	default:
		return fmt.Errorf("插件 %q 使用了非法 kind %q", m.ID, m.Kind)
	}
	return nil
}

func packPlugins(root, outDir, filter string, currentOnly bool) ([]packedArtifact, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	dirs, err := discoverPlugins(root)
	if err != nil {
		return nil, err
	}
	var results []packedArtifact
	for _, dir := range dirs {
		if err := validatePluginDir(dir); err != nil {
			return nil, err
		}
		m, err := loadManifest(dir)
		if err != nil {
			return nil, err
		}
		if filter != "" && m.ID != filter {
			continue
		}
		if m.Kind == "declarative" {
			art, err := packDeclarative(dir, outDir, m)
			if err != nil {
				return nil, err
			}
			results = append(results, art)
			continue
		}
		arts, err := packExecutable(root, dir, outDir, m, currentOnly)
		if err != nil {
			return nil, err
		}
		results = append(results, arts...)
	}
	if filter != "" && len(results) == 0 {
		return nil, fmt.Errorf("未找到指定插件 %q", filter)
	}
	return results, nil
}

func packDeclarative(dir, outDir string, m manifestDoc) (packedArtifact, error) {
	manifestRaw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return packedArtifact{}, err
	}
	specRaw, err := os.ReadFile(filepath.Join(dir, "spec.json"))
	if err != nil {
		return packedArtifact{}, err
	}
	zipFiles := map[string][]byte{
		"manifest.json": manifestRaw,
		"spec.json":     specRaw,
	}
	if err := attachPluginGuideFile(dir, m, zipFiles); err != nil {
		return packedArtifact{}, err
	}
	zipName := fmt.Sprintf("%s-%s-any.zip", m.ID, m.Version)
	zipPath := filepath.Join(outDir, zipName)
	data, sum, err := writeDeterministicZip(zipPath, zipFiles)
	if err != nil {
		return packedArtifact{}, err
	}
	return packedArtifact{
		PluginID: m.ID,
		Manifest: m,
		OS:       "any",
		Arch:     "any",
		ZipName:  zipName,
		ZipPath:  zipPath,
		SHA256:   sum,
		Size:     int64(len(data)),
	}, nil
}

func packExecutable(root, dir, outDir string, m manifestDoc, currentOnly bool) ([]packedArtifact, error) {
	manifestRaw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	pkgRel, err := filepath.Rel(root, dir)
	if err != nil {
		return nil, err
	}
	pkgSpec := "./" + filepath.ToSlash(pkgRel)

	var out []packedArtifact
	for _, target := range m.Binaries {
		if currentOnly && (target.GOOS != runtime.GOOS || target.GOARCH != runtime.GOARCH) {
			continue
		}
		tmpDir, err := os.MkdirTemp("", "plugin-build-*")
		if err != nil {
			return nil, err
		}
		binOut := filepath.Join(tmpDir, filepath.Base(target.Path))
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", binOut, pkgSpec)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+target.GOOS, "GOARCH="+target.GOARCH)
		if buildOut, err := cmd.CombinedOutput(); err != nil {
			_ = os.RemoveAll(tmpDir)
			return nil, fmt.Errorf("编译可执行插件 %s (%s/%s) 失败: %w\n%s", m.ID, target.GOOS, target.GOARCH, err, string(buildOut))
		}
		binBytes, err := os.ReadFile(binOut)
		_ = os.RemoveAll(tmpDir)
		if err != nil {
			return nil, err
		}
		zipFiles := map[string][]byte{
			"manifest.json": manifestRaw,
			target.Path:     binBytes,
		}
		if err := attachPluginGuideFile(dir, m, zipFiles); err != nil {
			return nil, err
		}
		zipName := fmt.Sprintf("%s-%s-%s-%s.zip", m.ID, m.Version, target.GOOS, target.GOARCH)
		zipPath := filepath.Join(outDir, zipName)
		data, sum, err := writeDeterministicZip(zipPath, zipFiles)
		if err != nil {
			return nil, err
		}
		out = append(out, packedArtifact{
			PluginID: m.ID,
			Manifest: m,
			OS:       target.GOOS,
			Arch:     target.GOARCH,
			ZipName:  zipName,
			ZipPath:  zipPath,
			SHA256:   sum,
			Size:     int64(len(data)),
		})
	}
	return out, nil
}

func writeDeterministicZip(destPath string, files map[string][]byte) ([]byte, string, error) {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range keys {
		hdr := &zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: fixedZipModTime,
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(name, "bin/") {
			mode = 0o755
		}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, "", err
		}
		if _, err := io.Copy(w, bytes.NewReader(files[name])); err != nil {
			return nil, "", err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	raw := buf.Bytes()
	if err := os.WriteFile(destPath, raw, 0o644); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}

func writeOrMergeIndex(indexPath, urlTemplate string, artifacts []packedArtifact, now time.Time) error {
	idx := registryIndex{SchemaVersion: 1}
	if existing, err := os.ReadFile(indexPath); err == nil && len(bytes.TrimSpace(existing)) > 0 {
		if err := json.Unmarshal(existing, &idx); err != nil {
			return fmt.Errorf("解析已有索引 %s 失败: %w", indexPath, err)
		}
	}
	idx.SchemaVersion = 1
	idx.UpdatedAt = now.UTC().Format(time.RFC3339)

	byID := make(map[string]*registryEntry, len(idx.Plugins))
	for i := range idx.Plugins {
		e := idx.Plugins[i]
		byID[e.ID] = &e
	}

	grouped := make(map[string][]packedArtifact)
	for _, a := range artifacts {
		grouped[a.PluginID] = append(grouped[a.PluginID], a)
	}

	for id, group := range grouped {
		m := group[0].Manifest
		entry, ok := byID[id]
		if !ok {
			entry = &registryEntry{ID: id}
			byID[id] = entry
		}
		entry.Name = m.Name
		entry.Description = m.Description
		entry.Kind = m.Kind
		entry.Capabilities = m.Capabilities
		entry.Modes = m.Modes
		entry.LatestVersion = m.Version

		regArts := make([]registryArtifact, 0, len(group))
		for _, a := range group {
			u := strings.NewReplacer("{id}", m.ID, "{version}", m.Version, "{file}", a.ZipName).Replace(urlTemplate)
			regArts = append(regArts, registryArtifact{
				OS:     a.OS,
				Arch:   a.Arch,
				URL:    u,
				SHA256: a.SHA256,
				Size:   a.Size,
				Format: "zip",
			})
		}
		verObj := registryVersion{
			Version:          m.Version,
			ProtocolVersion:  m.ProtocolVersion,
			CLICompatibility: m.CLICompatibility,
			PublishedAt:      now.UTC().Format(time.RFC3339),
			Artifacts:        regArts,
		}
		entry.Versions = upsertVersion(entry.Versions, verObj)
	}

	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	idx.Plugins = make([]registryEntry, 0, len(ids))
	for _, id := range ids {
		idx.Plugins = append(idx.Plugins, *byID[id])
	}

	if err := os.MkdirAll(filepath.Dir(indexPath), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(indexPath, raw, 0o644)
}

func upsertVersion(existing []registryVersion, next registryVersion) []registryVersion {
	for i := range existing {
		if existing[i].Version == next.Version {
			existing[i] = next
			return existing
		}
	}
	return append(existing, next)
}

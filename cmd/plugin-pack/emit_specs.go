package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	defaultReleaseRepo = "eucli-projects/eucli-search-plugins"
	defaultIndexBranch = "main"
	defaultIndexFile   = "registry/index.json"
	releaseTagTemplate = "{id}-v{version}"
)

type releaseSpecDoc struct {
	ReleaseRepo      string               `json:"releaseRepo"`
	ID               string               `json:"id"`
	Version          string               `json:"version"`
	TagTemplate      string               `json:"tagTemplate"`
	Name             string               `json:"name"`
	Body             string               `json:"body"`
	Assets           []string             `json:"assets"`
	ItemMetaTemplate specItemMetaTemplate `json:"itemMetaTemplate"`
	EntryTemplate    specEntryTemplate    `json:"entryTemplate"`
	Index            specIndexTarget      `json:"index"`
}

type specItemMetaTemplate struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Kind          string   `json:"kind"`
	Capabilities  []string `json:"capabilities"`
	Modes         []string `json:"modes"`
	LatestVersion string   `json:"latestVersion"`
}

type specEntryTemplate struct {
	Version          string                 `json:"version"`
	ProtocolVersion  int                    `json:"protocolVersion"`
	CLICompatibility map[string]any         `json:"cliCompatibility,omitempty"`
	PublishedAt      string                 `json:"publishedAt"`
	Artifacts        []specArtifactTemplate `json:"artifacts"`
}

type specArtifactTemplate struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   string `json:"size"`
	Format string `json:"format"`
}

type specIndexTarget struct {
	Mode                 string `json:"mode"`
	Repo                 string `json:"repo"`
	Branch               string `json:"branch"`
	File                 string `json:"file"`
	ArrayField           string `json:"arrayField"`
	IDField              string `json:"idField"`
	VersionsField        string `json:"versionsField"`
	VersionField         string `json:"versionField"`
	SortBy               string `json:"sortBy"`
	TimestampField       string `json:"timestampField"`
	RequireExistingIndex bool   `json:"requireExistingIndex"`
}

type emitSpecsConfig struct {
	ReleaseRepo string
	IndexRepo   string
	IndexBranch string
	IndexFile   string
}

func cmdEmitSpecs(args []string) error {
	fs := flag.NewFlagSet("emit-specs", flag.ContinueOnError)
	root := fs.String("root", ".", "插件仓库根目录")
	outDir := fs.String("out", "", "打包产物输出目录（建议指向仓库外临时目录，避免污染源码树）")
	specsDir := fs.String("specs-dir", "", "Layer-1 声明式发布规格输出目录（默认 <out>/specs）")
	pluginFilter := fs.String("plugin", "", "仅导出指定插件 ID（留空导出全部）")
	releaseRepo := fs.String("release-repo", defaultReleaseRepo, "GitHub Release 宿主仓库（owner/repo）")
	indexRepo := fs.String("index-repo", "", "静态索引仓库（默认与 --release-repo 相同）")
	indexBranch := fs.String("index-branch", defaultIndexBranch, "静态索引所在分支")
	indexFile := fs.String("index-file", defaultIndexFile, "静态索引仓内路径")
	currentOnly := fs.Bool("current-platform", false, "可执行插件仅构建当前平台")
	if err := fs.Parse(args); err != nil {
		return err
	}

	trimmedOut := strings.TrimSpace(*outDir)
	if trimmedOut == "" {
		return fmt.Errorf("emit-specs 必须指定非空 --out <dir>")
	}
	absOut, err := filepath.Abs(trimmedOut)
	if err != nil {
		return fmt.Errorf("解析 --out 路径失败: %w", err)
	}

	resolvedSpecs := strings.TrimSpace(*specsDir)
	if resolvedSpecs == "" {
		resolvedSpecs = filepath.Join(absOut, "specs")
	}
	absSpecs, err := filepath.Abs(resolvedSpecs)
	if err != nil {
		return fmt.Errorf("解析 --specs-dir 路径失败: %w", err)
	}

	cfg, err := normalizeEmitSpecsConfig(*releaseRepo, *indexRepo, *indexBranch, *indexFile)
	if err != nil {
		return err
	}

	artifacts, err := packPlugins(*root, absOut, strings.TrimSpace(*pluginFilter), *currentOnly)
	if err != nil {
		return err
	}
	count, err := writeReleaseSpecs(absSpecs, artifacts, cfg)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(
		os.Stdout,
		"[plugin-pack] emitted %d release specs into %s (%d artifacts in %s)\n",
		count,
		absSpecs,
		len(artifacts),
		absOut,
	)
	return nil
}

func normalizeEmitSpecsConfig(releaseRepo, indexRepo, indexBranch, indexFile string) (emitSpecsConfig, error) {
	rel := strings.TrimSpace(releaseRepo)
	if rel == "" || strings.Count(rel, "/") != 1 {
		return emitSpecsConfig{}, fmt.Errorf("--release-repo 必须是 owner/repo 格式: %q", releaseRepo)
	}
	idxRepo := strings.TrimSpace(indexRepo)
	if idxRepo == "" {
		idxRepo = rel
	}
	if strings.Count(idxRepo, "/") != 1 {
		return emitSpecsConfig{}, fmt.Errorf("--index-repo 必须是 owner/repo 格式: %q", indexRepo)
	}
	branch := strings.TrimSpace(indexBranch)
	if branch == "" {
		return emitSpecsConfig{}, fmt.Errorf("--index-branch 不能为空")
	}
	file := strings.TrimSpace(indexFile)
	if file == "" {
		return emitSpecsConfig{}, fmt.Errorf("--index-file 不能为空")
	}
	return emitSpecsConfig{
		ReleaseRepo: rel,
		IndexRepo:   idxRepo,
		IndexBranch: branch,
		IndexFile:   file,
	}, nil
}

func writeReleaseSpecs(specsDir string, artifacts []packedArtifact, cfg emitSpecsConfig) (int, error) {
	if err := os.MkdirAll(specsDir, 0o755); err != nil {
		return 0, fmt.Errorf("创建规格输出目录失败: %w", err)
	}
	grouped := make(map[string][]packedArtifact)
	for _, art := range artifacts {
		grouped[art.PluginID] = append(grouped[art.PluginID], art)
	}
	ids := make([]string, 0, len(grouped))
	for id := range grouped {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	for _, id := range ids {
		spec, err := buildReleaseSpecDoc(grouped[id], cfg)
		if err != nil {
			return 0, err
		}
		raw, err := marshalPrettyJSONNoEscape(spec)
		if err != nil {
			return 0, fmt.Errorf("序列化插件 %q 发布规格失败: %w", id, err)
		}
		dest := filepath.Join(specsDir, id+".json")
		if err := os.WriteFile(dest, raw, 0o644); err != nil {
			return 0, fmt.Errorf("写入插件 %q 发布规格失败: %w", id, err)
		}
	}
	return len(ids), nil
}

func buildReleaseSpecDoc(group []packedArtifact, cfg emitSpecsConfig) (releaseSpecDoc, error) {
	if len(group) == 0 {
		return releaseSpecDoc{}, fmt.Errorf("插件打包结果为空，无法生成发布规格")
	}
	m := group[0].Manifest
	if !isStrictSemver(m.Version) {
		return releaseSpecDoc{}, fmt.Errorf("插件 %q 版本号 %q 必须是严格的 x.y.z 格式", m.ID, m.Version)
	}

	assets := make([]string, 0, len(group))
	artTemplates := make([]specArtifactTemplate, 0, len(group))
	for i, art := range group {
		absZip, err := filepath.Abs(art.ZipPath)
		if err != nil {
			return releaseSpecDoc{}, fmt.Errorf("解析产物路径 %q 失败: %w", art.ZipPath, err)
		}
		assets = append(assets, absZip)
		artTemplates = append(artTemplates, specArtifactTemplate{
			OS:     art.OS,
			Arch:   art.Arch,
			URL:    fmt.Sprintf("{{assets[%d].downloadUrl}}", i),
			SHA256: fmt.Sprintf("{{assets[%d].sha256}}", i),
			Size:   fmt.Sprintf("{{assets[%d].sizeBytes}}", i),
			Format: "zip",
		})
	}

	tag := fmt.Sprintf("%s-v%s", m.ID, m.Version)
	return releaseSpecDoc{
		ReleaseRepo: cfg.ReleaseRepo,
		ID:          m.ID,
		Version:     m.Version,
		TagTemplate: releaseTagTemplate,
		Name:        tag,
		Body:        fmt.Sprintf("Official esearch provider plugin release %s", tag),
		Assets:      assets,
		ItemMetaTemplate: specItemMetaTemplate{
			ID:            "{{id}}",
			Name:          m.Name,
			Description:   m.Description,
			Kind:          m.Kind,
			Capabilities:  m.Capabilities,
			Modes:         m.Modes,
			LatestVersion: "{{version}}",
		},
		EntryTemplate: specEntryTemplate{
			Version:          "{{version}}",
			ProtocolVersion:  m.ProtocolVersion,
			CLICompatibility: m.CLICompatibility,
			PublishedAt:      "{{generatedAt}}",
			Artifacts:        artTemplates,
		},
		Index: specIndexTarget{
			Mode:                 "aggregate-history",
			Repo:                 cfg.IndexRepo,
			Branch:               cfg.IndexBranch,
			File:                 cfg.IndexFile,
			ArrayField:           "plugins",
			IDField:              "id",
			VersionsField:        "versions",
			VersionField:         "version",
			SortBy:               "id",
			TimestampField:       "updatedAt",
			RequireExistingIndex: true,
		},
	}, nil
}

func marshalPrettyJSONNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func isStrictSemver(raw string) bool {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 {
		return false
	}
	for _, seg := range parts {
		if !isCanonicalUintSegment(seg) {
			return false
		}
	}
	return true
}

func isCanonicalUintSegment(seg string) bool {
	if seg == "" || (len(seg) > 1 && seg[0] == '0') {
		return false
	}
	for i := 0; i < len(seg); i++ {
		if seg[i] < '0' || seg[i] > '9' {
			return false
		}
	}
	return true
}

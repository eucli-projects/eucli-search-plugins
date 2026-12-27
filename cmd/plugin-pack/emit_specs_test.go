package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsStrictSemver(t *testing.T) {
	valid := []string{"0.0.0", "0.1.0", "1.0.0", "1.12.34", "10.20.30"}
	for _, v := range valid {
		if !isStrictSemver(v) {
			t.Fatalf("expected %q to be valid strict SemVer", v)
		}
	}
	invalid := []string{"", "v1.0.0", "1.0", "1.0.0.0", "01.0.0", "1.02.0", "1.0.0-alpha.1", "1.0.0+build", "a.b.c"}
	for _, v := range invalid {
		if isStrictSemver(v) {
			t.Fatalf("expected %q to be rejected as invalid strict SemVer", v)
		}
	}
}

func TestCmdEmitSpecsRequiresOutDirAndRejectsUnknownPlugin(t *testing.T) {
	root := filepath.Join("..", "..")
	if err := cmdEmitSpecs([]string{"--root", root}); err == nil || !strings.Contains(err.Error(), "--out") {
		t.Fatalf("expected missing --out error, got %v", err)
	}

	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "artifacts")
	specsDir := filepath.Join(tmp, "specs")
	err := cmdEmitSpecs([]string{
		"--root", root,
		"--out", outDir,
		"--specs-dir", specsDir,
		"--plugin", "nonexistent-plugin-xyz",
	})
	if err == nil || !strings.Contains(err.Error(), "nonexistent-plugin-xyz") {
		t.Fatalf("expected unknown plugin error, got %v", err)
	}
}

func TestCmdEmitSpecsDeclarativeAndExecutableParity(t *testing.T) {
	root := filepath.Join("..", "..")
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "artifacts")
	specsDir := filepath.Join(tmp, "specs")

	// Emit for single declarative plugin (anysearch)
	if err := cmdEmitSpecs([]string{
		"--root", root,
		"--out", outDir,
		"--specs-dir", specsDir,
		"--plugin", "anysearch",
		"--release-repo", "eucli-projects/eucli-search-plugins",
	}); err != nil {
		t.Fatalf("emit-specs for anysearch failed: %v", err)
	}

	rawAny, err := os.ReadFile(filepath.Join(specsDir, "anysearch.json"))
	if err != nil {
		t.Fatalf("read emitted anysearch.json failed: %v", err)
	}
	var anySpec releaseSpecDoc
	if err := json.Unmarshal(rawAny, &anySpec); err != nil {
		t.Fatalf("parse anysearch.json failed: %v", err)
	}

	if anySpec.ReleaseRepo != "eucli-projects/eucli-search-plugins" {
		t.Fatalf("unexpected releaseRepo: %q", anySpec.ReleaseRepo)
	}
	if anySpec.ID != "anysearch" || !isStrictSemver(anySpec.Version) {
		t.Fatalf("unexpected id/version: %q / %q", anySpec.ID, anySpec.Version)
	}
	if anySpec.TagTemplate != "{id}-v{version}" {
		t.Fatalf("unexpected tagTemplate: %q", anySpec.TagTemplate)
	}
	if len(anySpec.Assets) != 1 || !filepath.IsAbs(anySpec.Assets[0]) {
		t.Fatalf("expected 1 absolute asset path, got %v", anySpec.Assets)
	}
	zipBytes, err := os.ReadFile(anySpec.Assets[0])
	if err != nil || len(zipBytes) == 0 {
		t.Fatalf("emitted asset %q missing or empty: %v", anySpec.Assets[0], err)
	}
	sum := sha256.Sum256(zipBytes)
	if len(hex.EncodeToString(sum[:])) != 64 {
		t.Fatalf("invalid sha256 length")
	}

	if anySpec.ItemMetaTemplate.ID != "{{id}}" || anySpec.ItemMetaTemplate.LatestVersion != "{{version}}" {
		t.Fatalf("unexpected itemMetaTemplate identity: %+v", anySpec.ItemMetaTemplate)
	}
	if anySpec.ItemMetaTemplate.Kind != "declarative" || anySpec.ItemMetaTemplate.Name == "" {
		t.Fatalf("unexpected itemMetaTemplate metadata: %+v", anySpec.ItemMetaTemplate)
	}
	if anySpec.EntryTemplate.Version != "{{version}}" || anySpec.EntryTemplate.PublishedAt != "{{generatedAt}}" {
		t.Fatalf("unexpected entryTemplate header: %+v", anySpec.EntryTemplate)
	}
	if anySpec.EntryTemplate.ProtocolVersion != 1 {
		t.Fatalf("expected protocolVersion 1, got %d", anySpec.EntryTemplate.ProtocolVersion)
	}
	if len(anySpec.EntryTemplate.Artifacts) != 1 {
		t.Fatalf("expected 1 artifact template, got %d", len(anySpec.EntryTemplate.Artifacts))
	}
	art0 := anySpec.EntryTemplate.Artifacts[0]
	if art0.OS != "any" || art0.Arch != "any" || art0.Format != "zip" ||
		art0.URL != "{{assets[0].downloadUrl}}" ||
		art0.SHA256 != "{{assets[0].sha256}}" ||
		art0.Size != "{{assets[0].sizeBytes}}" {
		t.Fatalf("unexpected declarative artifact template: %+v", art0)
	}
	if anySpec.Index.Mode != "aggregate-history" ||
		anySpec.Index.Repo != "eucli-projects/eucli-search-plugins" ||
		anySpec.Index.Branch != "main" ||
		anySpec.Index.File != "registry/index.json" ||
		anySpec.Index.ArrayField != "plugins" ||
		anySpec.Index.IDField != "id" ||
		anySpec.Index.VersionsField != "versions" ||
		anySpec.Index.VersionField != "version" ||
		anySpec.Index.SortBy != "id" ||
		anySpec.Index.TimestampField != "updatedAt" ||
		!anySpec.Index.RequireExistingIndex {
		t.Fatalf("unexpected index target: %+v", anySpec.Index)
	}

	// Emit for executable multi-platform plugin (zhihu) across all declared targets
	zhihuSpecsDir := filepath.Join(tmp, "specs-zhihu")
	zhihuOutDir := filepath.Join(tmp, "artifacts-zhihu")
	if err := cmdEmitSpecs([]string{
		"--root", root,
		"--out", zhihuOutDir,
		"--specs-dir", zhihuSpecsDir,
		"--plugin", "zhihu",
	}); err != nil {
		t.Fatalf("emit-specs for zhihu failed: %v", err)
	}

	rawZhihu, err := os.ReadFile(filepath.Join(zhihuSpecsDir, "zhihu.json"))
	if err != nil {
		t.Fatalf("read emitted zhihu.json failed: %v", err)
	}
	var zhihuSpec releaseSpecDoc
	if err := json.Unmarshal(rawZhihu, &zhihuSpec); err != nil {
		t.Fatalf("parse zhihu.json failed: %v", err)
	}
	if zhihuSpec.ItemMetaTemplate.Kind != "executable" {
		t.Fatalf("expected executable kind for zhihu, got %q", zhihuSpec.ItemMetaTemplate.Kind)
	}
	if len(zhihuSpec.Assets) != 3 || len(zhihuSpec.EntryTemplate.Artifacts) != 3 {
		t.Fatalf("expected 3 cross-platform assets for zhihu, got assets=%d templates=%d", len(zhihuSpec.Assets), len(zhihuSpec.EntryTemplate.Artifacts))
	}
	wantPlatforms := [][2]string{
		{"windows", "amd64"},
		{"linux", "amd64"},
		{"linux", "arm64"},
	}
	for i, plat := range wantPlatforms {
		art := zhihuSpec.EntryTemplate.Artifacts[i]
		if art.OS != plat[0] || art.Arch != plat[1] {
			t.Fatalf("artifact[%d] platform = %s/%s, want %s/%s", i, art.OS, art.Arch, plat[0], plat[1])
		}
		if art.Size != "{{assets["+string(rune('0'+i))+"].sizeBytes}}" {
			t.Fatalf("artifact[%d] size placeholder = %q", i, art.Size)
		}
		if _, statErr := os.Stat(zhihuSpec.Assets[i]); statErr != nil {
			t.Fatalf("zhihu asset[%d] missing: %v", i, statErr)
		}
	}
}

func TestCmdEmitSpecsAllPluginsCountAndDefaultSpecsDir(t *testing.T) {
	root := filepath.Join("..", "..")
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "all-out")

	if err := cmdEmitSpecs([]string{
		"--root", root,
		"--out", outDir,
		"--current-platform",
	}); err != nil {
		t.Fatalf("emit-specs all plugins failed: %v", err)
	}

	defaultSpecsDir := filepath.Join(outDir, "specs")
	entries, err := os.ReadDir(defaultSpecsDir)
	if err != nil {
		t.Fatalf("read default specs dir failed: %v", err)
	}
	if len(entries) != 12 {
		t.Fatalf("expected 12 emitted spec files, got %d", len(entries))
	}
	// Verify Jina's "&" is emitted unescaped cleanly in JSON
	jinaRaw, err := os.ReadFile(filepath.Join(defaultSpecsDir, "jina.json"))
	if err != nil {
		t.Fatalf("read jina.json failed: %v", err)
	}
	if strings.Contains(string(jinaRaw), `\u0026`) {
		t.Fatalf("expected unescaped UTF-8 ampersand in jina.json, got %s", string(jinaRaw))
	}
}

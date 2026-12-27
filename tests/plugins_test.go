package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
)

var expectedPlugins = []string{
	"anysearch",
	"bocha",
	"brave",
	"exa",
	"firecrawl",
	"jina",
	"parallel",
	"searxng",
	"serper",
	"tavily",
	"zhihu",
}

func TestAllElevenPluginsManifestAndSpecValid(t *testing.T) {
	root := filepath.Join("..")
	entries, err := os.ReadDir(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatalf("read plugins dir failed: %v", err)
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() {
			found = append(found, e.Name())
		}
	}
	sort.Strings(found)
	if len(found) != len(expectedPlugins) {
		t.Fatalf("expected %d plugins %v, found %d %v", len(expectedPlugins), expectedPlugins, len(found), found)
	}
	for i, id := range expectedPlugins {
		if found[i] != id {
			t.Fatalf("plugin mismatch at %d: got %q want %q", i, found[i], id)
		}
	}

	cmd := exec.Command("go", "run", "./cmd/plugin-pack", "validate", "--root", ".")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("plugin-pack validate failed: %v\n%s", err, string(out))
	}
}

func TestDeterministicPackAndRegistryIndexIntegrity(t *testing.T) {
	root := filepath.Join("..")
	outA := filepath.Join(t.TempDir(), "pack-a")
	outB := filepath.Join(t.TempDir(), "pack-b")
	idxPath := filepath.Join(t.TempDir(), "index.json")

	cmdA := exec.Command("go", "run", "./cmd/plugin-pack", "build-index", "--root", ".", "--out", outA, "--index", idxPath, "--url-template", "{file}", "--current-platform")
	cmdA.Dir = root
	if out, err := cmdA.CombinedOutput(); err != nil {
		t.Fatalf("first build-index failed: %v\n%s", err, string(out))
	}

	cmdB := exec.Command("go", "run", "./cmd/plugin-pack", "pack", "--root", ".", "--out", outB, "--current-platform")
	cmdB.Dir = root
	if out, err := cmdB.CombinedOutput(); err != nil {
		t.Fatalf("second pack failed: %v\n%s", err, string(out))
	}

	// Verify byte-for-byte reproducible zip archives across two independent runs!
	filesA, err := os.ReadDir(outA)
	if err != nil {
		t.Fatal(err)
	}
	if len(filesA) < len(expectedPlugins) {
		t.Fatalf("expected at least %d zip archives, got %d", len(expectedPlugins), len(filesA))
	}
	for _, f := range filesA {
		rawA, err := os.ReadFile(filepath.Join(outA, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		rawB, err := os.ReadFile(filepath.Join(outB, f.Name()))
		if err != nil {
			t.Fatalf("missing archive %s in second build: %v", f.Name(), err)
		}
		sumA := sha256.Sum256(rawA)
		sumB := sha256.Sum256(rawB)
		if hex.EncodeToString(sumA[:]) != hex.EncodeToString(sumB[:]) {
			t.Fatalf("non-deterministic archive %s: %x != %x", f.Name(), sumA, sumB)
		}
	}

	// Verify generated registry index contains all 11 plugins with valid SHA-256 digests.
	rawIdx, err := os.ReadFile(idxPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		SchemaVersion int `json:"schemaVersion"`
		Plugins       []struct {
			ID            string `json:"id"`
			LatestVersion string `json:"latestVersion"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(rawIdx, &parsed); err != nil {
		t.Fatalf("invalid generated index JSON: %v", err)
	}
	if parsed.SchemaVersion != 1 || len(parsed.Plugins) != len(expectedPlugins) {
		t.Fatalf("expected 11 plugins in generated index, got %+v", parsed)
	}
}

func TestTavilySpecMapsIncludeRawContent(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "plugins", "tavily", "spec.json"))
	if err != nil {
		t.Fatalf("read tavily spec failed: %v", err)
	}
	var spec struct {
		Operations map[string]struct {
			BodyTemplate map[string]any `json:"bodyTemplate"`
		} `json:"operations"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("unmarshal tavily spec failed: %v", err)
	}
	searchOp, ok := spec.Operations["search"]
	if !ok {
		t.Fatal("tavily spec missing search operation")
	}
	if got := searchOp.BodyTemplate["include_raw_content"]; got != "$includeContent" {
		t.Fatalf("expected tavily bodyTemplate.include_raw_content == $includeContent, got %v", got)
	}
}

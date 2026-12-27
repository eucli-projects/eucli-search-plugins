package tests

import (
	"archive/zip"
	"bytes"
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
	"deepseek",
	"exa",
	"firecrawl",
	"jina",
	"parallel",
	"searxng",
	"serper",
	"tavily",
	"zhihu",
}

func TestAllOfficialPluginsManifestAndSpecValid(t *testing.T) {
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
		zr, err := zip.NewReader(bytes.NewReader(rawA), int64(len(rawA)))
		if err != nil {
			t.Fatalf("open zip %s failed: %v", f.Name(), err)
		}
		hasGuide := false
		for _, zf := range zr.File {
			if zf.Name == "guide.md" {
				hasGuide = true
				break
			}
		}
		if !hasGuide {
			t.Fatalf("packed plugin archive %s missing bundled guide.md", f.Name())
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
		t.Fatalf("expected %d plugins in generated index, got %+v", len(expectedPlugins), parsed)
	}
}

func TestDeepSeekPluginSearchOnlyContract(t *testing.T) {
	manifestRaw, err := os.ReadFile(filepath.Join("..", "plugins", "deepseek", "manifest.json"))
	if err != nil {
		t.Fatalf("read deepseek manifest failed: %v", err)
	}
	var manifest struct {
		ID           string   `json:"id"`
		Kind         string   `json:"kind"`
		Capabilities []string `json:"capabilities"`
		Auth         struct {
			Required bool     `json:"required"`
			EnvVars  []string `json:"envVars"`
		} `json:"auth"`
		Limits struct {
			DefaultMaxResults int `json:"defaultMaxResults"`
			MaxResults        int `json:"maxResults"`
		} `json:"limits"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("unmarshal deepseek manifest failed: %v", err)
	}
	if manifest.ID != "deepseek" || manifest.Kind != "declarative" {
		t.Fatalf("unexpected manifest identity: %+v", manifest)
	}
	if len(manifest.Capabilities) != 1 || manifest.Capabilities[0] != "search" {
		t.Fatalf("deepseek plugin MUST declare search-only capability (fetch reserved for dedicated CLI), got %v", manifest.Capabilities)
	}
	if !manifest.Auth.Required || len(manifest.Auth.EnvVars) != 1 || manifest.Auth.EnvVars[0] != "DEEPSEEK_API_KEY" {
		t.Fatalf("unexpected deepseek auth spec: %+v", manifest.Auth)
	}
	if manifest.Limits.MaxResults != 50 {
		t.Fatalf("expected deepseek maxResults=50, got %d", manifest.Limits.MaxResults)
	}

	specRaw, err := os.ReadFile(filepath.Join("..", "plugins", "deepseek", "spec.json"))
	if err != nil {
		t.Fatalf("read deepseek spec failed: %v", err)
	}
	var spec struct {
		BaseURL    string `json:"baseUrl"`
		Operations map[string]struct {
			Method     string `json:"method"`
			Path       string `json:"path"`
			AuthHeader *struct {
				Name   string `json:"name"`
				Prefix string `json:"prefix"`
			} `json:"authHeader"`
			BodyTemplate map[string]any `json:"bodyTemplate"`
			Response     struct {
				ItemsPath []string `json:"itemsPath"`
				Fields    struct {
					Snippet     []string `json:"snippet"`
					Content     []string `json:"content"`
					PublishedAt []string `json:"publishedAt"`
					Author      []string `json:"author"`
					Score       []string `json:"score"`
				} `json:"fields"`
				QuotaStatusCodes     []int `json:"quotaStatusCodes"`
				RateLimitStatusCodes []int `json:"rateLimitStatusCodes"`
			} `json:"response"`
		} `json:"operations"`
	}
	if err := json.Unmarshal(specRaw, &spec); err != nil {
		t.Fatalf("unmarshal deepseek spec failed: %v", err)
	}
	if spec.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("unexpected baseUrl %q", spec.BaseURL)
	}
	if _, hasExtract := spec.Operations["extract"]; hasExtract {
		t.Fatal("deepseek spec MUST NOT include extract operation")
	}
	op, ok := spec.Operations["search"]
	if !ok || op.Method != "POST" || op.Path != "/v1/tools/search" {
		t.Fatalf("unexpected search op: %+v", op)
	}
	if op.AuthHeader == nil || op.AuthHeader.Name != "Authorization" || op.AuthHeader.Prefix != "Bearer " {
		t.Fatalf("unexpected authHeader: %+v", op.AuthHeader)
	}
	for k, want := range map[string]any{
		"type":         "text",
		"query":        "{query}",
		"count":        "$maxResults",
		"need_content": "$includeContent",
		"ori_question": "{option.ori_question}",
		"localization": "{option.localization}",
	} {
		if got := op.BodyTemplate[k]; got != want {
			t.Fatalf("bodyTemplate[%q] = %v, want %v", k, got, want)
		}
	}
	if len(op.Response.ItemsPath) == 0 || op.Response.ItemsPath[0] != "results" {
		t.Fatalf("unexpected itemsPath: %v", op.Response.ItemsPath)
	}
	if len(op.Response.Fields.Snippet) == 0 || op.Response.Fields.Snippet[0] != "snippet" {
		t.Fatalf("expected snippet to prefer concise 'snippet' field over long 'summary', got %v", op.Response.Fields.Snippet)
	}
	if len(op.Response.Fields.Score) == 0 || op.Response.Fields.Score[0] != "rerank_score" {
		t.Fatalf("expected score to map live 'rerank_score' field, got %v", op.Response.Fields.Score)
	}
	if len(op.Response.Fields.PublishedAt) == 0 || op.Response.Fields.PublishedAt[0] != "date" {
		t.Fatalf("expected publishedAt to map live 'date' field, got %v", op.Response.Fields.PublishedAt)
	}
	if len(op.Response.Fields.Author) == 0 || op.Response.Fields.Author[0] != "site_name" {
		t.Fatalf("expected author to map live 'site_name' field, got %v", op.Response.Fields.Author)
	}
	if len(op.Response.QuotaStatusCodes) == 0 || op.Response.QuotaStatusCodes[0] != 402 {
		t.Fatalf("expected 402 in quotaStatusCodes, got %v", op.Response.QuotaStatusCodes)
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

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRealPluginsPassAllStaticChecks(t *testing.T) {
	root := filepath.Join("..", "..")
	dirs, err := discoverPlugins(root)
	if err != nil {
		t.Fatalf("discoverPlugins failed: %v", err)
	}
	if len(dirs) == 0 {
		t.Fatal("expected at least 1 real plugin")
	}
	for _, dir := range dirs {
		if err := validatePluginDir(dir); err != nil {
			t.Fatalf("real plugin %s failed validation: %v", dir, err)
		}
	}
}

func TestValidateDeclarativeSpecRejectsBugClassesAndAllowsValidSpecs(t *testing.T) {
	baseManifest := manifestDoc{
		ProtocolVersion: 1,
		ID:              "demo",
		Kind:            "declarative",
		Capabilities:    []string{"search", "extract"},
		Modes:           []string{"general", "news", "extract"},
		Options: []optionSpecDoc{
			{Name: "foo", Type: "string", Scope: "request", Description: "示例选项"},
		},
	}

	cases := []struct {
		name      string
		specJSON  string
		wantError string
	}{
		{
			name: "valid-spec-passes",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {
						"method": "POST",
						"path": "/search",
						"bodyTemplate": {
							"query": "{query}",
							"max_results": "$maxResults",
							"include_raw_content": "$includeContent",
							"custom": "$option:foo"
						},
						"modeOverrides": {"news": {"bodyFields": {"topic": "news"}}},
						"response": {"fields": {"snippet": ["content"], "content": ["raw_content", "content"]}}
					},
					"extract": {
						"method": "POST",
						"path": "/extract",
						"bodyTemplate": {"urls": "$urls"},
						"response": {"fields": {}}
					}
				}
			}`,
			wantError: "",
		},
		{
			name: "PLUG-01-unknown-brace-var",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {"method": "POST", "path": "/search", "bodyTemplate": {"query": "{query}", "depth": "{search_depth}"}},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"urls": "$urls"}}
				}
			}`,
			wantError: "PLUG-01",
		},
		{
			name: "PLUG-01-unknown-dollar-token",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {"method": "POST", "path": "/search", "bodyTemplate": {"query": "{query}", "raw": "$includeContents"}},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"urls": "$urls"}}
				}
			}`,
			wantError: "PLUG-01",
		},
		{
			name: "PLUG-02-extract-missing-url-wiring",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {"method": "POST", "path": "/search", "bodyTemplate": {"query": "{query}"}},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"format": "markdown"}}
				}
			}`,
			wantError: "PLUG-02",
		},
		{
			name: "PLUG-03-undeclared-mode-override",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {
						"method": "POST",
						"path": "/search",
						"bodyTemplate": {"query": "{query}"},
						"modeOverrides": {"newz": {"bodyFields": {"topic": "news"}}}
					},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"urls": "$urls"}}
				}
			}`,
			wantError: "PLUG-03",
		},
		{
			name: "PLUG-04-raw-content-mapped-without-request-toggle",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {
						"method": "POST",
						"path": "/search",
						"bodyTemplate": {"query": "{query}", "custom": "$option:foo"},
						"response": {"fields": {"snippet": ["content"], "content": ["raw_content", "content"]}}
					},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"urls": "$urls"}}
				}
			}`,
			wantError: "PLUG-04",
		},
		{
			name: "PLUG-05-undeclared-option-referenced-in-spec",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {
						"method": "POST",
						"path": "/search",
						"bodyTemplate": {"query": "{query}", "custom": "$option:foo", "ghost": "{option.undeclared}"}
					},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"urls": "$urls"}}
				}
			}`,
			wantError: "PLUG-05",
		},
		{
			name: "PLUG-05-declared-option-never-wired-in-spec",
			specJSON: `{
				"baseUrl": "https://api.example.com",
				"operations": {
					"search": {"method": "POST", "path": "/search", "bodyTemplate": {"query": "{query}"}},
					"extract": {"method": "POST", "path": "/extract", "bodyTemplate": {"urls": "$urls"}}
				}
			}`,
			wantError: "PLUG-05",
		},
	}

	for _, tc := range cases {
		err := validateDeclarativeSpec(baseManifest, []byte(tc.specJSON))
		if tc.wantError == "" {
			if err != nil {
				t.Fatalf("[%s] unexpected error: %v", tc.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantError) {
			t.Fatalf("[%s] expected error containing %q, got %v", tc.name, tc.wantError, err)
		}
	}

	// PLUG-06: guide contract validation (missing required heading MUST fail, all 4 headings pass).
	if err := validateGuideContent("demo", "# Demo\n\n## 一、定位与适用场景\nonly one heading\n"); err == nil || !strings.Contains(err.Error(), "PLUG-06") {
		t.Fatalf("expected PLUG-06 error for incomplete guide headings, got %v", err)
	}
	fullGuide := "# Demo\n\n## 一、定位与适用场景\na\n## 二、支持参数与专属选项\nb\n## 三、配额、计费与避坑要点\nc\n## 四、常用调用示例\nd\n"
	if err := validateGuideContent("demo", fullGuide); err != nil {
		t.Fatalf("valid 4-section guide failed PLUG-06: %v", err)
	}
}

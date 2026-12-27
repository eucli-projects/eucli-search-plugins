package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type declarativeSpecDoc struct {
	BaseURL    string                      `json:"baseUrl"`
	Headers    map[string]string           `json:"headers,omitempty"`
	Operations map[string]declarativeOpDoc `json:"operations"`
}

type declarativeOpDoc struct {
	Method        string                         `json:"method"`
	Path          string                         `json:"path"`
	Headers       map[string]string              `json:"headers,omitempty"`
	QueryParams   []declarativeQueryParam        `json:"queryParams,omitempty"`
	BodyTemplate  map[string]any                 `json:"bodyTemplate,omitempty"`
	ModeOverrides map[string]declarativeOverride `json:"modeOverrides,omitempty"`
	Response      declarativeResponseDoc         `json:"response"`
}

type declarativeQueryParam struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type declarativeOverride struct {
	Path        string                  `json:"path,omitempty"`
	QueryParams []declarativeQueryParam `json:"queryParams,omitempty"`
	BodyFields  map[string]any          `json:"bodyFields,omitempty"`
}

type declarativeResponseDoc struct {
	Fields declarativeFieldMapping `json:"fields"`
}

type declarativeFieldMapping struct {
	Snippet []string `json:"snippet,omitempty"`
	Content []string `json:"content,omitempty"`
}

var allowedBraceVars = map[string]bool{
	"baseUrl": true, "query": true, "url": true,
	"urlEncoded": true, "queryEncoded": true, "mode": true,
	"maxResults": true, "apiKey": true,
	"timeRange": true, "startDate": true, "endDate": true,
	"language": true, "zone": true, "country": true,
	"domain": true, "tag": true, "searchDepth": true, "topic": true,
	"includeContent": true, "includeAnswer": true,
}

var allowedDollarTokens = map[string]bool{
	"$maxResults":     true,
	"$includeContent": true,
	"$includeAnswer":  true,
	"$urls":           true,
}

// validateDeclarativeSpec enforces zero-false-positive protocol v1 static invariants on spec.json.
func validateDeclarativeSpec(m manifestDoc, rawSpec []byte) error {
	var spec declarativeSpecDoc
	if err := json.Unmarshal(rawSpec, &spec); err != nil {
		return fmt.Errorf("声明式插件 %q 的 spec.json 非法: %w", m.ID, err)
	}
	if len(spec.Operations) == 0 {
		return fmt.Errorf("声明式插件 %q 的 spec.json 缺少 operations", m.ID)
	}
	for k, v := range spec.Headers {
		if err := validateBracePlaceholders(m.ID, "headers."+k, v); err != nil {
			return err
		}
	}

	declaredModes := make(map[string]bool, len(m.Modes))
	for _, mode := range m.Modes {
		declaredModes[strings.ToLower(strings.TrimSpace(mode))] = true
	}

	for _, capName := range m.Capabilities {
		if _, ok := spec.Operations[capName]; !ok {
			return fmt.Errorf("PLUG-02: 插件 %q 声明了能力 %q，但 spec.operations 缺少对应操作定义", m.ID, capName)
		}
	}

	for opName, op := range spec.Operations {
		if err := validateDeclarativeOp(m.ID, opName, op, declaredModes); err != nil {
			return err
		}
	}
	return nil
}

func validateDeclarativeOp(pluginID, opName string, op declarativeOpDoc, declaredModes map[string]bool) error {
	if err := validateOpPlaceholders(pluginID, opName, op); err != nil {
		return err
	}
	for modeKey, ov := range op.ModeOverrides {
		if !declaredModes[strings.ToLower(strings.TrimSpace(modeKey))] {
			return fmt.Errorf("PLUG-03: 插件 %q 的 %s.modeOverrides 引用了未在 manifest.modes 中声明的模式 %q", pluginID, opName, modeKey)
		}
		if err := validateBracePlaceholders(pluginID, opName+".modeOverrides."+modeKey+".path", ov.Path); err != nil {
			return err
		}
		for _, qp := range ov.QueryParams {
			if err := validateBracePlaceholders(pluginID, opName+".modeOverrides."+modeKey+".queryParams."+qp.Name, qp.Value); err != nil {
				return err
			}
		}
		if err := validateBodyValue(pluginID, opName+".modeOverrides."+modeKey+".bodyFields", ov.BodyFields); err != nil {
			return err
		}
	}
	if err := validateOpInputWiring(pluginID, opName, op); err != nil {
		return err
	}
	if opName == "search" {
		if err := validateRawContentToggle(pluginID, op); err != nil {
			return err
		}
	}
	return nil
}

func validateOpPlaceholders(pluginID, opName string, op declarativeOpDoc) error {
	if err := validateBracePlaceholders(pluginID, opName+".path", op.Path); err != nil {
		return err
	}
	for k, v := range op.Headers {
		if err := validateBracePlaceholders(pluginID, opName+".headers."+k, v); err != nil {
			return err
		}
	}
	for _, qp := range op.QueryParams {
		if err := validateBracePlaceholders(pluginID, opName+".queryParams."+qp.Name, qp.Value); err != nil {
			return err
		}
	}
	return validateBodyValue(pluginID, opName+".bodyTemplate", op.BodyTemplate)
}

func validateBodyValue(pluginID, ctxPath string, raw any) error {
	switch typed := raw.(type) {
	case string:
		if strings.HasPrefix(typed, "$") {
			if allowedDollarTokens[typed] {
				return nil
			}
			if strings.HasPrefix(typed, "$option:") && strings.TrimSpace(strings.TrimPrefix(typed, "$option:")) != "" {
				return nil
			}
			return fmt.Errorf("PLUG-01: 插件 %q 的 %s 使用了未定义的协议类型占位符 %q", pluginID, ctxPath, typed)
		}
		return validateBracePlaceholders(pluginID, ctxPath, typed)
	case map[string]any:
		for k, v := range typed {
			if err := validateBodyValue(pluginID, ctxPath+"."+k, v); err != nil {
				return err
			}
		}
	case []any:
		for i, elem := range typed {
			if err := validateBodyValue(pluginID, fmt.Sprintf("%s[%d]", ctxPath, i), elem); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBracePlaceholders(pluginID, ctxPath, tpl string) error {
	for i := 0; i < len(tpl); {
		openIdx := strings.IndexByte(tpl[i:], '{')
		if openIdx < 0 {
			break
		}
		rest := tpl[i+openIdx+1:]
		closeIdx := strings.IndexByte(rest, '}')
		if closeIdx < 0 {
			break
		}
		key := rest[:closeIdx]
		if !isAllowedBraceVar(key) {
			return fmt.Errorf("PLUG-01: 插件 %q 的 %s 使用了未定义的模板变量 {%s}", pluginID, ctxPath, key)
		}
		i += openIdx + 1 + closeIdx + 1
	}
	return nil
}

func isAllowedBraceVar(key string) bool {
	if allowedBraceVars[key] {
		return true
	}
	if strings.HasPrefix(key, "option.") && strings.TrimSpace(strings.TrimPrefix(key, "option.")) != "" {
		return true
	}
	if strings.HasPrefix(key, "config.") && strings.TrimSpace(strings.TrimPrefix(key, "config.")) != "" {
		return true
	}
	return false
}

func validateOpInputWiring(pluginID, opName string, op declarativeOpDoc) error {
	tokens := collectOpStringValues(op)
	switch opName {
	case "search":
		if !containsAnyToken(tokens, "{query}", "{queryEncoded}") {
			return fmt.Errorf("PLUG-02: 插件 %q 的 search 操作未在 path/queryParams/bodyTemplate 中绑定 {query} 或 {queryEncoded}", pluginID)
		}
	case "extract":
		if !containsAnyToken(tokens, "$urls", "{url}", "{urlEncoded}") {
			return fmt.Errorf("PLUG-02: 插件 %q 的 extract 操作未在 path/queryParams/bodyTemplate 中绑定 $urls / {url} / {urlEncoded}", pluginID)
		}
	}
	return nil
}

func validateRawContentToggle(pluginID string, op declarativeOpDoc) error {
	snippetSet := make(map[string]bool, len(op.Response.Fields.Snippet))
	for _, s := range op.Response.Fields.Snippet {
		snippetSet[strings.ToLower(strings.TrimSpace(s))] = true
	}
	needsRawToggle := false
	for _, c := range op.Response.Fields.Content {
		lc := strings.ToLower(strings.TrimSpace(c))
		if (strings.Contains(lc, "raw_content") || strings.Contains(lc, "rawcontent")) && !snippetSet[lc] {
			needsRawToggle = true
			break
		}
	}
	if !needsRawToggle {
		return nil
	}
	tokens := collectOpStringValues(op)
	if containsAnyToken(tokens, "$includeContent", "{includeContent}") {
		return nil
	}
	for k := range op.BodyTemplate {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "raw_content") || strings.Contains(lk, "rawcontent") {
			return nil
		}
	}
	for _, qp := range op.QueryParams {
		lk := strings.ToLower(qp.Name)
		if strings.Contains(lk, "raw_content") || strings.Contains(lk, "rawcontent") {
			return nil
		}
	}
	return fmt.Errorf("PLUG-04: 插件 %q 的 search 响应映射了 opt-in 字段 raw_content，但请求模板未绑定 $includeContent / {includeContent} 或 raw_content 请求开关", pluginID)
}

func collectOpStringValues(op declarativeOpDoc) []string {
	vals := []string{op.Path}
	for _, qp := range op.QueryParams {
		vals = append(vals, qp.Value)
	}
	collectAnyStrings(op.BodyTemplate, &vals)
	return vals
}

func collectAnyStrings(raw any, out *[]string) {
	switch typed := raw.(type) {
	case string:
		*out = append(*out, typed)
	case map[string]any:
		for _, v := range typed {
			collectAnyStrings(v, out)
		}
	case []any:
		for _, elem := range typed {
			collectAnyStrings(elem, out)
		}
	}
}

func containsAnyToken(values []string, needles ...string) bool {
	for _, v := range values {
		for _, needle := range needles {
			if strings.Contains(v, needle) {
				return true
			}
		}
	}
	return false
}

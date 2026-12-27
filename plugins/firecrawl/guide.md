# Firecrawl 插件实战指南

## 一、定位与适用场景

Firecrawl 同时具备网页搜索与服务端无头渲染 Markdown 提取能力，特别适合处理客户端 SPA 动态渲染或带基础反爬策略的网页正文提取兜底。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 5，最高 20）、`--lang`、`--country`；配合 `esearch extract` 提取单页 Markdown。
- **插件专属选项**：无额外专属选项；随时可运行 `esearch plugin help firecrawl` 核对。

## 三、配额、计费与避坑要点

- 需配置 `FIRECRAWL_API_KEY`；按积分（Credits）计费，执行 `esearch extract` 时宿主流水线会优先使用免费本地直抓，仅当本地直抓遇到 SPA 空壳或受阻时才降级消耗 Firecrawl 积分。
- 遇到 `402` 积分耗尽或 `429` 限流时自动触发 Key 轮换与冷却保护。

## 四、常用调用示例

```text
esearch search "Next.js App Router caching" -p firecrawl --lang en --country us -n 5
esearch extract "https://docs.example.com/spa-page" -p firecrawl --max-output 8000
```

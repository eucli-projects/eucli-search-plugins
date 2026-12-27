# SearXNG 插件实战指南

## 一、定位与适用场景

SearXNG 是零按次费用的开源自托管元搜索引擎，适合已部署本机或局域网 SearXNG 实例的开发者做完全免费的多源聚合检索与离线隐私优先查询。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`--lang`（`language`）、`--time-range`（`time_range`）。
- **模式自动联动**：`-m news` 自动附带 `categories=news`；`-m academic` 自动附带 `categories=science`。
- **实例地址配置**：默认指向 `http://127.0.0.1:8080`，可通过 `esearch config provider-set searxng --base-url <实例URL>` 永久覆写。
- **插件专属选项**：无额外专属选项；运行 `esearch plugin help searxng` 可随时核对。

## 三、配额、计费与避坑要点

- 完全免 API Key 与按次费用，但目标 SearXNG 实例必须在配置中开启 `search.formats: [html, json]` 否则会返回 `403`。
- 若实例运行在公网并设有限流，遇到 `429` 时宿主会自动将其置入冷却期。

## 四、常用调用示例

```text
esearch config provider-set searxng --base-url "http://127.0.0.1:8080"
esearch search "Linux eBPF tracing tutorial" -p searxng --lang en --time-range month -n 10
```

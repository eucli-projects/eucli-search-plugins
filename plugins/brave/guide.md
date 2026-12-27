# Brave Search 插件实战指南

## 一、定位与适用场景

Brave Search 拥有独立全网网页索引，延迟低、国际英文网页与新闻覆盖广，适合作为多引擎并发融合里的低延迟独立召回源。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 10，最高 20）、`--country`、`--lang`（`search_lang`）、`--time-range`（`freshness`）。
- **模式自动联动**：`-m news` 自动切换至 Brave 专属新闻检索端点 `/res/v1/news/search`。
- **插件专属选项**：无额外专属选项；运行 `esearch plugin help brave` 可随时核对。

## 三、配额、计费与避坑要点

- 需配置 `BRAVE_API_KEY`（通过 `X-Subscription-Token` 头鉴权）。
- 免费或低档订阅有严格 QPS 限制，若并发高频触发 `429`，建议配置多 Key 或配合其他引擎做融合降级。

## 四、常用调用示例

```text
esearch search "Rust async trait stabilization" -p brave --country US --lang en -n 5
esearch search "latest AI chip announcements" -m news -p brave -n 5
```

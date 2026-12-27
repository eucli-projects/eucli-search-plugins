# Serper 插件实战指南

## 一、定位与适用场景

Serper 提供极低延迟的 Google 网页 SERP、Google News 与 **Google Scholar 学术题录**检索，并且能抽取 Google Answer Box 直出答案，是唯一原生覆盖 `scholar` 模式的官方插件。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 10，最高 100）、`--country`（`gl`）、`--lang`（`hl`）。
- **模式自动联动**：`-m news` 自动切换至 `/news`；`-m scholar` 与 `-m academic` 自动切换至 `/scholar`。
- **插件专属选项**：无额外专属选项；随时可运行 `esearch plugin help serper` 核对。

## 三、配额、计费与避坑要点

- 需配置 `SERPER_API_KEY`（通过 `X-API-KEY` 头鉴权）；响应中的 `credits` 字段会自动记录进每次尝试明细。
- 按次消耗 Credit（大条数 `num > 10` 通常消耗双倍 Credit），日常查精准题录保持 `-n 5..10` 最划算。

## 四、常用调用示例

```text
esearch search "Attention Is All You Need citation count" -m scholar -p serper -n 5
esearch search "OpenAI DevDay announcements" -m news -p serper --country us --lang en -n 5
```

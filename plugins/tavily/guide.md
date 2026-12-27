# Tavily 插件实战指南

## 一、定位与适用场景

Tavily 是面向 AI Agent 设计的检索与正文提取引擎，参数体系最完整，原生支持新闻/财经主题、精确起止日期窗口、国家过滤、直接摘要回答（`--include-answer`）与完整原文（`--include-content`），非常适合时效性核查与多源融合互补。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 5，最高 20）、`--search-depth`（`basic` | `advanced`）、`--topic`（`general` | `news` | `finance`）、`--include-answer`、`--include-content`（联动 `include_raw_content`）、`--country`（小写全称如 `united states`）、`--time-range`（`day` | `week` | `month` | `year`）、`--start-date` / `--end-date`（`YYYY-MM-DD`）。
- **模式自动联动**：`-m news` 默认注入 `topic=news`，`-m deep` 默认注入 `search_depth=advanced`；若同时显式指定 `--topic` 或 `--search-depth`，用户显式参数始终优先。
- **插件专属选项**：无额外专属选项；运行 `esearch plugin help tavily` 可随时查看参数表。

## 三、配额、计费与避坑要点

- `search_depth=basic` 消耗 1 Credit，`advanced` 消耗 2 Credits；默认按 `0.008 USD/次` 估算。
- `--time-range` 与 `--start-date`/`--end-date` 在 Tavily 上游互斥，宿主在 `-m auto` 下若检测到显式起止日期会自动抑制 `freshnessHint`，避免冲突报错。
- 命中 `402`/`432` 配额耗尽或 `429` 限流时自动切换下一把已配置 Key 并启用冷却保护。

## 四、常用调用示例

```text
esearch search "NVIDIA quarterly earnings" -m news -p tavily --topic finance --time-range week --include-answer -n 3
esearch search "Go 1.24 release notes" -p tavily --include-content --start-date 2025-01-01 -n 3
esearch extract "https://go.dev/doc/" -p tavily --max-output 4000
```

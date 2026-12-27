# Parallel 插件实战指南

## 一、定位与适用场景

Parallel 专为 AI Agent 检索工作流设计，以“目标意图（`objective`）”驱动高摘录密度片段返回，延迟低、信息压缩比高，适合复杂调研问题与多引擎融合补充。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 8，最高 20）。
- **插件专属选项**：无额外专属选项；可随时运行 `esearch plugin help parallel` 查看最新参数表。

## 三、配额、计费与避坑要点

- 需配置 `PARALLEL_API_KEY`（通过 `x-api-key` 头鉴权）。
- 查询文本直接映射为 `objective`，建议用清晰完整的英文或中文目标句提问而非零散单词。

## 四、常用调用示例

```text
esearch search "Compare Go 1.24 Swiss Tables map performance benchmarks" -p parallel -n 5
esearch search "distributed consensus protocols survey" -m academic -p parallel -n 8
```

# DeepSeek Search 插件实战指南

## 一、定位与适用场景

DeepSeek Search 接入 DeepSeek 官方自研网页搜索引擎（仅专注网页搜索，不包含网页抓取），响应快、中英文质量均衡，单条结果同时附带精简短摘要、高密度长摘要、相关性重排分（`rerank_score`）、发布日期与来源站点名，非常适合高性价比主检索与多源 RRF 融合主力引擎。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 10，最高 50）、`--include-content`（联动官方 `need_content` 返回完整页面正文）。
- **插件专属选项**（推荐带作用域防串味传参）：
  - `--option deepseek.ori_question=<原始问题>`：传入完整上下文问题，显著改善关键词改写后的相关性重排。
  - `--option deepseek.localization=<IP>`：指定本地化优先排序 IP。
- 随时运行 `esearch plugin help deepseek` 查看结构化参数表。

## 三、配额、计费与避坑要点

- 官方定价约 **$0.75 / 1000 次成功调用**（无有效结果不扣费），预付费余额耗尽返回 `402`，宿主会自动识别为配额错误并切换备用 Key 或进入冷却。
- 官方文本搜索接口暂无原生时间区间与国家代码过滤字段；如需严格按日期窗口筛选，建议与 Tavily 并发融合或单指定 Tavily。
- 开启 `--include-content` 时单条正文较长，配合 `--max-output` 控制上下文预算更省 Token。

## 四、常用调用示例

```text
esearch search "Go 1.24 release notes" -p deepseek -n 5
esearch search "DeepSeek V3 architecture" -p deepseek --include-content --option deepseek.ori_question="DeepSeek V3有哪些核心架构特点" --max-output 8000
esearch search "Model Context Protocol" --strategy fused --sources 3 -n 6
```

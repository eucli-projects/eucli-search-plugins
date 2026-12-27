# Exa 插件实战指南

## 一、定位与适用场景

Exa 主打神经语义向量检索，极其擅长查找英文前沿技术文档、arXiv 学术论文、开源代码库与概念相似页面，返回结果自带完整文本、作者、发布日期与每次调用的精确美元成本。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 8，最高 100）、`--start-date`、`--end-date`。
- **模式自动联动**：`-m academic` 自动注入 `category="research paper"`；`-m news` 自动注入 `category="news"`。
- **插件专属选项**：无额外专属选项；可随时运行 `esearch plugin help exa` 核对。

## 三、配额、计费与避坑要点

- 需配置 `EXA_API_KEY`（通过 `x-api-key` 头鉴权）；响应内的 `costDollars.total` 会自动汇总进 `esearch` 的成本统计字段。
- 默认请求已附带页面全文（`contents.text: true`），高条数调用时建议配合 `--max-output` 或 `--compact` 控制体积。

## 四、常用调用示例

```text
esearch search "speculative decoding LLM inference" -m academic -p exa -n 5
esearch search "Kubernetes gateway API migration" -p exa --start-date 2026-01-01 -n 6
```

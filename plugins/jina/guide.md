# Jina Search & Reader 插件实战指南

## 一、定位与适用场景

Jina 集成 s.jina.ai 网页搜索与 r.jina.ai 纯文本/Markdown 正文读取能力，开箱支持免 Key 低频使用，配置 Bearer 密钥后可显著提升并发限额，非常适合轻量级阅读器兜底与英文资料检索。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 5，最高 10）；配合 `esearch extract` 通过 Jina Reader 提取单页纯文本正文。
- **插件专属选项**：无额外专属选项；运行 `esearch plugin help jina` 可随时核对。

## 三、配额、计费与避坑要点

- 匿名免 Key 模式下 RPM 较低，易触发 `429`；高频或生产使用建议配置 `JINA_API_KEY`。
- 宿主已对免 Key 与带 Key 两个桶分别维护独立冷却期，配置密钥后不会受历史匿名限流牵连。

## 四、常用调用示例

```text
esearch search "Model Context Protocol architecture" -p jina -n 5
esearch extract "https://go.dev/doc/" -p jina --max-output 6000
```

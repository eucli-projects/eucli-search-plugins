# Bocha（博查）插件实战指南

## 一、定位与适用场景

博查面向中文互联网与国内资讯做了深度优化，默认开启面向 AI 的长摘要返回，非常适合中文事实核查、国内热点动态与中文技术博客检索。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 8，最高 50）、`--time-range`（映射至 `freshness` 时效过滤）。
- **插件专属选项**：无额外专属选项；可随时运行 `esearch plugin help bocha` 查看最新参数映射。

## 三、配额、计费与避坑要点

- 必须配置 `BOCHA_API_KEY`（或通过 `esearch config provider-set bocha --api-key-file -` 写入）。
- 接口采用业务码 `code == 200` 判成功；命中 `402` 余额不足或 `429` 限流时自动触发 Key 轮换与冷却保护。

## 四、常用调用示例

```text
esearch search "国内大模型最新开源动态" -p bocha --time-range week -n 6
esearch search "国产数据库选型对比" --strategy fused -p bocha,deepseek -n 8
```

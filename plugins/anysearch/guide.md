# AnySearch 插件实战指南

## 一、定位与适用场景

AnySearch 提供实时统一网页与垂直域检索，支持免 Key 试用与多 Key 提额轮换，非常适合中文/英文通用检索、技术代码文档检索与学术论文检索，单次最多支持 100 条高召回结果。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 8，最高 100）、`--domain`（如 `code`、`academic`）、`--tag`（如 `code.doc`）、`--zone`（如 `cn`、`us`）、`--lang`（如 `zh-CN`、`en`）。
- **模式自动联动**：`-m academic` 自动映射 `domain=academic`；显式传入 `--domain` 时优先尊重用户指定值。
- **插件专属选项**：无额外专属选项；随时可运行 `esearch plugin help anysearch` 核对参数表。

## 三、配额、计费与避坑要点

- 虽允许匿名免 Key 请求，但生产或高频场景建议通过 `esearch config provider-set anysearch --api-key-file -` 配置多把逗号分隔 Key 以启用自动轮换。
- 触发 `401`/`403` 或 `429` 时宿主会自动尝试下一把 Key，全部耗尽后进入跨进程阶梯冷却。

## 四、常用调用示例

```text
esearch search "golang context 最佳实践" -p anysearch --domain code --tag code.doc --zone cn --lang zh-CN -n 5
esearch search "transformer attention paper" -m academic -p anysearch -n 8
```

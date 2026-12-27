# Zhihu（知乎搜索）插件实战指南

## 一、定位与适用场景

知乎搜索是原生 Go 可执行插件，自动签名动态请求时间戳，适合检索真实用户评价、避坑经验、技术选型讨论与中文高质量长回答；在 `community` 模式下表现尤为突出，站内模式结果自带赞同数与评论数元数据。

## 二、支持参数与专属选项

- **通用 CLI 参数**：`-n/--max-results`（默认 5；站内搜索自动钳制至最高 10 条，全局搜索最高 20 条）。
- **插件专属选项**（同时支持单次 `--option` 覆盖与持久化 `config provider-set` 配置）：
  - `--option zhihu.zhihuSearchType=zhihu_search`（别名 `site`）：站内问答搜索，附带 `[赞同 N · 评论 M]` 前缀。
  - `--option zhihu.zhihuSearchType=global_search`（别名 `global`）：全局搜索，单次最多返回 20 条。
- 随时运行 `esearch plugin help zhihu` 核对参数与枚举值。

## 三、配额、计费与避坑要点

- 需向知乎开放平台申请 `ZHIHU_ACCESS_SECRET` 并通过 `esearch config provider-set zhihu --api-key-file -` 写入。
- 作为原生可执行插件，安装/更新时会实跑 `hello`/`ready`/`stop` 握手探针；跨平台独立分发 `windows/amd64`、`linux/amd64`、`linux/arm64` 三端二进制。

## 四、常用调用示例

```text
esearch search "机械键盘轴体真实体验避坑" -m community -p zhihu -n 5
esearch search "Go 微服务治理实践" -p zhihu --option zhihu.zhihuSearchType=global_search -n 10
esearch config provider-set zhihu --option zhihuSearchType=global_search
```

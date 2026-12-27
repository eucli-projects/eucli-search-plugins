> 归属：[文档总索引](README.md)

# 插件开发与发布指南

## 一、新增插件约定

1. **声明式插件（推荐优先）**：在 `plugins/<id>/` 下提供 `manifest.json` 与 `spec.json`，跨平台打成 `os: any / arch: any` 通用 ZIP 包。
2. **原生可执行插件**：当供应商需要动态签名、复杂协议或特殊抓取逻辑时，在 `plugins/<id>/` 下提供 `manifest.json` 与零第三方依赖 Go 入口（实现 `protocolVersion: 1` stdio NDJSON 协议），由打包器自动交叉编译为 `windows/amd64`、`linux/amd64`、`linux/arm64` 产物。

## 二、本地验证与打包

`plugin-pack validate` 自动执行六项零误报静态契约校验：`PLUG-01`（协议占位符白名单）、`PLUG-02`（能力与输入绑定一致性）、`PLUG-03`（`modeOverrides` 模式声明核对）、`PLUG-04`（`raw_content` 响应字段与请求开关联动校验）、`PLUG-05`（`manifest.options` 与 `spec.json` 专属选项双向同步校验）与 `PLUG-06`（全插件统一四章节 `guide.md` 实战指南校验）。

```powershell
# 校验全部插件清单与规范
go run ./cmd/plugin-pack validate --root .

# 本地全量打包并生成静态商店索引预览
go run ./cmd/plugin-pack build-index --root . --out dist/plugins --index registry/index.json

# 导出 Layer-1 声明式发布规格到外部临时目录（零源码树污染）
go run ./cmd/plugin-pack emit-specs --root . --out /tmp/plugin-artifacts --specs-dir /tmp/release-specs

# 运行完整测试与静态门禁
go -C .dev-tools run ./cmd/run-actions --root .. verify-fast
```

## 三、单仓两层云端发布（逻辑三层 / 调用 Layer-1 核心引擎）

本仓采用**单仓物理两层（逻辑三层）自包含云端发布架构**：

1. **仓内 Layer-2 领域适配层**：`cmd/plugin-pack emit-specs` 负责全部 12 款插件契约校验、确定性打包与 Layer-1 声明式发布规格生成（落至仓外临时目录，零仓库污染）；`tools/release/publish-plugins.mjs` 负责单插件与批量增量编排。
2. **Layer-1 通用核心发布引擎**：手动工作流 `.github/workflows/release-plugin.yml` 并列检出 `eucli-projects/release-workflows`（版本由 `core_ref` 控制），全权委托 Layer-1 执行 SemVer 递增校验、本仓 GitHub Release 资产上传（标签 `<plugin-id>-v<version>`）、基于 GitHub Contents API 乐观锁与 `409` 重试的 `registry/index.json` 原子提交、失败自动回滚以及发布后远端索引与下载字节数复核。
3. **手动触发与增量保护**：
   - 支持 `plugin_id`（留空为批量全量）、`dry_run`（默认 `true`）、`force`（默认 `false`）与 `core_ref`（默认 `main`）；
   - **单插件模式**：严格交给 Layer-1 校验 `new > remote`，未升版本直接失败（仅显式 `force=true` 允许覆写）；
   - **批量模式**：`dry_run=true` 或 `force=true` 时全量交由 Layer-1 执行；正式非强制发布时先读远端 `registry/index.json` 预检全部插件，遇任一降级立即中止，跳过已发布未变更版本，仅将升版或新增插件逐个原子发布。
   - 如需本地同源预演，可运行 `node tools/release/publish-plugins.mjs --core <release-workflows-dir> --specs-dir <specs-dir> --dry-run --json`。

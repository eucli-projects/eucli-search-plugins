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

# 打包并刷新本仓静态商店索引
go run ./cmd/plugin-pack build-index --root . --out dist/plugins --index registry/index.json

# 运行完整测试与静态门禁
go -C .dev-tools run ./cmd/run-actions --root .. verify-fast
```

## 三、单仓独立云端发版

通过 GitHub Actions 手动触发 `.github/workflows/release-plugin.yml`：
- 先运行全量测试与确定性打包；
- 将插件 ZIP 包及校验和发布至**本仓** GitHub Releases（标签 `<plugin-id>-v<version>`，与 CLI 本体仓完全隔离）；
- 确认资产上传完成后，原子更新本仓 `registry/index.json` 并提交回主分支。

> 归属：[仓库总入口](../README.md)

# 官方搜索供应商插件区

本目录收录 **12 款**面向 `esearch`（`eucli-search`）的官方搜索供应商插件，完全遵守双模插件协议 v1。

| 插件 ID | 形态 | 能力 | 覆盖模式 | 鉴权方式 |
| --- | --- | --- | --- | --- |
| `anysearch` | `declarative` | `search` | `general`, `news`, `academic`, `community`, `deep` | 可选（支持匿名或 `ANYSEARCH_API_KEY`） |
| `tavily` | `declarative` | `search`, `extract` | `general`, `news`, `academic`, `extract`, `deep` | `TAVILY_API_KEY` |
| `deepseek` | `declarative` | `search` | `general`, `news`, `academic`, `community`, `deep` | `DEEPSEEK_API_KEY` |
| `zhihu` | `executable`（原生 Go） | `search` | `community`, `general`, `deep` | `ZHIHU_ACCESS_SECRET` + 动态时间戳 |
| `exa` | `declarative` | `search` | `general`, `news`, `academic`, `deep` | `EXA_API_KEY` |
| `brave` | `declarative` | `search` | `general`, `news`, `deep` | `BRAVE_API_KEY` |
| `serper` | `declarative` | `search` | `general`, `news`, `scholar`, `academic`, `deep` | `SERPER_API_KEY` |
| `searxng` | `declarative` | `search` | `general`, `news`, `academic`, `deep` | 免 Key（自托管实例 `baseUrl`） |
| `firecrawl` | `declarative` | `search`, `extract` | `general`, `news`, `extract`, `deep` | `FIRECRAWL_API_KEY` |
| `jina` | `declarative` | `search`, `extract` | `general`, `academic`, `extract`, `deep` | 可选（免 Key 或 `JINA_API_KEY`） |
| `parallel` | `declarative` | `search` | `general`, `news`, `academic`, `deep` | `PARALLEL_API_KEY` |
| `bocha` | `declarative` | `search` | `general`, `news`, `community`, `deep` | `BOCHA_API_KEY` |

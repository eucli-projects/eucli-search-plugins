> 归属：[仓库总入口](../README.md)

# 官方搜索供应商插件区

本目录收录 **12 款**面向 `esearch`（`eucli-search`）的官方搜索供应商插件，完全遵守双模插件协议 v1。

| 插件 ID | 形态 | 能力 | 覆盖模式 | 鉴权方式 | 实战指南 |
| --- | --- | --- | --- | --- | --- |
| `anysearch` | `declarative` | `search` | `general`, `news`, `academic`, `community`, `deep` | 可选（支持匿名或 `ANYSEARCH_API_KEY`） | [guide.md](anysearch/guide.md) |
| `tavily` | `declarative` | `search`, `extract` | `general`, `news`, `academic`, `extract`, `deep` | `TAVILY_API_KEY` | [guide.md](tavily/guide.md) |
| `deepseek` | `declarative` | `search` | `general`, `news`, `academic`, `community`, `deep` | `DEEPSEEK_API_KEY` | [guide.md](deepseek/guide.md) |
| `zhihu` | `executable`（原生 Go） | `search` | `community`, `general`, `deep` | `ZHIHU_ACCESS_SECRET` + 动态时间戳 | [guide.md](zhihu/guide.md) |
| `exa` | `declarative` | `search` | `general`, `news`, `academic`, `deep` | `EXA_API_KEY` | [guide.md](exa/guide.md) |
| `brave` | `declarative` | `search` | `general`, `news`, `deep` | `BRAVE_API_KEY` | [guide.md](brave/guide.md) |
| `serper` | `declarative` | `search` | `general`, `news`, `scholar`, `academic`, `deep` | `SERPER_API_KEY` | [guide.md](serper/guide.md) |
| `searxng` | `declarative` | `search` | `general`, `news`, `academic`, `deep` | 免 Key（自托管实例 `baseUrl`） | [guide.md](searxng/guide.md) |
| `firecrawl` | `declarative` | `search`, `extract` | `general`, `news`, `extract`, `deep` | `FIRECRAWL_API_KEY` | [guide.md](firecrawl/guide.md) |
| `jina` | `declarative` | `search`, `extract` | `general`, `academic`, `extract`, `deep` | 可选（免 Key 或 `JINA_API_KEY`） | [guide.md](jina/guide.md) |
| `parallel` | `declarative` | `search` | `general`, `news`, `academic`, `deep` | `PARALLEL_API_KEY` | [guide.md](parallel/guide.md) |
| `bocha` | `declarative` | `search` | `general`, `news`, `community`, `deep` | `BOCHA_API_KEY` | [guide.md](bocha/guide.md) |

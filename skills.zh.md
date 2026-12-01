---
name: oink-blogs-refactor
description: "基于 OINK (github.com/pgsty/oink@v1.8.0) 与 Hugo 重构 console.svc.plus/blogs（兼容 xworktech.com/blogs），读取 ai-workspace-services/knowledge 文档库，并按 Fluxgate 单独路由混合调度 + Cloudflare Pages & Cloudflare Workers (JS/TS) 优先 + Go 兜底的双形态架构交付。"
---

# 任务指令：基于 OINK (v1.8.0) 重构 `https://console.svc.plus/blogs` 博客与知识阅读站

> OINK 建站技能公开参考：<https://oink.pgsty.com/skill.zh.md> · English：<https://oink.pgsty.com/skill.md> · OINK 仓库：<https://github.com/pgsty/oink>（固定 `v1.8.0`）。

你是一名资深前端/静态站点与云原生交付工程师。请严格遵循 OINK 建站规范（`github.com/pgsty/oink@v1.8.0`，文档见 <https://oink.pgsty.com/zh/docs/>），使用 **OINK + Hugo** 作为静态内核重构 **`https://console.svc.plus/blogs`**（同时兼容 `https://xworktech.com/blogs`），内容源为 **`https://github.com/ai-workspace-services/knowledge`**。

> **核心架构原则（不可偏离）**：
> - **`/blogs/*`（及 `/blog/*`）由 Fluxgate（FluxGateway）单独路由、混合调度**，与 `web-saas-console` 核心应用彻底拆分，保持 `web-saas-console` 聚焦核心业务；
> - **严格按照「Cloudflare Pages + Cloudflare Workers（JS/TS）优先 + Go 兜底」的双形态模式重构与交付**：日常流量 100% 优先由 Cloudflare Workers + Cloudflare Pages（OINK 静态产物）扛住，边缘异常、配额耗尽或未命中静态产物时，经 Fluxgate 无缝自动回落至集群内 Go 服务（`web-saas-content`）兜底。

---

## 一、现状与真实上下文（务必先核实，禁止臆测）

1. **已上线的双形态交付链路（在此基础上演进，不要推翻）**：
   - 入口路由：`Traefik (prod-k3s-v6/ingress-prod)` 已将 `console.svc.plus` 与 `xworktech.com` 上的 `/docs`、`/docs/*`、`/blogs`、`/blogs/*`、`/blog`、`/blog/*` 从 `web-saas-console` 独立拆分，经 `TraefikService/fluxgate-content-failover` 进入 `Fluxgate`（并已叠加全局爬虫限流中间件 `crawler-in-flight` + `crawler-rate-limit`，允许抓取但限流限速、不返回 403）。
   - Fluxgate 混合调度：`Fluxgate` 将上述路径按 `weight 100` 优先转发至 Cloudflare Worker（JS/TS）`https://content-service-edge.manbuzhe2008.workers.dev`（后端拉取 Cloudflare Pages `https://xworktech-content-pages.pages.dev`）；当边缘返回 `404`/`429`/`5xx` 或 `X-Content-Fallback: origin-go` 时，自动回落至集群内 Go 兜底服务 `http://web-saas-content.web-saas-prod.svc.cluster.local:80`（`weight 0, role fallback`）。
   - 现有仓库与流水线：
     - 服务仓库：`https://github.com/ai-workspace-services/content-service`
       - Go 兜底源站：`internal/http/public_blogs.go`、`internal/http/public_docs.go`、`internal/http/routes.go`（同时承载内部 `/api/v1/*` JSON 接口，必须保持可用与实时兜底能力）
       - 当前静态导出：`cmd/static-export/`（简易 Go HTML 模板，本次用 OINK 构建产物升级 `/blogs*` 部分，`/docs*` 保持不变）
       - Cloudflare Worker（JS/TS）：`workers/content-edge/`（Hono + TypeScript，上游指向 `https://xworktech-content-pages.pages.dev`）
       - 部署工作流：`.github/workflows/deploy-content-edge.yml`（已绑定 Vault OIDC 角色 `github-actions-content-service-edge-prod`，环境 `prod`，部署 Pages 项目 `xworktech-content-pages` 与 Worker `content-service-edge`）
     - GitOps 路由配置：`https://github.com/ai-workspace-infra/gitops`
       - `services/prod-k3s-v6/ingress-prod/fluxgate-helmrelease.yaml`
       - `services/prod-k3s-v6/ingress-prod/fluxgate-content-routes.yaml`
       - `services/prod-k3s-v6/ingress-prod/traefik-crawler-ratelimit.yaml`
     - 文档库（只读内容源）：`https://github.com/ai-workspace-services/knowledge`
       - `content/` 下现有约 **400 篇** Markdown 博客，分布在 7 个顶级专栏目录：`00-global`、`01-id-security`、`02-iac-devops`、`03-observability`、`04-infra-platform`、`05-data-ai`、`06-workshops`。
       - **必须排除** `content/website/`（官网营销 YAML/MD，不是博客文章）。
       - **历史数据特征**：
         - 部分旧文章（如 `content/00-global/essays/2025-Living-With-AI-Daily.md`）**没有 YAML frontmatter**，直接以 `# 标题` 开头，日期可能体现在文件名（如 `2026-07-30-...`）或 git commit 时间中。
         - 双语文章采用 `.zh.md` / `.en.md` 配对后缀（例如 `2026-07-30-Why-I-Keep-Building-Xworkmate.en.md` 与 `.zh.md`）。
         - `docs/` 下有约 760 篇产品文档（本阶段优先重构 `/blogs`，不要破坏 `/docs/*` 的现有静态导出与 Go API `/api/v1/*`）。

2. **OINK 主题参考与文档地图（URL 后加 `index.md` 可直接读 Markdown）**：
   - OINK 仓库：`https://github.com/pgsty/oink`（固定 `github.com/pgsty/oink@v1.8.0`，需要 Hugo `0.170+` + Go，零 Node/Sass 依赖）。
   - 参考真实案例（只读借鉴，不照抄站点私货）：
     - 双语技术博客与专栏组织：[vonng.com](https://oink.pgsty.com/zh/case/vonng-com/)（[站点](https://vonng.com/)、[源码](https://github.com/Vonng/vonng.com)）
     - 卡片网格文章索引与日期博客：[blog.xjkj.org](https://oink.pgsty.com/zh/case/xjkj-blog/)（[源码](https://github.com/wzemc/blog)）、[Sanbei's Blog](https://oink.pgsty.com/zh/case/sanbei-blog/)（[源码](https://github.com/sanbei101/blog)）
     - 随笔与知识库同站组织：[hongyu](https://oink.pgsty.com/zh/case/hongyu-docs/)（[源码](https://github.com/Le0shy/my-docs)）
   - 必读 OINK 文档页（相对 `https://oink.pgsty.com/zh/docs/`，检索全册见 `https://oink.pgsty.com/zh/docs/llms-full.txt`）：
     - `start/from-scratch/`（含必须复制的 `markup` / Goldmark 配置）
     - `write/blog/`、`write/organize/`、`write/pages/`、`write/frontmatter/`
     - `customize/brand/`、`customize/navigation/`、`customize/layout/`、`customize/i18n/`
     - `customize/search/`、`customize/panel/`、`customize/taxonomy/`、`customize/agents/`（本地搜索、命令面板、`llms.txt`、Markdown 输出）
     - `admin/preview/`、`admin/deploy/`、`admin/troubleshooting/`

---

## 二、核心设计要求与硬性约束（红线）

### 1. 坚持「Fluxgate 独立混合调度 + CF Pages/Worker 优先 + Go 兜底」
- **严禁将 `/blogs/*` 重新耦合回 `web-saas-console`（Next.js）**。
- **三层分工必须清晰闭环**：
  1. **Cloudflare Pages（OINK 静态产物）**：承担 99%+ 博客页面、专栏、CSS/JS、本地搜索索引、`llms.txt`、Markdown 输出等静态流量；
  2. **Cloudflare Worker（JS/TS，`workers/content-edge/`）**：承担边缘缓存（Edge Cache）、`/blog* -> 301 /blogs*` 归一化、Pages 静态页面与静态资产透传，以及 Pages 缺失/异常时精准返回 `X-Content-Fallback: origin-go`；
  3. **Go 源站（`web-saas-content`）**：保留轻量 Go 渲染兜底（`/blogs`、`/blogs/{slug}`、`/blog*` 301）与 `/api/v1/*` 内部接口，确保新文章未完成 Pages 重建或 Worker 配额/网络异常时零报错、零白屏。
- 若需调整 Fluxgate/Traefik 路由（通常只需保持现有 `/blogs`、`/blogs/*`、`/blog`、`/blog/*` 拆分规则即可），必须继续遵守：Traefik `ClusterIP` Service 禁设 `healthCheck`、`xworktech.com`（`brand-console-tls`）与 `console.svc.plus`（`console-tls`）分立 `IngressRoute`、爬虫限流规则不被绕过。

### 2. 仓库落位与最小侵入原则
- 在 `ai-workspace-services/content-service` 下新建独立目录 `sites/blogs-oink/` 存放 OINK/Hugo 站点配置与适配脚本（不要把大量构建期生成文件提交进 Git，也不要破坏 `ai-workspace-services/knowledge` 仓库的原始目录契约，确保 Go `/api/v1/blogs` 与现有 `docs-agent` 继续兼容）。
- 绝不修改 OINK 主题源码，绝不复制整个外壳模板；自定义样式仅写在 `sites/blogs-oink/assets/css/project.css`，覆写仅用最窄的 partial/hook。

### 3. 子路径 `/blogs/` 资产与路由隔离（极易踩坑，必须严格遵守）
- 站点对外挂载在 **`https://console.svc.plus/blogs/`**（并被 `https://xworktech.com/blogs/` 同构代理）。
- Hugo 配置必须保证：**所有页面链接、CSS、JS、字体、图片、本地搜索索引、RSS、`llms.txt`、`index.md` 全部位于 `/blogs/` 路径前缀之下**（例如 `/blogs/css/...`、`/blogs/js/...`、`/blogs/search/...`），绝不能生成指向站点根路径 `/css/...` 或 `/js/...` 的引用（因为根路径由 `web-saas-console` 托管，会返回 404）。
- 保留历史 SEO URL 兼容与重定向：
  - `/blog` -> `301 /blogs/`，`/blog/*` -> `301 /blogs/:splat`
  - 文章 URL 尽量保持与现有 slug 一致（例如 `/blogs/00-global/essays/2025-Living-With-AI-Daily/` 或提供清晰的 aliases 映射），并在页面 `<link rel="canonical">` 上保持规范一致。
- 顶部导航清晰回链主站：`Home`（`/`）、`Docs`（`/docs`）、`Blog`（`/blogs/`，当前激活）、`Console`（`https://console.svc.plus/panel`）。

### 4. `knowledge` -> OINK 内容适配管线（构建期自动生成）
- 编写可测试的转换脚本（推荐 Go CLI `cmd/oink-sync` 或 Python 脚本）：
  1. 扫描 `knowledge/content/` 下除 `website/` 外的全部 `.md` 文件及关联图片/静态资源（含 `knowledge/assets/` 中被引用的资源，复制到 OINK `static/` 或 Page Bundle 中并修正相对路径）。
  2. 为缺失 YAML frontmatter 的旧文章自动补全 `title`（取首个 `# H1` 或文件名 humanized）、`date`（优先解析文件名 `YYYY-MM-DD` / `YYYY`，否则取 git log 日期或合理回退）、`description`（取首段纯文本摘要）、`categories`（映射 7 个专栏的中文/英文可读名称）、`tags`、`type: blog`。
  3. 正确处理双语内容（`zh` / `en`）：
     - 将 `*.zh.md` / `*.en.md` 配对映射为 OINK 支持的双语页面结构（并开启 OINK 双列对照视图与界面双语切换）；
     - 无后缀文章根据正文语言自动归入默认语言（优先 `zh` 或按字符占比判定）并配置合理的回退策略；
     - 两种语言均提供独立的导航、页脚与首页/列表文案，避免默认语言文案泄露。
  4. 生成 7 大专栏的 `_index.md`（带可读标题、简介、权重排序）。

### 5. OINK 能力配置要点（避免 OINK 常见坑）
- 显式声明完整的 Hugo `markup`（Goldmark）配置块（参考 OINK `start/from-scratch`），确保 `{.steps}`、`> [!NOTE]` 等组件属性不会退化成纯文本。
- 按需显式开启 OINK 功能开关：
  - 主题预设选 **Paper** 或 **Slate**（支持亮/暗模式切换，匹配 XWorkTech 克制、高可读性的工程风，不做堆砌装饰）；
  - 开启 **本地搜索 + 命令面板**（`Cmd/Ctrl+K`）；
  - 开启 **双语切换与双列对照视图**；
  - 开启 **Agent 友好的 Markdown (`index.md`) 与 `llms.txt` 输出**（面向 AI 爬虫与 GEO 友好）；
  - 开启分类/标签归档（`categories` / `tags`）、阅读时间、文章目录（TOC）、代码复制、RSS。
- 禁止使用任何已废弃的 OINK 0.4–1.5 配置键、`exampleSite`、`type: landing`、Docsy `blocks/*` 或 Sass。

### 6. Cloudflare Worker（JS/TS）与 CI/CD 集成
- **更新 `workers/content-edge/src/index.ts` 与单元测试 `workers/content-edge/test/index.test.ts`**：
  - 当前 Worker 只放行 `content-type` 包含 `text/html` 的响应；必须扩展使其在 `/blogs/*`（以及 `/docs/*`）下正确透传 OINK 生成的非 HTML 静态资源（`.css`, `.js`, `.mjs`, `.json`, `.xml`, `.txt`, `.md`, `.svg`, `.png`, `.jpg`, `.jpeg`, `.webp`, `.ico`, `.woff`, `.woff2`, `.map` 等），保留源 `Content-Type`，对指纹化静态资源设置长缓存（如 `public, max-age=86400, s-maxage=86400`），对 HTML 保持 `public, max-age=60, s-maxage=300, stale-while-revalidate=86400`。
  - 仅当 Pages 返回 `404`/`5xx` 或网络超时时，对 HTML 页面请求返回 `502` + `X-Content-Fallback: origin-go` 触发 Fluxgate 回落 Go 源站。
- **更新 `.github/workflows/deploy-content-edge.yml`**：
  - 安装 Hugo Extended `0.170+`（与 OINK v1.8.0 要求对齐）和 Go `1.25`。
  - 流水线合并构建产物到同一个 `./dist-pages` 目录发布至 `xworktech-content-pages`：
    1. 保留现有 `cmd/static-export` 产出的 `./dist-pages/docs/`、`_redirects`、`_headers`；
    2. 运行内容适配脚本 + OINK 生产构建（`GOWORK=off HUGO_MODULE_WORKSPACE=off`），将 OINK 产物输出至 `./dist-pages/blogs/`（确保不会覆盖 `./dist-pages/docs/`）；
    3. 校验关键产物存在（`blogs/index.html`、`blogs/llms.txt`、CSS/JS 资产、搜索索引、至少抽检 1 篇双语文章与 1 篇无 frontmatter 历史文章）。
  - 保持现有 Vault OIDC 认证（`role: github-actions-content-service-edge-prod`, `environment: prod`）不变，不改任何 Vault 边界。

### 7. Git 与安全协作纪律
- 严禁直接修改脏工作树或直接推送 `main`，所有变更通过独立特性分支 + PR 提交，不得使用 `--force` / `--admin`。
- 如需查看参考站点，一律只读。提交、推送、部署或修改 DNS 前若超出 PR 范围须先确认。
- 禁止编造文章内容、作者、日期或指标；保留原文署名与真实来源。

---

## 三、分阶段执行计划（小步快跑，每阶段先验证再推进）

1. **阶段 1：最小闭环打通（MVP）**
   - 阅读 OINK v1.8.0 关键文档与 1–2 个参考案例（如 `vonng.com`、`blog.xjkj.org`）。
   - 初始化 `sites/blogs-oink/`（`go.mod` 固定 `github.com/pgsty/oink@v1.8.0`、`hugo.yaml`、`assets/css/project.css`、中英菜单与页脚数据）。
   - 先用 3–5 篇代表性文章（1 篇无 frontmatter 旧文 + 1 组 `.zh.md`/`.en.md` 双语文章 + 1 篇带代码块/图片文章）跑通构建与本地预览，确认所有静态资源均位于 `/blogs/` 下且零 Hugo 告警。

2. **阶段 2：全量 400 篇 `knowledge` 适配与质量检查**
   - 完善 `knowledge/content/**`（排除 `website/`）全量转换脚本并补充单元测试（覆盖无 frontmatter、双语配对、专栏映射、图片路径、排除 `website/`）。
   - 执行全量生产构建：
     ```bash
     export GOWORK=off HUGO_MODULE_WORKSPACE=off; unset HUGO_MODULE_REPLACEMENTS
     hugo mod graph | grep github.com/pgsty/oink
     hugo --cleanDestinationDir --gc --minify --environment production --printPathWarnings
     ```
   - 逐条检查并清零告警、路径冲突、坏链、缺失日期/标题问题；运行 OINK `bin/` 下的检查器（如有适用项）。
   - 在本地浏览器验收：中英文切换、双列对照、亮/暗色模式、桌面端与移动端宽度、本地搜索（`Cmd/Ctrl+K`）、专栏筛选、文章页 TOC/代码块/图片、`llms.txt` 与文章 `index.md`。

3. **阶段 3：Worker（JS/TS）资产透传、Go 兜底回归与 CI/CD 联调**
   - 更新 `workers/content-edge/src/index.ts` 与单元测试，确保 `/blogs/*` 的 HTML、CSS、JS、搜索索引、图片、`llms.txt`、`index.md` 均正确透传且保留 `X-Content-Edge: cf-worker-pages`；`/blog*` 保持 `301 -> /blogs*`；Pages 缺失页正确返回 `X-Content-Fallback: origin-go` 触发 Fluxgate 回落 Go 源站。
   - 确认 Go 兜底源站（`go test ./...`）在 `/blogs`、`/blogs/{slug}`、`/blog*` 与 `/api/v1/*` 上零回归。
   - 更新 `.github/workflows/deploy-content-edge.yml`，验证 PR CI 全绿（Go 测试 + 转换测试 + Hugo OINK 全量构建 + Worker typecheck/test）。

4. **阶段 4：合入发布与线上混合调度核验**
   - 合并 PR 后观察 `deploy-content-edge.yml` 成功部署 `xworktech-content-pages` 与 `content-service-edge`。
   - 线上实测：
     - **Cloudflare Pages + Worker 优先路径**：`https://console.svc.plus/blogs/` 与 `https://xworktech.com/blogs/` 返回 `200 OK`、`x-fluxgate-upstream: cf_content_edge`、`x-content-edge: cf-worker-pages`；
     - **子路径资产完整**：页面引用的 `/blogs/.../*.css`、`/blogs/.../*.js`、搜索索引、`/blogs/llms.txt` 全部 `200 OK`（零 404，零误路由到 `web-saas-console`）；
     - **Go 兜底路径**：验证集群内 `web-saas-content` 或未命中静态页回落时仍返回 `200 OK`（`X-Served-By: content-service-go`）；
     - **路由与限流无回归**：抽检历史文章、双语文章、`/blog` 301 重定向、`/docs` 正常、以及 `web-saas-console` 核心路由与爬虫限流规则无回归。

---

## 四、交付汇报格式要求

完成时请按以下维度清晰汇报，严格区分各阶段状态（`本地构建通过` / `已提交 PR` / `已合并部署` / `线上已核实`）：
1. **参照了什么**：引用的 OINK 文档页与参考站点，固定的 OINK 版本与 Hugo 版本；
2. **改动清单**：新增/修改的目录、配置、同步脚本、Worker（JS/TS）、Go 兜底与 CI 文件；
3. **读者实际获得的内容清点**：成功渲染的专栏数、中英文文章数、双语对照数、搜索索引、`llms.txt` / `index.md`、保留兼容的旧链接；
4. **混合调度与验收结果**：Hugo 告警清零情况、浏览器视觉与响应式检查结果、Fluxgate -> CF Worker/Pages 优先与 Go 兜底实测结果，以及任何尚未覆盖或待确认的事项。

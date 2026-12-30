# ModelLens · 镜测

**简体中文** | [English](./README_EN.md)

**ModelLens（镜测）** 是一款单二进制、纯本地运行的 LLM API 渠道检测与评测 Web 工具。面向模型中转站与多协议 API 渠道，一站式提供**流式测速与假流式识别**、基于 **Dubias** 参考库的**模型指纹比对**，以及 **2D 动态 SVG / 3D 交互场景绘图评测**，所有密钥与检测数据均严格隔离并保存在本地。

## 界面预览

| 首页 | 检测报告 |
| :---: | :---: |
| ![检测配置与中转站实力榜](docs/screenshots/home.png) | ![测速、模型指纹与基础体检结果](docs/screenshots/report.png) |
| 选择中转站和模型，对比各站最近一次实测表现。 | 查看首字延迟、输出速度、指纹匹配和绘图结果。 |
| **高级测试** | **巡检计划** |
| ![四项专项测试与历史记录](docs/screenshots/advanced.png) | ![巡检计划创建入口](docs/screenshots/schedules.png) |
| 按需核验词表、长上下文推理、约束遵循和多轮修改。 | 定期抽测中转站，跟踪延迟和模型匹配结果的变化。 |

---

## 核心特性

### 1. 多协议渠道管理与智能粘贴
- **三协议原生直连**：支持 `OpenAI Chat Completions`（`/v1/chat/completions`）、`OpenAI Responses`（`/v1/responses`）与 `Anthropic Messages`（`/v1/messages`，支持 `x-api-key` 与 `Bearer` 鉴权切换）。
- **智能粘贴解析**：直接粘贴论坛分享文本、`.env` 配置、`curl` 命令或 JSON 片段，自动提取 Base URL、API Key（兼容 Base64 编码密钥自动解码）并推断协议与站点名称。
- **连通性工具箱**：支持自动探测三协议可用端点、一键拉取模型列表、批量模型存活测试，以及自定义请求头（`customHeaders`）、模型列表路径（`modelsPath`）与对话路径（`chatPath`）。

### 2. 流式测速与假流式检测
- **精细时延拆分**：分别记录正文首字延迟（`TTFT Text`）、思考/推理首字延迟（`TTFT Think`）、思考耗时、正文输出耗时、总耗时与实际输出吞吐（`TPS`），支持 1–5 轮多轮采样取均值。
- **16 段节奏直方图与假流式判定**：将 SSE chunk 到达时间映射到 16-bin 节奏柱状图（Cadence Sparkline），自动识别缓冲式集中吐字、超长静默间隔（Gap）或极少量分片突发（Burst）等典型假流式异常。

### 3. 模型指纹比对（Powered by Dubias）
- **Dubias 参考库集成**：内置 [`github.com/Ikaleio/dubias/sdk/go`](https://github.com/Ikaleio/dubias) 检测引擎，服务启动时自动在后台预热参考库（缓存至本地 `lmfpd-data.bin`），支持在设置页一键同步最新版本。
- **目标模型**：首页按中转站的模型 ID 自动匹配参考库，支持多层路由、日期和思考强度后缀。可直接点选卡片或在「更多模型」中搜索。未识别时须手动选择；选择「其他 / 未收录模型」会跳过专属与指纹基准，不影响测速。
- **多轮多语种随机数字挑战**：并行发起 1–3 轮多语种随机数字生成挑战，流式实时回传进度并在达标时早停截断，输出候选模型与家族概率排行、期望基准模型匹配度，以及 `与宣称一致 / 疑似路由替换 / 部分样本排行` 判定结论。
- **Tokenizer 核验与思考强度控制**：可选轻量级 Tokenizer `prompt_tokens` 合理性检查；支持 `default / off / low / medium / high / xhigh` 六档思考强度配置，并提供指纹采样低思考保护（`fpForceLow`），避免推理阶段消耗过多额度。

### 4. 2D 动态 SVG 与 3D 交互绘图评测
- **双题库模式**：
  - **经典模式**：经典的「鹈鹕骑自行车（Pelican on a bicycle）」基准测试。
  - **随机组合题库**：由 **24 个主体 × 18 种动作 × 18 个场景 = 7,776 种**组合随机抽题，有效防缓存、防背题。
- **安全净化与沙盒渲染**：2D SVG 自动清洗 `<script>`、`<foreignObject>`、事件属性及外部链接，规范化 `viewBox` 并统计矢量节点数；3D 模式生成自包含 HTML5 Canvas / CSS 3D 可拖拽旋转场景。
- **两阶段异步执行与独立重试**：测速与指纹完成即立刻进入报告页，2D/3D 绘图在后台异步生成并增量回写；报告页支持针对 2D 或 3D 单独重试、降思考强度重试或换题重绘。

### 5. 实时 SSE 流水线、多记录对比与本地工具链

- **巡检计划（v0.6.7）**：在 `/schedules` 添加多个中转站与模型，按间隔、每日多个时刻或五段 Cron 执行。预览采用服务器当地时间，每轮按顺序检测各目标，编辑计划保留历史。可配置指纹、体检、工具与高级专项；知识时效和原生音频只在 GPT 6.3 Astra 目标上执行。
- **异常推送**：按目标统计连续异常次数，通过 Webhook、飞书、Telegram 或 Bark 发送通知。可先发送测试告警。推送密钥保存在本机数据库中，请保护数据目录及备份。
- **GPT 6.3 Astra 专属**：选择该目标后自动勾选两项，可手动取消。知识时效核验按月随机抽题，检查四项事实与一次边界弃答；结果只能估计知识范围，不能证明是否联网。原生音频核验（v0.6.5）通过 Chat Completions 或 Responses 发送随机合成的 5 秒 WAV（Anthropic 协议跳过）。报告可回放原音，核对三组各有几声、音高如何变化，以及哪一组的单音更长。
- **交互式原理指南**：在「原理」页（`/principles`）分步查看 13 项测试的动画，切换平面图解与 2.5D 微缩工坊，对照正常与异常示例。
- **实时流式推送**：通过 SSE（`stage`、`sample`、`pelican`、`core_ready`、`pelican_update`、`completed`）实时呈现采样进度与增量更新。
- **检测记录（v0.6.6）**：在 `/records` 搜索、筛选和排序最近 200 条记录，按需显示列。勾选后可对比同一中转站的不同检测、批量删除或导出 CSV / JSON。未勾选时导出当前筛选结果；切换筛选条件不会取消已有选择。
- **完整页面视图**：内置控制台（`/`）、多记录横向对比（`/compare`）、历史记录管理（`/records`）、详细评测报告（`/records/:id`）、渠道管理（`/providers`）与偏好设置（`/settings`）。
- **零 CGO 本地持久化**：采用纯 Go SQLite（`modernc.org/sqlite`，开启 WAL 模式）存储渠道、记录与偏好，支持一键数据库热备份。
- **日志抽屉与密钥脱敏**：内存环形缓冲（最近 1,000 条）+ 按天滚动的 JSONL 日志文件（保留 14 天），自动脱敏 API Key 与 Bearer Token，支持前端按级别/分类/关键词检索与一键下载。
- **本地代理自动探测**：支持 `auto`（自动）/ `on`（开启）/ `custom`（指定地址）/ `off`（直连）。检测系统代理环境变量及常用端口，不扫描 Mihomo 控制端口 `9090`。本机地址自动直连。
- **界面外观定制**：支持 `light / dark / warm` 三套主题、`clean / dots / paper` 三种背景纹理、`compact / comfortable / spacious` 密度切换及 `90% / 100% / 110%` 缩放比例。

---

## 技术栈与架构

| 层级 | 选型 | 说明 |
| --- | --- | --- |
| **后端服务** | Go + `net/http` | 原生标准库路由与 SSE 推送，无重型框架依赖 |
| **静态资源打包** | `//go:embed all:web/dist` | 编译时将前端产物嵌入单个可执行文件，开箱即用 |
| **本地数据库** | `modernc.org/sqlite` | 纯 Go 实现 SQLite，无需 CGO 即可跨平台编译 |
| **指纹引擎** | `github.com/Ikaleio/dubias/sdk/go` | Dubias 官方 Go SDK，本地离线分析 + 在线参考库同步 |
| **前端应用** | React 19 + TypeScript + Vite 6 | SPA 路由、实时 EventSource 订阅、响应式主题系统 |

```text
Browser (React 19 SPA)
  │  HTTP REST + Server-Sent Events (/api/audits/{id}/events)
  ▼
Go Single Binary (net/http + go:embed web/dist)
  ├── Runner ──► Phase 1 (Core): Speed Probe + Dubias Fingerprint ──► SSE core_ready
  │          └── Phase 2 (Async): 2D SVG & 3D HTML Draw Probes   ──► SSE pelican_update
  ├── Provider Client (OpenAI / Responses / Anthropic + Auto Local Proxy)
  ├── Store (modernc.org/sqlite WAL ──► ModelLens-Data/modellens.db)
  └── Logger (Secret-redacted ring buffer + daily JSONL ──► ModelLens-Data/logs/)
```

---

## 快速开始

### 环境要求
- **Go**（见 [`go.mod`](./go.mod)，建议使用最新稳定版 Go）
- **Node.js**（推荐 Node.js 18+ 及 npm）

### 1. 构建前端资源

> **重要提示**：[`main.go`](./main.go) 使用 `//go:embed all:web/dist` 将前端静态资源内嵌到二进制中，因此在执行 `go build` 或 `go run .` 之前，**必须先构建 `web/dist`**。

```bash
cd web
npm install
npm run build
cd ..
```

### 2. 编译并运行

```bash
# 如需加速 Go 模块下载（中国大陆网络环境），可设置代理镜像：
# macOS / Linux:
#   export GOPROXY=https://goproxy.cn,direct
# Windows PowerShell:
#   $env:GOPROXY="https://goproxy.cn,direct"

# 方式一：直接运行
go run .

# 方式二：编译为单文件可执行程序
go build -o modellens .
./modellens
# Windows 下可编译为 modellens.exe 并运行 .\modellens.exe
```

启动后在浏览器访问：

```text
http://127.0.0.1:8080
```

---

## 命令行参数与开发模式

### CLI 启动参数

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | HTTP 服务监听地址与端口 |
| `-data-dir` | `~/Documents`（自动隔离） | 数据根目录，程序会自动在其下创建并使用 `ModelLens-Data/` 子目录 |
| `-base-path` | 空 | 外部路径前缀，如 `/modellens`，也可设 `MODELLENS_BASE_PATH` |
| `-auth-user` | 空 | 用户名，也可设 `MODELLENS_AUTH_USER` |
| `-auth-pass` | 空 | 密码，建议通过 `MODELLENS_AUTH_PASS` 提供，避免出现在进程参数中 |

仅当用户名和密码均非空时才启用登录。公网部署请使用受限权限的环境文件，同时设置两项，保持后端监听回环地址。HTTPS 反代可用 `location /modellens/` 配合 `proxy_pass http://127.0.0.1:8080/;`，覆盖 `Host`、`X-Real-IP` 和 `X-Forwarded-Proto`，关闭 `proxy_buffering` 以支持 SSE。未登录时 `/api/health` 仅返回 `{"ok":true}`。

会话默认有效 7 天，勾选「记住此设备」后为 30 天。未指定 `MODELLENS_AUTH_SECRET` 时会自动生成 `ModelLens-Data/.auth_secret`。修改账号、密码或签名密钥并重启会使原会话失效。登录保护不加密 SQLite 数据库，请限制数据目录的访问权限。

**可选双因素认证（TOTP）**：启用密码登录后，在「偏好设置 → 双因素认证」中用手机验证器扫码（本地生成），输入 6 位动态码确认。请离线保存仅显示一次的 8 个恢复码，每个只能用一次。重新生成恢复码需要当前密码和新动态码；关闭时可用恢复码代替动态码。开启或关闭后，其他设备需重新登录。

**SSH 应急重置**：停服，删除 `ModelLens-Data/.totp.json` 后启动；或使用 `-totp-reset` / `MODELLENS_TOTP_RESET=1` 启动一次，随即移除该选项，再登录绑定。重置保留密码登录。TOTP 密钥使用签名密钥加密，切换 `MODELLENS_AUTH_SECRET` 或替换 `.auth_secret` 前请先关闭 TOTP。

示例：

```bash
./modellens -addr 127.0.0.1:9090 -data-dir /path/to/workspace
```

### 前后端热更新开发模式

1. **启动 Go 后端**（监听 `:8080`，前提是已存在一次 `web/dist` 构建产物）：
   ```bash
   go run . -addr 127.0.0.1:8080
   ```
2. **启动 Vite 开发服务器**（监听 `:5173`，自动将 `/api` 代理转发至 `http://127.0.0.1:8080`）：
   ```bash
   cd web
   npm run dev
   ```
3. 浏览器打开 `http://localhost:5173` 即可享受前端热重载，同时后端提供完整 API 与 SSE 流。

---

## 目录结构

```text
.
├── main.go                     # 程序入口、CLI 参数解析、前端静态资源嵌入与服务启动
├── go.mod / go.sum             # Go 模块依赖定义
├── internal/
│   ├── api/                    # HTTP 路由、REST 处理器、SSE 推送与 SPA 回退静态托管
│   ├── config/                 # 数据目录隔离校验（ModelLens-Data/）与默认路径解析
│   ├── logger/                 # 结构化日志、API Key/Bearer 自动脱敏与 14 天按日轮转
│   ├── probe/                  # 测速与假流式分析、Dubias 指纹采样、2D/3D 绘图与 SVG 净化
│   ├── provider/               # OpenAI / Responses / Anthropic 客户端、协议探测与本地代理扫描
│   ├── runner/                 # 两阶段并发评测编排器与 SSE 事件广播
│   └── store/                  # 纯 Go SQLite 数据库迁移、CRUD 与热备份
└── web/
    ├── index.html
    ├── package.json
    ├── vite.config.ts          # Vite 构建与 /api 开发代理配置
    └── src/
        ├── App.tsx             # 顶层状态、客户端路由与 SSE 生命周期管理
        ├── types.ts            # 前后端共享数据模型与常量定义
        ├── api/                # 前端 HTTP API 封装
        ├── components/         # 顶栏、供应商弹窗、日志抽屉、灯箱、绘图等待态等组件
        ├── styles/             # 多主题、纹理、密度与缩放 CSS 变量体系
        ├── utils/              # 智能粘贴解析（含 Base64 解码）、评分与格式化工具
        └── views/              # 控制台、对比、历史、报告、渠道与设置六大视图
```

---

## API 概览

所有后端接口挂载于 `/api` 前缀下：

### 渠道管理与连通性探测
- `GET /api/channels` · `POST /api/channels` · `PUT /api/channels/{id}` · `DELETE /api/channels/{id}` — 渠道增删改查
- `POST /api/channels/detect-protocol` — 自动探测 OpenAI / Responses / Anthropic 协议可用性
- `POST /api/channels/fetch-models` — 拉取渠道 `/models` 模型列表
- `POST /api/channels/test-models` — 批量测试所选模型连通性与延迟

### 实时检测任务（SSE）
- `POST /api/audits` — 创建并启动一次评测任务，返回 `runId`
- `GET /api/audits/{id}/events` — 订阅评测实时 SSE 事件流（`stage`、`sample`、`pelican`、`core_ready`、`pelican_update`、`completed`、`error`、`cancelled`）
- `POST /api/audits/{id}/cancel` — 中止运行中的评测任务

### 评测记录与绘图重试
- `GET /api/records` · `GET /api/records/{id}` — 查询最近检测摘要（最多 200 条，不含绘图和音频）或单条完整报告
- `POST /api/records/batch-delete` — 按 `{"ids":["rec_1","rec_2"]}` 批量删除，返回实际删除条数 `deleted`
- `POST /api/records/{id}/retry-pelican` — 单独重试某条记录的 2D 或 3D 绘图（支持切换思考强度或换题重绘）
- `DELETE /api/records/{id}` · `DELETE /api/records` — 删除单条或清空全部记录

### 设置、指纹库、日志与工具接口
- `GET /api/health` — 健康检查、统计信息与 Dubias 指纹库状态
- `GET /api/settings` · `PUT /api/settings` — 读写外观偏好、代理策略与备份目录
- `POST /api/settings/detect-proxy` — 重新扫描环境变量与本地常见代理端口
- `POST /api/settings/backup` — 执行 SQLite WAL 检查点并导出带时间戳的数据库备份
- `GET /api/fingerprint/models` · `POST /api/fingerprint/sync` — 获取 Dubias 参考模型列表 / 强制同步参考库
- `GET /api/logs` · `GET /api/logs/download` · `DELETE /api/logs` — 查询、下载当日 JSONL 日志或清理日志
- `GET /api/draw/pool` — 获取随机组合绘图题库（主体 / 动作 / 场景）

---

## 本地数据隔离与隐私说明

- **完全本地化存储**：所有 API Key、渠道配置、检测报告与偏好设置均仅保存在本地隔离目录中，默认路径为 `~/Documents/ModelLens-Data`（若 `Documents` 目录不存在则回退至用户主目录或当前目录）。
- **目录结构**：
  - `modellens.db` — SQLite 主数据库（WAL 模式）
  - `lmfpd-data.bin` — Dubias 指纹参考库本地缓存
  - `logs/modellens-YYYY-MM-DD.log` — 按天轮转的 JSONL 运行日志（自动保留最近 14 天）
- **路径安全护栏**：`-data-dir` 与备份目录均强制校验为合法的绝对路径，拒绝 `..` 路径穿越与系统敏感目录，并自动归入独立的 `ModelLens-Data/` 子目录，避免污染原有文件夹。
- **日志凭据脱敏**：所有写入内存缓冲与磁盘日志的记录都会自动对常见 API Key（如 `sk-*`、`sk-ant-*`、`sk-proj-*`、`AIza*`、`xai-*`、`gsk_*`、`cr_*`）及 `Bearer` Token 进行掩码脱敏，防止凭据外泄。
- **网络访问说明**：除向你主动配置的 LLM API 渠道发送直连检测请求，以及按需从 Dubias 官方源（`lm.ikale.io / jsdmirror`）同步指纹参考库外，应用不会向任何第三方遥测服务器上传你的密钥或评测数据。

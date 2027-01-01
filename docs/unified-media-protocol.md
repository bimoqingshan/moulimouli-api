# MouliMouli 统一多模态对外协议与渠道接入规范

本文档定义 `https://api.moulimouli.com` 的**对外唯一接口标准**，以及以后接入任何新渠道供应商时**必须遵循的内部转换与配置流程**。

## 一、核心原则

1. **文本模型**：兼容四套主流厂商协议（OpenAI Chat Completions、OpenAI Responses、Anthropic Messages、Google Gemini）。
2. **非文本模型（图片、视频、音频、音乐、3D）**：对外**每种模态严格只暴露一套标准协议**。无论底层上游是官方、聚合中转还是私有 API，一切路径、鉴权头、请求字段、状态枚举、异步轮询、产物代理和错误结构都必须在网关内部（Task Plugin）完成转换。
3. **禁止污染对外文档**：`/docs` 页面（`web/src/features/docs/reference/`）禁止再为单个供应商或模型家族新增独立协议文档，也禁止在公开文档正文中出现内部供应商名单或「无论底层上游是……」等路由宣传语。旧链接 ID 通过 `legacyOperationAliases` 自动跳转到对应模态的统一文档。

---

## 二、对外唯一协议矩阵

| 模态 | 宿主机协议名 | `models.endpoints` 键 | 对外端点 | 调用模式 |
| --- | --- | --- | --- | --- |
| 文本 | — | `openai` / `openai-response` / `anthropic` / `gemini` | `/v1/chat/completions`、`/v1/responses`、`/v1/messages`、`/v1beta/models/{model}:generateContent` | 同步 / 流式 |
| 图片 | `openai_image` | `image-generation` | `POST /v1/images/generations`、`POST /v1/images/edits`、`GET /v1/images/{id}`、`GET\|HEAD /v1/images/{id}/content?index=N` | 异步任务 |
| 视频 | `openai_video` | `openai-video` | `POST /v1/videos`、`GET /v1/videos/{id}`、`GET\|HEAD /v1/videos/{id}/content` | 异步任务 |
| 音频 | `openai_audio` | `openai-audio` | `POST /v1/audio/generations`、`POST /v1/audio/speech`、`POST /v1/audio/transcriptions`、`POST /v1/audio/translations`、`GET /v1/audio/{id}`、`GET\|HEAD /v1/audio/{id}/content?index=N` | 异步任务 |
| 音乐 | `openai_music` | `openai-music` | `POST /v1/music`、`GET /v1/music/{id}`、`GET\|HEAD /v1/music/{id}/content?index=N` | 异步任务 |
| 3D | `openai_3d` | `openai-3d` | `POST /v1/3d`、`GET /v1/3d/{id}`、`GET\|HEAD /v1/3d/{id}/content?index=N` | 异步任务 |

### 统一响应与状态契约

- **图片（`openai_image`）**：创建返回 `{ id, object: "image", model, status, progress, created_at }`（拒绝 `stream: true`）；查询状态固定为 `queued | in_progress | completed | failed`，完成后返回 `data: [{ index, url: "/v1/images/{id}/content?index={i}", revised_prompt?, ... }]`（不直接内联 `b64_json`），图片统一经 `GET /v1/images/{id}/content?index=N` 代理下载（Bearer 鉴权）。普通 Type 1 / Type 60 渠道由网关包装为 `relay_image` 异步任务。
  - **图片分层 / 图层拆分**：统一支持 `layer_decomposition`（boolean）与 `layer_decomposition_options`（`max_images`: `2–128` 含底图、`text_recognition`: boolean；拆层时允许省略 `prompt`、支持 `size: "auto"`）；响应 `data[]` 统一保留 `size`、`z_index`、`name`、`description`、`bounding_box`、`text_recognition` 等图层元数据。
- **视频（`openai_video`）**：创建返回 `{ id, object: "video", model, status, progress, created_at }`；查询状态固定为 `queued | in_progress | completed | failed`；成片统一经 `GET /v1/videos/{id}/content` 代理下载（Bearer 鉴权）。
  - **首尾帧与尾帧返回**：统一支持 `first_frame`（兼容 `first_frame_image`、`first_frame_url`）、`last_frame`（兼容 `last_frame_image`、`last_frame_url`、`image_tail`）以及 `images: [{ url, role: "first_frame" | "last_frame" | "reference_image" }]`；支持 `return_last_frame: true` 时在完成态响应中返回 `last_frame_url`。
  - **样片模式**：统一支持 `draft: true`（生成样片）与 `draft_task_id`（基于样片任务网关 `id` 生成正式成片，禁止与 `draft: true` 同传；通过 `originTaskIds` / `ctx.originTasks` 固定原渠道并替换为上游任务 ID）。
- **音频（`openai_audio`）**：四个提交端点均返回 `{ id, object: "audio", model, status, progress, created_at }`（拒绝 `stream_format: "sse"`）；查询状态固定为 `queued | in_progress | completed | failed`。
  - `POST /v1/audio/generations` 的 `mode` 按模型能力支持 `generate`（生成）、`reference`（参考生成）、`separate_audio`（分轨）和 `dub_video`（视频翻配）。翻配使用 `dubbing_config.target_language` 指定目标语言，附加产物由 `include` 指定。
  - 音频生成和语音合成完成后返回 `data: [{ index, audio_url: "/v1/audio/{id}/content?index={i}", format?, duration_ms?, type?, description? }]`。网关将未被插件声明的 `/v1/audio/speech` 模型包装为 `relay_audio` 异步任务。
  - 按需返回的 `video_url`、`subtitles[].url` 和 `subtitles_source[].url` 分别使用同一任务的 `/content?asset=video`、`/content?asset=subtitles&index={i}` 和 `/content?asset=subtitles_source&index={i}`。全部下载支持鉴权的 `GET` 和 `HEAD`，音轨、译文字幕和原文字幕各自从 0 编号。
  - 语音转写（`/v1/audio/transcriptions`）与语音翻译（`/v1/audio/translations`）由网关包装为 `relay_audio` 异步任务，完成后在 `GET /v1/audio/{id}` 返回 `text`、`result`（JSON 响应时）与 `content_url: "/v1/audio/{id}/content"`。
- **音乐（`openai_music`）**：创建返回 `{ id, object: "music", model, status, progress, created_at }`；查询状态固定为 `queued | in_progress | completed | failed`，完成后返回 `data: [{ index, id?, title?, audio_url: "/v1/music/{id}/content?index={i}", image_url?, duration?, lyrics? }]`；音轨统一经 `GET /v1/music/{id}/content?index=N` 代理下载。
- **3D（`openai_3d`）**：创建返回 `{ id, object: "3d", model, status, progress, created_at }`；查询状态固定为 `queued | in_progress | completed | failed`，完成后返回 `data: [{ index, url: "/v1/3d/{id}/content?index={i}", format?, kind?, preview_url?, metadata? }]`；网格与预览产物统一经 `GET /v1/3d/{id}/content?index=N` 代理下载。

---

## 三、新渠道供应商接入 SOP（强制执行）

下次接入任何新渠道供应商时，严格按以下步骤执行：

### 步骤 1：判断接入方式

- **纯文本模型**（OpenAI / Anthropic / Gemini 兼容）：直接创建标准渠道（Type 1 / 14 / 24 / 60）。
- **标准 OpenAI 兼容图片 / TTS / STT / 翻译**（且上游响应完全符合 OpenAI 标准）：可使用 Type 1 / Type 60 渠道（`relay/channel/newapi/adaptor.go` 已支持音频转发）。
- **任何非标准字段、非标准路径、自定义鉴权头或异步轮询的非文本模型**（图片、视频、音频、音乐）：**必须编写 Task Plugin 适配器**，放在 `plugins/suppliers/<supplier-key>/plugin.js`（**不要**放进上游 `plugins/tasks/`，也**不要**在 `plugins/` 下创建 `.md` / README 文件）。

### 步骤 2：编写适配器插件 `plugins/suppliers/<key>/plugin.js`

- 使用 `apiVersion: 1`，声明准确的 `baseUrl`、`models`、`fetchMode: "per_task"`。
- `meta.protocols` **必须**只声明目标统一宿主协议：`"openai_image"` / `"openai_video"` / `"openai_audio"` / `"openai_music"`。
- 在 `decodeRequest`、`buildSubmitRequest`、`parseSubmitResponse`、`buildQueryRequest`、`parseTaskResult`、`listArtifacts`、`buildContentRequest`、`render` 内吞掉全部供应商差异：
  - **路径差异**：如 `/api/v3/tts/create`、`/v1/images/edits`、`/api/v1/tools/enhance-video-generative`、`/v1/music` 等全部封装在插件内。
  - **异步/同步差异**：图片与音频如果是异步上游，直接返回 `taskId`（宿主会自动内部轮询至终态）；如果是同步上游，返回 `immediate: { status: "SUCCESS", progress: "100%" }`。
  - **鉴权差异**：如 `X-Api-Key`、`Authorization: Bearer` 等在 `buildSubmitRequest` / `buildQueryRequest` 内部组装。
  - **多产物差异**：音乐多音轨使用 `audio-0`、`audio-1`... 作为 `listArtifacts` key（`type: "audio"`），由 `/v1/music/:task_id/content?index=N` 统一代理。
  - **图片计费安全**：`extractUsageOnComplete` 必须基于真实图片载荷（`max(urlCount, b64Count)`）返回 `image_count`，不得直接数数组长度。
  - **元数据文案**：`usageSchema` 数值字段的 `description` 必须是「计费对象 + 单价」（如 `视频生成单价`、`图片生成单价`、`音频生成单价`、`音乐生成单价`），无币种数字、无句尾标点。

### 步骤 3：配置计费表达式（严禁 `fixed(...)`）

Type-61 插件渠道计费**禁止**使用 `fixed(...)` 函数，必须在 `billing_setting.plugin_billing_expr` 中以 `<pluginKey>::<model>` 为键编写 `u(...)` 表达式，直接返回 USD 金额：

- 按次计费示例：`tier("request", u("count") * 0.107143)`
- 按张计费示例：`tier("image", u("image_count") * 0.021429)`
- 分辨率分档示例：`u("resolution") == "1080p" ? tier("1080p", u("count") * 0.13) : u("resolution") == "480p" ? tier("480p", u("count") * 0.04) : tier("request", u("count") * 0.071429)`
- 按秒计费示例：`tier("seconds", u("seconds") * 0.02)`

### 步骤 4：配置渠道、能力与模型元数据

- 通过网关管理 API（`POST /api/plugin/task`）上传并启用插件，确保无 `routing_error` 和 `skipped_routes`。
- 通过网关管理 API（`POST /api/channel/` / `PUT /api/channel/`）创建或更新 Type-61 渠道，设置 `setting.task_plugin_key = "<pluginKey>"`；切勿只改 SQL 而不重建 `abilities` 表。
- 混合渠道（如同时包含文本与音频/音乐的供应商）应按模态拆分为独立渠道（文本保留 Type 60，媒体用 Type 61），复用同一个上游密钥。
- 在 `models` 表中按模态规范填写 `endpoints`：
  - 图片：`{"image-generation": "/v1/images/generations"}`
  - 视频：`{"openai-video": "/v1/videos"}`
  - 音频：`{"openai-audio": "/v1/audio/generations"}`
  - 音乐：`{"openai-music": "/v1/music"}`

### 步骤 5：测试与验收

1. 在 `plugins/supplier_plugins_test.go` 增加该插件的用例（编译、协议 decode、`buildSubmitRequest`、轮询、`listArtifacts`、`extractUsage`）。
2. 如修改了 `pluginkit/` 或 `relaykit/`，分别执行 `GOWORK=off go build ./... && GOWORK=off go test ./...`。
3. 运行 `go test ./router ./controller ./plugins ./pkg/jsplugin ./relay/channel/newapi`。
4. 生产部署前先执行 `pg_dump` 备份，部署后通过无计费参数校验请求（如空 `prompt`）确认路由命中正确插件且返回 400 参数错误（而非 `invalid_api_platform` 或 `model_price_error`）。

---

## 四、生产环境（`155.103.158.108`）渠道映射表

| 供应商 / 渠道 | 渠道类型 | 绑定插件 | 模态 / 对外协议 | 上游 Base URL |
| --- | --- | --- | --- | --- |
| GPT | Type 1 | — | 文本 | `https://direct-api.cangyuansuanli.cn` |
| ALL（文本） | Type 60 | — | 文本 | `https://api.seedance.nz` |
| ALL · 音频 | Type 61 | `seedance-audio` | 音频（`openai_audio`） | `https://api.seedance.nz` |
| Prompt Hubs · 生图 | Type 60 | — | 图片（OpenAI Images 兼容） | `https://console.prompt-hubs.com` |
| 影策中转站 · 视频+生图 | Type 60 | — | 图片（OpenAI Images 兼容） | `https://api.yingce.tv` |
| 卡藏 | Type 60 | — | 图片（OpenAI Images 兼容） | `https://newapi.prompt-hubs.com` |
| 沧元 · 生图 | Type 61 | `cangyuan-image` | 图片（`openai_image`） | `https://direct-api.cangyuansuanli.cn` |
| 沧元 · 视频 | Type 61 | `cangyuan-video` | 视频（`openai_video`） | `https://direct-api.cangyuansuanli.cn` |
| 沧元 · 音频 | Type 61 | `cangyuan-audio` | 音频（`openai_audio`） | `https://direct-api.cangyuansuanli.cn` |
| 沧元 · 音乐 | Type 61 | `cangyuan-music` | 音乐（`openai_music`） | `https://direct-api.cangyuansuanli.cn` |
| 沧元 · 3D | Type 61 | `cangyuan-3d` | 3D（`openai_3d`） | `https://direct-api.cangyuansuanli.cn` |
| 源点 · 视频 | Type 61 | `tack2ai-video` | 视频（`openai_video`） | `https://ai.tack2ai.cn` |
| 源点 · 生图 | Type 61 | `tack2ai-image` | 图片（`openai_image`） | `https://ai.tack2ai.cn` |
| 源点 · 音频 | Type 61 | `tack2ai-audio` | 音频（`openai_audio`） | `https://ai.tack2ai.cn` |
| 火山MediaKit | Type 61 | `volcengine-mediakit` | 视频（`openai_video`） | `https://mediakit.cn-beijing.volces.com` |
| YuxiBox | Type 61 | `yuxibox-video` | 视频（`openai_video`） | `https://yuxibox.xyz` |
| 可美 · 文本 | Type 60 | — | 文本 / 向量 | `https://token.xinhankr.com` |
| 可美 · 视频 | Type 61 | `kemei-video` | 视频（`openai_video`） | `https://token.xinhankr.com` |
| 可美 · 生图 | Type 61 | `kemei-image` | 图片（`openai_image`） | `https://token.xinhankr.com` |
| 可美 · 音频 | Type 61 | `kemei-audio` | 音频生成（`/v1/audio/generations`） | `https://token.xinhankr.com` |
| 可美 · 音频（TTS） | Type 60 | — | 语音合成（`/v1/audio/speech`） | `https://token.xinhankr.com` |
| 米粒 | Type 61 | `mili-video` | 视频（`openai_video`） | `https://miliapi.com` |

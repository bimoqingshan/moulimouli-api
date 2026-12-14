# Volcengine Ark · Seedance 2.5

## Seedance 统一视频请求

**创建** `POST /v1/videos` · JSON · `Authorization: Bearer $API_KEY`。标准模型 `doubao-seedance-2-5-260628` 支持本页列明的顶层参数。模型及具体操作仍需该视频插件声明支持。该入口把响应包装为 OpenAI Video task schema。原生 Ark body 与查询响应不同，见下节。

```bash
curl --fail-with-body "$BASE_URL/v1/videos" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedance-2-5-260628","prompt":"雨夜霓虹街道，稳定的横向电影镜头","seconds":8,"size":"1280x720","ratio":"16:9","resolution":"720p","generate_audio":true,"watermark":false,"output_format":"mp4"}'
```

| 字段 | 类型 | 必填 | 默认值、取值、转换及验证 |
|---|---|---|---|
| `model` | string | 是 | 启用的 Seedance 视频模型或 Endpoint 映射。标准示例模型如左。Flash 型号有更窄的分辨率范围。 |
| `prompt` | string | 文生任务必填 | 插件将其转换为 Ark `{type:"text",text}` 内容。 |
| `seconds` | integer | 按操作 | 标准 Seedance 2.5 可 `4–30` 或 `-1` 自动。视频编辑要求 `-1`。插件对不同模型按其 profile 再验证。 |
| `size` | string | 否 | OpenAI 视频字段 `WIDTHxHEIGHT`，用于推导比例/分辨率；本协议优先直接给 `ratio`、`resolution`。 |
| `ratio` | enum | 否 | `adaptive`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`、`21:9`。由 Seedance 支持范围校验。 |
| `resolution` | enum | 否 | 标准模型 `480p`、`720p`、`1080p`、`4k`；Flash 仅 `480p`、`720p`。Seedance 默认 `720p`。 |
| `generate_audio` | boolean | 否 | 是否生成同步声音。方舟标准默认为 `true`。 |
| `watermark` | boolean | 否 | 是否加水印，默认 `false`。 |
| `output_format` | enum | 否 | Ark 原生允许 `mp4`、`mov`，默认 MP4。 |
| `return_last_frame` | boolean | 否 | 成功结果请求附带末帧 URL。 |
| `draft` | boolean | 否 | 标准 Seedance 2.5 草稿生成。标准模型限制 `480p`。 |
| `omni_reference_task_type` | enum | 否 | `auto`、`reference`、`edit`、`extend`。编辑/延长需视频参考。编辑要求 duration `-1` 与适用比例。 |
| `execution_expires_after` | integer | 否 | 3600–259200 秒，官方默认 172800。 |
| `priority` | integer | 否 | 优先级 0–9。 |
| `safety_identifier` | string | 否 | 最长 64 字符的稳定、非明文用户标识。 |
| `tools` | object[] | 否 | 支持时使用 `[{"type":"web_search"}]`。 |
| `callback_url` | URL | 否 | 当前插件拒绝此字段，应轮询任务。 |
| `stream` | boolean | 否 | 此异步视频接口不通过 SSE 传输成片。 |

尺寸快捷字段与对应原生字段同时传时不要相互矛盾。具体错误会指出 Seedance 参数不符合模型或任务约束。

## 首帧、尾帧、参考素材、视频编辑

顶层统一路由从 Seedance `content` 接受结构化素材。文本、首帧和尾帧按数组顺序给出。参考媒体必须可由 Ark 获取。

```bash
curl --fail-with-body "$BASE_URL/v1/videos" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"海浪缓慢靠近礁石，镜头从远景推进"},{"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example.com/first.jpg"}},{"type":"image_url","role":"last_frame","image_url":{"url":"https://cdn.example.com/last.jpg"}}],"seconds":8,"ratio":"16:9","resolution":"720p"}'
```

| content item | 字段 | 用途和约束 |
|---|---|---|
| 文本 | `{"type":"text","text":"…"}` | 可包含多个有序文本片段。 |
| 图像 | `type: "image_url"`、`image_url.url` | `role` 可为 `first_frame`、`last_frame`、`reference_image`。图片用 https URL 或 Ark 接受的数据 URL，素材数量按所选模型任务限制。 |
| 视频 | `type: "video_url"`、`video_url.url` | `role: "reference_video"`。支持 Ark 可访问的 MP4/MOV 或适用资产 ID。 |
| 音频 | `type: "audio_url"`、`audio_url.url` | `role: "reference_audio"`。音频格式和时长按模型限制。 |
| 草稿续作 | `type: "draft_task"`、`draft_task.id` | 指向本渠道可用的先前 draft task。网关 public ID 会映射为上游 ID。 |

视频编辑或延长需 `omni_reference_task_type` 为相应模式、reference video 及该模式约束的 duration。纯视频引用时，输出尺寸、音频和画面范围受输入素材及模型约束。创建响应里的 ID 是网关任务 ID。

## 统一任务查询及下载

```bash
curl --fail-with-body "$BASE_URL/v1/videos/$VIDEO_ID" -H "Authorization: Bearer $API_KEY"
curl --fail-with-body -L "$BASE_URL/v1/videos/$VIDEO_ID/content" -H "Authorization: Bearer $API_KEY" -o seedance.mp4
```

统一查询返回 OpenAI Video 状态 `queued`、`in_progress`、`completed`、`failed`。失败查看 `error.code` / `error.message`。成功时 content 路由代理视频下载。任务完成前不要请求内容。

## Ark 原生 Content Generation

使用 `POST /doubao/api/v3/contents/generations/tasks` 可直接控制完整 Ark JSON 并解析 Ark 原生响应。不是 `/v1/videos` 包装格式。成功返回 `id`、`model`、`status` 等任务数据；以返回 ID 查询原生任务。

```bash
curl --fail-with-body "$BASE_URL/doubao/api/v3/contents/generations/tasks" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"雨夜霓虹街道，稳定的横向电影镜头"}],"duration":8,"resolution":"720p","ratio":"16:9","generate_audio":true,"watermark":false,"output_format":"mp4"}'
curl --fail-with-body "$BASE_URL/doubao/api/v3/contents/generations/tasks/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

原生路由的任务状态是 Ark `queued`、`running`、`succeeded`、`failed` 等。运行中按返回状态继续查询，成功从原生 content/video URL 读取结果，失败读 `error.code`、`error.message`。不要把原生 `running/succeeded` 当成统一端点的 `in_progress/completed`。完整正式字段和素材约束以 [Ark Content Generation API](https://www.volcengine.com/docs/82379/1520757) 为准。

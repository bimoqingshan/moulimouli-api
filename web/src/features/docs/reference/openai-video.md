# 统一视频 API（Video）

所有视频模型统一通过以下异步任务协议接入。

## 1. 创建任务

`POST /v1/videos` · `Content-Type: application/json`（或 `multipart/form-data`） · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-video-model","prompt":"海面上红色风筝掠过，电影镜头","seconds":5,"ratio":"16:9","resolution":"720p","generate_audio":true,"watermark":false}'
```

### 首尾帧生成

通过 `first_frame` / `last_frame`（或 `images` 对象数组的 `role` 字段）指定起止关键帧，可同时设置 `return_last_frame: true` 在任务完成时返回尾帧图链接 `last_frame_url`。

```bash
curl --fail-with-body "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-video-model","prompt":"镜头从清晨海面缓慢拉升至日落剪影","first_frame":"https://example.com/start.png","last_frame":"https://example.com/end.png","return_last_frame":true,"seconds":5,"resolution":"720p"}'
```

### 样片模式（Draft）

第一步设置 `draft: true` 快速生成低成本样片预览；确认满意后，第二步传入样片任务返回的网关 `id` 作为 `draft_task_id`（不得与 `draft: true` 同时使用），由网关关联原任务生成正式成片。

```bash
# 第一步：生成样片
curl --fail-with-body "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-video-model","prompt":"海面上红色风筝掠过，电影镜头","draft":true,"seconds":5,"ratio":"16:9","resolution":"480p"}'

# 第二步：基于样片任务 ID 生成正式成片
curl --fail-with-body "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-video-model","draft_task_id":"task_01j...","resolution":"1080p"}'
```

### 统一请求字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `model` | string | 是 | 已启用的视频模型 ID 或别名。 |
| `prompt` | string | 文生视频必填 | 视频生成提示词；部分图生、增强或基于 `draft_task_id` 的任务可省略。 |
| `seconds` | integer | 否 | 目标时长（秒），默认由模型决定；允许范围见具体模型说明。 |
| `size` | string | 否 | 像素尺寸（如 `1280x720`）；若与 `ratio` / `resolution` 同时提供须保持一致。 |
| `ratio` | string | 否 | 画幅比例（如 `16:9`、`9:16`、`1:1`、`4:3`、`3:4`、`21:9`、`adaptive`）。 |
| `resolution` | string | 否 | 分辨率档位（如 `480p`、`720p`、`768p`、`1080p`、`2k`、`4k`）。 |
| `first_frame` | string | 否 | 首帧图片 URL 或 Data URL（兼容别名 `first_frame_image`、`first_frame_url`）。 |
| `last_frame` | string | 否 | 尾帧图片 URL 或 Data URL（兼容别名 `last_frame_image`、`last_frame_url`、`image_tail`）。 |
| `return_last_frame` | boolean | 否 | 是否在任务完成后返回尾帧图链接 `last_frame_url`（依模型能力）。 |
| `draft` | boolean | 否 | 是否开启样片模式以快速生成预览视频（依模型能力，不能与 `draft_task_id` 同传）。 |
| `draft_task_id` | string | 否 | 样片任务的网关 `id`，用于基于样片生成正式视频（依模型能力，不能与 `draft: true` 同传）。 |
| `input_reference` | string / file | 否 | 单张参考图快捷字段（URL、Data URL 或 multipart 文件）。 |
| `images` | string[] / object[] | 否 | 参考图片列表；对象形式可带 `{ "url": "...", "role": "first_frame" | "last_frame" | "reference_image" }`。 |
| `videos` | string[] / object[] | 否 | 参考视频或视频增强源视频列表。 |
| `audios` | string[] / object[] | 否 | 参考音频列表。 |
| `generate_audio` | boolean | 否 | 是否同步生成音频（依模型能力）。 |
| `watermark` | boolean | 否 | 是否添加水印。 |
| `metadata` | object | 否 | 仅用于少数模型专属可选扩展参数，不保证透传任意字段。 |

### 创建响应

```json
{
  "id": "task_01j...",
  "object": "video",
  "model": "your-video-model",
  "status": "queued",
  "progress": 0,
  "created_at": 1760000000
}
```

## 2. 查询任务状态

`GET /v1/videos/{id}` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/videos/$VIDEO_ID" \
  -H "Authorization: Bearer $API_KEY"
```

统一状态枚举：`queued`、`in_progress`、`completed`、`failed`。若请求开启了 `return_last_frame: true` 且模型支持，完成后的响应中会包含 `last_frame_url`。失败时检查 `error.code` 与 `error.message`。

## 3. 下载视频内容

任务状态变为 `completed` 后，携带同一网关密钥请求代理端点下载成片：

```bash
curl --fail-with-body -L "$BASE_URL/v1/videos/$VIDEO_ID/content" \
  -H "Authorization: Bearer $API_KEY" \
  -o video.mp4
```

- 网关自动完成鉴权、跳转与字节流代理。
- 请按任务耗时做退避轮询，不要高频轮询或因连接超时盲目重复创建任务。

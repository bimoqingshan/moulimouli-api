# xAI Grok Imagine Video

网关暴露 xAI 原生操作前缀 `/xai/v1/videos`。使用网关 Bearer Key。生成、编辑、延长是不同 body。`grok-imagine-video` 支持编辑及延长，1.5 型号只按模型表开放生成。

## 生成 / 文生 / 图生 / 参考生

```bash
curl --fail-with-body "$BASE_URL/xai/v1/videos/generations" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"grok-imagine-video-1.5","prompt":"A paper lantern drifting across a quiet river at night","duration":8,"resolution":"720p","aspect_ratio":"16:9","generate_audio":true}'
```

| 字段 | 类型 | 必填 | 限制 |
|---|---|---|---|
| `model` | string | 是 | `grok-imagine-video`、`grok-imagine-video-1.5` 或 `grok-imagine-video-1.5-lite`。 |
| `prompt` | string | 文生/参考生必填 | 生成描述。纯首帧图生可省略。 |
| `duration` | integer | 否 | 1–15 秒，默认 8。 |
| `resolution` | enum | 否 | 默认 `480p`。首代模型仅 `480p` / `720p`，1.5 和 lite 也允许 `1080p`。 |
| `aspect_ratio` | enum | 否 | `1:1`、`16:9`、`9:16`、`4:3`、`3:4`、`3:2`、`2:3`、`21:9`、`5:2`。 |
| `image` | URL/data URL/object | 否 | 单图输入。 |
| `reference_images` | object[] | 否 | 每项 `{ "url": "…" }` 或支持的媒体对象。 |
| `last_frame` | URL/object | 否 | 尾帧引导。 |
| `keyframes` | object[] | 否 | 每项 `{ "image": "…", "timestamp_s": number }`。 |
| `reference_audios` | object[] | 否 | 每项含 `voice_id` 或音频 `url`。 |
| `generate_audio` | boolean | 否 | 若所选模型允许控制原生声音，传布尔值。 |

## 编辑视频

```bash
curl --fail-with-body "$BASE_URL/xai/v1/videos/edits" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"grok-imagine-video","video":"https://cdn.example.com/source.mp4","prompt":"Make the sky turn into a vivid sunset"}'
```

`video` 是必填视频 URL 或被支持的媒体输入。源时长至多约 8.7 秒，成功结果保留源时长。编辑仅 `grok-imagine-video`，分辨率不由请求指定，结果上限 720p。

## 延长视频

```bash
curl --fail-with-body "$BASE_URL/xai/v1/videos/extensions" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"grok-imagine-video","video":"https://cdn.example.com/source.mp4","prompt":"Continue the camera movement toward the lighthouse","duration":6}'
```

`duration` 是延长秒数，允许 2–10，默认 6。输入视频最长 15 秒。输出总时长是输入时长加延长时长。编辑、延长仅限 `grok-imagine-video`。

## 查询

创建返回的 `request_id` 用于轮询。`done: true` 表示处理完成，仍需检查 `status`、`error` 和 `video.url`。内容审核可能导致完成但没有视频 URL。

```bash
curl --fail-with-body "$BASE_URL/xai/v1/videos/$REQUEST_ID" -H "Authorization: Bearer $API_KEY"
```

响应含 `request_id`、`status`、`video`（成功时含 `url`）、`duration`、`resolution` 和错误详情。xAI 错误使用自身 error object。生成因 moderation 拦截不等于请求未计费，按供应商账单结果处理。

[xAI 视频 API 官方文档](https://docs.x.ai/developers/model-capabilities/video/generation)

# Google Veo 与 Vertex AI 视频

Google Generative Language 原生 V1beta API 与 Vertex AI 渠道对客户提供的操作不同。调用者使用网关 Key。

## Google Veo

```bash
curl --fail-with-body "$BASE_URL/google/v1beta/models/veo-3.1-generate-preview:predictLongRunning" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"instances":[{"prompt":"A quiet forest stream at dawn"}],"parameters":{"durationSeconds":8,"resolution":"1080p","aspectRatio":"16:9","sampleCount":1,"personGeneration":"allow_adult"}}'
```

`instances` 恰好包含一个生成实例。文生传 `prompt`，图生在 instance 附加 `{ "image": {"inlineData":{"mimeType":"image/png","data":"BASE64"}} }` 或该模型支持的 image URI。

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `{model}` | path string | 是 | `veo-3.1-generate-preview` 等当前渠道启用模型。 |
| `instances` | object[1] | 是 | 本插件只接受恰好一个元素。 |
| `instances[0].prompt` | string | 文生必填 | 提示词。 |
| `instances[0].image` | object | 图生可选 | 图像 MIME 类型和数据须匹配模型。 |
| `parameters.durationSeconds` | integer | 否 | Veo 常见可选值 4、6、8。模型可能只支持部分时长。 |
| `parameters.resolution` | enum | 否 | `720p`、`1080p`、`4k`，按型号能力。 |
| `parameters.aspectRatio` | enum | 否 | 支持时为 `16:9` 或 `9:16`。 |
| `parameters.sampleCount` | integer | 否 | 模型支持的候选数。 |
| `parameters.negativePrompt` | string | 否 | 反向提示。 |
| `parameters.personGeneration` | enum | 否 | Google 模型支持时使用 `dont_allow`、`allow_adult`、`allow_all`。 |

提交响应是 long-running operation，含 `name`、`done`。将 `name` 最后一个 path id 保存为 `$TASK_ID`。此 gateway 插件轮询使用其公开操作格式的 GET endpoint `/google/v1beta/models/{model}/operations/{task_id}`。

```bash
curl --fail-with-body "$BASE_URL/google/v1beta/models/veo-3.1-generate-preview/operations/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

检查 `done`。完成后从 `response` 的生成视频 URI 取结果，按接口返回字段下载。失败时 `error.code`、`error.message` 是操作错误。

## Vertex AI Veo

Vertex 插件将任务接入统一 `/v1/videos` API 和 OpenAI Responses 后台操作，不注册公开 `/vertex-ai/...` native route。Vertex project、location、OAuth 身份由渠道设置。创建请求使用统一 video body。

```bash
curl --fail-with-body "$BASE_URL/v1/videos" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"veo-3.1-generate-preview","prompt":"A quiet forest stream at dawn","seconds":8,"size":"1920x1080","metadata":{"aspectRatio":"16:9"}}'
```

支持 `veo-3.0-generate-001`、`veo-3.0-fast-generate-001`、`veo-3.1-generate-preview`、`veo-3.1-fast-generate-preview` 等插件声明模型。统一入口接受 4/6/8 秒与 720p/1080p/4k，并转换为 Vertex `instances[0]` 与 `parameters`。图像可经 `input_reference`/`image` 转为首帧，要求 JPEG 或 PNG。创建返回 OpenAI Video task ID。使用 `/v1/videos/{id}` 查询，并在完成后用 `/v1/videos/{id}/content` 下载。网关后台用 Vertex `predictLongRunning` 提交及 `fetchPredictOperation` 查询。

插件另接受原生 Gemini Omni 模型 `gemini-omni-1.2-flash`、`gemini-omni-1.1-flash-preview`、`gemini-omni-flash-preview`，但直接访问 Vertex Interactions API。输入是提示词和可选图片，输出通过 `response_format` 指定 video。插件限制 3–15 秒，缺省 8 秒，分辨率为 360p、720p、1080p、4k。Omni 使用 Vertex Interactions API 的 GET 查询和 inline/GCS 视频结果。Omni 不支持经 New API gateway 的转发。

[Google Veo 官方文档](https://cloud.google.com/vertex-ai/generative-ai/docs/model-reference/veo-video-generation)

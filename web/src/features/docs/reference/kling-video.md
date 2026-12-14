# Kling 视频 API

Kling 插件提供 2.x/3.x legacy endpoints 和 Kling 4.0 paths。2.x/3.x 的 body 与 4.0 的 body 不兼容。调用者使用网关 Bearer Key。

## Kling 2.x / 3.x

### 文生

```bash
curl --fail-with-body "$BASE_URL/kling/v1/videos/text2video" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model_name":"kling-v2-6","prompt":"金色麦田中的风吹过麦浪","mode":"std","duration":"5","aspect_ratio":"16:9","sound":"off"}'
```

### 图生

```bash
curl --fail-with-body "$BASE_URL/kling/v1/videos/image2video" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model_name":"kling-v2-6","prompt":"云层缓慢移动","image":"https://cdn.example.com/frame.png","mode":"std","duration":"5"}'
```

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `model_name` | string | 是 | `kling-v2-5-turbo`、`kling-v2-6`、`kling-v3`。实际映射由渠道确定。 |
| `prompt` | string | 文生必填 | 提示词。 |
| `image` | URL 或 file | 图生必填 | 首帧图片。支持的格式由 Kling 接口约束。 |
| `mode` | string | 否 | 插件默认为 `std`。所用模型的允许模式包括 `std`、`pro`，部分支持 `4k`。 |
| `duration` | string/integer | 否 | 插件默认 `5`，要求正整数且不超过 3600，然后由上游按模型再校验。不同模型有不同的合法秒数。 |
| `aspect_ratio` | enum | 文生可选 | 插件将宽高比归一到 `16:9`、`9:16`、`1:1`。图生不由该统一映射设置。 |
| `metadata.sound` | string | 否 | Kling 扩展字段，例如开启原生音频用 `on`，按型号和模式支持范围传递。 |
| `metadata.image_tail` | URL/file | 否 | 适配支持首尾帧的模型扩展。 |
| `metadata.voice_list` | object[] | 否 | 支持参考音色的模型扩展。 |

查询按任务类型使用创建返回的 `data.task_id`。成功后 `task_status` 为完成态并在响应 data 中含视频 URL；处理中继续轮询。

```bash
curl --fail-with-body "$BASE_URL/kling/v1/videos/text2video/$TASK_ID" -H "Authorization: Bearer $API_KEY"
curl --fail-with-body "$BASE_URL/kling/v1/videos/image2video/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

## Kling 4.0

### 文生

```bash
curl --fail-with-body "$BASE_URL/kling/text-to-video/kling-4.0" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"prompt":"海岸公路的无人机镜头","settings":{"duration":8,"aspect_ratio":"16:9","resolution":"720p"},"callback_url":null}'
```

### 首尾帧图生

```bash
curl --fail-with-body "$BASE_URL/kling/image-to-video/kling-4.0" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"contents":[{"type":"prompt","text":"从白天平滑转为日落"},{"type":"first_frame","url":"https://cdn.example.com/day.png"},{"type":"last_frame","url":"https://cdn.example.com/sunset.png"}],"settings":{"duration":8,"resolution":"1080p"}}'
```

图生 `contents[]` 可用 `prompt`、`first_frame` 和 `last_frame` 内容。Omni 路由 `POST /kling/omni-video/kling-4.0` 接受 Kling 内容项及 `feature_video`、`base_video` 或 `element` 等原生素材项。

| 字段 | 类型 | 约束 |
|---|---|---|
| `prompt` | string | 文生提示。 |
| `contents[]` | object[] | Omni/图生原生内容项。图片和视频 URL 需要上游可访问。 |
| `settings.duration` | integer | 3–30 秒。 |
| `settings.resolution` | enum | `720p`、`1080p`。 |
| `settings.aspect_ratio` | enum | 文生支持 `16:9`、`9:16`、`1:1`、`21:9`、`4:3`、`3:4`。 |
| `callback_url`、`options.callback_url` | URL | 网关不支持上游 callback，传入会拒绝。使用轮询。 |

创建响应把网关任务 ID 放在 `data.id`。Kling 4.0 查询以逗号分隔 `task_ids`，查询响应列表在 `data[]`，状态可为 `submitted`、`processing`、`succeeded`、`failed`。

```bash
curl --fail-with-body "$BASE_URL/kling/tasks?task_ids=$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

错误响应包含数字 `code` 和 `message`。HTTP 200 也要检查业务状态。Kling 4.0 插件不接收 callback URL。完整字段依各版官方 API 文档及指定模型。

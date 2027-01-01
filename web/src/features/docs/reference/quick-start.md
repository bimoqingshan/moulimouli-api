# 快速接入

1. 在控制台创建网关 API 密钥。本文的 `$API_KEY` 均指该密钥（兼容 `Authorization: Bearer $API_KEY`、`x-api-key`、`x-goog-api-key`）。厂商密钥、云账号凭据、上游签名与协议转换全部由网关内部完成。
2. 将 `$BASE_URL` 设为页面顶部显示的网关地址（不带 `/v1` 或末尾斜杠）。示例中的 `model` 须与当前密钥可用的模型 ID 或别名一致。
3. **文本大模型**兼容四套主流厂商协议；**图片、视频、音频、音乐、3D**各自对外统一采用一套标准异步任务协议。调用 URL、请求字段、状态枚举和响应结构均保持一致。

```bash
export BASE_URL='https://api.moulimouli.com'
export API_KEY='your-gateway-key'
curl --fail-with-body "$BASE_URL/v1/models" -H "Authorization: Bearer $API_KEY"
```

`data[].id` 为当前密钥可调用的模型列表。

## 协议总览

| 模态 | 对外标准协议 | 端点 | 调用模式 |
| --- | --- | --- | --- |
| 文本 | OpenAI Chat / OpenAI Responses / Anthropic Messages / Google Gemini | `/v1/chat/completions`、`/v1/responses`、`/v1/messages`、`/v1beta/models/{model}:generateContent` | 同步 / 流式 |
| 图片 | 统一 Images API | `POST /v1/images/generations`、`POST /v1/images/edits`、`GET /v1/images/{id}`、`GET /v1/images/{id}/content` | 异步任务（创建 → 轮询 → 下载） |
| 视频 | 统一 Video API | `POST /v1/videos`、`GET /v1/videos/{id}`、`GET /v1/videos/{id}/content` | 异步任务（创建 → 轮询 → 下载） |
| 音频 | 统一 Audio API | `POST /v1/audio/generations`、`POST /v1/audio/speech`、`POST /v1/audio/transcriptions`、`POST /v1/audio/translations`、`GET /v1/audio/{id}`、`GET /v1/audio/{id}/content` | 异步任务（创建 → 轮询 → 下载） |
| 音乐 | 统一 Music API | `POST /v1/music`、`GET /v1/music/{id}`、`GET /v1/music/{id}/content` | 异步任务（创建 → 轮询 → 下载） |
| 3D | 统一 3D API | `POST /v1/3d`、`GET /v1/3d/{id}`、`GET /v1/3d/{id}/content` | 异步任务（创建 → 轮询 → 下载） |

## 错误与重试说明

- 常见 HTTP 状态：`400` 参数或模型能力不匹配、`401` 鉴权失败、`403` 权限或额度不足、`404` 任务或资源不存在、`429` 请求限流、`5xx` 网关或上游异常。
- 异步接口（图片、视频、音频、音乐、3D）HTTP 200 仅代表已接单，请保存返回的 `id`，按同一协议轮询直至 `completed` 或 `failed`。
- 生成请求发生连接超时时，先确认任务是否已创建，避免盲目重复提交造成重复计费。

# 统一音频 API（Audio）

所有音频能力（音频生成、语音合成、语音转写、语音翻译）统一通过以下异步任务协议接入：创建任务 → 轮询状态 → 下载产物内容。

## 1. 创建任务

以下四个提交端点均返回统一的异步任务对象（HTTP `200` 仅代表已受理，不支持 `stream_format: "sse"`）：

```json
{
  "id": "task_01j...",
  "object": "audio",
  "model": "your-audio-model",
  "status": "queued",
  "progress": 0,
  "created_at": 1760000000
}
```

### 音频生成

`POST /v1/audio/generations` · `Content-Type: application/json` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-audio-model","prompt":"雨声渐缓，远处传来温暖的钢琴旋律","format":"wav","sample_rate":44100}'
```

#### 请求字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `model` | string | 是 | 已启用的音频生成模型 ID 或别名。 |
| `prompt` / `input` | string | 是 | 文本描述或待合成内容。 |
| `voice` | string | 否 | 音色 / speaker ID（依模型支持集）。 |
| `format` | enum | 否 | 输出编码格式：`wav`、`mp3`、`pcm`、`ogg_opus`（`opus` 自动映射）。 |
| `sample_rate` | integer | 否 | 采样率（如 `16000`、`24000`、`44100`、`48000`）。 |
| `speed` | number | 否 | 语速倍率（通常 `0.25–4.0`，默认 `1.0`）。 |
| `pitch_rate` | integer | 否 | 音调偏移（`-12` 至 `12`，依模型支持）。 |
| `loudness_rate` | integer | 否 | 响度偏移（`-50` 至 `100`，依模型支持）。 |
| `reference_audios` | string[] / object[] | 否 | 参考音频 URL 或 Data URL（依模型支持上限）。 |
| `reference_images` | string[] / object[] | 否 | 参考图片 URL 或 Data URL（依模型互斥规则）。 |
| `reference_video` | string / string[] | 否 | 参考或翻配视频 URL（依模型支持）。 |
| `mode` | enum | 否 | 任务模式：`generate`（默认）、`separate_audio`（分轨）、`dub_video`（视频翻配）。 |
| `watermark` | boolean | 否 | 是否添加水印。 |

### 语音合成（TTS）

`POST /v1/audio/speech` · `Content-Type: application/json` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/speech" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"tts-1","input":"Good morning. The meeting starts in five minutes.","voice":"alloy","response_format":"mp3","speed":1}'
```

### 语音转写（STT）

`POST /v1/audio/transcriptions` · `multipart/form-data` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/transcriptions" \
  -H "Authorization: Bearer $API_KEY" \
  -F file=@meeting.mp3 \
  -F model=whisper-1 \
  -F response_format=verbose_json \
  -F language=en \
  -F 'timestamp_granularities[]=segment'
```

### 语音翻译

`POST /v1/audio/translations` · `multipart/form-data` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/translations" \
  -H "Authorization: Bearer $API_KEY" \
  -F file=@french-audio.mp3 \
  -F model=whisper-1 \
  -F response_format=json
```

## 2. 查询任务状态

`GET /v1/audio/{id}` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/$AUDIO_ID" \
  -H "Authorization: Bearer $API_KEY"
```

统一状态枚举：`queued`、`in_progress`、`completed`、`failed`。

- **音频生成 / 语音合成**完成后返回 `data[]` 音轨列表：

```json
{
  "id": "task_01j...",
  "object": "audio",
  "model": "your-audio-model",
  "status": "completed",
  "progress": 100,
  "created_at": 1760000000,
  "completed_at": 1760000012,
  "data": [
    {
      "index": 0,
      "audio_url": "/v1/audio/task_01j.../content?index=0",
      "format": "wav"
    }
  ]
}
```

- **语音转写 / 语音翻译**完成后返回 `text`、原始结构化结果 `result`（JSON 响应时）与 `content_url`：

```json
{
  "id": "task_01j...",
  "object": "audio",
  "model": "whisper-1",
  "status": "completed",
  "progress": 100,
  "created_at": 1760000000,
  "completed_at": 1760000008,
  "text": "Good morning, everyone.",
  "result": {
    "text": "Good morning, everyone."
  },
  "content_url": "/v1/audio/task_01j.../content"
}
```

失败时检查 `error.code` 与 `error.message`。

## 3. 下载产物内容

任务状态变为 `completed` 后，携带同一网关密钥请求代理端点下载对应音频字节流或转写结果（默认 `index=0`）：

```bash
curl --fail-with-body -L "$BASE_URL/v1/audio/$AUDIO_ID/content?index=0" \
  -H "Authorization: Bearer $API_KEY" \
  -o output.mp3
```

- 多音轨任务请按 `data[].index` 遍历下载。
- 网关自动完成鉴权、跳转与字节流代理；请按任务耗时做退避轮询，不要高频轮询或因连接超时盲目重复创建任务。

# 统一音频 API（Audio）

音频能力对外统一为以下标准接口，异步任务由网关内部自动轮询完成。

## 1. 音频生成（统一 JSON）

`POST /v1/audio/generations` · `Content-Type: application/json` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-audio-model","prompt":"雨声渐缓，远处传来温暖的钢琴旋律","format":"wav","sample_rate":44100,"response_format":"url"}'
```

### 请求字段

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
| `response_format` | enum | 否 | `url`（默认）或 `b64_json`（网关自动内联 Base64）。 |
| `watermark` | boolean | 否 | 是否添加水印。 |

### 统一响应结构

```json
{
  "id": "task_01j...",
  "object": "audio.generation",
  "model": "your-audio-model",
  "created_at": 1760000000,
  "data": [
    {
      "url": "https://cdn.example.com/output.wav",
      "format": "wav",
      "type": "composite"
    }
  ],
  "usage": {
    "duration_ms": 12500
  }
}
```

## 2. 语音合成（OpenAI SDK 兼容 · 二进制音频流）

`POST /v1/audio/speech` · `Content-Type: application/json` · 成功直接返回音频字节流（非 JSON）。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/speech" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"tts-1","input":"Good morning. The meeting starts in five minutes.","voice":"alloy","response_format":"mp3","speed":1}' \
  --output speech.mp3
```

## 3. 语音转写（STT）

`POST /v1/audio/transcriptions` · `multipart/form-data`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/transcriptions" \
  -H "Authorization: Bearer $API_KEY" \
  -F file=@meeting.mp3 \
  -F model=whisper-1 \
  -F response_format=verbose_json \
  -F language=en \
  -F 'timestamp_granularities[]=segment'
```

## 4. 语音翻译

`POST /v1/audio/translations` · `multipart/form-data`

```bash
curl --fail-with-body "$BASE_URL/v1/audio/translations" \
  -H "Authorization: Bearer $API_KEY" \
  -F file=@french-audio.mp3 \
  -F model=whisper-1 \
  -F response_format=json
```

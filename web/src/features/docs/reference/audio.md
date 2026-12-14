# OpenAI Audio 与 Volcengine SeedAudio

语音合成、文件转写、文件翻译和 SeedAudio Content Generation 是四类协议。每条路径有独立请求/响应类型。

## OpenAI Speech 文本转语音

**请求** `POST /v1/audio/speech` · JSON。成功 body 是音频字节，不是 JSON。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/speech" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"tts-1","input":"Good morning. The meeting starts in five minutes.","voice":"alloy","response_format":"mp3","speed":1}' --output speech.mp3
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `model` | string | 是 | 启用的 TTS 模型。 |
| `input` | string | 是 | 要朗读的文本，长度由上游限制。 |
| `voice` | string | 是 | voice/speaker ID，由该模型定义。 |
| `response_format` | enum | 否 | OpenAI 常见 `mp3`（默认）、`opus`、`aac`、`flac`、`wav`、`pcm`。允许格式依渠道。 |
| `speed` | number | 否 | 常见 OpenAI 范围 0.25–4.0，默认 1.0。具体适配器/模型限制优先。 |
| `stream_format` | enum | 否 | 模型支持时控制音频流格式。 |
| `instructions` | string | 否 | 支持指令式语音的模型才处理说话风格要求。 |

保存原始二进制 response body。遇 JSON error body 时检查 HTTP status 和 error 字段。

## Transcriptions · 音频转文字

**请求** `POST /v1/audio/transcriptions` · `multipart/form-data`。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/transcriptions" -H "Authorization: Bearer $API_KEY" \
 -F file=@meeting.mp3 -F model=whisper-1 -F response_format=verbose_json -F language=en -F 'timestamp_granularities[]=segment'
```

## Translations · 音频翻译

**请求** `POST /v1/audio/translations` · `multipart/form-data`。这个 operation 由上游转换成文字翻译输出语言，不等于多语种原文转写。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/translations" -H "Authorization: Bearer $API_KEY" \
 -F file=@french-audio.mp3 -F model=whisper-1 -F response_format=json
```

两条 multipart 接口的字段：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `file` | binary | 是 | 音频文件。格式、时长和大小按上游。 |
| `model` | string | 是 | 配置支持相应 transcription/translation operation 的模型。 |
| `language` | string | 否 | 输入语音的 ISO-639-1 语言提示，适用时提供。 |
| `prompt` | string | 否 | 上下文或术语提示。 |
| `response_format` | enum | 否 | 上游可支持 `json`、`text`、`srt`、`vtt`、`verbose_json` 子集。 |
| `temperature` | number | 否 | 渠道支持时设置解码温度。 |
| `timestamp_granularities[]` | enum[] | 否 | `segment` / `word` 等时间戳粒度。仅 verbose format 与模型支持时使用。 |

转写 JSON 常见 `{"text":"…"}`，verbose 结构另含 language、duration、segments。Text/SRT/VTT 则按选择格式返回文本。翻译响应按所选 response_format。错误检查 gateway error body。

## Ark SeedAudio 1.5 同步 Content Generation

**网关路由** `POST /v1/audio/generations`。Ark 原生兼容路径为 `POST /doubao/api/v3/contents/generations`。两者均 JSON 输入、同步 JSON 输出，model 需要是该网关启用的 SeedAudio 模型。不能用 `/v1/audio/speech` body 代替。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seed-audio-1-5-261128","content":[{"type":"text","text":"雨声渐缓，远处传来温暖的钢琴旋律"}],"output_format":"wav","audio_config":{"sample_rate":44100},"watermark":false}'
```

### content 组成模式

| 操作 | 输入 items | 约束 |
|---|---|---|
| 文本生成 | 一条 `text` | `{"type":"text","text":"…"}`；最多 10000 字符。 |
| 参考音频 | 一条 text + 0–6 条 `audio_url` role `reference_audio`；或 text + 1 条 reference video；或单独一张 reference image | image 不能与 audio/video 混用。音频和视频可组合。 |
| 分轨 | 一条 text + 一条 `audio_url` role `separate_audio` | WAV/MP3，2–360 秒，≤90MB；输出最多 6 轨。不接受 speaker/file 音色 ID。 |
| 视频翻配 | 单独一条 `video_url` role `dubbing_video` | 需 `dubbing_config.target_language`，不能与其它输入内容组合。 |

Reference audio 常见格式 WAV/MP3、每条 2–30 秒、≤15MB、最多 6 条、总长 ≤180 秒。`url` 可为 Ark 可读取 https、`data:audio/...;base64,`、`speaker://ID` 或 `file://ID`。图片 `image_url` 和视频 `video_url` 对象同样使用嵌套 `url`。Ark 必须能访问外部 URL。

### 共享字段

| JSON path | 类型 | 默认/约束 |
|---|---|---|
| `model` | string | 必填，为启用 SeedAudio 1.5 模型或其渠道别名。 |
| `content` | object[] | 必填，只能使用上表中一种有效内容组合。 |
| `output_format` | enum | `wav` 默认，也可 `mp3`、`pcm`、`ogg_opus`。 |
| `watermark` | boolean | 默认 `false`。 |
| `audio_config.sample_rate` | integer | 常见 WAV/MP3/PCM 可为 8000/16000/24000/32000/44100/48000，默认 44100；OGG Opus 使用 48000。 |
| `audio_config.loudness_rate` | integer | 默认 0，范围 -50 至 100。分轨/翻配不接受。 |
| `audio_config.pitch_rate` | integer | 默认 0，范围 -12 至 12。分轨/翻配不接受。 |
| `audio_config.speech_rate` | integer | 默认 0，范围 -50 至 100。分轨/翻配不接受。 |

### 视频翻配独有字段

```json
{"model":"doubao-seed-audio-1-5-261128","content":[{"type":"video_url","role":"dubbing_video","video_url":{"url":"https://cdn.example.com/interview.mp4"}}],"dubbing_config":{"target_language":"en","dialogue_enhancement":"medium"},"include":["video_url","subtitles.srt","subtitles_source.srt"]}
```

`target_language` 必填，语言代码随 Ark 支持集，例如 `zh`、`en`、`ja`、`ko`、`fr`、`de`、`es-ES`。`dialogue_enhancement` 为 `off`、`low`、`medium`、`high`。自定义字幕用 `custom_subtitle: {"format":"srt","url":"https://…"}`。自定义字幕和 `glossaries` 互斥。词汇表最多 20 个 source/target 对。`include[]` 可要 `video_url` 和 subtitles 的 srt/jsonl 形式。

### 同步响应

```json
{"id":"audio-request-id","model":"doubao-seed-audio-1-5-261128","content":{"audios":[{"url":"https://cdn.example.com/output.wav","type":"composite"}]},"output_format":"wav","usage":{"duration_ms":12500,"final_duration_ms":12800}}
```

SeedAudio 不轮询 task。读 `content.audios[]` URL，按需要读取字幕或 video URL。Ark 媒体链接有效期有限，应在有效期内下载。`usage.duration_ms` 是生成时长，`final_duration_ms` 是交付时长。无有效 URL 时不能把生成成功当成已取得媒体。

[SeedAudio 1.5 官方文档](https://www.volcengine.com/docs/82379/2862272)

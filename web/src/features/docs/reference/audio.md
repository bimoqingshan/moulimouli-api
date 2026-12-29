# 统一音频 API（Audio）

音频生成、语音合成、语音转写和语音翻译共用一套异步流程。先创建任务，保存返回的 `id`，再轮询状态并下载结果。

## 1. 创建任务

先按快速入门设置 `BASE_URL` 和 `API_KEY`。从 `GET /v1/models` 返回的 `data[].id` 中选择已开通且支持目标任务的模型，替换示例中的模型 ID。将 `example.com` 地址换成可直接访问的素材链接。

四个提交端点都返回任务对象。HTTP `200` 仅代表已受理，接口不支持 `stream_format: "sse"`。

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

`model` 选择模型，`mode` 选择本次任务。同一个模型可以支持多种模式，每次请求只选一种。下表和示例适用于支持相应模式的模型。

| `mode` | 用途 | 必填输入 |
| --- | --- | --- |
| `generate` | 文生音频 | 一条 `prompt` |
| `reference` | 多模态参考生音频 | 一条 `prompt` 和至少一种参考素材 |
| `separate_audio` | 音频分轨 | 一条 `prompt` 和 `reference_audios` 中的一段原音频 |
| `dub_video` | 视频翻配 | 一个 `reference_video` 和 `dubbing_config.target_language`，不传提示词 |

前三种模式用 `prompt` 描述任务，也可改用 `input`。两者选一，提示词最多 10,000 个字符。

#### 文生音频 · `generate`

只传文字，描述要听到的声音、台词和节奏。省略 `mode` 且没有参考素材时，默认使用此模式。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "your-audio-model",
    "mode": "generate",
    "prompt": "一阵细雨落在车窗上。雨声渐弱，女声轻声说：下一站，海边。",
    "format": "wav",
    "sample_rate": 44100
  }'
```

#### 多模态参考生音频 · `reference`

用音频指定音色，用人物图片匹配音色，或按视频画面配音。音频可与视频搭配，图片须单独使用。下面的示例按参考人声给视频录制新台词，并请求合成视频。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "your-audio-model",
    "mode": "reference",
    "prompt": "用参考音频中的音色，在列车到站时平静地说：欢迎来到海边。",
    "reference_audios": ["https://example.com/voice.wav"],
    "reference_video": "https://example.com/train.mp4",
    "include": ["video_url"]
  }'
```

| 字段 | 类型 | 素材要求 |
| --- | --- | --- |
| `reference_audios` | string[] | WAV 或 MP3，每段 2–30 秒、最多 15 MB，总时长最多 180 秒。可传 HTTP(S) URL 或音频 Data URL。 |
| `voice` | string | 可用的音色 ID。与 `reference_audios` 合计最多 6 个音色或音频。 |
| `reference_images` | string[] | 一张人物图片，支持 HTTP(S) URL 或图片 Data URL，如 JPEG、PNG。最大 10 MB，不能同时传音频、音色或视频。 |
| `reference_video` | string | 一个 MP4 或 MOV 的 HTTP(S) URL。视频要求也适用于翻配。 |

视频时长须为 4–360 秒，帧率 12–60 FPS，支持 360p、480p、720p、1080p，单个文件最大 200 MB。图片和视频的宽、高分别为 300–6000 像素，宽高比为 0.4–2.5。视频总像素数须在 172,800–2,086,876 之间。

#### 音频分轨 · `separate_audio`

在 `reference_audios` 数组中只放一段 WAV 或 MP3（2–360 秒，最大 90 MB）。用提示词指定要拆出的声音，也可以要求合并部分声音。最多返回 6 条音轨。不能传音色 ID、图片或视频。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "your-audio-model",
    "mode": "separate_audio",
    "prompt": "分成两轨，人声单独一轨，背景音乐和环境音合成另一轨。",
    "reference_audios": ["https://example.com/interview.wav"]
  }'
```

#### 视频翻配 · `dub_video`

只提交一个含对白的视频和翻配配置。不要传 `prompt`、`input`、音频、音色或图片。默认自动翻译视频对白并配音。下例将中文对白译成英语，指定地名译法，并请求成片、英文字幕和原文字幕。

```bash
curl --fail-with-body "$BASE_URL/v1/audio/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "your-audio-model",
    "mode": "dub_video",
    "reference_video": "https://example.com/tour.mp4",
    "dubbing_config": {
      "target_language": "en",
      "dialogue_enhancement": "medium",
      "glossaries": [{"source": "月湾", "target": "Moon Bay"}]
    },
    "include": ["video_url", "subtitles.srt", "subtitles_source.srt"],
    "format": "wav"
  }'
```

`dubbing_config` 仅用于视频翻配。

| 字段 | 类型 | 用法 |
| --- | --- | --- |
| `target_language` | string | 必填，指定配音语言，如 `zh`（中文）、`en`（英语）、`ja`（日语）。 |
| `dialogue_enhancement` | string | 人声增强程度。默认 `off`，`low`、`medium`、`high` 依次更突出对白。 |
| `glossaries` | object[] | 自动翻译时最多传 20 项。每项必须有 `source`，用 `target` 指定译法。省略 `target` 或填入原词可提示识别热词。单个词不超过 50 个字符或 5 个单词。 |
| `custom_subtitle` | object | 使用已有译稿，必须提供 `format`（固定为 `srt`）与 `url`。与 `glossaries` 互斥。 |

目标语言代码可选 `zh`、`en`、`ja`、`ko`、`de`、`fr`、`pt-BR`、`th`、`id`、`vi`、`ms`、`fil`、`it`、`ru`、`nl`、`pl`、`tr`、`sv`、`es-ES`、`es-MX`、`ar`、`pt-PT`、`fi`、`da`、`no`、`cs`、`hu`、`el`、`ro`、`hi`。

已有英文字幕时，可将上例的整个 `dubbing_config` 替换为下面的对象。模型会跳过自动翻译，按字幕时间轴配音。字幕须采用 UTF-8 编码，语言与 `target_language` 一致。时间段按顺序排列，在视频时长内且互不重叠，每段大于 0 秒、最多 15 秒。此时即使请求字幕也不会返回字幕文件。

```json
{
  "target_language": "en",
  "custom_subtitle": {
    "format": "srt",
    "url": "https://example.com/tour-en.srt"
  }
}
```

#### 音频输出参数

以下字段均为可选项，与 `model` 同级。分轨和翻配不支持调整语速、音调或响度，请省略 `speed`、`speech_rate`、`pitch_rate` 和 `loudness_rate`。

| 字段 | 类型 | 用法 |
| --- | --- | --- |
| `format` | string | 默认 `wav`，也可选 `mp3`、`pcm`、`ogg_opus`（别名 `opus`）。 |
| `sample_rate` | integer | 采样率以 Hz 为单位。`ogg_opus` 仅支持 `48000`，其余格式默认 `44100`，可选 `8000`、`16000`、`24000`、`32000`、`44100`、`48000`。 |
| `speed` | number | 语速倍率 0.5–2，默认 1。与 `speech_rate` 选一。 |
| `speech_rate` | integer | 语速偏移量，范围 −50 至 100，默认 0。 |
| `pitch_rate` | integer | 音调偏移量，范围 −12 至 12，默认 0。 |
| `loudness_rate` | integer | 响度偏移量，范围 −50 至 100，默认 0。 |
| `watermark` | boolean | 是否在音频末尾添加水印，默认 `false`。 |

#### 附加产物 · `include`

`include` 是字符串数组。默认返回音频，按需添加下列值。分轨只返回音轨，省略 `include`。

| 可选值 | 何时可用 | 结果字段 |
| --- | --- | --- |
| `video_url` | 带参考视频的生成、视频翻配 | `video_url`，合成后的视频 |
| `subtitles.srt`、`subtitles.jsonl` | 文生音频、参考生成、自动翻配 | `subtitles[]`，与输出音频对应的字幕 |
| `subtitles_source.srt`、`subtitles_source.jsonl` | 自动翻配 | `subtitles_source[]`，原视频对白字幕 |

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

把创建任务返回的 `id` 赋给 `AUDIO_ID`。状态为 `queued` 或 `in_progress` 时，逐步延长查询间隔。看到 `completed` 后下载结果。若为 `failed`，检查 `error.code` 和 `error.message`。连接超时时先确认原任务状态，避免重复提交。

```bash
export AUDIO_ID='task_01j...'
curl --fail-with-body "$BASE_URL/v1/audio/$AUDIO_ID" \
  -H "Authorization: Bearer $API_KEY"
```

### 音频生成与语音合成

`data[]` 每项对应一条音轨。下例是上述自动翻配任务的结果。`video_url` 和两个字幕列表都是可选字段，字幕列表的每项包含 `format` 和 `url`。按实际返回的格式和路径下载。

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
  ],
  "video_url": "/v1/audio/task_01j.../content?asset=video",
  "subtitles": [
    {"format": "srt", "url": "/v1/audio/task_01j.../content?asset=subtitles&index=0"}
  ],
  "subtitles_source": [
    {"format": "srt", "url": "/v1/audio/task_01j.../content?asset=subtitles_source&index=0"}
  ]
}
```

分轨时，`data[].type` 可为 `speaker`（人声）、`sfx`（音效）、`bgm`（背景音）或 `composite`（复合轨）。`description` 说明该轨包含的声音。不要根据索引推断音轨类型。例如，上面的分轨任务可返回以下 `data` 数组。

```json
[
  {
    "index": 0,
    "audio_url": "/v1/audio/task_02k.../content?index=0",
    "format": "wav",
    "type": "speaker",
    "description": "采访中的说话声"
  },
  {
    "index": 1,
    "audio_url": "/v1/audio/task_02k.../content?index=1",
    "format": "wav",
    "type": "composite",
    "description": "背景音乐和环境音"
  }
]
```

### 语音转写与语音翻译

完成后可直接读取 `text`。`content_url` 指向可下载的结果，JSON 响应还包含原始结构化结果 `result`。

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

## 3. 下载产物内容

`GET /v1/audio/{id}/content` 下载文件，`HEAD /v1/audio/{id}/content` 只取响应头。将返回的相对路径拼接到 `BASE_URL`，携带创建任务时的网关密钥。每类产物独立从 `index=0` 开始编号，索引越界返回 HTTP `404`。

下面的命令下载自动翻配示例的音轨、视频和两份字幕。其他任务只下载结果里实际存在的文件。

```bash
curl --fail-with-body -L "$BASE_URL/v1/audio/$AUDIO_ID/content?index=0" \
  -H "Authorization: Bearer $API_KEY" -o output.wav

curl --fail-with-body -L "$BASE_URL/v1/audio/$AUDIO_ID/content?asset=video" \
  -H "Authorization: Bearer $API_KEY" -o dubbed.mp4

curl --fail-with-body -L "$BASE_URL/v1/audio/$AUDIO_ID/content?asset=subtitles&index=0" \
  -H "Authorization: Bearer $API_KEY" -o translated.srt

curl --fail-with-body -L "$BASE_URL/v1/audio/$AUDIO_ID/content?asset=subtitles_source&index=0" \
  -H "Authorization: Bearer $API_KEY" -o original.srt
```

多音轨任务按 `data[].audio_url` 逐条下载，并使用对应的 `format` 保存文件。转写和翻译任务使用 `content_url` 下载文本或结构化结果。

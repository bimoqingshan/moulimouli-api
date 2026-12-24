# 统一音乐 API（Music）

所有音乐生成模型统一通过以下异步任务协议接入，生命周期与统一视频 API 完全对称。

## 1. 创建任务

`POST /v1/music` · `Content-Type: application/json` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/music" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-music-model","prompt":"雨夜慢速爵士钢琴，温暖安静，无人声","instrumental":true}'
```

### 统一请求字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `model` | string | 是 | 已启用的音乐模型 ID 或别名。 |
| `prompt` | string | 是（或提供 `lyrics`） | 音乐风格、情绪、编曲或主题描述。 |
| `lyrics` | string | 否 | 自定义歌词（仅支持歌词模式的模型生效）。 |
| `style` | string | 否 | 风格标签（如 `jazz, piano, ambient`）。 |
| `title` | string | 否 | 歌曲标题。 |
| `instrumental` | boolean | 否 | 是否纯音乐；显式 `false` 会原样透传给支持该开关的上游。 |
| `metadata` | object | 否 | 仅用于模型专属可选扩展参数。 |

### 创建响应

```json
{
  "id": "task_01j...",
  "object": "music",
  "model": "your-music-model",
  "status": "queued",
  "progress": 0,
  "created_at": 1760000000
}
```

## 2. 查询任务状态

`GET /v1/music/{id}` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/music/$MUSIC_ID" \
  -H "Authorization: Bearer $API_KEY"
```

统一状态枚举：`queued`、`in_progress`、`completed`、`failed`。任务完成后返回 `data[]` 音轨列表：

```json
{
  "id": "task_01j...",
  "object": "music",
  "model": "your-music-model",
  "status": "completed",
  "progress": 100,
  "created_at": 1760000000,
  "completed_at": 1760000045,
  "data": [
    {
      "index": 0,
      "audio_url": "/v1/music/task_01j.../content?index=0"
    },
    {
      "index": 1,
      "audio_url": "/v1/music/task_01j.../content?index=1"
    }
  ]
}
```

失败时检查 `error.code` 与 `error.message`。

## 3. 下载音频文件

任务完成后，携带同一网关密钥请求代理端点下载对应音轨（默认 `index=0`）：

```bash
curl --fail-with-body -L "$BASE_URL/v1/music/$MUSIC_ID/content?index=0" \
  -H "Authorization: Bearer $API_KEY" \
  -o track-0.mp3
```

- 一次请求可能返回多首音轨，请按 `data[].index` 遍历下载。
- 上游签名链接由网关代理转发，请及时下载持久化。

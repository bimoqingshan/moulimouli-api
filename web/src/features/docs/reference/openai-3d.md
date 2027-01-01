# 统一 3D API（3D）

所有 3D 模型生成统一通过以下异步任务协议接入，生命周期与统一视频、音乐 API 完全对称。

## 1. 创建任务

`POST /v1/3d` · `Content-Type: application/json` · `Authorization: Bearer $API_KEY`

### 文生 3D 示例

```bash
curl --fail-with-body "$BASE_URL/v1/3d" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-3d-model","prompt":"一只穿着太空服的卡通橘猫，可爱 Q 版风格，细节清晰","texture":true,"pbr":true}'
```

### 图生 3D 示例

```bash
curl --fail-with-body "$BASE_URL/v1/3d" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-3d-model","image_url":"https://example.com/object.png"}'
```

### 统一请求字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `model` | string | 是 | 已启用的 3D 模型 ID 或别名。 |
| `prompt` | string | 否 | 文本描述；纯图生 3D 模型可不传。 |
| `image_url` | string | 否 | 参考图公网 URL 或 Data URL；图生 3D 必填。 |
| `images` | array | 否 | 多视图参考图列表（支持字符串 URL 或 `{"url":"..."}`）。 |
| `negative_prompt` | string | 否 | 负向提示词（仅支持该字段的模型生效）。 |
| `texture` | boolean | 否 | 是否生成贴图。 |
| `pbr` | boolean | 否 | 是否生成 PBR 材质贴图。 |
| `quad` | boolean | 否 | 是否输出四边面拓扑（仅部分模型支持）。 |
| `texture_quality` | string | 否 | 贴图质量（如 `standard`、`detailed`）。 |
| `geometry_quality` | string | 否 | 几何质量（如 `standard`、`detailed`）。 |
| `face_limit` | integer | 否 | 输出网格面数上限。 |
| `generate_parts` | boolean | 否 | 是否开启部件拆分（仅部分模型支持）。 |
| `seed` | integer | 否 | 随机种子，用于结果复现。 |

### 创建响应

```json
{
  "id": "task_01j...",
  "object": "3d",
  "model": "your-3d-model",
  "status": "queued",
  "progress": 0,
  "created_at": 1760000000
}
```

## 2. 查询任务状态

`GET /v1/3d/{id}` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/3d/$MODEL_3D_ID" \
  -H "Authorization: Bearer $API_KEY"
```

统一状态枚举：`queued`、`in_progress`、`completed`、`failed`。任务完成后返回 `data[]` 模型产物列表：

```json
{
  "id": "task_01j...",
  "object": "3d",
  "model": "your-3d-model",
  "status": "completed",
  "progress": 100,
  "created_at": 1760000000,
  "completed_at": 1760000060,
  "data": [
    {
      "index": 0,
      "url": "/v1/3d/task_01j.../content?index=0",
      "format": "glb",
      "preview_url": "https://example.com/preview.png"
    }
  ]
}
```

失败时检查 `error.code` 与 `error.message`。

## 3. 下载 3D 模型文件

任务完成后，携带同一网关密钥请求代理端点下载对应模型文件（默认 `index=0`，支持 `GET` 与 `HEAD`）：

```bash
curl --fail-with-body -L "$BASE_URL/v1/3d/$MODEL_3D_ID/content?index=0" \
  -H "Authorization: Bearer $API_KEY" \
  -o model.glb
```

- 常见输出格式包括 `glb`、`obj`、`usdz` 等，具体以返回项 `format` 字段为准。
- 一次请求可能返回多个产物（如主网格与预览图），请按 `data[].index` 遍历下载。
- 上游签名链接由网关代理转发，请及时下载持久化。

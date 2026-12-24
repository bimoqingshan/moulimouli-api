# 统一图片 API（Images）

所有图片模型统一通过以下两个同步端点接入。异步任务由网关内部自动轮询完成，调用方无需额外轮询。

## 文生图 · JSON

`POST /v1/images/generations` · `Content-Type: application/json` · `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/images/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"gpt-image-2","prompt":"白色背景上的蓝色磨砂玻璃花朵，商业静物摄影","size":"1024x1024","n":1,"response_format":"url"}'
```

## 图生图 / 编辑 · JSON 或 multipart

`POST /v1/images/edits` · 支持 `application/json`（传入公网 URL / Data URL）或 `multipart/form-data`（上传本地文件）。

```bash
curl --fail-with-body "$BASE_URL/v1/images/edits" \
  -H "Authorization: Bearer $API_KEY" \
  -F model=gpt-image-2 \
  -F 'prompt=在花朵旁增加一只蓝色小鸟' \
  -F image=@flower.png \
  -F n=1 \
  -F size=1024x1024
```

## 图片分层 / 图层拆分（Layer Decomposition）

支持图层拆分的模型可通过 `POST /v1/images/generations`（或 `POST /v1/images/edits`）传入单张输入图与 `layer_decomposition: true`，将原图拆分为底图及多个独立图层，按 `z_index` 升序叠放即可还原画面。

```bash
curl --fail-with-body "$BASE_URL/v1/images/generations" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"your-image-model","image":"https://example.com/poster.png","size":"auto","layer_decomposition":true,"layer_decomposition_options":{"max_images":12,"text_recognition":true}}'
```

分层响应项除 `url` / `b64_json` 外，可携带图层定位与文字识别字段：

```json
{
  "created": 1760000000,
  "data": [
    {
      "url": "https://cdn.example.com/layer-0.png",
      "size": "1024x1024",
      "z_index": 0,
      "name": "background",
      "description": "背景底图",
      "bounding_box": {
        "absolute": [0, 0, 1024, 1024],
        "normalized": [0, 0, 1000, 1000]
      }
    },
    {
      "url": "https://cdn.example.com/layer-1.png",
      "size": "480x160",
      "z_index": 1,
      "name": "title",
      "description": "主标题文字",
      "bounding_box": {
        "absolute": [120, 80, 600, 240],
        "normalized": [117, 78, 586, 234]
      },
      "text_recognition": {
        "text": "HELLO"
      }
    }
  ]
}
```

- 按 `z_index` 升序叠放各图层。
- `bounding_box.absolute` 为 `[left, top, right, bottom]` 像素坐标；`bounding_box.normalized` 为 `0–1000` 归一化坐标，投射到 `W×H` 画布时 X 坐标乘 `W / 1000`，Y 坐标乘 `H / 1000`。

## 请求字段

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `model` | string | 是 | 已启用的图片模型 ID 或别名。 |
| `prompt` | string | 生成/编辑必填 | 生成或编辑提示词；开启 `layer_decomposition: true` 时可省略。 |
| `n` | integer | 否 | 生成数量，默认 `1`；具体上限受模型能力约束。 |
| `size` | string | 否 | 像素尺寸（如 `1024x1024`）或画幅比例（如 `16:9`、`1:1`），由内部适配器统一转换为上游格式；拆层模式支持 `auto`。 |
| `aspect_ratio` | string | 否 | 画幅比例（如 `1:1`、`16:9`、`9:16`、`4:3`、`3:4`、`21:9`）。 |
| `resolution` | string | 否 | 分辨率档位（如 `1k`、`2k`、`4k`）。 |
| `quality` | string | 否 | 质量档位（如 `low`、`medium`、`high`）。 |
| `image` / `images` | string / string[] / file | 编辑/拆层必填 | 参考图 URL、Data URL 或 multipart 文件；多参考图上限以具体模型为准，拆层通常要求单张输入图。 |
| `mask` | string / file | 否 | 局部重绘蒙版（仅支持该能力的模型生效）。 |
| `response_format` | enum | 否 | `url`（默认）或 `b64_json`。选择 `b64_json` 时网关会自动拉取并内联 Base64。 |
| `output_format` | enum | 否 | 输出格式，如 `png`、`jpeg`、`webp`（依模型能力）。 |
| `background` | enum | 否 | `auto`、`opaque`、`transparent`（依模型能力；拆层模式通常不可用）。 |
| `watermark` | boolean | 否 | 是否添加水印，默认按模型或网关配置。 |
| `seed` | integer | 否 | 随机种子（依模型能力）。 |
| `layer_decomposition` | boolean | 否 | 是否开启图片分层 / 图层拆分，默认 `false`（依模型能力）。 |
| `layer_decomposition_options.max_images` | integer | 否 | 最大输出图层数（含底图），范围 `2–128`（具体上限受模型能力约束）。 |
| `layer_decomposition_options.text_recognition` | boolean | 否 | 是否输出图层结构化文字识别结果 `text_recognition`（依模型能力）。 |

## 统一响应结构

```json
{
  "created": 1760000000,
  "data": [
    {
      "url": "https://cdn.example.com/image.png",
      "revised_prompt": "A frosted blue glass flower on a white background"
    }
  ],
  "usage": {
    "total_tokens": 1024
  }
}
```

- `response_format: "b64_json"` 时读取 `data[].b64_json`。
- 失败时返回统一错误对象 `{ "error": { "message": "...", "type": "...", "code": "..." } }`。
- 上游返回临时签名链接时，请及时下载持久化。

# Volcengine Ark · Seedream 5.5

方舟原生图片协议 `POST /doubao/api/v3/images/generations`。请求使用 JSON 和网关 Bearer key。图片生成是同步请求。通过该端点可以使用 Seedream 特有的输出格式、透明背景、连续生成控制和图层拆分字段。Seedream 对外统一请求和原生方舟语义一致。

## 文本生成与参考图生成

```bash
curl --fail-with-body "$BASE_URL/doubao/api/v3/images/generations" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedream-5-5-261028","prompt":"蓝色磨砂玻璃花朵，白色背景，商业静物摄影","size":"2K","response_format":"url","output_format":"png","background":"opaque","watermark":false,"sequential_image_generation":"disabled"}'
```

```bash
curl --fail-with-body "$BASE_URL/doubao/api/v3/images/generations" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedream-5-5-261028","prompt":"参考图的蓝色改为珊瑚橘，保持花瓣轮廓","image":["https://cdn.example.com/reference-a.png","https://cdn.example.com/reference-b.png"],"size":"1.5K","seed":2468}'
```

| 字段 | 类型 | 必填 | 取值及约束 |
|---|---|---|---|
| `model` | string | 是 | `doubao-seedream-5-5-261028`。网关渠道也可将已配置 Endpoint 映射为模型。 |
| `prompt` | string | 新图必填 | 描述目标图像。图层拆分可使用输入图而不指定生成 prompt。 |
| `image` | string/string[] | 否 | 参考图 URL 或 `data:image/<format>;base64,…`。5.5 最多 10 张参考图。拆层要求一张输入。 |
| `size` | string | 否 | `1K`、`1.5K`、`2K`，或自定义 `WIDTHxHEIGHT`，总像素 921600–8294400、宽高比 1:16 至 16:1。拆层支持 `auto`。插件默认值依模型 profile，通用 Seedream 默认 `2K`。 |
| `response_format` | enum | 否 | `url`（默认）或 `b64_json`。URL 有效期 24 小时。 |
| `output_format` | enum | 否 | `png` 默认，或 `jpeg`。图层结果仍为 PNG。 |
| `background` | enum | 否 | `auto`、`opaque`、`transparent`。透明背景需要 PNG。拆层模式不接受该参数。 |
| `watermark` | boolean | 否 | 是否带水印。Ark 模型默认 `true`，本例显式关闭。 |
| `seed` | integer | 否 | 随机种子。 |
| `optimize_prompt_options.mode` | enum | 否 | Seedream 5.5 支持 `standard`。 |
| `sequential_image_generation` | enum | 否 | 5.5 固定支持 `disabled`。该型号不支持 `auto` 组图。 |
| `stream` | boolean | 否 | `false`。5.5 拒绝 `true`。 |
| `layer_decomposition` | boolean | 否 | 默认 `false`。设 `true` 返回图层。 |
| `layer_decomposition_options.max_images` | integer | 拆层可选 | 2–100，含底图。默认 30。 |
| `layer_decomposition_options.text_recognition` | boolean | 否 | 是否结构化识别画面文字。 |
| `safety_identifier` | string | 否 | 最长 64 字符。 |
| `tools` | array | 否 | Seedream 5.5 不支持。 |

常见响应直接保留方舟字段。检查 `data[]` 每个结果中的 `url` / `b64_json`，及 `usage.generated_images`、`usage.input_images`、`usage.output_tokens` 和 `usage.total_tokens`。单项可能带 error，整体失败检查顶层 `error`。链接有效期 24 小时。

```json
{"model":"doubao-seedream-5-5-261028","data":[{"url":"https://cdn.example.com/image.png","size":"2048x2048"}],"usage":{"generated_images":1,"input_images":0,"output_tokens":1024,"total_tokens":1024}}
```

## 图层拆分

```bash
curl --fail-with-body "$BASE_URL/doubao/api/v3/images/generations" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedream-5-5-261028","image":"https://cdn.example.com/poster.png","size":"auto","layer_decomposition":true,"layer_decomposition_options":{"max_images":12,"text_recognition":true}}'
```

图层响应项除图像 URL、名称、描述外可包含 `z_index`、`bounding_box.absolute` `[left,top,right,bottom]` 像素坐标、`bounding_box.normalized` 的 0–1000 坐标及 `text_recognition`。按 `z_index` 升序叠放。归一化框投射到 W×H 目标画布时，各 X 坐标乘 `W/1000`，Y 坐标乘 `H/1000`。拆层的详细计费和输出项以实际返回 usage/data 为准。

Seedream 5.5 不接受 `n > 1` 的 OpenAI Images 调用。若需理解统一 wrapper，见 [OpenAI Images](/docs?operation=openai-image)。

[Seedream 图片生成 API](https://www.volcengine.com/docs/82379/1541523)

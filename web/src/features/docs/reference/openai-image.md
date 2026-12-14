# OpenAI Images 生成与编辑

## 生成 · JSON

```bash
curl --fail-with-body "$BASE_URL/v1/images/generations" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"image-model","prompt":"A blue glass flower on a white background","size":"1024x1024","n":1,"response_format":"url"}'
```

## 编辑 · multipart

```bash
curl --fail-with-body "$BASE_URL/v1/images/edits" -H "Authorization: Bearer $API_KEY" \
 -F model=image-model -F 'prompt=Add a small blue bird beside the flower' -F image=@flower.png -F n=1 -F size=1024x1024
```

| 字段 | 类型 | 必填 | 约束及网关行为 |
|---|---|---|---|
| `model` | string | 是 | 已启用并声明 `openai_image` 的模型。 |
| `prompt` | string | 生成/编辑需要 | 图像生成/修改指令。 |
| `image` | file, URL, data URL | 编辑必填 | multipart 可用 `image`/`image[]` 文件字段。模型插件须支持输入图。 |
| `n` | integer | 否 | 公共 task plugin 当前校验为 1。Alibaba/Qwen 走同一协议的已声明 adapter 可有模型专属数量转换。 |
| `size` | string | 否 | `WIDTHxHEIGHT` 或模型预设，由适配器解释。 |
| `response_format` | enum | 否 | `url` 或 `b64_json`，依模型插件能力。Base64 结果需上游返回/网关下载。 |
| `quality` / `style` / `user` | string | 否 | 仅对应适配器接收的字段有效。不要假设都透传。 |
| `stream` | boolean | 否 | 该通用协议拒绝 `true`。 |

成功同步返回 OpenAI Images wrapper：

```json
{"created":1760000000,"data":[{"url":"https://cdn.example.com/image.png","revised_prompt":"A blue glass flower"}]}
```

设置 `response_format: "b64_json"` 时读取 `data[].b64_json`。底层 URL 转 Base64 需要由网关下载，若上游结果返回 URL 则检查该 URL 有效期及体积。生成失败时返回 HTTP 错误 envelope。

OpenAI 协议不等于每家厂商支持同一参数。方舟 Seedream 的原生完整图像 schema 见 [Seedream 5.5](/docs?operation=seedream-55)，阿里百炼请看 [Wan/Qwen Image](/docs?operation=alibaba-image)。

# OpenAI Chat Completions

**请求路径** `POST $BASE_URL/v1`，后接路径 `/chat/completions` · `application/json`  
**鉴权** `Authorization: Bearer $API_KEY`

```bash
CHAT_SUFFIX="/chat/completions"
curl --fail-with-body "$BASE_URL/v1$CHAT_SUFFIX" \
  -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"gpt-4.1","messages":[{"role":"system","content":"回答简洁"},{"role":"user","content":"用一句话解释缓存"}],"max_completion_tokens":256,"stream":false}'
```

| 参数 | 类型 | 必填 | 默认值、取值及约束 |
|---|---|---|---|
| `model` | string | 是 | 网关已启用的 Chat 模型或别名。 |
| `messages` | object[] | 是 | 按对话顺序。`role` 常用 `system`、`developer`、`user`、`assistant`、`tool`，以模型为准。 |
| `messages[].content` | string 或 object[] | 普通消息必填 | 文本可直接传字符串。视觉消息用 `{"type":"text","text":"…"}` 和 `{"type":"image_url","image_url":{"url":"…"}}`，须用视觉模型。工具调用消息可含 `tool_calls`，工具结果用 `role: "tool"` 和 `tool_call_id`。 |
| `max_completion_tokens` | integer | 否 | 输出 token 上限，具体最大值由模型决定。老模型可能只接受 `max_tokens`，选该模型支持的一个。 |
| `temperature` / `top_p` | number | 否 | OpenAI 常见默认均为 `1`，范围分别 `0–2`、`0–1`。部分推理模型只接受其默认采样设置。 |
| `stop` | string 或 string[] | 否 | 支持的模型遇停止序列停止。OpenAI 支持时最多 4 个。 |
| `n` | integer | 否 | OpenAI 默认 `1`。仅在所选渠道和模型支持时请求多个候选。 |
| `tools` | object[] | 否 | 函数定义使用 `type: "function"`、`function.name`、`function.description` 和 JSON Schema `function.parameters`。 |
| `tool_choice` | string 或 object | 否 | `none`、`auto`、`required`，或 `{"type":"function","function":{"name":"…"}}`。依据模型能力。 |
| `response_format` | object | 否 | 支持时使用 `{"type":"json_object"}`，或 `type: "json_schema"` 加 `json_schema`。结构化输出要结合模型能力。 |
| `stream` | boolean | 否 | 默认 `false`。`true` 时返回 SSE。 |
| `stream_options.include_usage` | boolean | 否 | 流模式下请求末尾用量块，仅支持 `stream_options` 的渠道生效。 |

```json
{"id":"chatcmpl_example","object":"chat.completion","created":1760000000,"model":"gpt-4.1","choices":[{"index":0,"message":{"role":"assistant","content":"缓存把常用数据存到更快的位置，方便下次直接读取。"},"finish_reason":"stop"}],"usage":{"prompt_tokens":23,"completion_tokens":16,"total_tokens":39}}
```

**流式响应** 将 `stream` 改为 `true`，curl 加 `-N`。逐条读取 `choices[].delta.content`。函数调用增量按选择索引和工具调用索引组装。`finish_reason` 标明停止原因，OpenAI 风格传输以 `data: [DONE]` 结束。

```text
data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"缓存"},"finish_reason":null}]}

data: [DONE]
```

**错误示例** HTTP 400 时检查 `error.param` 和 `error.message`。兼容渠道的错误码可不同。

```json
{"error":{"message":"Invalid messages","type":"invalid_request_error","param":"messages","code":null}}
```

## 厂商接入

| 厂商 | 协议及字段差异 |
|---|---|
| OpenAI | 用本页 Chat 字段。需要 `input`、`instructions` 或 Responses 类型的工具时，使用 [OpenAI Responses](/docs?operation=openai-responses)。 |
| Azure OpenAI | 对外还是本页 URL、Bearer 网关密钥和 Chat 请求体。`model` 选网关配置的部署映射。资源地址、部署 ID、API 版本在渠道侧。 |
| DeepSeek | Chat 使用本页 `messages`。适配器把 developer role 转为 system。推理字段及返回的 `reasoning_content` 以配置模型为准。配置了 Messages 兼容的模型可走 [Anthropic Messages](/docs?operation=anthropic-messages)。 |
| Moonshot AI / Kimi | Chat 使用本页格式。工具、视觉和采样限制按所选型号。已配置 Anthropic 兼容渠道时使用 Messages 端点和其专用字段。 |
| 火山方舟、阿里百炼 | Chat 兼容通道使用网关模型名和本页 body。Responses 需要模型另外声明对应能力。原生多模态输入见对应媒体文档。 |
| xAI | Grok 文本模型使用 OpenAI Chat body。视频生成、编辑、延长使用独立 xAI 视频协议。 |
| MiniMax、Mistral、Cohere | 配置 Chat 适配器时由网关转换 `model`、`messages` 及支持的参数。专属字段以实际映射为准，例如 Cohere 原生 connectors/documents 没有通用 Chat 字段。 |
| OpenRouter | 使用配置的网关模型名及 Chat body。采样、工具、结构化输出取决于实际路由的模型。 |

[OpenAI Chat Completions 官方参考](https://platform.openai.com/docs/api-reference/chat)

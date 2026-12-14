# Anthropic Messages

**请求** `POST /v1/messages` · `application/json`  
**鉴权** `x-api-key: $API_KEY`，并传 `anthropic-version: 2023-06-01`。

```bash
curl --fail-with-body "$BASE_URL/v1/messages" \
  -H "x-api-key: $API_KEY" -H 'anthropic-version: 2023-06-01' -H 'Content-Type: application/json' \
  -d '{"model":"claude-sonnet-4-6","max_tokens":256,"system":"回答简洁","messages":[{"role":"user","content":[{"type":"text","text":"用一句话解释缓存"}]}]}'
```

| 字段 | 类型 | 必填 | 默认值、取值及约束 |
|---|---|---|---|
| `model` | string | 是 | 支持 Messages 的网关模型。 |
| `max_tokens` | integer | 是 | 本次最大生成 token。用正整数，最大值以模型为准。 |
| `messages` | object[] | 是 | `role` 为 `user` 或 `assistant`。`content` 为字符串或类型化 block 数组。 |
| `messages[].content[].type` | string | block 必填 | 文本 `text` 搭配 `text`；支持视觉时 `image` 搭配 `source`，例如 source 的 `type: "base64"`、`media_type`、`data`。工具用 `tool_use` 和 `tool_result`。 |
| `system` | string 或 text block[] | 否 | 系统指令在请求顶层。支持时可为系统块设置 `cache_control`。 |
| `temperature` / `top_p` / `top_k` | number / number / integer | 否 | 可用性由 Claude 型号决定。Anthropic 接受温度的模型用 `0–1`，默认 `1`。 |
| `stop_sequences` | string[] | 否 | 自定义停止序列。对应 `stop_reason: "stop_sequence"`。 |
| `tools` | object[] | 否 | 自定义工具用 `name`、`description`、`input_schema`。读取 `tool_use.id` 后，在下一个 user 消息用 `tool_result.tool_use_id` 回传结果。 |
| `tool_choice` | object | 否 | `type` 常用 `auto`、`any`、`tool`、`none`。`tool` 时附 `name`。 |
| `thinking` | object | 否 | 支持时按型号使用 `type`。使用 `enabled` 的预算式型号另传 `budget_tokens`，并满足模型的预算约束。 |
| `stream` | boolean | 否 | 默认 `false`。`true` 为 SSE。 |

```json
{"id":"msg_example","type":"message","role":"assistant","model":"claude-sonnet-4-6","content":[{"type":"text","text":"缓存会暂存常用数据，让后续读取更快。"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":23,"output_tokens":14}}
```

`stop_reason` 常见 `end_turn`、`max_tokens`、`stop_sequence`、`tool_use`。流式调用用 `curl -N`，处理 `message_start`、`content_block_start`、`content_block_delta`、`content_block_stop`、`message_delta` 和 `message_stop`。按 `index` 追加 `text_delta.text` 或工具 JSON 增量。

```text
event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"缓存"}}
```

```json
{"type":"error","error":{"type":"invalid_request_error","message":"max_tokens: Field required"}}
```

DeepSeek 或 Kimi 的 Messages 兼容渠道同样使用本页网关端点和基础消息格式。工具、图片、缓存和思考属于各模型的兼容范围。

[Anthropic Messages 官方参考](https://platform.claude.com/docs/en/api/messages/create)

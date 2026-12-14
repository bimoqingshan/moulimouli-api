# OpenAI Responses

**创建** `POST /v1/responses` · `application/json`  
**鉴权** `Authorization: Bearer $API_KEY`

```bash
curl --fail-with-body "$BASE_URL/v1/responses" \
  -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
  -d '{"model":"gpt-4.1","instructions":"回答简洁","input":[{"role":"user","content":[{"type":"input_text","text":"用一句话解释缓存"}]}],"max_output_tokens":256,"stream":false}'
```

| 字段 | 类型 | 必填 | 默认值、取值及约束 |
|---|---|---|---|
| `model` | string | 接入时提供 | 支持 Responses 的网关模型。 |
| `input` | string 或 object[] | 首轮需要输入 | 字符串是用户文本。数组可包含带 `role` 的 message，内容项如 `input_text`（`text`）、`input_image`（`image_url` 或模型支持的文件标识）。能力取决于所选模型。 |
| `instructions` | string | 否 | 本轮高优先级指令。多轮时可再次提供。 |
| `max_output_tokens` | integer | 否 | 输出预算，限制受模型影响。 |
| `previous_response_id` | string | 否 | 仅支持保存和多轮的上游路径。传上一次协议响应返回的 `id`。 |
| `tools` / `tool_choice` | object[] / string 或 object | 否 | Responses 函数定义使用顶层 `type`、`name`、`description`、`parameters`。工具回传 item 用 `type: "function_call_output"`、`call_id`、`output`。内置工具须由所选路径实现。 |
| `text.format` | object | 否 | 支持时使用 `type: "text"`、`json_object` 或 `json_schema`。用 JSON Schema 时按该协议供给 `name` 和 `schema`。 |
| `reasoning.effort` | string | 否 | 支持的推理模型接受模型专用枚举。 |
| `store` / `background` | boolean | 否 | 持久化和后台执行取决于所选实现。同步请求可省略。 |
| `stream` | boolean | 否 | 默认为 `false`。`true` 时读取 Responses SSE 事件。 |

```json
{"id":"resp_example","object":"response","status":"completed","model":"gpt-4.1","output":[{"type":"message","id":"msg_example","role":"assistant","status":"completed","content":[{"type":"output_text","text":"缓存让频繁读取的数据可以更快取用。","annotations":[]}]}],"usage":{"input_tokens":23,"output_tokens":14,"total_tokens":37}}
```

读取 `output[]` 时先按 `type` 分派。文本来自 message 的 `output_text`，工具调用、推理和媒体是其他条目。`status` 为 `failed` 或 `incomplete` 时分别检查 `error` 或 `incomplete_details`。

## 流式事件

开启 `stream` 并用 `curl -N`。按事件类型处理 `response.created`、`response.output_text.delta`、`response.completed`。客户端按条目和内容索引累计 delta，并处理失败或未完成事件。

```text
event: response.output_text.delta
data: {"type":"response.output_text.delta","item_id":"msg_example","output_index":0,"content_index":0,"delta":"缓存"}
```

## 查询网关插件任务

仅支持保留结果的任务插件可通过此网关查询。保存创建返回的 `id`。根据 `status` 判断 `queued`、`in_progress`、`completed` 或 `failed`。HTTP `404` 表示此查询下任务不可用。

```bash
curl --fail-with-body "$BASE_URL/v1/responses/$RESPONSE_ID" \
  -H "Authorization: Bearer $API_KEY"
```

OpenAI 直连渠道和其他厂商适配器的 `tools`、流式事件、后台执行能力由模型和实现决定。网关 HTTP 失败时检查 `error.message` 和 `error.code`。

[OpenAI Responses 官方参考](https://platform.openai.com/docs/api-reference/responses)

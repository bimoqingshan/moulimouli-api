# Google Gemini GenerateContent

**同步** `POST /v1beta/models/{model}:generateContent`  
**流式** `POST /v1beta/models/{model}:streamGenerateContent?alt=sse`  
**鉴权** `x-goog-api-key: $API_KEY`。请求采用 `application/json`。

```bash
curl --fail-with-body "$BASE_URL/v1beta/models/gemini-2.5-flash:generateContent" \
  -H "x-goog-api-key: $API_KEY" -H 'Content-Type: application/json' \
  -d '{"systemInstruction":{"parts":[{"text":"回答简洁"}]},"contents":[{"role":"user","parts":[{"text":"用一句话解释缓存"}]}],"generationConfig":{"maxOutputTokens":256}}'
```

| 字段 | 类型 | 必填 | 默认值、取值及约束 |
|---|---|---|---|
| `{model}` | path string | 是 | 支持 Gemini 请求的网关模型名。 |
| `contents` | object[] | 是 | `role` 为 `user` 或 `model`，`parts` 为内容数组。 |
| `contents[].parts[]` | object | 每条消息至少一项 | 文本用 `text`。模型支持媒体时，内联数据用 `inlineData.mimeType` 和原始 Base64 `inlineData.data`。可用文件引用及大小取决于模型和渠道。 |
| `systemInstruction.parts` | object[] | 否 | 系统指令，通常使用 text part。 |
| `generationConfig.maxOutputTokens` | integer | 否 | 正整数，上限由模型决定。 |
| `generationConfig.temperature` / `topP` / `topK` | number / number / integer | 否 | 采样控制。模型有各自默认值和可用范围。 |
| `generationConfig.stopSequences` | string[] | 否 | 支持时设置最多 5 个停止序列。 |
| `generationConfig.responseMimeType` / `responseSchema` | string / object | 否 | 支持结构化输出时，搭配 `application/json` 和 Schema。 |
| `tools[].functionDeclarations` | object[] | 否 | 函数声明含 `name`、`description`、`parameters`。返回的 `functionCall` 对应下一轮的 `functionResponse`。 |
| `toolConfig.functionCallingConfig` | object | 否 | 支持时设置 `mode`（如 `AUTO`、`ANY`、`NONE`）和允许的函数名。 |
| `safetySettings` | object[] | 否 | 每项传 `category` 和 `threshold`。枚举和可配置项按模型。 |

```json
{"candidates":[{"index":0,"content":{"role":"model","parts":[{"text":"缓存暂存常用数据以加快后续读取。"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":23,"candidatesTokenCount":14,"totalTokenCount":37}}
```

流式请求使用相同 body，换成 `:streamGenerateContent?alt=sse` 并加 `curl -N`。每个 `data:` 是一个 Gemini JSON chunk，按 candidate 和 part 顺序累加文本。检查 `finishReason` 和 `usageMetadata`。输入被拦截时可能没有 candidate，检查 `promptFeedback.blockReason`。

```json
{"error":{"code":400,"message":"Invalid contents","status":"INVALID_ARGUMENT"}}
```

[Google Gemini GenerateContent 官方参考](https://ai.google.dev/api/generate-content)

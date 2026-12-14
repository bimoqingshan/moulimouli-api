# 快速接入

1. 在控制台创建网关 API 密钥。本文的 `$API_KEY` 均指该密钥，包括 `x-api-key` 和 `x-goog-api-key`。厂商密钥、云账号凭据、上游签名及实际模型映射由网关渠道配置。
2. 将 `$BASE_URL` 设为页面顶部显示的网关地址，不带 `/v1` 或末尾斜杠。示例里的模型名须与密钥可用的模型或别名一致。示例媒体域名和本地文件名需要换成自己的素材。
3. 按所用厂商和操作打开左侧文档。协议决定 URL、请求体、成功字段和出错方式。调用异步接口时，保存创建响应中的任务 ID，按同一协议查询。

```bash
export BASE_URL='https://your-gateway.example.com'
export API_KEY='your-gateway-key'
curl --fail-with-body "$BASE_URL/v1/models" -H "Authorization: Bearer $API_KEY"
```

`data[].id` 是可用于请求的模型名。端点仍受渠道配置和模型能力限制。

| 能力 | 如何选协议 |
|---|---|
| 文本 | OpenAI Chat Completions、OpenAI Responses、Anthropic Messages、Google Gemini 各自使用独立请求结构。OpenAI 兼容厂商的网关入口见 Chat 文档。 |
| 视频 | 已启用的方舟 Seedance 2.5 可在统一入口使用 `content`、`duration` 等字段。现有其他渠道按各自适配范围或厂商原生协议接入。 |
| 图片 | 方舟 Seedream 5.5 支持生成、多图参考和拆层。完整方舟响应走原生路由。其他图片渠道按其兼容入口或原生协议接入。 |
| 音频 | OpenAI Speech、Transcriptions、Translations 和方舟 SeedAudio 是独立接口。 |

HTTP 失败时先保留原始响应和请求 ID。常见 `400` 是参数或模型能力不匹配，`401` 是鉴权失败，`429` 是请求受限，`5xx` 涉及网关或上游失败。`403`、`404` 的含义以正文为准，例如权限、额度或任务不存在。HTTP 成功的异步创建只表示已接单。继续检查查询接口的状态和业务错误字段。生成请求连接超时时，先核实任务是否已创建，重复提交可能生成新任务。

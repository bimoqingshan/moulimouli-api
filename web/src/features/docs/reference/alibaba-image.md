# Alibaba Cloud DashScope · Wan / Qwen Image

阿里图片插件宣告同一 OpenAI Images 兼容端点，也提供 DashScope 原生端点。上游使用的 DashScope key 由渠道设置，调用者使用网关 Bearer Key。选对型号 family，再选它支持的同步或异步端点。Qwen Image 相关型号可使用 OpenAI Images wrapper 或原生多模态 generation。Wan 旧型号存在同步和任务式 API。

## OpenAI Images 兼容入口

见 [OpenAI Images 的 JSON 和 multipart 字段](/docs?operation=openai-image)。该接口中的 `model` 可用插件声明的 Wan Image、Qwen Image、Z-Image 模型。每个模型支持的 `n` 不同。Qwen-Image 3.0 / 2.0 可输出至多 6 张，旧 Qwen Image 常固定 1 张；编辑型号要求参考图片并有输入数量限制。不要直接把 `n` 的上限套用到所有型号。

## Qwen Image 原生同步多模态入口

```bash
curl --fail-with-body "$BASE_URL/ali/api/v1/services/aigc/multimodal-generation/generation" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"qwen-image-3.0","input":{"messages":[{"role":"user","content":[{"text":"画一盏纸灯笼，暖黄色灯光，纯色背景"}]}]},"parameters":{"size":"2048*2048","n":2,"prompt_extend":true,"watermark":false,"output_image_type":"png"}}'
```

| 字段 | 类型 | 必填 | 限制 |
|---|---|---|---|
| `model` | string | 是 | 已声明的 `qwen-image*`、`z-image-turbo` 或该路由允许的 Wan 型号。 |
| `input.messages[]` | object[] | 是 | 用户输入消息。 |
| `input.messages[].content[]` | object[] | 文生必填 | 文本项形如 `{ "text": "…" }`。图像编辑时可传模型支持的图像项。 |
| `parameters.n` | integer | 否 | Qwen Image 2/3 最高 6。较早模型和 Z-Image 固定为 1。 |
| `parameters.size` | string | 否 | 型号特定像素规格，如 `2048*2048`，不可据此推断所有型号都支持此尺寸。 |
| `parameters.seed` | integer | 否 | 随机种子。 |
| `parameters.prompt_extend` | boolean | 否 | 是否扩写提示词。 |
| `parameters.watermark` | boolean | 否 | 是否添加水印。 |
| `parameters.output_image_type` / `input_image_type` | enum | 否 | 支持时指定输出/输入格式，如 png。Qwen Image 3.0 可用这些字段控制 tier，且尺寸影响输出档位。 |
| `parameters` 其余字段 | model-specific | 否 | 只传所选型号原生文档支持的参数。 |

插件把 Qwen 图片协议发送到 DashScope `multimodal-generation/generation`。这是同步响应，通常从 `output.choices[].message.content[]` 读取图像 URL 和文字说明。失败检查 DashScope `code`、`message`、`request_id`。

## Wan Image 异步图片端点

Wan 2.7/2.6 提供 `/image-generation/generation` 返回任务结果的形式。旧版 Wan 文生走 text2image。提交任务的参数放进 `input` 和 `parameters`。

```bash
curl --fail-with-body "$BASE_URL/ali/api/v1/services/aigc/image-generation/generation" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"wan2.6-t2i","input":{"prompt":"黄昏灯塔，浪花飞溅"},"parameters":{"size":"1024*1024","n":1,"watermark":false}}'
curl --fail-with-body "$BASE_URL/ali/api/v1/tasks/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

插件当前原生路径映射如下：

| 模型族/操作 | 提交路径 | 响应 |
|---|---|---|
| Wan 2.7/2.6 image | `/ali/api/v1/services/aigc/image-generation/generation` | 异步 `output.task_id`，查询 task。 |
| Wan 2.5/2.2/Wanx 文生 | `/ali/api/v1/services/aigc/text2image/image-synthesis` | 异步 `output.task_id`，查询 task。 |
| Wan 2.5 I2I/Wanx edit | `/ali/api/v1/services/aigc/image2image/image-synthesis` | 异步。`input` 和 function schema 依型号。 |
| Qwen Image、Z-Image | `/ali/api/v1/services/aigc/multimodal-generation/generation` | 同步 `output.choices`，无需 query。 |

DashScope 任务成功查询检查 `output.task_status`，图片链接一般在 `output.results[]` / 模型专用输出。网关对未知 `task_id` 可按插件返回 `UNKNOWN` 业务状态，因此也检查 `output.task_status`。

完整字段和图片尺寸限制跟随对应 [Qwen Image API](https://help.aliyun.com/zh/model-studio/qwen-image-api)、[Wan Image API](https://help.aliyun.com/zh/model-studio/wan-image-generation-api-reference) 和该型号文档。另见统一的 [Seedream 5.5](/docs?operation=seedream-55)。

# OpenAI Video API

**创建** `POST /v1/videos` · JSON · `Authorization: Bearer $API_KEY`。该网关协议把请求解码后交给声明了 `openai_video` 的模型插件。字段支持范围取决于模型。任务状态与结果内容端点见下方。

```bash
curl --fail-with-body "$BASE_URL/v1/videos" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"doubao-seedance-2-5-260628","prompt":"海面上红色风筝掠过，电影镜头","seconds":5,"size":"1280x720","metadata":{"ratio":"16:9","generate_audio":false}}'
```

| 字段 | 类型 | 必填 | 行为与支持范围 |
|---|---|---|---|
| `model` | string | 是 | 已启用且声明 OpenAI Video 的网关模型。 |
| `prompt` | string | 按任务 | 文本生成提示词。纯图像驱动任务可由插件允许省略。 |
| `seconds` | integer | 否 | 输出秒数。默认、范围和枚举按厂商模型决定。例如 xAI 为 1–15 秒，默认 8；Seedance 标准模型允许 4–30 秒及 `-1` 自动。 |
| `size` | string | 否 | 可为 `WIDTHxHEIGHT` 或模型特定分辨率。转换规则按适配器。 |
| `input_reference` | URL/data URL/file | 否 | 参考图像快捷字段，不保证插件接受上传或每种源格式。 |
| `image` / `images` | URL / URL[] | 否 | 由模型适配器识别。多参考图须目标模型支持。 |
| `metadata` | object | 否 | 已支持的插件字段扩展。它不表示任意供应商原生字段会原样透传。 |
| `stream` | boolean | 否 | 视频结果是异步任务。创建返回任务收据，不是视频字节流。 |

创建响应为 `id`、`object: "video"`、`status`、`progress`、`created_at`。保存 `id` 供下列查询使用。

```bash
curl --fail-with-body "$BASE_URL/v1/videos/$VIDEO_ID" -H "Authorization: Bearer $API_KEY"
curl --fail-with-body "$BASE_URL/v1/videos/$VIDEO_ID/content" -H "Authorization: Bearer $API_KEY" -L -o video.mp4
```

查询状态为 `queued`、`in_progress`、`completed` 或 `failed`。完成后 content 路由返回媒体内容，由 `curl -L -o` 保存。失败检查响应的 `error`。轮询间隔按任务耗时退避，直到终态。若调用方未能收到创建响应，不要立即盲目重复创建。

这是跨插件入口。方舟 Seedance 的字段映射和完整支持表见 [Seedance 2.5 协议](/docs?operation=seedance-25)。其它原生字段请看 [Wan](/docs?operation=alibaba-video)、[Kling](/docs?operation=kling-video)、[xAI](/docs?operation=xai-video)、[Veo](/docs?operation=google-video)、[Vidu](/docs?operation=vidu-video)、[Hailuo](/docs?operation=hailuo-video) 和 [即梦](/docs?operation=jimeng-video)。

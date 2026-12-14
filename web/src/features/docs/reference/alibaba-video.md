# Alibaba Cloud DashScope · Wan Video

渠道插件提供 Wan 文生视频和图生视频两类异步原生路由。路径前缀 `/ali` 是网关渠道命名空间。客户端用网关 Bearer Key，DashScope key 及上游签名由渠道配置。

## Wan 文生视频

```bash
curl --fail-with-body "$BASE_URL/ali/api/v1/services/aigc/video-generation/video-synthesis" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"wan2.6-t2v","input":{"prompt":"日出时薄雾散开，山间溪流穿过森林"},"parameters":{"size":"1920*1080","duration":5,"prompt_extend":true,"watermark":false}}'
```

| 字段 | 类型 | 必填 | 限制 |
|---|---|---|---|
| `model` | string | 是 | 选插件 WAN 视频表中的模型，例如 `wan2.6-t2v`、`wan2.7-t2v`。 |
| `input.prompt` | string | 文生必填 | 视频生成提示词。 |
| `parameters.size` | string | 否 | 常见 `WIDTH*HEIGHT`。请求支持的尺寸受模型、宽高比和像素约束。插件也接受所实现的 resolution 别名。 |
| `parameters.duration` | integer | 按型号 | Wan 2.6 常用 5、10、15 秒；部分型号的允许值不同。省略时取型号默认时长。检查模型专属约束。 |
| `parameters.prompt_extend` | boolean | 否 | DashScope 提示词扩写开关，若插件接受则按原生值处理。 |
| `parameters.watermark` | boolean | 否 | 是否添加水印。 |
| `parameters.seed` | integer | 否 | 可选随机种子，取值范围依上游型号。 |
| `parameters.shot_type` | enum | 否 | 对支持多镜头生成的型号指定 `single` 或 `multi`。 |
| `parameters.audio` / `parameters` 其它字段 | model-specific | 否 | 音频、负向提示、镜头脚本和生成质量仅在型号文档定义时传入。 |

## Wan 图生视频

```bash
curl --fail-with-body "$BASE_URL/ali/api/v1/services/aigc/image2video/video-synthesis" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"wan2.6-i2v","input":{"prompt":"镜头缓慢推进，人物转头微笑","img_url":"https://cdn.example.com/first-frame.png"},"parameters":{"resolution":"720P","duration":5}}'
```

图生接口使用 `input.img_url`，同一图片素材支持 URL 或模型允许的传输形式。关键帧到视频、参考视频、参考音频不是所有 Wan 型号都开放。图片比例、尺寸、文件格式按 DashScope 型号检查。

## 查询任务

创建成功响应中保存 `output.task_id`。按原生 API 请求头轮询，直至 `SUCCEEDED` 或 `FAILED`。

```bash
curl --fail-with-body "$BASE_URL/ali/api/v1/tasks/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

返回的 `output.task_status` 是业务状态。成功视频 URL 位于 `output.video_url` 或该模型的输出字段。异步任务报错查看 `code`、`message`、`request_id`，不要只看 HTTP 200。任务链接时效、签名和可下载时间由 DashScope 决定。

当前模型表逐型号的可用分辨率和时长见本项目 [Wan 视频模型清单](https://help.aliyun.com/zh/model-studio/wan-video-generation-api-reference)。通用统一入口见 [OpenAI Video API](/docs?operation=openai-video)。

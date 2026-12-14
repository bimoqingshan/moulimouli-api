# Vidu 视频 API

Vidu 原生端点是不同生成任务的独立 schema。Vidu 原生授权可用渠道配置的 `Token` 语义，但调用 MouliMouli 网关时统一传 `Authorization: Bearer $API_KEY`。请求创建后保存 `task_id`。

## 文生视频

```bash
curl --fail-with-body "$BASE_URL/vidu/ent/v2/text2video" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"viduq3-pro","prompt":"A tiny boat passing under an old stone bridge","duration":5,"resolution":"720p","movement_amplitude":"auto","bgm":false}'
```

## 图生、首尾帧、参考生

```bash
curl --fail-with-body "$BASE_URL/vidu/ent/v2/start-end2video" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"viduq2-pro","images":["https://cdn.example.com/first.png","https://cdn.example.com/last.png"],"prompt":"The sun sets behind the skyline","duration":5,"resolution":"720p"}'
```

| 路由 | 用途 | 输入 |
|---|---|---|
| `POST /vidu/ent/v2/text2video` | 文生 | `model`、`prompt` 及 Vidu 控制项。 |
| `POST /vidu/ent/v2/img2video` | 图生 | `model`、起始图字段 `images` 或上游定义的 `image`。 |
| `POST /vidu/ent/v2/start-end2video` | 首尾帧 | `images` 按首帧、尾帧顺序各一张。 |
| `POST /vidu/ent/v2/reference2video` | 参考生 | `images` 为主体参考图，另传提示词。 |

| 字段 | 类型 | 约束 |
|---|---|---|
| `model` | string | 插件支持 viduq4-preview、viduq3、viduq2、viduq1、vidu2.0 等系列，端点与型号组合不同。 |
| `prompt` | string | 除部分 image-to-video 型号允许图驱动外，提供提示词。 |
| `images` | string[] | URL/上传媒体输入。数量及其语义由调用 route 区分。 |
| `duration` | integer | 可用范围按型号。插件表中的范围约 1–16 秒，vidu2.0 有 4/8 秒规格；型号可能只支持固定秒数。 |
| `resolution` | enum | 型号允许 `360p`、`540p`、`720p`、`1080p`、`2K`、`4K` 子集。 |
| `seed` | integer | 可选随机种子。 |
| `movement_amplitude` | enum | Vidu 支持时可选运动幅度。 |
| `bgm` | boolean | 型号支持时控制背景音乐。 |
| `callback_url` | URL | 当前网关拒绝 callback，改为轮询。 |

每个型号/路由精确的 duration 和 resolution 组合以 Vidu 官方型号清单及网关适配器校验为准，不能用某一端点的设置套所有 endpoint。

## 查询生成结果

```bash
curl --fail-with-body "$BASE_URL/vidu/ent/v2/tasks/$TASK_ID/creations" -H "Authorization: Bearer $API_KEY"
```

查询返回 `id`、`state`、`err_code`、`creations[]` 等 Vidu schema。状态为处理中时继续查询，完成后读取 `creations[].url` 或该型号结果字段。

[Vidu 视频 API 官方文档](https://platform.vidu.com/docs/api-reference/video-models)

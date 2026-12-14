# MiniMax Hailuo 视频

V1 与 MiniMax-H3 V2 使用不同 body 和 query response。请求经网关调用时用 Bearer gateway key。URL namespace 为 `/hailuo`。

## Hailuo V1 文生 / 图生

```bash
curl --fail-with-body "$BASE_URL/hailuo/v1/video_generation" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"MiniMax-Hailuo-02","prompt":"雨滴落在窗边，窗外城市灯光散景","duration":6,"resolution":"768P","prompt_optimizer":true,"aigc_watermark":false}'
```

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `model` | string | 是 | V1 型号，如 `MiniMax-Hailuo-2.3`、`MiniMax-Hailuo-02`、`T2V-01`、`I2V-01` 系列。 |
| `prompt` | string | 文生必填 | 文生描述。 |
| `first_frame_image` / `last_frame_image` | URL | 图生可选 | V1 首/尾帧扩展字段。 |
| `subject_reference` | object | 否 | 支持主体参考的 V1 型号扩展。 |
| `duration` | integer | 按型号 | V1 模型支持值不同。以具体型号官方表为准。 |
| `resolution` | string | 否 | 各 V1 型号固定质量档不同。 |
| `prompt_optimizer` | boolean | 否 | 是否优化提示词。 |
| `fast_pretreatment` | boolean | 否 | V1 支持时启用快速预处理。 |
| `aigc_watermark` | boolean | 否 | 是否添加 AI 生成标记。 |

创建响应有 `task_id`。查询 V1 任务后，如成功返回 `file_id`，使用 retrieve route 获得下载地址。

```bash
curl --fail-with-body "$BASE_URL/hailuo/v1/query/video_generation?task_id=$TASK_ID" -H "Authorization: Bearer $API_KEY"
curl --fail-with-body "$BASE_URL/hailuo/v1/files/retrieve?file_id=$FILE_ID" -H "Authorization: Bearer $API_KEY"
```

V1 供应商可能用 HTTP 200 返回 `{ "base_resp": {"status_code": ..., "status_msg": ...} }`。必须检查 `base_resp.status_code`。

## MiniMax-H3 V2 多模态内容

```bash
curl --fail-with-body "$BASE_URL/hailuo/v2/video_generation" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"model":"MiniMax-H3","prompt":"女孩走进春日花园","content":[{"type":"text","text":"女孩走进春日花园"},{"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example.com/start.png"}},{"type":"image_url","role":"last_frame","image_url":{"url":"https://cdn.example.com/end.png"}}],"duration":8,"resolution":"768P","ratio":"16:9"}'
```

| 字段 | 类型 | 约束 |
|---|---|---|
| `model` | string | `MiniMax-H3` 或 `MiniMax-H3-Max`。 |
| `content[]` | object[] | 有序 `text`、`image_url`、`video_url`、`audio_url`。图片 role 可为 first_frame、last_frame、middle_frame、reference_image。素材组合限制由 validator 强校验。 |
| `duration` | integer | H3 为 4–15 秒，H3 Max 为 5–15 秒，省略默认 5 秒。 |
| `resolution` | enum | H3 为 `768P` / `2K`。H3 Max 为 `480P` / `768P`。 |
| `ratio` | string | 输出画面比例，按 H3 原生支持值。 |
| `aigc_watermark` | boolean | V2 水印开关。 |
| `callback_url` | URL | 网关拒绝，使用查询。 |

```bash
curl --fail-with-body "$BASE_URL/hailuo/v2/query/video_generation/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

V2 query 返回 `{ "task": {"id":"…","status":"…","file_id":"…"} }` 形状。继续轮询到终态，取成功对象里的下载字段。查错时检查 V2 error type 和 message。不要将 V1 `base_resp` 与 V2 `task` 包装混读。

[MiniMax 视频 API 官方文档](https://platform.minimaxi.com/docs/api-reference/video-generation)

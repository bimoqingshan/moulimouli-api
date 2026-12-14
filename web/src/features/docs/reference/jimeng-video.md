# 火山引擎即梦视频

网关保留即梦提交和查询操作的 body。客户端使用网关 Bearer Key。渠道 AK/SK 用于网关对上游 V4 签名，不能在这条 gateway API 请求里替换成火山凭据。

## 提交任务

```bash
curl --fail-with-body "$BASE_URL/jimeng/api/common/v3/submit_task_v2" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"req_key":"jimeng_vgfm_t2v_l20","prompt":"一朵红色纸花在微风中展开","aspect_ratio":"16:9","seed":12345}'
```

| 字段 | 类型 | 必填 | 限制 |
|---|---|---|---|
| `req_key` | string | 是 | 业务产品 key。网关会按插件支持的产品校验，且请求必须使用该 key 可用的模型路由。 |
| `prompt` | string | 按操作 | 文生提示词。 |
| `image_urls` | string[] | 图生可用 | 网关/上游可以读取的 URL 数组。 |
| `binary_data_base64` | string[] | 图生可用 | Base64 素材数组。插件按实际图片数映射编辑/生成产品 key。 |
| `aspect_ratio` | enum | 否 | 插件支持 `16:9`、`9:16`、`1:1`、`4:3`、`3:4`、`21:9`。 |
| `seed` | integer | 否 | 可选种子。 |
| `frames` | integer | 条件必填 | 即梦 3.0 key 为 5 秒或 10 秒。缺省时插件按秒数设置为 121 或 241 帧。非 3.0 使用自身固定时长，frames 被移除。 |
| 其它原生字段 | model-specific | 否 | `template_id`、图像引导权重等只适用于特定 req_key。由上游该产品 schema 验证。 |

图像提交示例：

```bash
curl --fail-with-body "$BASE_URL/jimeng/api/common/v3/submit_task_v2" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"req_key":"jimeng_vgfm_t2v_l20","prompt":"沿着手绘草图生成动态镜头","image_urls":["https://cdn.example.com/sketch.png"],"aspect_ratio":"16:9","seed":12345}'
```

创建返回 `data.task_id` 或等价任务 ID。查询 body 带 `req_key` 与 `task_id`，请求其原生 get result 路由。

```bash
curl --fail-with-body "$BASE_URL/jimeng/api/common/v3/get_result_v2" -H "Authorization: Bearer $API_KEY" -H 'Content-Type: application/json' \
 -d '{"req_key":"jimeng_vgfm_t2v_l20","task_id":"'$TASK_ID'"}'
```

查询状态为成功时从 `data.video_url` 或该 req_key 的输出字段取视频。等待态继续轮询。失败检查 `code`、`message` 和 request id。网关把创建返回的任务 ID 用作后续查询 ID。

[火山即梦视频生成 API](https://www.volcengine.com/docs/85621/1537648)

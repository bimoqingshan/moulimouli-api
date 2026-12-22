# Volcengine Ark 媒体 API 接入

本文只描述本项目网关开放的 Ark 视频、图片和音频路由及其协议边界。完整的分参数、请求响应示例、查询方式和错误语义见服务端文档页对应章节：

- 视频统一入口和 Ark 原生路由：`/docs?operation=seedance-25`
- 图片生成、参考图和图层拆分：`/docs?operation=seedream-55`
- SeedAudio 1.5 生成、参考、分轨、翻配：`/docs?operation=audio`
- 网关基础地址、Key 和请求示例：`/docs?operation=quick-start`

客户端请求使用网关 API Key。上游 Ark API Key、Endpoint 映射和渠道凭证由管理员在渠道配置中设置。

## 视频

Seedance 2.5 统一协议使用 `POST /v1/videos`。请求可用 `model`、`prompt`、`seconds`、`size`、`content`、`duration`、`ratio`、`resolution`、`generate_audio`、`watermark` 等字段。`content[]` 可由有序 `text`、首帧/尾帧/参考图、参考视频、参考音频和 draft task 组成。标准 Seedance 2.5 duration 为 4–30 秒或 `-1` 自动。Flash 的可用分辨率仅 480p/720p。参数值会按当前 model profile 校验。

统一入口创建后返回 OpenAI Video task 形状。查询使用 `GET /v1/videos/{id}`，成功后以 `GET /v1/videos/{id}/content` 下载。

需要 Ark 原生响应时，创建使用 `POST /doubao/api/v3/contents/generations/tasks`，按返回 ID 使用 `GET /doubao/api/v3/contents/generations/tasks/{task_id}` 查询。原生状态为 Ark task 状态，不能与统一入口的状态名混用。

## 图片

Seedream 5.5 使用 `POST /doubao/api/v3/images/generations`，同步返回 Ark JSON。模型为 `doubao-seedream-5-5-261028` 或配置的对应 Endpoint 映射。JSON 支持 prompt、image[]、size、response_format、output_format、background、watermark、seed、sequential_image_generation 及 layer_decomposition。5.5 最多 10 张参考图，输出 size 支持 1K/1.5K/2K 或满足像素及比例边界的 WxH。拆层使用单张输入图、`layer_decomposition_options.max_images` 和 `text_recognition`。Seedream 5.5 不支持 `stream: true` 或 `sequential_image_generation: "auto"`。

OpenAI Images 兼容入口为 `POST /v1/images/generations` 与 `POST /v1/images/edits`，返回 OpenAI `created` + `data[]`，并不等价于 Ark 原生响应。

## 音频

SeedAudio 1.5 同步 JSON 入口为 `POST /v1/audio/generations`，Ark 原生形状为 `POST /doubao/api/v3/contents/generations`。`content[]` 按操作使用 text、reference_audio、reference_video、reference_image、separate_audio 或 dubbing_video。参考图片不能与参考音视频混用。音频分轨最多输出 6 条音轨；视频翻配要求 `dubbing_config.target_language`。请求会返回音频/视频/字幕产物 URL 及 usage，不创建轮询任务。下载链接需按 Ark 规定的有效期及时读取。

OpenAI 兼容音频路由则按操作分开：`POST /v1/audio/speech` 用 JSON 输入并返回音频字节，`POST /v1/audio/transcriptions` 与 `POST /v1/audio/translations` 用 multipart 上传音频文件。它们不是 SeedAudio Content Generation 的别名。

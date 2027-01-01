const TOKEN_VIDEO_MODELS = [
  "doubao-seedance-2-6-261215",
  "doubao-seedance-2-6-flash-261215",
  "doubao-seedance-2-6-tj",
  "doubao-seedance-2-6-flash-tj",
  "doubao-seedance-2-5-260628",
  "doubao-seedance-2-5-flash-261115",
  "doubao-seedance-2-0-260128",
  "doubao-seedance-2-0-fast-260128",
  "doubao-seedance-2-0-mini-260615",
  "doubao-seedance-2-0-10086",
  "artsdance-2-6-pro-270101",
  "artsdance-2-6-flash-270101",
  "artsdance-2-5-pro-261101",
  "artsdance-2-5-flash-261101",
  "artsdance-2-0-pro-261101",
  "artsdance-2-5-260628",
  "artsdance-2-5-flash-261115",
  "artsdance-2-5-260628-tj",
  "artsdance-2-5-flash-261115-tj",
  "artsdance-2-0-260128",
  "artsdance-2-0-260128-tj",
  "artsdance-2-0-fast-260128",
  "artsdance-2-0-mini-260615",
  "artsdance-2-0-fast-260801",
  "artsdance-2-0-mini-260801",
  "qqdance-2-5-tx",
  "qqdance-2-0-tx",
  "qqdance-2-0-fast-tx",
  "qqdance-2-0-mini-tx",
  "seedance-2.6",
  "seedance-2.6-flash",
  "seedance-2.5",
  "seedance-2.5-flash",
  "seedance-2.0",
  "seedance-2.0-fast",
  "seedance-2.0-mini",
];

const REF_FLAG_SECONDS_MODELS = [
  "doubao-seedance-2-6-stj",
  "doubao-seedance-2-6-flash-stj",
];

const KLING4_MODELS = [
  "kling-4.0",
  "kling-4.0-flash",
  "kling-4.0-261101",
];

const HAPPYWAN_PRIME_MODELS = ["happywan-prime", "happywan-prime-tj"];

const IO_SECONDS_MODELS = [
  "happywan",
  "happywan-tj",
  "wan3.0-video",
  "wan3.0-video-tj",
  "wan3.0-video-prime",
  "wan3.0-video-prime-tj",
  "pixverse-v7",
  "muse-video-2",
  "muse-video-2-tj",
  "artsdance-tx-2-5-260901",
  "artsdance-tx-2-0-260901",
  "artsdance-tx-H3-260901",
  "muse-video-2.0",
];

const MINIMAX_H3_MODELS = ["MiniMax-H3", "MiniMax-H3-Max"];

const SECONDS_RES_MODELS = [
  "kling-4-5-preview",
  "magi-2",
  "magi-2-sand",
  "magi-2-tj",
  "kling-4.5",
];

const ALL_VIDEO_MODELS = [].concat(
  TOKEN_VIDEO_MODELS,
  REF_FLAG_SECONDS_MODELS,
  KLING4_MODELS,
  HAPPYWAN_PRIME_MODELS,
  IO_SECONDS_MODELS,
  MINIMAX_H3_MODELS,
  SECONDS_RES_MODELS,
);

const MAX_TOKEN_FACT = 2147483647;

const RESOLUTION_DIMENSIONS = {
  "480p": { w: 854, h: 480 },
  "720p": { w: 1280, h: 720 },
  "768p": { w: 1360, h: 768 },
  "1080p": { w: 1920, h: 1080 },
  "2k": { w: 2560, h: 1440 },
  "4k": { w: 3840, h: 2160 },
};

const VIDEO_INPUT_ENUM = {
  enum: ["none", "video"],
  description: { en: "Reference video input", zh: "参考视频输入" },
  enumLabels: {
    none: { en: "No reference video", zh: "无参考视频" },
    video: { en: "With reference video", zh: "有参考视频" },
  },
};

const TOKEN_VIDEO_USAGE_SCHEMA = {
  tokens: {
    type: "number",
    unit: "token",
    description: { en: "Billing token unit price", zh: "计费 Token 单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  video_input: VIDEO_INPUT_ENUM,
};

const TOKEN_VIDEO_USAGE_EXAMPLES = [
  { label: "720p · 5s", facts: { tokens: 108000, resolution: "720p", video_input: "none" } },
  { label: "1080p · 5s · 参考视频", facts: { tokens: 243000, resolution: "1080p", video_input: "video" } },
];

const REF_FLAG_SECONDS_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  video_input: VIDEO_INPUT_ENUM,
};

const IO_SECONDS_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Output video generation unit price", zh: "输出视频生成单价" },
  },
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video billing unit price", zh: "参考视频计费单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  video_input: VIDEO_INPUT_ENUM,
};

const SECONDS_RES_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

const KLING4_USAGE_SCHEMA = Object.assign({}, REF_FLAG_SECONDS_USAGE_SCHEMA, {
  reference_seconds: IO_SECONDS_USAGE_SCHEMA.reference_seconds,
});

const HAPPYWAN_PRIME_USAGE_SCHEMA = Object.assign({}, IO_SECONDS_USAGE_SCHEMA, {
  dynamic_range: {
    enum: ["sdr", "hdr"],
    enumLabels: { sdr: "SDR", hdr: "HDR" },
    description: { en: "Output video dynamic range", zh: "输出视频动态范围" },
  },
});

const MINIMAX_H3_USAGE_SCHEMA = Object.assign({}, SECONDS_RES_USAGE_SCHEMA, {
  extra_images: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Additional reference image unit price", zh: "额外参考图单价" },
  },
});

const DEFAULT_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "video", zh: "条" },
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "kemei-video",
  name: "KeMei Video",
  icon: "text:KM",
  description: {
    en: "KeMei video generation via unified Video API",
    zh: "可美视频生成统一协议适配",
  },
  version: "1.0.5",
  author: { name: "MouliMouli" },
  baseUrl: "https://token.xinhankr.com",
  models: ALL_VIDEO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: DEFAULT_USAGE_SCHEMA,
  usageProfiles: [
    { models: TOKEN_VIDEO_MODELS, schema: TOKEN_VIDEO_USAGE_SCHEMA, examples: TOKEN_VIDEO_USAGE_EXAMPLES },
    { models: REF_FLAG_SECONDS_MODELS, schema: REF_FLAG_SECONDS_USAGE_SCHEMA },
    { models: KLING4_MODELS, schema: KLING4_USAGE_SCHEMA },
    { models: HAPPYWAN_PRIME_MODELS, schema: HAPPYWAN_PRIME_USAGE_SCHEMA },
    { models: IO_SECONDS_MODELS, schema: IO_SECONDS_USAGE_SCHEMA },
    { models: MINIMAX_H3_MODELS, schema: MINIMAX_H3_USAGE_SCHEMA },
    { models: SECONDS_RES_MODELS, schema: SECONDS_RES_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function trimmedString(value) {
  return typeof value === "string" ? value.trim() : "";
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function hasModel(list, model) {
  return list.indexOf(trimmed(model)) >= 0;
}

function currentModel(ctx) {
  return trimmed(ctx && (ctx.upstreamModel || ctx.model));
}

function supportsSmartDuration(model) {
  const m = trimmed(model).toLowerCase();
  return (
    m.indexOf("seedance") >= 0 ||
    m.indexOf("artsdance") >= 0 ||
    m.indexOf("qqdance") >= 0 ||
    m.indexOf("wan3.0") >= 0 ||
    m.indexOf("happywan") >= 0
  );
}

function maxDurationForModel(model) {
  const m = trimmed(model).toLowerCase();
  if (m.indexOf("happywan") === 0) return 45;
  if (m.indexOf("2-0") >= 0 || m.indexOf("2.0") >= 0) return 15;
  return 30;
}

function forbidsAdaptiveRatio(model) {
  const m = trimmed(model).toLowerCase();
  return (
    m === "pixverse-v7" ||
    m.indexOf("muse-video-2") === 0 ||
    m.indexOf("magi-2") === 0 ||
    m === "kling-4-5-preview" ||
    m === "kling-4.5"
  );
}

function isWxHSize(value) {
  return /^\d{2,5}x\d{2,5}$/i.test(trimmed(value));
}

function defaultResolutionForModel(model) {
  const m = trimmed(model);
  if (m === "MiniMax-H3" || m === "MiniMax-H3-Max" || m === "artsdance-tx-H3-260901") return "768p";
  if (m === "magi-2" || m === "magi-2-sand" || m === "magi-2-tj" || m === "kling-4-5-preview") return "1080p";
  return "720p";
}

function requestedResolution(req, model) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = trimmed(req.resolution || metadata.resolution).toLowerCase();
  if (raw === "4k" || raw === "2160p") return "4k";
  if (raw === "2k" || raw === "1440p") return "2k";
  if (raw === "1080p") return "1080p";
  if (raw === "768p") return "768p";
  if (raw === "720p") return "720p";
  if (raw === "480p") return "480p";
  const size = trimmed(req.size).toLowerCase();
  if (size === "4k" || size === "4096x4096" || size === "3840x2160" || size === "2160x3840") return "4k";
  if (size === "2k" || size === "2048x2048" || size === "2560x1440" || size === "1440x2560") return "2k";
  if (size === "1920x1080" || size === "1080x1920" || size === "1080p") return "1080p";
  if (size === "768p") return "768p";
  if (size === "1280x720" || size === "720x1280" || size === "720p") return "720p";
  if (size === "854x480" || size === "480x854" || size === "480p") return "480p";
  return defaultResolutionForModel(model);
}

function normalizeResolution(req, model) {
  const resolution = requestedResolution(req, model);
  // An unsupported upstream resolution cannot be priced as a different tier.
  if (hasModel(TOKEN_VIDEO_MODELS, model) || hasModel(REF_FLAG_SECONDS_MODELS, model) || hasModel(KLING4_MODELS, model)) {
    if (resolution === "2k" || resolution === "768p") throw new Error("unsupported resolution for " + model);
    if (model.indexOf("doubao-seedance-2-6") === 0) {
      const flash = model.indexOf("-flash-") >= 0;
      if ((resolution === "4k" && flash) || (resolution === "480p" && (!flash || model.endsWith("-stj")))) {
        throw new Error("unsupported resolution for " + model);
      }
    }
  }
  if (hasModel(MINIMAX_H3_MODELS, model) || model === "artsdance-tx-H3-260901") {
    if (resolution === "720p") return "768p";
  }
  if (model === "magi-2" || model === "magi-2-sand" || model === "magi-2-tj") {
    return "1080p";
  }
  return resolution;
}

function happyWanDynamicRange(req, resolution) {
  const value = trimmed(req.dynamic_range || (req.metadata && req.metadata.dynamic_range) || "sdr").toLowerCase();
  if (value === "hdr" && resolution !== "4k") throw new Error("HappyWan Prime HDR requires 4k resolution");
  if (value !== "sdr" && value !== "hdr") throw new Error("dynamic_range must be sdr or hdr");
  return value;
}

function normalizeDuration(req, model) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : metadata.duration;
  if (raw === undefined || raw === null || raw === "") return 5;
  const num = Number(raw);
  if (!Number.isFinite(num)) throw new Error("seconds must be a finite number");
  if (num === -1) {
    if (!supportsSmartDuration(model)) throw new Error("smart duration (-1) is not supported by " + model);
    return -1;
  }
  if (!Number.isInteger(num) || num < 1 || num > 3600) throw new Error("seconds must be an integer between 1 and 3600");
  return num;
}

function billableDuration(req, model) {
  const duration = normalizeDuration(req, model);
  return duration === -1 ? maxDurationForModel(model) : duration;
}

function normalizeReferenceSeconds(req) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = req.reference_seconds !== undefined ? req.reference_seconds : metadata.reference_seconds;
  if (raw !== undefined && raw !== null && raw !== "") {
    const num = Number(raw);
    if (!Number.isFinite(num) || num < 0 || num > 3600) {
      throw new Error("reference_seconds must be between 0 and 3600");
    }
    return num;
  }
  let sum = 0;
  if (Array.isArray(req.videos)) {
    for (const entry of req.videos) {
      if (entry && typeof entry === "object" && trimmed(entry.url) && entry.duration !== undefined && entry.duration !== null && entry.duration !== "") {
        const d = Number(entry.duration);
        if (Number.isFinite(d) && d > 0) sum += d;
      }
    }
  }
  if (sum <= 0) return 0;
  return Math.min(3600, sum);
}

function estimateTokens(seconds, refSeconds, resolution) {
  const dims = RESOLUTION_DIMENSIONS[resolution] || RESOLUTION_DIMENSIONS["720p"];
  const totalSec = Math.max(1, seconds + refSeconds);
  const raw = Math.round((totalSec * dims.w * dims.h * 24) / 1024);
  if (!Number.isFinite(raw) || raw < 1) return 1;
  return Math.min(MAX_TOKEN_FACT, raw);
}

function collectMedia(req) {
  let firstFrame = trimmed(req.first_frame || req.first_frame_image || req.first_frame_url);
  let lastFrame = trimmed(req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail);
  const images = [];
  const videos = [];
  const audios = [];

  if (firstFrame) images.push({ url: firstFrame, role: "first_frame" });
  if (lastFrame) images.push({ url: lastFrame, role: "last_frame" });
  if (trimmed(req.input_reference)) {
    images.push({ url: trimmed(req.input_reference), role: "reference_image" });
  }
  const rawImages = Array.isArray(req.images) ? req.images : Array.isArray(req.image_urls) ? req.image_urls : [];
  for (const entry of rawImages) {
    if (typeof entry === "string" && trimmed(entry)) {
      images.push({ url: trimmed(entry), role: "reference_image" });
    } else if (entry && typeof entry === "object" && trimmed(entry.url)) {
      const role = trimmed(entry.role || entry.type).toLowerCase();
      const url = trimmed(entry.url);
      if (role === "first_frame") {
        if (!firstFrame) {
          firstFrame = url;
          images.push({ url: url, role: "first_frame" });
        }
      } else if (role === "last_frame") {
        if (!lastFrame) {
          lastFrame = url;
          images.push({ url: url, role: "last_frame" });
        }
      } else if (role === "middle_frame" || role === "refer_image") {
        images.push({ url: url, role: role });
      } else {
        images.push({ url: url, role: "reference_image" });
      }
    }
  }
  if (Array.isArray(req.videos)) {
    for (const entry of req.videos) {
      if (typeof entry === "string" && trimmed(entry)) videos.push(trimmed(entry));
      else if (entry && typeof entry === "object" && trimmed(entry.url)) videos.push(trimmed(entry.url));
    }
  }
  if (Array.isArray(req.audios)) {
    for (const entry of req.audios) {
      if (typeof entry === "string" && trimmed(entry)) audios.push(trimmed(entry));
      else if (entry && typeof entry === "object" && trimmed(entry.url)) audios.push(trimmed(entry.url));
    }
  }
  return {
    images: images,
    videos: videos,
    audios: audios,
    hasFrameRole: Boolean(firstFrame || lastFrame),
    hasAnyMedia: Boolean(images.length > 0 || videos.length > 0 || audios.length > 0),
  };
}

function resolveOriginTaskId(publicId, originTasks) {
  const id = trimmed(publicId);
  if (!id || !Array.isArray(originTasks)) return id;
  for (const task of originTasks) {
    if (task && task.taskId === id && trimmed(task.upstreamTaskId)) return trimmed(task.upstreamTaskId);
  }
  return id;
}

function validateDraftOptions(req) {
  if (req.return_last_frame !== undefined && typeof req.return_last_frame !== "boolean") {
    throw new Error("return_last_frame must be a boolean");
  }
  if (req.draft !== undefined && typeof req.draft !== "boolean") {
    throw new Error("draft must be a boolean");
  }
  const draftTaskId = trimmed(req.draft_task_id || req.draft_id);
  if (req.draft === true && draftTaskId) {
    throw new Error("draft and draft_task_id cannot be combined");
  }
  return draftTaskId;
}

function videoURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  if (Array.isArray(data.data) && data.data.length > 0 && data.data[0] && typeof data.data[0] === "object") {
    const firstUrl = trimmedString(data.data[0].url) || trimmedString(data.data[0].video_url);
    if (firstUrl) return firstUrl;
  }
  return (
    trimmedString(data.video_url) ||
    trimmedString(data.videoUrl) ||
    trimmedString(data.result_url) ||
    trimmedString(data.url) ||
    (data.content && trimmedString(data.content.video_url)) ||
    (data.data && !Array.isArray(data.data) && trimmedString(data.data.video_url)) ||
    (data.output && (trimmedString(data.output.videoUrl) || trimmedString(data.output.url))) ||
    ""
  );
}

function lastFrameURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  if (Array.isArray(data.data) && data.data.length > 0 && data.data[0] && typeof data.data[0] === "object") {
    const firstLastFrame = trimmedString(data.data[0].last_frame_url);
    if (firstLastFrame) return firstLastFrame;
  }
  return (
    trimmedString(data.last_frame_url) ||
    (data.content && trimmedString(data.content.last_frame_url)) ||
    (data.output && trimmedString(data.output.last_frame_url)) ||
    (data.data && !Array.isArray(data.data) && trimmedString(data.data.last_frame_url)) ||
    ""
  );
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "video generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.fail_reason)) return trimmed(body.fail_reason);
  if (trimmed(body.message)) return trimmed(body.message);
  return "video generation failed";
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const model = currentModel(ctx);
  const prompt = trimmed(req.prompt);
  const draftTaskId = validateDraftOptions(req);
  if (!prompt && !draftTaskId) throw new Error("prompt is required");

  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const collected = collectMedia(req);
  const body = {
    model: model,
    duration: normalizeDuration(req, model),
    resolution: normalizeResolution(req, model),
  };
  if (hasModel(HAPPYWAN_PRIME_MODELS, model)) body.dynamic_range = happyWanDynamicRange(req, body.resolution);
  if (prompt) body.prompt = prompt;
  if (trimmed(req.negative_prompt)) body.negative_prompt = trimmed(req.negative_prompt);
  if (isWxHSize(req.size)) body.size = trimmed(req.size);

  const ratio = trimmed(req.ratio || req.aspect_ratio || metadata.ratio);
  if (ratio) {
    if (ratio.toLowerCase() !== "adaptive" || !forbidsAdaptiveRatio(model)) {
      body.ratio = ratio;
    }
  } else if (collected.hasFrameRole && !forbidsAdaptiveRatio(model)) {
    body.ratio = "adaptive";
  }

  if (collected.images.length > 0) body.images = collected.images;
  if (collected.videos.length > 0) body.videos = collected.videos;
  if (collected.audios.length > 0) body.audios = collected.audios;

  if (typeof req.generate_audio === "boolean") body.generate_audio = req.generate_audio;
  if (typeof req.watermark === "boolean") body.watermark = req.watermark;
  if (req.seed !== undefined && req.seed !== null && Number.isFinite(Number(req.seed))) body.seed = Number(req.seed);
  if (typeof req.return_last_frame === "boolean") body.return_last_frame = req.return_last_frame;
  if (typeof req.draft === "boolean") body.draft = req.draft;
  if (draftTaskId) body.draft_task_id = resolveOriginTaskId(draftTaskId, ctx.originTasks);
  if (trimmed(req.output_format)) body.output_format = trimmed(req.output_format);
  if (trimmed(req.omni_reference_task_type)) body.omni_reference_task_type = trimmed(req.omni_reference_task_type);
  if (req.camera_control !== undefined) body.camera_control = req.camera_control;
  if (req.previous_video !== undefined) body.previous_video = req.previous_video;

  return {
    url: baseURL(ctx) + "/v1/video/generations",
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
    body: body,
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  const taskId = trimmed(body.task_id || body.id || (body.data && (body.data.task_id || body.data.id)));
  if (!taskId) throw new Error(errorMessage(body));
  const result = { taskId: taskId, taskData: body };
  const model = currentModel(ctx);
  if (hasModel(KLING4_MODELS, model) && collectMedia(ctx.requestBody || {}).videos.length > 0) {
    // Polling has no request body. Either measured duration may arrive on its own.
    result.state = {
      outputSeconds: billableDuration(ctx.requestBody, model),
      inputSeconds: normalizeReferenceSeconds(ctx.requestBody),
    };
  }
  return result;
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const model = currentModel(ctx);
  const resolution = normalizeResolution(req, model);
  const seconds = billableDuration(req, model);
  const collected = collectMedia(req);
  const muse = model.indexOf("muse-video-2") === 0;
  const hasVideo = collected.videos.length > 0 || (muse && Boolean(req.previous_video));
  const videoInput = hasVideo ? "video" : "none";
  const refSeconds = hasVideo ? normalizeReferenceSeconds(req) : 0;

  if (hasModel(TOKEN_VIDEO_MODELS, model)) {
    return {
      tokens: estimateTokens(seconds, refSeconds, resolution),
      resolution: resolution,
      video_input: videoInput,
    };
  }
  const facts = { seconds: seconds, resolution: resolution };
  if (hasModel(MINIMAX_H3_MODELS, model)) {
    facts.extra_images = Math.max(0, collected.images.length - 5);
    return facts;
  }
  if (hasModel(SECONDS_RES_MODELS, model)) return facts;
  if (hasModel(REF_FLAG_SECONDS_MODELS, model)) {
    facts.video_input = videoInput;
    return facts;
  }
  if (hasModel(KLING4_MODELS, model) || hasModel(IO_SECONDS_MODELS, model) || hasModel(HAPPYWAN_PRIME_MODELS, model)) {
    facts.video_input = videoInput;
    facts.reference_seconds = muse ? Math.ceil(refSeconds) : refSeconds;
    // KeMei bills Kling 4 video input for at least the output duration.
    if (hasModel(KLING4_MODELS, model) && hasVideo) facts.reference_seconds = Math.max(seconds, refSeconds);
    if (hasModel(HAPPYWAN_PRIME_MODELS, model)) facts.dynamic_range = happyWanDynamicRange(req, resolution);
    return facts;
  }
  facts.count = 1;
  return facts;
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/video/generations/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
  };
}

export function parseTaskResult(ctx, body) {
  const payload = body && typeof body === "object" ? body : {};
  const status = trimmed(payload.status || payload.state || (payload.data && !Array.isArray(payload.data) && payload.data.status)).toLowerCase();
  if (status === "pending" || status === "queued" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    const prog = payload.progress !== undefined ? String(payload.progress).replace(/%$/, "") + "%" : "50%";
    return { status: "IN_PROGRESS", progress: prog };
  }
  if (status === "completed" || status === "succeeded" || status === "success") {
    const result = { status: "SUCCESS", progress: "100%" };
    const url = videoURLFromData(payload);
    if (url) result.url = url;
    return result;
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function listArtifacts(task) {
  return task.status === "SUCCESS" ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}

export function buildContentRequest(ctx) {
  if (ctx.artifactKey !== "video") throw new Error("artifact_not_found");
  const url = videoURLFromData(ctx.data);
  if (!url) throw new Error("artifact_not_found");
  return { url: url, method: ctx.clientRequest.method, credentialless: true };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = currentModel(task);
  const payload = body && typeof body === "object" ? body : {};
  const usage = payload.usage && typeof payload.usage === "object" ? payload.usage : {};
  if (hasModel(TOKEN_VIDEO_MODELS, model)) {
    const rawTokens = usage.completion_tokens !== undefined ? usage.completion_tokens : usage.total_tokens;
    const tokens = Number(rawTokens);
    if (rawTokens !== undefined && rawTokens !== null && Number.isInteger(tokens) && tokens >= 1 && tokens <= MAX_TOKEN_FACT) {
      return { tokens: Math.min(tokens, MAX_TOKEN_FACT) };
    }
    return {};
  }
  const facts = {};
  const muse = model.indexOf("muse-video-2") === 0;
  // usage.duration may already include input time. Only apply the output component here.
  const seconds = Number(usage.output_video_duration ?? usage.output_duration ?? payload.duration ?? payload.seconds);
  if (Number.isFinite(seconds) && seconds > 0 && seconds <= 3600) {
    facts.seconds = muse ? Math.ceil(seconds) : seconds;
  }
  if (hasModel(IO_SECONDS_MODELS, model) || hasModel(HAPPYWAN_PRIME_MODELS, model) || hasModel(KLING4_MODELS, model)) {
    const rawRef = usage.input_video_duration ?? payload.reference_seconds;
    const refSec = Number(rawRef);
    if (rawRef !== undefined && rawRef !== null && rawRef !== "" && Number.isFinite(refSec) && refSec >= 0 && refSec <= 3600) {
      facts.reference_seconds = muse ? Math.ceil(refSec) : refSec;
    }
    if (hasModel(KLING4_MODELS, model) && task.state) {
      facts.reference_seconds = Math.max(facts.seconds ?? task.state.outputSeconds, facts.reference_seconds ?? task.state.inputSeconds);
    }
  }
  return facts;
}

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      const draftTaskId = validateDraftOptions(req);
      if (!trimmed(req.prompt) && !draftTaskId) throw new Error("prompt is required");
      normalizeDuration(req, ctx.model);
      if (req.reference_seconds !== undefined) normalizeReferenceSeconds(req);
      const intent = {
        kind: "submit",
        model: ctx.model,
        action: collectMedia(req).hasAnyMedia || draftTaskId ? "image_to_video" : "text_to_video",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
      if (draftTaskId) intent.originTaskIds = [draftTaskId];
      return intent;
    },
    render: function (ctx, task) {
      const output = {};
      if (task.status === "SUCCESS") {
        const lastFrameUrl = lastFrameURLFromData(task.data);
        if (lastFrameUrl) output.last_frame_url = lastFrameUrl;
      }
      if (task.status === "FAILURE") {
        output.error = { code: "video_generation_failed", message: task.fail_reason || "video generation failed" };
      }
      return output;
    },
  },
};

export function buildBalanceRequest(ctx) {
  return {
    method: "GET",
    path: "/v1/balance",
    headers: { Accept: "application/json", Authorization: "Bearer " + ctx.apiKey },
  };
}

export function parseBalance(ctx, resp) {
  if (!resp || resp.status !== 200) {
    return { error: "HTTP " + (resp ? resp.status : "error") };
  }
  let body;
  try {
    body = JSON.parse(resp.body || "{}");
  } catch (e) {
    return { error: "invalid balance JSON response" };
  }
  if (!body || typeof body !== "object" || body.success === false) {
    return { error: trimmed(body && body.message) || "balance query failed" };
  }
  if (body.is_active === 0 || body.is_active === false) {
    return { error: "upstream token is disabled" };
  }
  const windows = [];
  const pushWindow = function (nameEn, nameZh, limitVal, usedVal) {
    const limit = Number(limitVal);
    if (!Number.isFinite(limit) || limit <= 0) return;
    const used = Number(usedVal);
    windows.push({
      name: { en: nameEn, zh: nameZh },
      used: Number.isFinite(used) && used >= 0 ? used : 0,
      limit: limit,
      unit: "CNY",
    });
  };
  pushWindow("Total quota", "总配额", body.quota_limit, body.used_balance);
  pushWindow("Daily quota", "日配额", body.daily_quota_limit, body.daily_used_balance);
  pushWindow("Weekly quota", "周配额", body.weekly_quota_limit, body.weekly_used_balance);
  pushWindow("Monthly quota", "月配额", body.monthly_quota_limit, body.monthly_used_balance);
  const remain = Number(body.remain_balance);
  if (body.remain_balance !== undefined && body.remain_balance !== null && Number.isFinite(remain) && remain >= 0) {
    const result = { amount: remain, currency: "CNY" };
    if (windows.length > 0) result.windows = windows;
    return result;
  }
  if (body.unlimited_quota === true) {
    const result = { unlimited: true };
    if (windows.length > 0) result.windows = windows;
    return result;
  }
  return { error: "balance response missing remain_balance" };
}

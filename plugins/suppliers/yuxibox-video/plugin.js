const MINIMAX_H3_MODELS = [
  "minimax-h3-15s",
  "minimax-h3-fast",
  "minimax-h3-quality",
  "MiniMax-H3",
];

const REF_SECONDS_MODELS = [
  "happywan",
  "happywan-prime",
  "pixverse-v7",
  "seedance2.5-s-stable",
  "seedance2.6-10-stable",
  "seedance2.6-flash-s-w",
  "seedance2.6-s-w",
  "seedance2.6-stable",
];

const FLASH_MODEL = "seedance-2.6-flash";

const REF_VIDEO_FLAG_MODELS = [
  "seedance2.0-Y",
  "seedance2.5-Y",
  "seedance2.6-Y",
  "seedance2.6-flash-Y",
  FLASH_MODEL,
  "seedance-2.0",
];

const SECONDS_ONLY_MODELS = [
  "kling4.5-w",
  "muse-video-2.0-Y",
  "seedance2.0-fast-Y",
  "seedance2.0-mini-Y",
  "seedance2.5-flash-Y",
  "seedance-2.5-flash",
  "seedance-2.0-fast",
  "seedance-2.0-mini",
  "kling-4.5",
  "muse-video-2.0",
];

const PER_VIDEO_MODELS = [
  "happywan-deal",
  "kling4.5-deal",
  "magi-2",
  "seedance-2.5",
  "seedance-2.5-flash-w",
  "seedance-2.6",
  "seedance2.5-jw",
  "seedance2.5-ss",
  "seedance2.5-sss",
  "seedance2.5-yx-count",
  "seedance2.5-yx-ml",
  "seedance2.6-flash-az-t",
  "seedance2.6-flash-az-限时",
  "seedance2.6-flash-w",
  "seedance2.6-jw",
  "seedance2.6-sss",
  "seedance2.6-w",
  "vidu-q4-nopeak",
  "vidu-q4",
];

const ALL_VIDEO_MODELS = [].concat(
  MINIMAX_H3_MODELS,
  REF_SECONDS_MODELS,
  REF_VIDEO_FLAG_MODELS,
  SECONDS_ONLY_MODELS,
  PER_VIDEO_MODELS,
);

const MINIMAX_H3_USAGE_SCHEMA = {
  billing_period: {
    enum: ["peak", "off_peak"],
    description: { en: "Submission time period", zh: "提交时段" },
    enumLabels: {
      peak: {
        en: "Peak (08:00-24:00, UTC+8)",
        zh: "高峰（北京时间 08:00-24:00）",
      },
      off_peak: {
        en: "Off-peak (00:00-08:00, UTC+8)",
        zh: "空闲（北京时间 00:00-08:00）",
      },
    },
  },
  resolution: {
    enum: ["480p", "768p"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
};

const REF_SECONDS_USAGE_SCHEMA = {
  reference_duration_source: {
    enum: ["reserved", "reported", "declared"],
    description: { en: "Reference duration source", zh: "参考时长来源" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Output video generation unit price", zh: "输出视频生成单价" },
  },
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video generation unit price", zh: "参考视频计费单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

const REF_VIDEO_FLAG_USAGE_SCHEMA = {
  reference_video: {
    enum: ["no", "yes"],
    description: { en: "Reference video input", zh: "参考视频输入" },
    enumLabels: {
      no: { en: "Without reference video", zh: "不含参考视频" },
      yes: { en: "With reference video", zh: "含参考视频" },
    },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
};

const SECONDS_ONLY_USAGE_SCHEMA = {
  resolution: {
    enum: ["480p", "720p", "1080p"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
};

const PER_VIDEO_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "video", zh: "条" },
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

const FLASH_USAGE_SCHEMA = {
  count: PER_VIDEO_USAGE_SCHEMA.count,
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video input unit price", zh: "参考视频输入单价" },
  },
  reference_duration_source: REF_SECONDS_USAGE_SCHEMA.reference_duration_source,
  // Keep the previous profile's fields for existing provider expressions.
  reference_video: REF_VIDEO_FLAG_USAGE_SCHEMA.reference_video,
  resolution: REF_VIDEO_FLAG_USAGE_SCHEMA.resolution,
  seconds: REF_SECONDS_USAGE_SCHEMA.seconds,
};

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
  key: "yuxibox-video",
  name: "YuxiBox Video",
  icon: "text:YX",
  description: {
    en: "YuxiBox video generation via unified Video API",
    zh: "YuxiBox 视频生成统一协议适配",
  },
  version: "2.2.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://yuxibox.xyz",
  models: ALL_VIDEO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: DEFAULT_USAGE_SCHEMA,
  usageProfiles: [
    { models: MINIMAX_H3_MODELS, schema: MINIMAX_H3_USAGE_SCHEMA },
    { models: REF_SECONDS_MODELS, schema: REF_SECONDS_USAGE_SCHEMA },
    { models: REF_VIDEO_FLAG_MODELS.filter(name => name !== FLASH_MODEL), schema: REF_VIDEO_FLAG_USAGE_SCHEMA },
    { models: [FLASH_MODEL], schema: FLASH_USAGE_SCHEMA },
    { models: SECONDS_ONLY_MODELS, schema: SECONDS_ONLY_USAGE_SCHEMA },
    { models: PER_VIDEO_MODELS, schema: PER_VIDEO_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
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

function isFlash(ctx) {
  const target = currentModel(ctx).toLowerCase();
  if (target === FLASH_MODEL) return true;
  // Match the host's profile fallback when mapping to a vendor endpoint ID.
  return trimmed(ctx.model).toLowerCase() === FLASH_MODEL &&
    !ALL_VIDEO_MODELS.some(name => name.toLowerCase() === target);
}

function isMinimaxH3(model) {
  return hasModel(MINIMAX_H3_MODELS, model);
}

function isRefSeconds(model) {
  return hasModel(REF_SECONDS_MODELS, model);
}

function isRefVideoFlag(model) {
  return hasModel(REF_VIDEO_FLAG_MODELS, model);
}

function isSecondsOnly(model) {
  return hasModel(SECONDS_ONLY_MODELS, model);
}

function isPerVideo(model) {
  return hasModel(PER_VIDEO_MODELS, model);
}

function isWxHSize(value) {
  return /^\d{2,5}x\d{2,5}$/i.test(trimmed(value));
}

function normalizeResolution(req, model) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = trimmed(req.resolution || metadata.resolution).toLowerCase();
  let resolved = "";
  if (raw === "4k" || raw === "2160p") resolved = "4k";
  else if (raw === "2k" || raw === "1440p") resolved = "2k";
  else if (raw === "1080p") resolved = "1080p";
  else if (raw === "768p") resolved = "768p";
  else if (raw === "720p") resolved = "720p";
  else if (raw === "480p") resolved = "480p";
  if (!resolved) {
    const size = trimmed(req.size).toLowerCase();
    if (size === "4k" || size === "4096x4096" || size === "3840x2160" || size === "2160x3840") resolved = "4k";
    else if (size === "2k" || size === "2048x2048" || size === "2560x1440" || size === "1440x2560") resolved = "2k";
    else if (size === "1920x1080" || size === "1080x1920" || size === "1080p") resolved = "1080p";
    else if (size === "854x480" || size === "480x854" || size === "480p") resolved = "480p";
    else if (size === "768p") resolved = "768p";
    else if (size === "1280x720" || size === "720x1280" || size === "720p") resolved = "720p";
  }
  const m = trimmed(model);
  if (!resolved) {
    if (isMinimaxH3(m)) return "768p";
    if (m === "magi-2") return "1080p";
    if (m === "kling4.5-deal") return "480p";
    return "720p";
  }
  if (isMinimaxH3(m)) {
    return resolved === "480p" ? "480p" : "768p";
  }
  return resolved;
}

function defaultSecondsForModel(model) {
  const m = trimmed(model);
  if (m === "seedance2.6-10-stable" || m === "kling4.5-w") return 10;
  return 5;
}

function normalizeSeconds(req, model) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : metadata.duration;
  if (raw === undefined || raw === null || raw === "") return defaultSecondsForModel(model);
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > 3600) throw new Error("seconds must be between 1 and 3600");
  return Math.round(num);
}

const NO_FRAME_MODELS = [
  "minimax-h3-fast",
  "minimax-h3-15s",
  "minimax-h3-quality",
  "MiniMax-H3",
  "seedance2.6-flash-w",
  "magi-2",
];

function forbidsAdaptiveRatio(model) {
  const m = trimmed(model).toLowerCase();
  return (
    m.indexOf("minimax-h3") === 0 ||
    m === "magi-2" ||
    m.indexOf("vidu-q4") === 0 ||
    m.indexOf("kling4.5") === 0 ||
    m.indexOf("muse-video-2.0") === 0 ||
    m === "pixverse-v7"
  );
}

// Only these listings explicitly bound the combined reference duration.
const REFERENCE_SECONDS_MAX = {
  happywan: 45,
  "happywan-prime": 45,
  "seedance2.6-flash-s-w": 30,
};

function normalizeReferenceSeconds(req, model) {
  if (!collectMedia(req).videos.length) return { declared: 0, effective: 0 };
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = req.reference_seconds !== undefined ? req.reference_seconds : metadata.reference_seconds;
  const limit = REFERENCE_SECONDS_MAX[model];
  if (raw !== undefined && raw !== null && raw !== "") {
    const sum = Number(raw);
    const maxAllowed = limit || 3600;
    if (!Number.isFinite(sum) || sum <= 0 || sum > maxAllowed) {
      throw new Error("reference_seconds must be positive and at most " + maxAllowed);
    }
    return { declared: sum, effective: limit || sum };
  }
  let sum = 0;
  let allHaveDuration = true;
  for (const entry of req.videos) {
    const dRaw = entry && typeof entry === "object" ? entry.duration : undefined;
    if (dRaw === undefined || dRaw === null || dRaw === "") {
      allHaveDuration = false;
      continue;
    }
    const duration = Number(dRaw);
    if (!Number.isFinite(duration) || duration <= 0) {
      throw new Error("reference_seconds is required for reference videos");
    }
    sum += duration;
  }
  if (allHaveDuration) {
    const maxAllowed = limit || 3600;
    if (!Number.isFinite(sum) || sum <= 0 || sum > maxAllowed) {
      throw new Error("reference_seconds must be positive and at most " + maxAllowed);
    }
    return { declared: sum, effective: limit || sum };
  }
  if (limit) {
    // Bounded reference-duration model: reserve max conservatively when omitted.
    return { declared: 0, effective: limit };
  }
  throw new Error("reference_seconds is required for reference videos");
}

function positiveReferenceSeconds(raw) {
  if (typeof raw !== "number" && !(typeof raw === "string" && /^\d+(?:\.\d+)?$/.test(raw.trim()))) return 0;
  const seconds = Number(raw);
  return Number.isFinite(seconds) && seconds > 0 && seconds <= 3600 ? seconds : 0;
}

// A single URL can use the request total. With several clips the total must
// be accounted for by the duration of every URL sent to /v1/videos.
function flashReferenceSeconds(req) {
  if (req.videos == null) return 0;
  if (!Array.isArray(req.videos)) throw new Error("videos must be an array");
  if (!req.videos.length) return 0;
  const totals = [req.reference_seconds, req.metadata?.reference_seconds].filter(value => value !== undefined);
  let total = 0;
  for (const clip of req.videos) {
    const url = typeof clip === "string" ? clip : clip?.url;
    if (typeof url !== "string" || !url.trim()) throw new Error("Each reference video requires a URL");
    const raw = clip.duration === undefined && req.videos.length === 1 ? totals[0] : clip.duration;
    const seconds = positiveReferenceSeconds(raw);
    if (!seconds) throw new Error("Provide positive reference_seconds for one video or a positive duration for each reference video");
    total += seconds;
  }
  if (total > 3600) throw new Error("Total reference_seconds must be at most 3600");
  for (const raw of totals) {
    const declared = positiveReferenceSeconds(raw);
    if (!declared || Math.abs(declared - total) > Number.EPSILON * total * req.videos.length) {
      throw new Error("reference_seconds must match the total duration of the reference videos");
    }
  }
  return total;
}

function currentBeijingBillingPeriod() {
  const nowSec =
    typeof utils !== "undefined" && utils && typeof utils.unixNow === "function"
      ? utils.unixNow()
      : Math.floor(Date.now() / 1000);
  const utc8Hour = new Date((nowSec + 8 * 3600) * 1000).getUTCHours();
  return utc8Hour >= 8 ? "peak" : "off_peak";
}

function collectMedia(req) {
  let firstFrame = trimmed(req.first_frame || req.first_frame_image || req.first_frame_url);
  let lastFrame = trimmed(req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail);
  const images = [];
  const videos = [];
  const audios = [];

  if (trimmed(req.input_reference)) {
    images.push(trimmed(req.input_reference));
  }
  if (Array.isArray(req.images)) {
    for (const entry of req.images) {
      if (typeof entry === "string" && trimmed(entry)) {
        images.push(trimmed(entry));
      } else if (entry && typeof entry === "object" && trimmed(entry.url)) {
        const role = trimmed(entry.role || entry.type).toLowerCase();
        const url = trimmed(entry.url);
        if (role === "first_frame") {
          if (!firstFrame) firstFrame = url;
        } else if (role === "last_frame") {
          if (!lastFrame) lastFrame = url;
        } else {
          images.push(url);
        }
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
    firstFrame: firstFrame,
    lastFrame: lastFrame,
    images: images,
    videos: videos,
    audios: audios,
    hasFrameRole: Boolean(firstFrame || lastFrame),
    hasAnyMedia: Boolean(firstFrame || lastFrame || images.length > 0 || videos.length > 0 || audios.length > 0),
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
  const draftTaskId = trimmed(req.draft_task_id);
  if (req.draft === true && draftTaskId) {
    throw new Error("draft and draft_task_id cannot be combined");
  }
  return draftTaskId;
}

function videoURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  return trimmed(
    data.video_url ||
      data.videoUrl ||
      data.result_url ||
      data.url ||
      data.content_url ||
      data.download_url ||
      (data.data && data.data.video_url) ||
      (data.output && data.output.url) ||
      (data.metadata && (data.metadata.video_url || data.metadata.url)),
  );
}

function lastFrameURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  return trimmed(
    data.last_frame_url ||
      (data.content && data.content.last_frame_url) ||
      (data.output && data.output.last_frame_url) ||
      (data.data && data.data.last_frame_url),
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
    model: model === "MiniMax-H3" ? "minimax-h3" : model,
    seconds: normalizeSeconds(req, model),
    resolution: normalizeResolution(req, model),
  };
  if (prompt) body.prompt = prompt;
  if (isWxHSize(req.size)) body.size = trimmed(req.size);

  const ratio = trimmed(req.ratio || req.aspect_ratio || metadata.ratio);
  if (ratio) {
    if (ratio.toLowerCase() !== "adaptive" || !forbidsAdaptiveRatio(model)) {
      body.ratio = ratio;
    }
  } else if (collected.hasFrameRole && !forbidsAdaptiveRatio(model)) {
    body.ratio = "adaptive";
  }

  if (hasModel(NO_FRAME_MODELS, model)) {
    const mergedImages = [];
    if (collected.firstFrame) mergedImages.push(collected.firstFrame);
    if (collected.lastFrame) mergedImages.push(collected.lastFrame);
    for (const img of collected.images) mergedImages.push(img);
    if (mergedImages.length > 0) body.images = mergedImages;
  } else {
    if (collected.firstFrame) body.first_frame = collected.firstFrame;
    if (collected.lastFrame) body.last_frame = collected.lastFrame;
    if (collected.images.length > 0) body.images = collected.images;
  }
  if (collected.videos.length > 0) body.videos = collected.videos;
  if (collected.audios.length > 0) body.audios = collected.audios;

  if (typeof req.watermark === "boolean") body.watermark = req.watermark;
  if (typeof req.return_last_frame === "boolean") body.return_last_frame = req.return_last_frame;
  if (typeof req.draft === "boolean") body.draft = req.draft;
  if (draftTaskId) body.draft_task_id = resolveOriginTaskId(draftTaskId, ctx.originTasks);
  if (trimmed(req.negative_prompt)) body.negative_prompt = trimmed(req.negative_prompt);
  if (req.seed !== undefined && req.seed !== null && Number.isFinite(Number(req.seed))) body.seed = Number(req.seed);
  if (typeof req.generate_audio === "boolean") body.generate_audio = req.generate_audio;
  if (typeof req.camera_fixed === "boolean") body.camera_fixed = req.camera_fixed;

  return {
    url: baseURL(ctx) + "/v1/videos",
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
  const taskId = trimmed(body.id || body.task_id || body.taskId || (body.data && body.data.id));
  if (!taskId) throw new Error(errorMessage(body));
  const model = currentModel(ctx);
  if (isFlash(ctx)) {
    // A poll replaces taskData. Preserve a measurement from the receipt if
    // the final response omits it.
    const reportedReferenceSeconds = positiveReferenceSeconds(body.reference_seconds);
    if (reportedReferenceSeconds) return { taskId, taskData: body, state: { reportedReferenceSeconds } };
  }
  if (isRefSeconds(model)) {
    const ref = normalizeReferenceSeconds(ctx.requestBody || {}, model);
    if (ref.declared > 0) return { taskId: taskId, taskData: body, state: { referenceSeconds: ref.declared } };
  }
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const model = currentModel(ctx);
  const resolution = normalizeResolution(req, model);

  if (isFlash(ctx)) {
    const reference = flashReferenceSeconds(req);
    const facts = {
      reference_video: reference ? "yes" : "no",
      resolution,
      seconds: normalizeSeconds(req, model),
    };
    // Legacy per-call pricing multiplies numeric fields. Only expressions
    // add the reference charge to the single video this request generates.
    if (ctx.usagePurpose === "billing_ratios") return facts;
    facts.count = 1;
    facts.reference_seconds = reference;
    if (reference) facts.reference_duration_source = "declared";
    return facts;
  }
  if (isMinimaxH3(model)) {
    return {
      billing_period: currentBeijingBillingPeriod(),
      resolution: resolution,
      seconds: normalizeSeconds(req, model),
    };
  }
  if (isRefSeconds(model)) {
    const ref = normalizeReferenceSeconds(req, model);
    const reserve = REFERENCE_SECONDS_MAX[model];
    const usage = {
      seconds: normalizeSeconds(req, model),
      reference_seconds: ref.effective,
      resolution: resolution,
    };
    if (ref.effective > 0) usage.reference_duration_source = reserve ? "reserved" : "declared";
    return usage;
  }
  if (isRefVideoFlag(model)) {
    const collected = collectMedia(req);
    return {
      reference_video: collected.videos.length > 0 ? "yes" : "no",
      resolution: resolution,
      seconds: normalizeSeconds(req, model),
    };
  }
  if (isSecondsOnly(model)) {
    return {
      resolution: resolution,
      seconds: normalizeSeconds(req, model),
    };
  }
  if (isPerVideo(model)) {
    return {
      count: 1,
      resolution: resolution,
    };
  }
  return {
    count: 1,
    seconds: normalizeSeconds(req, model),
    resolution: resolution,
  };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/videos/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
  };
}

export function parseTaskResult(ctx, body) {
  const payload = body && typeof body === "object" ? body : {};
  const status = trimmed(payload.status || payload.state || (payload.data && payload.data.status)).toLowerCase();
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "in_progress" || status === "processing" || status === "running") {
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
  if (url) return { url: url, method: ctx.clientRequest.method, credentialless: true };
  return {
    url: baseURL(ctx) + "/v1/videos/" + encodeURIComponent(ctx.upstreamTaskId) + "/content",
    method: ctx.clientRequest.method,
    headers: { Authorization: "Bearer " + ctx.apiKey },
  };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = trimmed(task && (task.upstreamModel || task.model));
  const facts = {};
  if (isPerVideo(model)) {
    facts.count = 1;
    return facts;
  }
  const secondsRaw = body && (body.seconds !== undefined ? body.seconds : body.duration);
  const seconds = Number(secondsRaw);
  if (secondsRaw !== undefined && secondsRaw !== null && secondsRaw !== "" && Number.isFinite(seconds) && seconds > 0 && seconds <= 3600) {
    facts.seconds = Math.round(seconds);
  }
  if (isFlash(task)) {
    // Missing or invalid measurements leave the frozen reference charge intact.
    const measured = positiveReferenceSeconds(body?.reference_seconds) ||
      positiveReferenceSeconds(task.state?.reportedReferenceSeconds);
    if (measured) {
      facts.reference_seconds = measured;
      facts.reference_duration_source = "reported";
    }
  } else if (isRefSeconds(model)) {
    const declared = task.state && task.state.referenceSeconds;
    const raw = body && body.reference_seconds;
    const refSec = Number(raw);
    if (raw !== undefined && raw !== null && raw !== "" && Number.isFinite(refSec) && refSec >= 0 && refSec <= 3600) {
      facts.reference_seconds = refSec;
      facts.reference_duration_source = "reported";
    } else if (declared) {
      facts.reference_seconds = declared;
      facts.reference_duration_source = "declared";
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
      normalizeSeconds(req, ctx.model);
      if (isFlash(ctx)) flashReferenceSeconds(req);
      if (isRefSeconds(ctx.model)) normalizeReferenceSeconds(req, ctx.model);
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

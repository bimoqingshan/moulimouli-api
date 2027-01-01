const TOKEN_VIDEO_MODELS = [
  "doubao-seedance-2.0",
  "doubao-seedance-2.0-fast",
  "doubao-seedance-2.0-mini",
  "doubao-seedance-2.5-flash",
];

const GENERATION_VIDEO_MODELS = [
  "dreamina-seedance-2.0-mini",
  "gemini-omni-1.2-flash",
  "kling-4.0",
  "kling-4.0-flash",
  "kling-4.5",
  "kling-4.5-lite",
  "magi-2",
  "magi-2.5",
  "MiniMax-H3",
  "muse-video-60s",
  "pixverse-v7",
  "vidu-q4",
];

const TOPAZ_VIDEO_MODELS = ["topaz-video-upscale"];

const SECONDS_VIDEO_MODELS = [
  "doubao-seedance-2.5",
  "dreamina-seedance-2.0",
  "dreamina-seedance-2.0-fast",
  "dreamina-seedance-2.5",
  "dreamina-seedance-2.5-flash",
  "dreamina-seedance-2.6",
  "dreamina-seedance-2.6-flash",
  "enhance-video",
  "enhance-video-fast",
  "enhance-video-generative",
  "enhance-video-professional",
  "grok-imagine-video",
  "grok-imagine-video-1.5",
  "happywan",
  "happywan-prime",
  "muse-video-2.0",
  "wan3.0-video",
];

const PROMPT_OPTIONAL_MODELS = [
  "topaz-video-upscale",
  "enhance-video",
  "enhance-video-fast",
  "enhance-video-generative",
  "enhance-video-professional",
];

const ALL_VIDEO_MODELS = [].concat(
  TOKEN_VIDEO_MODELS,
  GENERATION_VIDEO_MODELS,
  TOPAZ_VIDEO_MODELS,
  SECONDS_VIDEO_MODELS
);

const RESOLUTION_TOKENS_PER_SEC = {
  "480p": 10000,
  "720p": 21600,
  "1080p": 48600,
  "4k": 194400,
};

const SECONDS_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video unit price", zh: "参考视频单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  reference_video: {
    enum: ["no", "yes"],
    description: { en: "Reference video input", zh: "参考视频输入" },
    enumLabels: {
      no: { en: "No reference video", zh: "无参考视频" },
      yes: { en: "With reference video", zh: "含参考视频" },
    },
  },
};

const TOKEN_USAGE_SCHEMA = {
  tokens: {
    type: "number",
    unit: "token",
    description: { en: "Video token unit price", zh: "视频生成Token单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  reference_video: {
    enum: ["no", "yes"],
    description: { en: "Reference video input", zh: "参考视频输入" },
    enumLabels: {
      no: { en: "No reference video", zh: "无参考视频" },
      yes: { en: "With reference video", zh: "含参考视频" },
    },
  },
};

const TOKEN_USAGE_EXAMPLES = [
  { label: "720p · 5s", facts: { tokens: 108000, resolution: "720p", reference_video: "no" } },
  { label: "1080p · 5s", facts: { tokens: 243000, resolution: "1080p", reference_video: "no" } },
];

const GENERATION_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "video", zh: "条" },
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

const POINTS_USAGE_SCHEMA = {
  points: {
    type: "number",
    unit: "credit",
    description: { en: "Video processing point unit price", zh: "视频处理点数单价" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "cangyuan-video",
  name: "Cangyuan Video",
  icon: "text:CV",
  description: {
    en: "Cangyuan video generation via unified OpenAI Videos API",
    zh: "沧元视频生成统一协议适配",
  },
  version: "1.1.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: ALL_VIDEO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: SECONDS_USAGE_SCHEMA,
  usageProfiles: [
    { models: TOKEN_VIDEO_MODELS, schema: TOKEN_USAGE_SCHEMA, examples: TOKEN_USAGE_EXAMPLES },
    { models: GENERATION_VIDEO_MODELS, schema: GENERATION_USAGE_SCHEMA },
    { models: TOPAZ_VIDEO_MODELS, schema: POINTS_USAGE_SCHEMA },
    { models: SECONDS_VIDEO_MODELS, schema: SECONDS_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function inList(list, value) {
  const lower = trimmed(value).toLowerCase();
  return list.some(function (item) { return item.toLowerCase() === lower; });
}

function normalizeResolution(req) {
  const raw = trimmed(req && (req.resolution || (req.metadata && req.metadata.resolution))).toLowerCase();
  if (raw === "4k" || raw === "2160p") return "4k";
  if (raw === "2k" || raw === "1440p") return "2k";
  if (raw === "1080p" || raw === "1080" || raw === "fhd") return "1080p";
  if (raw === "768p" || raw === "768") return "768p";
  if (raw === "480p" || raw === "480" || raw === "sd") return "480p";
  return "720p";
}

function normalizeSeconds(req, fallback) {
  const raw = req && (req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : req.metadata && req.metadata.duration);
  if (raw === undefined || raw === null || raw === "") return fallback;
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > 3600) {
    throw new Error("seconds must be between 1 and 3600");
  }
  return Math.ceil(num);
}

function normalizeReferenceSeconds(req, videos) {
  if (!videos || videos.length === 0) return 0;
  let sum = 0;
  let hasPerClip = false;
  if (Array.isArray(req.videos)) {
    for (const item of req.videos) {
      if (item && typeof item === "object" && item.duration !== undefined) {
        const d = Number(item.duration);
        if (Number.isFinite(d) && d > 0) {
          sum += d;
          hasPerClip = true;
        }
      }
    }
  }
  if (hasPerClip) return Math.min(3600, Math.ceil(sum));
  const raw = req.reference_seconds !== undefined ? req.reference_seconds : req.metadata && req.metadata.reference_seconds;
  if (raw !== undefined && raw !== null && raw !== "") {
    const d = Number(raw);
    if (Number.isFinite(d) && d >= 0 && d <= 3600) return Math.ceil(d);
  }
  return 0;
}

function extractMedia(req) {
  let firstFrame = trimmed(req.first_image_url || req.first_frame || req.first_frame_image || req.first_frame_url);
  let lastFrame = trimmed(req.last_image_url || req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail);
  const refImages = [];
  const pushImg = function (entry) {
    if (typeof entry === "string" && trimmed(entry)) {
      refImages.push(trimmed(entry));
    } else if (entry && typeof entry === "object") {
      const url = trimmed(entry.url || (entry.image_url && entry.image_url.url));
      if (!url) return;
      const role = trimmed(entry.role).toLowerCase();
      if (role === "first_frame" && !firstFrame) firstFrame = url;
      else if (role === "last_frame" && !lastFrame) lastFrame = url;
      else refImages.push(url);
    }
  };
  if (Array.isArray(req.reference_image_urls)) req.reference_image_urls.forEach(pushImg);
  if (Array.isArray(req.images)) req.images.forEach(pushImg);
  if (typeof req.image === "string" && trimmed(req.image)) pushImg(req.image);

  const videos = [];
  const pushVid = function (entry) {
    if (typeof entry === "string" && trimmed(entry)) videos.push(trimmed(entry));
    else if (entry && typeof entry === "object" && trimmed(entry.url)) videos.push(trimmed(entry.url));
  };
  if (trimmed(req.video_url)) pushVid(req.video_url);
  if (Array.isArray(req.reference_videos)) req.reference_videos.forEach(pushVid);
  if (Array.isArray(req.videos)) req.videos.forEach(pushVid);

  const audios = [];
  const pushAud = function (entry) {
    if (typeof entry === "string" && trimmed(entry)) audios.push(trimmed(entry));
    else if (entry && typeof entry === "object" && trimmed(entry.url)) audios.push(trimmed(entry.url));
  };
  if (Array.isArray(req.reference_audios)) req.reference_audios.forEach(pushAud);
  if (Array.isArray(req.audios)) req.audios.forEach(pushAud);

  return { firstFrame, lastFrame, refImages, videos, audios };
}

function extractVideoURL(data) {
  if (!data || typeof data !== "object") return "";
  if (trimmed(data.video_url)) return trimmed(data.video_url);
  if (Array.isArray(data.data) && data.data.length > 0 && data.data[0] && trimmed(data.data[0].url)) {
    return trimmed(data.data[0].url);
  }
  if (data.content && typeof data.content === "object" && trimmed(data.content.video_url)) {
    return trimmed(data.content.video_url);
  }
  if (trimmed(data.url)) return trimmed(data.url);
  return "";
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "video generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.message)) return trimmed(body.message);
  return "video generation failed";
}

const UPSTREAM_MODEL_MAP = {
  "magi-2": "MAGI-2",
  "MiniMax-H3": "minimax-h3",
};

function upstreamModelName(model) {
  const m = trimmed(model);
  return UPSTREAM_MODEL_MAP[m] || m;
}

function buildPayload(ctx) {
  const req = ctx.requestBody || {};
  const model = upstreamModelName(ctx.upstreamModel || ctx.model);
  const media = extractMedia(req);
  const prompt = trimmed(req.prompt);

  if (inList(TOPAZ_VIDEO_MODELS, model)) {
    if (media.videos.length === 0) throw new Error("video_url is required for topaz-video-upscale");
    const body = { model: model, video_url: media.videos[0] };
    for (const key of ["target_fps", "topaz_model", "upscale_factor"]) {
      if (req[key] !== undefined && req[key] !== null) body[key] = req[key];
    }
    return body;
  }

  if (model.indexOf("enhance-video") === 0) {
    if (media.videos.length === 0) throw new Error("reference_videos is required for enhance-video");
    const body = { model: model, reference_videos: media.videos };
    if (trimmed(req.resolution)) body.resolution = trimmed(req.resolution);
    return body;
  }

  if (!prompt && !inList(PROMPT_OPTIONAL_MODELS, model)) {
    throw new Error("prompt is required");
  }

  const body = { model: model };
  if (prompt) body.prompt = prompt;
  if (req.duration !== undefined && req.duration !== null && req.duration !== "") {
    body.duration = normalizeSeconds({ duration: req.duration }, 5);
  } else if (req.seconds !== undefined && req.seconds !== null && req.seconds !== "") {
    body.duration = normalizeSeconds({ seconds: req.seconds }, 5);
  }
  const aspectRatio = trimmed(req.aspect_ratio || req.ratio);
  if (aspectRatio) body.aspect_ratio = aspectRatio;
  if (trimmed(req.resolution)) body.resolution = trimmed(req.resolution);
  if (media.firstFrame) body.first_image_url = media.firstFrame;
  if (media.lastFrame) body.last_image_url = media.lastFrame;
  if (media.refImages.length > 0) body.reference_image_urls = media.refImages;
  if (media.videos.length > 0) body.reference_videos = media.videos;
  if (media.audios.length > 0) body.reference_audios = media.audios;
  for (const key of ["generate_audio", "camera_fixed", "seed", "face_mode", "face_processing", "size"]) {
    if (req[key] !== undefined && req[key] !== null) body[key] = req[key];
  }
  return body;
}

export function buildSubmitRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/videos",
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
    body: buildPayload(ctx),
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  const taskId = trimmed(body.id || body.task_id);
  if (!taskId) throw new Error(errorMessage(body));
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const req = ctx.requestBody || {};
  const media = extractMedia(req);
  const resolution = normalizeResolution(req);
  if (inList(TOPAZ_VIDEO_MODELS, model)) {
    const secs = normalizeSeconds(req, 5);
    // Milli-credits: 0.15 CNY / 10.5 CNY per credit ≈ 0.01429 credits -> 15 milli-credits per 5s.
    return { points: Math.max(15, Math.min(100000, Math.ceil(secs * 3))) };
  }
  if (inList(GENERATION_VIDEO_MODELS, model)) {
    return { count: 1, resolution: resolution };
  }
  if (inList(TOKEN_VIDEO_MODELS, model)) {
    const secs = normalizeSeconds(req, 5);
    const rate = RESOLUTION_TOKENS_PER_SEC[resolution] || RESOLUTION_TOKENS_PER_SEC["720p"];
    return {
      tokens: Math.max(1, Math.min(200000000, secs * rate)),
      resolution: resolution,
      reference_video: media.videos.length > 0 ? "yes" : "no",
    };
  }
  return {
    seconds: normalizeSeconds(req, 5),
    reference_seconds: normalizeReferenceSeconds(req, media.videos),
    resolution: resolution,
    reference_video: media.videos.length > 0 ? "yes" : "no",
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
  const status = trimmed(payload.status).toLowerCase();
  const progress = trimmed(payload.progress);
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: progress || "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    return { status: "IN_PROGRESS", progress: progress || "50%" };
  }
  if (status === "completed" || status === "succeeded" || status === "success") {
    const url = extractVideoURL(payload);
    if (!url) return { status: "FAILURE", progress: "100%", reason: "video generation completed without video URL" };
    return { status: "SUCCESS", progress: "100%", url: url };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = trimmed(task && (task.upstreamModel || task.model));
  const payload = body && typeof body === "object" ? body : {};
  const usage = payload.usage && typeof payload.usage === "object" ? payload.usage : {};
  if (inList(TOPAZ_VIDEO_MODELS, model)) {
    const pts = Number(usage.points ?? usage.pts ?? usage.credits);
    if (Number.isFinite(pts) && pts > 0 && pts <= 100) {
      return { points: Math.max(1, Math.min(100000, Math.ceil(pts * 1000))) };
    }
    return {};
  }
  if (inList(GENERATION_VIDEO_MODELS, model)) return {};
  if (inList(TOKEN_VIDEO_MODELS, model)) {
    const tokens = Number(usage.completion_tokens ?? usage.total_tokens);
    if (Number.isFinite(tokens) && tokens > 0 && tokens <= 200000000) {
      return { tokens: Math.ceil(tokens) };
    }
    return {};
  }
  const out = {};
  const outSec = Number(usage.output_video_duration ?? usage.duration ?? payload.duration ?? payload.seconds);
  if (Number.isFinite(outSec) && outSec > 0 && outSec <= 3600) {
    out.seconds = Math.ceil(outSec);
  }
  const inSec = Number(usage.input_video_duration ?? usage.reference_seconds);
  if (Number.isFinite(inSec) && inSec > 0 && inSec <= 3600) {
    out.reference_seconds = Math.ceil(inSec);
  }
  return out;
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const url = extractVideoURL(task.data);
  if (!url) return [];
  return [{ key: "video", type: "video", mimeType: "video/mp4" }];
}

export function buildContentRequest(ctx) {
  const url = extractVideoURL(ctx.data);
  if (!url) throw new Error("artifact_not_found");
  return {
    url: url,
    method: ctx.clientRequest.method,
    credentialless: true,
  };
}

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || (ctx.body.kind !== "json" && ctx.body.kind !== "multipart")) {
        throw new Error("JSON or multipart body required");
      }
      let req;
      if (ctx.body.kind === "json") {
        req = ctx.body.value;
      } else {
        const fields = ctx.body.fields || {};
        req = {};
        for (const key of Object.keys(fields)) {
          const vals = fields[key];
          req[key] = Array.isArray(vals) && vals.length > 0 ? vals[0] : undefined;
        }
      }
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      buildPayload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      const media = extractMedia(req);
      return {
        kind: "submit",
        model: ctx.model,
        action: media.firstFrame || media.refImages.length > 0 ? "image_to_video" : "text_to_video",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const output = {};
      if (task.status === "SUCCESS") {
        output.video_url = "/v1/videos/" + encodeURIComponent(task.task_id) + "/content";
        if (task.data && typeof task.data === "object") {
          if (task.data.usage) output.usage = task.data.usage;
          if (trimmed(task.data.last_frame_url)) output.last_frame_url = trimmed(task.data.last_frame_url);
        }
      }
      if (task.status === "FAILURE") {
        output.error = { code: "video_generation_failed", message: task.fail_reason || "video generation failed" };
      }
      return output;
    },
  },
};

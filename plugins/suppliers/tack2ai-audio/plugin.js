const SECONDS_AUDIO_MODELS = ["seed-audio-1.5"];
const SEED_AUDIO_15_OR_MODELS = ["seed-audio-1.5 OR"];
const REQUEST_AUDIO_MODELS = ["seed-audio-1.0 OR", "seed-audio-1.0"];
const ALL_AUDIO_MODELS = [].concat(SECONDS_AUDIO_MODELS, SEED_AUDIO_15_OR_MODELS, REQUEST_AUDIO_MODELS);

const MODEL_ALLOWED_MODES = {
  "seed-audio-1.5": ["audio_generation", "video_dubbing"],
  "seed-audio-1.5 OR": ["audio_generation", "audio_separation", "video_dubbing", "video_translation_dubbing"],
  "seed-audio-1.0 OR": ["audio_generation"],
  "seed-audio-1.0": ["audio_generation"],
};

const SECONDS_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
  video_input: {
    enum: ["no", "yes"],
    description: { en: "Reference video input", zh: "参考视频输入" },
    enumLabels: {
      no: { en: "Audio generation", zh: "音频生成" },
      yes: { en: "Video dubbing", zh: "视频配音" },
    },
  },
};

const SEED_AUDIO_15_OR_USAGE_SCHEMA = {
  duration_source: {
    enum: ["reserved", "reported", "declared"],
    description: { en: "Source duration origin", zh: "源素材时长来源" },
  },
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "800 characters or source minute per language", zh: "800 字符或每种语言每分钟" },
    description: { en: "Audio processing unit price", zh: "音频处理单价" },
  },
  mode: {
    enum: ["audio_generation", "audio_separation", "video_dubbing", "video_translation_dubbing"],
    description: { en: "Audio task mode", zh: "音频任务模式" },
  },
};

const REQUEST_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
};

const DEFAULT_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "tack2ai-audio",
  name: "Tack2AI Audio",
  icon: "text:T2",
  description: {
    en: "Tack2AI async audio generation via unified Audio API",
    zh: "源点异步音频生成统一协议适配",
  },
  version: "1.1.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://ai.tack2ai.cn",
  models: ALL_AUDIO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_audio"],
  usageSchema: DEFAULT_USAGE_SCHEMA,
  usageProfiles: [
    { models: SECONDS_AUDIO_MODELS, schema: SECONDS_USAGE_SCHEMA },
    { models: SEED_AUDIO_15_OR_MODELS, schema: SEED_AUDIO_15_OR_USAGE_SCHEMA },
    { models: ["seed-audio-1.0"], schema: REQUEST_USAGE_SCHEMA },
    { models: ["seed-audio-1.0 OR"], schema: {
      count: { ...REQUEST_USAGE_SCHEMA.count, unitLabel: { en: "800 characters", zh: "800 字符" } },
    } },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function isSecondsModel(model) {
  return SECONDS_AUDIO_MODELS.indexOf(trimmed(model)) >= 0;
}

function collectUrls(value) {
  const list = Array.isArray(value) ? value : value !== undefined && value !== null ? [value] : [];
  const result = [];
  for (const item of list) {
    if (typeof item === "string" && trimmed(item)) result.push(trimmed(item));
    else if (item && typeof item === "object" && trimmed(item.url)) result.push(trimmed(item.url));
  }
  return result;
}

function normalizeFormat(req) {
  const raw = trimmed(req.format || req.response_format || req.output_format || (req.metadata && req.metadata.format)).toLowerCase();
  if (raw === "opus" || raw === "ogg") return "ogg_opus";
  if (raw === "wav" || raw === "mp3" || raw === "pcm" || raw === "ogg_opus") return raw;
  return "mp3";
}

function mimeForFormat(format) {
  switch (trimmed(format).toLowerCase()) {
    case "wav":
      return "audio/wav";
    case "ogg_opus":
    case "opus":
    case "ogg":
      return "audio/ogg";
    case "pcm":
      return "audio/pcm";
    default:
      return "audio/mpeg";
  }
}

function normalizeEstimatedSeconds(req) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : metadata.duration;
  if (raw === undefined || raw === null || raw === "") return 10;
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > 3600) {
    throw new Error("seconds must be between 1 and 3600");
  }
  return Math.ceil(num);
}

function resolveMode(req, model, videos) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  let mode = trimmed(req.mode || metadata.mode);
  if (!mode) {
    mode = videos.length > 0 && model.indexOf("seed-audio-1.5") === 0 ? "video_dubbing" : "audio_generation";
  }
  const allowed = MODEL_ALLOWED_MODES[model] || ["audio_generation"];
  if (allowed.indexOf(mode) < 0) {
    throw new Error("mode " + mode + " is not supported by " + model);
  }
  return mode;
}

function extractArtifacts(data) {
  if (!data || typeof data !== "object") return [];
  const raw = Array.isArray(data.artifacts) ? data.artifacts : [];
  const out = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const key = trimmed(item.key);
    if (!key) continue;
    const type = trimmed(item.type).toLowerCase();
    if (!type || type === "audio") {
      const artifact = { key: key, type: "audio" };
      if (trimmed(item.mime_type)) artifact.mimeType = trimmed(item.mime_type);
      if (trimmed(item.content_url)) artifact.url = trimmed(item.content_url);
      out.push(artifact);
    }
  }
  return out;
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "audio generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.fail_reason)) return trimmed(body.fail_reason);
  if (trimmed(body.message)) return trimmed(body.message);
  return "audio generation failed";
}

function sourceUsage(req, mode) {
  const raw = req.source_seconds ?? req.seconds ?? req.duration ?? req.metadata?.duration;
  let seconds = 360;
  let declared = false;
  if (raw !== undefined && raw !== null && raw !== "") {
    seconds = Number(raw);
    if (!Number.isFinite(seconds) || seconds <= 0 || seconds > 360) {
      throw new Error("source_seconds must be positive and at most 360");
    }
    declared = true;
  }
  if (mode !== "video_translation_dubbing") return { seconds, declared, languages: 1 };
  const langs = req.target_languages;
  if (!Array.isArray(langs) || langs.length < 1 || langs.length > 4 || langs.some((lang) => typeof lang !== "string" || !lang.trim())) {
    throw new Error("target_languages must contain 1 to 4 languages");
  }
  return { seconds, declared, languages: langs.length };
}

function buildPayload(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const videos = collectUrls(req.reference_videos !== undefined ? req.reference_videos : req.videos);
  const images = collectUrls(req.reference_images !== undefined ? req.reference_images : req.images);
  const audios = collectUrls(req.reference_audios !== undefined ? req.reference_audios : req.audios);
  const mode = resolveMode(req, model, videos);
  const prompt = trimmed(req.prompt !== undefined ? req.prompt : req.input);
  if (!prompt && mode !== "audio_separation" && mode !== "video_translation_dubbing") {
    throw new Error("prompt or input is required");
  }
  if (isSecondsModel(model)) {
    if (req.seconds !== undefined || req.duration !== undefined || metadata.duration !== undefined) {
      normalizeEstimatedSeconds(req);
    }
  }

  if (model === "seed-audio-1.5" && images.length > 0 && videos.length > 0) {
    throw new Error("reference images and reference videos cannot be combined");
  }
  const body = {
    model: model,
    mode: mode,
  };
  if (prompt) body.prompt = prompt;
  if (model === "seed-audio-1.5 OR" && mode !== "audio_generation") {
    sourceUsage(req, mode);
    if (mode === "video_translation_dubbing") body.target_languages = req.target_languages;
  }

  if (model === "seed-audio-1.5") {
    const scenario = trimmed(req.scenario || metadata.scenario);
    if (scenario) {
      if (scenario !== "omni-dubbing" && scenario !== "text-reading") {
        throw new Error("scenario must be omni-dubbing or text-reading");
      }
      body.scenario = scenario;
    }
    const voice = trimmed(req.voice || metadata.voice || metadata.speaker);
    if (voice && voice.toLowerCase() !== "alloy") body.voice = voice;
    if (Object.keys(metadata).length > 0) body.metadata = metadata;
  } else {
    if (req.format !== undefined || req.response_format !== undefined || req.output_format !== undefined || metadata.format !== undefined) {
      body.format = normalizeFormat(req);
    }
    const sampleRate = req.sample_rate !== undefined ? req.sample_rate : metadata.sample_rate;
    if (sampleRate !== undefined && sampleRate !== null && trimmed(sampleRate)) {
      const sr = Number(sampleRate);
      if (Number.isFinite(sr) && sr >= 8000 && sr <= 44100) body.sample_rate = Math.round(sr);
    }
    if (req.speech_rate !== undefined) {
      body.speech_rate = Math.max(-50, Math.min(100, Math.round(Number(req.speech_rate))));
    } else if (req.speed !== undefined) {
      const speed = Number(req.speed);
      if (!Number.isFinite(speed) || speed < 0.25 || speed > 4) throw new Error("speed must be between 0.25 and 4");
      body.speech_rate = Math.max(-50, Math.min(100, Math.round(speed * 100 - 100)));
    }
    if (req.loudness_rate !== undefined) {
      body.loudness_rate = Math.max(-50, Math.min(100, Math.round(Number(req.loudness_rate))));
    }
    if (req.pitch_rate !== undefined) {
      body.pitch_rate = Math.max(-12, Math.min(12, Math.round(Number(req.pitch_rate))));
    }
    if (Array.isArray(req.audio_labels) && req.audio_labels.length > 0) {
      body.audio_labels = req.audio_labels.slice(0, 3);
    }
    const voice = trimmed(req.voice || metadata.voice || metadata.speaker);
    if (voice && voice.toLowerCase() !== "alloy") body.voice = voice;
    if (Object.keys(metadata).length > 0) body.metadata = metadata;
  }

  if (images.length > 0) body.images = images;
  if (videos.length > 0) body.videos = videos;
  if (audios.length > 0) body.audios = audios;

  return body;
}

export function buildSubmitRequest(ctx) {
  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    Authorization: "Bearer " + ctx.apiKey,
    "X-TD-Contract": "td.audio.v1",
  };
  if (trimmed(ctx.publicTaskId)) headers["Idempotency-Key"] = trimmed(ctx.publicTaskId);
  return {
    url: baseURL(ctx) + "/v1/audio/tasks",
    method: "POST",
    headers: headers,
    body: buildPayload(ctx),
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  const taskId = trimmed(body.task_id || body.id || (body.data && (body.data.task_id || body.data.id)));
  if (!taskId) throw new Error(errorMessage(body));
  const format = normalizeFormat(ctx.requestBody || {});
  const state = { format };
  const model = trimmed(ctx.upstreamModel || ctx.model);
  if (model === "seed-audio-1.5 OR") {
    const req = ctx.requestBody || {};
    const mode = resolveMode(req, model, collectUrls(req.reference_videos ?? req.videos));
    if (mode !== "audio_generation") state.source = sourceUsage(req, mode);
  }
  return {
    taskId: taskId,
    taskData: body,
    state,
  };
}

export function extractUsage(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const req = ctx.requestBody || {};
  const videos = collectUrls(req.reference_videos !== undefined ? req.reference_videos : req.videos);
  const mode = resolveMode(req, model, videos);
  if (isSecondsModel(model)) {
    return {
      seconds: normalizeEstimatedSeconds(req),
      video_input: videos.length > 0 ? "yes" : "no",
    };
  }
  if (model === "seed-audio-1.5 OR" && mode !== "audio_generation") {
    const source = sourceUsage(req, mode);
    // This contract permits up to six minutes. Reconcile the hold when the task finishes.
    return { count: 6 * source.languages, mode, duration_source: "reserved" };
  }
  if (model === "seed-audio-1.0 OR" || model === "seed-audio-1.5 OR") {
    const prompt = trimmed(req.prompt !== undefined ? req.prompt : req.input);
    const chars = Array.from(prompt).length;
    const limit = model === "seed-audio-1.0 OR" ? 3000 : 10000;
    if (chars < 1 || chars > limit) throw new Error("prompt must contain 1 to " + limit + " characters");
    const count = Math.ceil(chars / 800);
    return model === "seed-audio-1.5 OR" ? { count, mode } : { count };
  }
  return { count: 1 };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/tasks/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
  };
}

export function parseTaskResult(ctx, body) {
  const payload = body && typeof body === "object" ? body : {};
  const status = trimmed(payload.status || payload.state).toLowerCase();
  const deliveryStatus = trimmed(payload.delivery_status).toLowerCase();
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    const prog = payload.progress !== undefined ? String(payload.progress).replace(/%$/, "") + "%" : "50%";
    return { status: "IN_PROGRESS", progress: prog };
  }
  if (status === "succeeded" || status === "completed" || status === "success") {
    if (deliveryStatus && deliveryStatus !== "ready") {
      return { status: "IN_PROGRESS", progress: "99%" };
    }
    return { status: "SUCCESS", progress: "100%" };
  }
  if (status === "failed" || status === "failure" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = trimmed(task && (task.upstreamModel || task.model));
  const billing = body && body.billing && typeof body.billing === "object" ? body.billing : {};
  if (model === "seed-audio-1.5 OR" && task.state?.source) {
    const source = task.state.source;
    const reported = Number(billing.source_seconds ?? body?.source_seconds);
    const measured = Number.isFinite(reported) && reported > 0 && reported <= 360;
    if (measured) {
      return {
        count: Math.ceil(reported / 60) * source.languages,
        duration_source: "reported",
      };
    }
    if (source.declared) {
      return {
        count: Math.ceil(source.seconds / 60) * source.languages,
        duration_source: "declared",
      };
    }
    return {};
  }
  if (!isSecondsModel(model)) return {};
  const candidates = [billing.billed_seconds, billing.output_seconds, body && body.duration, body && body.seconds];
  for (const raw of candidates) {
    if (raw === undefined || raw === null || raw === "") continue;
    const num = Number(raw);
    if (Number.isFinite(num) && num > 0 && num <= 3600) {
      return { seconds: Math.ceil(num) };
    }
  }
  return {};
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const declared = extractArtifacts(task.data);
  if (declared.length > 0) {
    return declared.map(function (item) {
      const out = { key: item.key, type: "audio" };
      if (item.mimeType) out.mimeType = item.mimeType;
      return out;
    });
  }
  const format = task.state && task.state.format ? task.state.format : "mp3";
  return [{ key: "audio-0", type: "audio", mimeType: mimeForFormat(format) }];
}

function metadataDirectURL(metadata) {
  if (!metadata || typeof metadata !== "object") return "";
  const url = trimmed(metadata.audio_url || metadata.url);
  if (!url) return "";
  if (trimmed(metadata.delivery_mode) === "cos_private") {
    const expiresAt = trimmed(metadata.url_expires_at);
    if (expiresAt) {
      const expMs = Date.parse(expiresAt);
      const nowMs =
        typeof utils !== "undefined" && utils && typeof utils.unixNow === "function"
          ? utils.unixNow() * 1000
          : Date.now();
      if (Number.isFinite(expMs) && expMs <= nowMs) return "";
    }
  }
  return url;
}

export function buildContentRequest(ctx) {
  const key = trimmed(ctx.artifactKey) || "audio-0";
  const directUrl = trimmed(ctx.data && (ctx.data.audio_url || ctx.data.url)) || metadataDirectURL(ctx.data && ctx.data.metadata);
  if (directUrl) {
    return {
      url: directUrl,
      method: ctx.clientRequest.method,
      credentialless: true,
    };
  }
  const declared = extractArtifacts(ctx.data);
  for (const item of declared) {
    if (item.key === key && item.url) {
      return {
        url: item.url,
        method: ctx.clientRequest.method,
        credentialless: true,
      };
    }
  }
  return {
    url: baseURL(ctx) + "/v1/tasks/" + encodeURIComponent(ctx.upstreamTaskId) + "/artifacts/" + encodeURIComponent(key) + "/content",
    method: ctx.clientRequest.method,
    headers: { Authorization: "Bearer " + ctx.apiKey },
  };
}

export const protocols = {
  openai_audio: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      if (trimmed(req.stream_format).toLowerCase() === "sse") throw new Error("stream_format sse is not supported");
      buildPayload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      return {
        kind: "submit",
        model: ctx.model,
        action: "generate_audio",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const format = task && task.state && task.state.format ? task.state.format : "mp3";
      const declared = extractArtifacts(task.data);
      if (declared.length > 0) {
        return {
          data: declared.map(function (item, index) {
            return { index: index, format: format };
          }),
        };
      }
      return {
        data: [{ index: 0, format: format }],
      };
    },
  },
};

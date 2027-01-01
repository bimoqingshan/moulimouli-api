const SECONDS_AUDIO_MODELS = ["seed-audio-1.5"];
const CHAR_AUDIO_MODELS = [
  "elevenlabs-dialogue",
  "minimax-speech-2.8-turbo",
  "seed-tts-3.0",
];
const REQUEST_AUDIO_MODELS = [
  "elevenlabs-v4",
  "elevenlabs-v4-turbo",
  "elevenlabs-voice-clone",
  "gemini-3.8-flash-tts",
  "grok-voice-latest",
  "minimax-speech-2.8-hd",
  "minimax-voice-clone",
  "muse-tts",
  "qwen3-tts",
];
const ALL_AUDIO_MODELS = [].concat(SECONDS_AUDIO_MODELS, CHAR_AUDIO_MODELS, REQUEST_AUDIO_MODELS);

const REQUEST_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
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
      no: { en: "No reference video", zh: "无参考视频" },
      yes: { en: "With reference video", zh: "含参考视频" },
    },
  },
};

const CHAR_USAGE_SCHEMA = {
  characters: {
    type: "number",
    unit: "credit",
    description: { en: "Text character unit price", zh: "文本字符单价" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "cangyuan-audio",
  name: "Cangyuan Audio",
  icon: "text:CA",
  description: {
    en: "Cangyuan speech and audio generation via unified Audio API",
    zh: "沧元语音与音频生成统一协议适配",
  },
  version: "1.1.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: ALL_AUDIO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_audio"],
  usageSchema: REQUEST_USAGE_SCHEMA,
  usageProfiles: [
    { models: SECONDS_AUDIO_MODELS, schema: SECONDS_USAGE_SCHEMA },
    { models: CHAR_AUDIO_MODELS, schema: CHAR_USAGE_SCHEMA },
    { models: REQUEST_AUDIO_MODELS, schema: REQUEST_USAGE_SCHEMA },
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

function isCharModel(model) {
  return CHAR_AUDIO_MODELS.indexOf(trimmed(model)) >= 0;
}

function collectURLs(value) {
  const list = Array.isArray(value) ? value : value !== undefined && value !== null ? [value] : [];
  const out = [];
  for (const item of list) {
    if (typeof item === "string" && trimmed(item)) out.push(trimmed(item));
    else if (item && typeof item === "object" && trimmed(item.url)) out.push(trimmed(item.url));
  }
  return out;
}

function extractAudioItems(data) {
  if (!data || typeof data !== "object") return [];
  const items = Array.isArray(data.data) ? data.data : [];
  const out = [];
  for (const item of items) {
    if (!item || typeof item !== "object") continue;
    const url = trimmed(item.url || item.audio_url);
    if (!url) continue;
    const kind = trimmed(item.kind).toLowerCase();
    if (kind && kind !== "audio") continue;
    const metaObj = item.metadata && typeof item.metadata === "object" ? item.metadata : {};
    const entry = { url: url };
    if (trimmed(metaObj.mime_type)) entry.mimeType = trimmed(metaObj.mime_type);
    if (trimmed(metaObj.format || item.format)) entry.format = trimmed(metaObj.format || item.format);
    if (metaObj.duration !== undefined) entry.duration_ms = Math.round(Number(metaObj.duration) * 1000);
    else if (item.duration_ms !== undefined) entry.duration_ms = Math.round(Number(item.duration_ms));
    out.push(entry);
  }
  return out;
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "audio generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.message)) return trimmed(body.message);
  return "audio generation failed";
}

function charCount(text) {
  return Math.max(1, Math.min(10000000, Array.from(trimmed(text)).length));
}

function normalizeEstimatedSeconds(req) {
  const raw = req.seconds !== undefined ? req.seconds : req.duration;
  if (raw !== undefined && raw !== null && raw !== "") {
    const num = Number(raw);
    if (!Number.isFinite(num) || num <= 0 || num > 3600) throw new Error("seconds must be between 1 and 3600");
    return Math.ceil(num);
  }
  const videos = collectURLs(req.video_urls !== undefined ? req.video_urls : req.videos);
  const text = trimmed(req.input !== undefined ? req.input : req.prompt);
  const est = Math.ceil(Math.max(1, (Array.from(text).length / 1000) * 200));
  return Math.min(3600, videos.length > 0 ? Math.max(30, est) : est);
}

function buildPayload(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const input = trimmed(req.input !== undefined ? req.input : req.prompt);
  if (!input && !Array.isArray(req.dialogue)) throw new Error("input or prompt is required");

  const body = {
    model: model,
  };
  body["async"] = true;
  if (input) body.input = input;

  const voiceId = trimmed(req.voice_id);
  const voice = trimmed(req.voice);
  if (voiceId) body.voice_id = voiceId;
  if (voice) {
    body.voice = voice;
    if (!voiceId && (model.indexOf("minimax-") === 0 || model === "elevenlabs-voice-clone" || model === "seed-audio-1.5")) {
      body.voice_id = voice;
    }
  }

  const videoURLs = collectURLs(req.video_urls !== undefined ? req.video_urls : req.videos);
  const imageURLs = collectURLs(req.image_urls !== undefined ? req.image_urls : req.images);
  const audioURLs = collectURLs(req.audio_urls !== undefined ? req.audio_urls : req.audios);
  if (videoURLs.length > 0) body.video_urls = videoURLs;
  if (imageURLs.length > 0) body.image_urls = imageURLs;
  if (audioURLs.length > 0) body.audio_urls = audioURLs;

  if (model === "seed-audio-1.5") {
    const scenario = trimmed(req.scenario);
    body.scenario = scenario || (videoURLs.length > 0 ? "omni-dubbing" : "text-reading");
  }
  if (Array.isArray(req.dialogue)) body.dialogue = req.dialogue;

  for (const key of [
    "response_format",
    "speed",
    "bitrate",
    "channel",
    "effects",
    "language",
    "language_code",
    "language_boost",
    "pitch",
    "sample_rate",
    "timber_weights",
    "volume",
    "apply_text_normalization",
    "engine",
    "instruct",
    "seed",
    "similarity_boost",
    "stability",
  ]) {
    if (req[key] !== undefined && req[key] !== null) body[key] = req[key];
  }
  return body;
}

export function buildSubmitRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/audio/speech",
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
  const status = trimmed(body.status).toLowerCase();
  if ((status === "completed" || status === "succeeded" || status === "success") && extractAudioItems(body).length > 0) {
    return { taskId: taskId, taskData: body, immediate: { status: "SUCCESS", progress: "100%" } };
  }
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const req = ctx.requestBody || {};
  if (isSecondsModel(model)) {
    const videos = collectURLs(req.video_urls !== undefined ? req.video_urls : req.videos);
    return {
      seconds: normalizeEstimatedSeconds(req),
      video_input: videos.length > 0 ? "yes" : "no",
    };
  }
  if (isCharModel(model)) {
    let text = trimmed(req.input !== undefined ? req.input : req.prompt);
    if (!text && Array.isArray(req.dialogue)) {
      text = req.dialogue.map(function (d) { return trimmed(d && d.text); }).join("");
    }
    const chars = charCount(text);
    if (model === "seed-tts-3.0") {
      return { characters: Math.max(1000, Math.min(10000000, Math.ceil(chars / 1000) * 1000)) };
    }
    return { characters: chars };
  }
  return { count: 1 };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/audio/tasks/" + encodeURIComponent(ctx.taskId),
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
    const items = extractAudioItems(payload);
    if (items.length === 0) {
      return { status: "FAILURE", progress: "100%", reason: "audio generation completed without audio URL" };
    }
    return { status: "SUCCESS", progress: "100%", url: items[0].url };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = trimmed(task && (task.upstreamModel || task.model));
  if (!isSecondsModel(model)) return {};
  const payload = body && typeof body === "object" ? body : {};
  const usage = payload.usage && typeof payload.usage === "object" ? payload.usage : {};
  const metaObj = payload.metadata && typeof payload.metadata === "object" ? payload.metadata : {};
  const candidates = [usage.audio_duration, usage.output_duration, metaObj.duration, payload.duration];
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
  return extractAudioItems(task.data).map(function (entry, index) {
    return {
      key: "audio-" + index,
      type: "audio",
      mimeType: entry.mimeType || "audio/mpeg",
    };
  });
}

export function buildContentRequest(ctx) {
  const items = extractAudioItems(ctx.data);
  const match = /^audio-(\d+)$/.exec(String(ctx.artifactKey || ""));
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  if (!Number.isInteger(index) || index < 0 || index >= items.length) throw new Error("artifact_not_found");
  return {
    url: items[index].url,
    method: ctx.clientRequest.method,
    credentialless: true,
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
      const items = extractAudioItems(task.data);
      return {
        data: items.map(function (entry, index) {
          const item = { index: index };
          if (entry.format) item.format = entry.format;
          if (Number.isFinite(entry.duration_ms) && entry.duration_ms > 0) item.duration_ms = entry.duration_ms;
          return item;
        }),
      };
    },
  },
};

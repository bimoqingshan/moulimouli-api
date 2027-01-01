const AUDIO_15_MODEL = "doubao-seed-audio-1-5-261128";
const AUDIO_15_MODELS = [AUDIO_15_MODEL, "seed-audio-1.5"];
const AUDIO_10_MODEL = "seed-audio-1.0";
const ALL_AUDIO_MODELS = [].concat(AUDIO_15_MODELS, [AUDIO_10_MODEL]);

function isAudio15Model(model) {
  return AUDIO_15_MODELS.indexOf(trimmed(model)) >= 0;
}

const AUDIO_15_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
  mode: {
    enum: ["text", "separate", "dubbing", "video_ref"],
    description: { en: "Audio generation mode", zh: "音频生成模式" },
    enumLabels: {
      text: { en: "Text or non-video reference", zh: "文本或非视频参考" },
      separate: { en: "Audio track separation", zh: "音轨分离" },
      dubbing: { en: "Video dubbing", zh: "视频配音" },
      video_ref: { en: "Video reference", zh: "视频参考" },
    },
  },
};

const AUDIO_10_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Audio generation unit price", zh: "音频生成单价" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "kemei-audio",
  name: "KeMei Audio",
  icon: "text:KA",
  description: {
    en: "KeMei Seed Audio generation via unified Audio API",
    zh: "可美豆包音频生成统一协议适配",
  },
  version: "1.1.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://token.xinhankr.com",
  models: ALL_AUDIO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_audio"],
  usageSchema: AUDIO_10_USAGE_SCHEMA,
  usageProfiles: [
    { models: AUDIO_15_MODELS, schema: AUDIO_15_USAGE_SCHEMA },
    { models: [AUDIO_10_MODEL], schema: AUDIO_10_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function normalizeFormat(req) {
  const raw = trimmed(req.format || req.output_format || req.response_format).toLowerCase();
  if (raw === "opus") return "ogg_opus";
  if (raw === "wav" || raw === "mp3" || raw === "pcm" || raw === "ogg_opus") return raw;
  return "mp3";
}

function mimeForFormat(format) {
  if (format === "wav") return "audio/wav";
  if (format === "pcm") return "audio/pcm";
  if (format === "ogg_opus") return "audio/ogg";
  return "audio/mpeg";
}

function collectMedia(value) {
  const list = Array.isArray(value) ? value : value !== undefined && value !== null ? [value] : [];
  const items = [];
  for (const entry of list) {
    if (typeof entry === "string" && trimmed(entry)) {
      items.push(trimmed(entry));
    } else if (entry && typeof entry === "object" && trimmed(entry.url)) {
      items.push(trimmed(entry.url));
    }
  }
  return items;
}

function toRefObject(kind, raw) {
  if (raw.startsWith("data:")) {
    const comma = raw.indexOf(",");
    const payload = comma >= 0 ? raw.slice(comma + 1) : raw;
    return kind === "image" ? { image_data: payload } : { audio_data: payload };
  }
  return kind === "image" ? { image_url: raw } : { audio_url: raw };
}

function estimateSeconds(req, maximum = 3600) {
  const raw = req.seconds !== undefined ? req.seconds : req.duration;
  if (raw === undefined || raw === null || raw === "") return 10;
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > maximum) {
    throw new Error("seconds must be positive and at most " + maximum);
  }
  return Math.ceil(num);
}

const DUBBING_LANGUAGES = [
  "zh", "en", "ja", "ko", "de", "fr", "pt-BR", "th", "id", "vi", "ms", "fil", "it", "ru", "nl",
  "pl", "tr", "sv", "es-ES", "es-MX", "ar", "pt-PT", "fi", "da", "no", "cs", "hu", "el", "ro", "hi",
];
const AUDIO_15_SECONDS = 360;
const SEPARATION_SECONDS = AUDIO_15_SECONDS * 6;

function audio15Content(req, mode) {
  if (req.prompt !== undefined && req.input !== undefined) throw new Error("use either prompt or input");
  const media = [
    ["image_url", "reference_image", ["reference_images", "images"]],
    ["audio_url", mode === "separate_audio" ? "separate_audio" : "reference_audio", ["reference_audios", "audios"]],
    ["video_url", mode === "dub_video" ? "dubbing_video" : "reference_video", ["reference_video", "reference_videos", "videos"]],
    ["audio_url", "separate_audio", ["separate_audio"]],
    ["video_url", "dubbing_video", ["dubbing_video"]],
  ];
  const prompt = req.prompt !== undefined ? req.prompt : req.input;
  if (req.content !== undefined) {
    if (!Array.isArray(req.content) || !req.content.length) throw new Error("content must be a non-empty array");
    if (prompt !== undefined || req.voice !== undefined || media.some(([, , fields]) => fields.some((field) => req[field] !== undefined))) {
      throw new Error("content cannot be combined with prompt, voice or reference fields");
    }
    return req.content;
  }
  const content = [];
  if (prompt !== undefined) content.push({ type: "text", text: prompt });
  if (req.voice !== undefined) {
    if (typeof req.voice !== "string" || !req.voice.trim()) throw new Error("voice must be a non-empty string");
    const voice = req.voice.trim();
    if (voice.toLowerCase() !== "alloy") {
      const url = voice.includes("://") || voice.startsWith("data:") ? voice : "speaker://" + voice;
      content.push({ type: "audio_url", role: "reference_audio", audio_url: { url } });
    }
  }
  for (const [type, role, fields] of media) {
    const supplied = fields.filter((field) => req[field] !== undefined);
    if (supplied.length > 1) throw new Error("use one of " + fields.join(", "));
    if (!supplied.length) continue;
    const value = req[supplied[0]];
    for (const entry of Array.isArray(value) ? value : [value]) {
      const url = typeof entry === "string" ? entry : entry && entry.url;
      content.push({ type, role, [type]: { url } });
    }
  }
  return content;
}

function classifyAudio15(content) {
  const counts = { text: 0, reference_audio: 0, reference_image: 0, reference_video: 0, separate_audio: 0, dubbing_video: 0 };
  for (const item of content) {
    if (item && item.type === "text") {
      if (typeof item.text !== "string" || !item.text.trim() || [...item.text].length > 10000) {
        throw new Error("prompt or input must contain 1 to 10000 characters");
      }
      counts.text++;
      continue;
    }
    const role = item && item.role;
    const type = item && item.type;
    const audio = type === "audio_url" && (role === "reference_audio" || role === "separate_audio");
    const image = type === "image_url" && role === "reference_image";
    const video = type === "video_url" && (role === "reference_video" || role === "dubbing_video");
    if (!audio && !image && !video) throw new Error("unsupported audio generation content type or role");
    const url = item[type] && item[type].url;
    if (typeof url !== "string" || !url.trim()) throw new Error(type + ".url is required");
    const supported = /^https?:\/\/\S+$/i.test(url) ||
      (video && /^tos:\/\/\S+\/\S+/.test(url)) ||
      (image && /^data:image\/(jpeg|jpg|png|webp|bmp|tiff|gif|heic|heif);base64,./.test(url)) ||
      (audio && /^data:audio\/(wav|mp3|mpeg);base64,./.test(url)) ||
      (role === "reference_audio" && /^(speaker|file):\/\/\S+$/.test(url));
    if (!supported) throw new Error("invalid URL for " + role);
    counts[role]++;
  }
  if (counts.dubbing_video === 1 && content.length === 1) return "dubbing";
  if (counts.separate_audio === 1 && counts.text === 1 && content.length === 2) return "separate";
  if (counts.separate_audio || counts.dubbing_video) throw new Error("incompatible audio generation roles");
  if (counts.text !== 1) throw new Error("exactly one prompt or input is required");
  if (counts.reference_image && (counts.reference_audio || counts.reference_video)) {
    throw new Error("reference images cannot be combined with audio or video");
  }
  if (counts.reference_image > 1 || counts.reference_video > 1 || counts.reference_audio > 6) {
    throw new Error("expected at most one image, one video and six audio references including voice");
  }
  return counts.reference_video ? "video_ref" : "text";
}

function validateDubbingConfig(config) {
  if (!config || !DUBBING_LANGUAGES.includes(config.target_language)) {
    throw new Error("dubbing_config.target_language must be a supported language");
  }
  if (config.dialogue_enhancement !== undefined && !["off", "low", "medium", "high"].includes(config.dialogue_enhancement)) {
    throw new Error("unsupported dialogue_enhancement");
  }
  const { custom_subtitle, glossaries } = config;
  if (custom_subtitle !== undefined) {
    if (glossaries !== undefined) throw new Error("custom_subtitle and glossaries cannot be combined");
    if (!custom_subtitle || custom_subtitle.format !== "srt" || typeof custom_subtitle.url !== "string" || !/^(https?|tos):\/\/\S+$/.test(custom_subtitle.url)) {
      throw new Error("custom_subtitle requires format srt and an HTTP(S) or TOS URL");
    }
  }
  if (glossaries !== undefined) {
    if (!Array.isArray(glossaries) || glossaries.length > 20) throw new Error("glossaries must contain at most 20 entries");
    for (const entry of glossaries) {
      if (!entry || entry.source === undefined) throw new Error("glossaries.source is required");
      for (const value of entry.target === undefined ? [entry.source] : [entry.source, entry.target]) {
        if (typeof value !== "string" || !value.trim() || [...value].length > 50 || value.trim().split(/\s+/).length > 5) {
          throw new Error("glossary terms must be non-empty and at most 50 characters and 5 words");
        }
      }
    }
  }
}

function audio15OutputFormat(req) {
  let selected;
  for (const value of [req.output_format, req.format, req.response_format, req.audio_config && req.audio_config.format]) {
    if (value === undefined) continue;
    if (typeof value !== "string") throw new Error("audio format must be a string");
    const raw = value.trim().toLowerCase();
    const format = raw === "opus" ? "ogg_opus" : raw;
    if (!["wav", "mp3", "pcm", "ogg_opus"].includes(format)) throw new Error("unsupported audio format");
    if (selected && selected !== format) throw new Error("conflicting audio formats");
    selected = format;
  }
  return selected;
}

function audio15Output(req, mode) {
  const config = req.audio_config === undefined ? {} : req.audio_config;
  if (!config || typeof config !== "object" || Array.isArray(config)) throw new Error("audio_config must be an object");
  const body = {};
  const format = audio15OutputFormat(req);
  if (format) body.output_format = format;
  const audioConfig = {};
  for (const key of ["sample_rate", "speech_rate", "loudness_rate", "pitch_rate"]) {
    const value = req[key] !== undefined ? req[key] : config[key];
    if (value === undefined) continue;
    if (config[key] !== undefined && config[key] !== value) throw new Error("conflicting " + key);
    if (!Number.isInteger(value)) throw new Error(key + " must be an integer");
    if (key === "sample_rate") {
      const valid = body.output_format === "ogg_opus" ? [48000] : [8000, 16000, 24000, 32000, 44100, 48000];
      if (!valid.includes(value)) throw new Error("unsupported sample_rate for audio format");
    } else {
      const [low, high] = key === "pitch_rate" ? [-12, 12] : [-50, 100];
      if (value < low || value > high) throw new Error(key + " must be between " + low + " and " + high);
    }
    audioConfig[key] = value;
  }
  if (req.speed !== undefined) {
    if (!Number.isFinite(req.speed) || req.speed < 0.5 || req.speed > 2) throw new Error("speed must be between 0.5 and 2");
    if (audioConfig.speech_rate !== undefined) throw new Error("speed cannot be combined with speech_rate");
    audioConfig.speech_rate = Math.round(req.speed * 100) - 100;
  }
  if ((mode === "separate" || mode === "dubbing") && Object.keys(audioConfig).some((key) => key !== "sample_rate")) {
    throw new Error("separation and dubbing do not support voice adjustments");
  }
  if (Object.keys(audioConfig).length) body.audio_config = audioConfig;
  if (req.watermark !== undefined) {
    if (typeof req.watermark !== "boolean") throw new Error("watermark must be a boolean");
    body.watermark = req.watermark;
  }
  if (mode === "dubbing") {
    validateDubbingConfig(req.dubbing_config);
    body.dubbing_config = req.dubbing_config;
  } else if (req.dubbing_config !== undefined) {
    throw new Error("dubbing_config requires dubbing_video input");
  }
  if (req.include !== undefined) {
    const allowed = mode === "separate" ? [] : ["subtitles.srt", "subtitles.jsonl"];
    if (mode === "video_ref" || mode === "dubbing") allowed.push("video_url");
    if (mode === "dubbing") allowed.push("subtitles_source.srt", "subtitles_source.jsonl");
    if (!Array.isArray(req.include) || req.include.some((entry) => !allowed.includes(entry))) {
      throw new Error("unsupported include for audio generation mode");
    }
    body.include = req.include;
  }
  return body;
}

function audio15Input(req) {
  if (req.mode !== undefined && typeof req.mode !== "string") throw new Error("mode must be a string");
  let requested = trimmed(req.mode).toLowerCase();
  if (requested === "separate" || requested === "audio_separation") requested = "separate_audio";
  if (requested === "dubbing" || requested === "dubbing_video" || requested === "video_dubbing") requested = "dub_video";
  if (requested === "audio_generation") requested = "generate";
  const content = audio15Content(req, requested);
  // The upstream chooses the operation by role. Charge for the same content even on the generic task route.
  const mode = classifyAudio15(content);
  let action = "generate_audio";
  if (mode === "separate") action = "separate_audio";
  if (mode === "dubbing") action = "dub_video";
  if (requested) {
    const allowed = action === "generate_audio" ? ["generate"] : [action];
    if (action === "generate_audio" && content.length > 1) allowed.push("reference");
    if (!allowed.includes(requested)) throw new Error("mode does not match the supplied audio generation content");
  }
  const seconds = estimateSeconds(req, mode === "separate" ? SEPARATION_SECONDS : AUDIO_15_SECONDS);
  return { content, action, mode, seconds };
}

function buildAudio10Payload(ctx) {
  const req = ctx.requestBody || {};
  const prompt = trimmed(req.prompt !== undefined ? req.prompt : req.input);
  if (!prompt) throw new Error("prompt or input is required");
  const images = collectMedia(req.reference_images !== undefined ? req.reference_images : req.images);
  const audios = collectMedia(req.reference_audios !== undefined ? req.reference_audios : req.audios);
  if (images.length > 0 && audios.length > 0) {
    throw new Error("reference images and reference audios cannot be combined");
  }
  if (images.length > 1) throw new Error("at most 1 reference image is supported");
  if (audios.length > 3) throw new Error("at most 3 reference audios are supported");
  const voice = trimmed(req.voice);
  const audioMode = audios.length > 0 || trimmed(req.mode) === "unified_edit" ? "unified_edit" : "tts";
  const body = {
    audio_mode: audioMode,
    model: ctx.upstreamModel || ctx.model,
    text_prompt: prompt,
    audio_config: {
      format: normalizeFormat(req),
    },
  };
  if (req.sample_rate !== undefined && Number.isFinite(Number(req.sample_rate))) {
    body.audio_config.sample_rate = Math.round(Number(req.sample_rate));
  }
  if (req.speed !== undefined) {
    const speed = Number(req.speed);
    if (!Number.isFinite(speed) || speed <= 0) throw new Error("speed must be a positive number");
    const rate = Math.round(speed * 100 - 100);
    if (rate !== 0) body.audio_config.speech_rate = rate;
  } else if (req.speech_rate !== undefined && Number(req.speech_rate) !== 0) {
    body.audio_config.speech_rate = Math.round(Number(req.speech_rate));
  }
  if (images.length > 0) {
    body.references = images.map(function (entry) {
      return toRefObject("image", entry);
    });
  } else if (audios.length > 0) {
    const refs = audios.map(function (entry) {
      return toRefObject("audio", entry);
    });
    if (voice && refs.length < 3) refs.push({ speaker: voice });
    body.references = refs;
  } else if (voice) {
    body.references = [{ speaker: voice }];
  }
  return body;
}

function audio15Entries(data) {
  const content = data && data.content && typeof data.content === "object" ? data.content : {};
  const list = Array.isArray(content.audios) ? content.audios : [];
  const format = trimmed(data && (data.output_format || data._format)) || "wav";
  const entries = [];
  for (const item of list) {
    if (!item || typeof item !== "object") continue;
    const entry = { format: trimmed(item.format) || format };
    if (trimmed(item.url)) entry.url = trimmed(item.url);
    if (trimmed(item.b64_json)) entry.b64_json = trimmed(item.b64_json);
    if (trimmed(item.type)) entry.type = trimmed(item.type);
    if (trimmed(item.description)) entry.description = trimmed(item.description);
    if (entry.url || entry.b64_json) entries.push(entry);
  }
  return entries;
}

function audio10Entries(data) {
  const format = trimmed(data && data._format) || "mp3";
  const entry = { format: format };
  if (trimmed(data && data.url)) {
    entry.url = trimmed(data.url);
  } else if (trimmed(data && data.audio)) {
    const audio = trimmed(data.audio);
    entry.b64_json = audio.startsWith("data:") ? audio : "data:" + mimeForFormat(format) + ";base64," + audio;
  }
  return entry.url || entry.b64_json ? [entry] : [];
}

export function buildSubmitRequest(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  if (isAudio15Model(model)) {
    const { content, action, mode } = audio15Input(ctx.requestBody);
    const body = audio15Output(ctx.requestBody, mode);
    body.content = content;
    body.model = model;
    const headers = {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    };
    return {
      url: baseURL(ctx) + "/api/v3/contents/generations",
      method: "POST",
      headers: headers,
      action,
      body,
    };
  }
  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    Authorization: "Bearer " + ctx.apiKey,
    "X-Api-Key": ctx.apiKey,
  };
  if (ctx.publicTaskId) headers["X-Api-Request-Id"] = ctx.publicTaskId;
  return {
    url: baseURL(ctx) + "/api/v3/tts/create",
    method: "POST",
    headers: headers,
    body: buildAudio10Payload(ctx),
  };
}

export function parseSubmitResponse(ctx, resp) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  if (isAudio15Model(model)) {
    if (body.error && typeof body.error === "object" && trimmed(body.error.message)) {
      throw new Error(trimmed(body.error.message));
    }
    const entries = audio15Entries(body);
    const hasVideo = Boolean(body.content && trimmed(body.content.video_url));
    if (entries.length === 0 && !hasVideo) {
      throw new Error(trimmed(body.message) || "audio generation returned no audio output");
    }
    return {
      taskId: trimmed(body.id) || ctx.publicTaskId,
      taskData: Object.assign({}, body, { _model: AUDIO_15_MODEL, _format: audio15OutputFormat(ctx.requestBody || {}) || "wav" }),
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  const format = normalizeFormat(ctx.requestBody || {});
  if (body.code !== undefined && body.code !== 0 && body.code !== "0" && body.code !== "success") {
    throw new Error(trimmed(body.message) || "audio generation failed");
  }
  const url = trimmed(body.url);
  const audio = trimmed(body.audio);
  if (!url && !audio) {
    throw new Error(trimmed(body.message) || "audio generation returned no audio output");
  }
  return {
    taskId: ctx.publicTaskId,
    taskData: Object.assign({}, body, { _model: AUDIO_10_MODEL, _format: format }),
    immediate: { status: "SUCCESS", progress: "100%" },
  };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  if (isAudio15Model(model)) {
    const { seconds, mode } = audio15Input(req);
    return { seconds, mode };
  }
  return { seconds: estimateSeconds(req) };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/api/v3/tts/query/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
      "X-Api-Key": ctx.apiKey,
    },
  };
}

export function parseTaskResult() {
  return { status: "SUCCESS", progress: "100%" };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = trimmed(task && (task.upstreamModel || task.model));
  const payload = body && typeof body === "object" ? body : {};
  if (isAudio15Model(model)) {
    const durationMs = payload.usage && payload.usage.duration_ms;
    const maximum = task.action === "separate_audio" ? SEPARATION_SECONDS : AUDIO_15_SECONDS;
    if (Number.isInteger(durationMs) && durationMs > 0 && durationMs <= maximum * 1000) {
      return { seconds: Math.ceil(durationMs / 1000) };
    }
    return {};
  }
  const origDuration = Number(payload.original_duration);
  if (Number.isFinite(origDuration) && origDuration > 0) {
    return { seconds: Math.min(3600, Math.max(1, Math.ceil(origDuration))) };
  }
  return {};
}

function mediaArtifacts(data) {
  const entries = isAudio15Model(data._model) || data.content ? audio15Entries(data) : audio10Entries(data);
  const artifacts = [];
  for (let i = 0; i < entries.length; i++) {
    const entry = entries[i];
    if (entry.url) {
      artifacts.push({ key: "audio-" + i, type: "audio", mimeType: mimeForFormat(entry.format), url: entry.url });
    }
  }
  const content = data.content || {};
  if (trimmed(content.video_url)) {
    artifacts.push({ key: "video", type: "video", url: trimmed(content.video_url) });
  }
  for (const kind of ["subtitles", "subtitles_source"]) {
    const files = content[kind];
    if (!Array.isArray(files)) continue;
    for (let i = 0; i < files.length; i++) {
      const file = files[i];
      if (!file || !trimmed(file.url)) continue;
      const mimeType = file.format === "srt" ? "application/x-subrip" : "application/x-ndjson";
      artifacts.push({ key: kind + "-" + i, type: "file", mimeType, url: trimmed(file.url) });
    }
  }
  return artifacts;
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  return mediaArtifacts(task.data || {}).map(({ key, type, mimeType }) => mimeType ? { key, type, mimeType } : { key, type });
}

export function buildContentRequest(ctx) {
  const file = mediaArtifacts(ctx.data || {}).find((artifact) => artifact.key === ctx.artifactKey);
  if (!file) throw new Error("artifact_not_found");
  return { url: file.url, method: ctx.clientRequest.method, credentialless: true };
}

export const protocols = {
  openai_audio: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      let action = "generate_audio";
      if (isAudio15Model(ctx.upstreamModel || ctx.model)) {
        const input = audio15Input(req);
        audio15Output(req, input.mode);
        action = input.action;
      } else {
        buildAudio10Payload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
        if (req.seconds !== undefined || req.duration !== undefined) estimateSeconds(req);
      }
      return {
        kind: "submit",
        model: ctx.model,
        action,
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const data = task.data && typeof task.data === "object" ? task.data : {};
      if (isAudio15Model(data._model) || data.content) {
        const output = { data: audio15Entries(data) };
        if (data.content && data.content.video_url) output.video_url = data.content.video_url;
        if (data.content && data.content.subtitles) output.subtitles = data.content.subtitles;
        if (data.content && data.content.subtitles_source) output.subtitles_source = data.content.subtitles_source;
        if (data.usage) output.usage = data.usage;
        return output;
      }
      return { data: audio10Entries(data) };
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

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
  version: "1.0.2",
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

function estimateSeconds(req) {
  const raw = req.seconds !== undefined ? req.seconds : req.duration;
  if (raw === undefined || raw === null || raw === "") return 10;
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > 3600) {
    throw new Error("seconds must be between 1 and 3600");
  }
  return Math.ceil(num);
}

function detectAudio15Mode(req) {
  if (Array.isArray(req.content) && req.content.length > 0) {
    let hasSeparate = false;
    let hasDubbing = false;
    let hasVideoRef = false;
    for (const item of req.content) {
      if (!item || typeof item !== "object") continue;
      const role = trimmed(item.role).toLowerCase();
      if (role === "separate_audio") hasSeparate = true;
      else if (role === "dubbing_video") hasDubbing = true;
      else if (role === "reference_video") hasVideoRef = true;
    }
    if (hasSeparate) return "separate";
    if (hasDubbing) return "dubbing";
    if (hasVideoRef) return "video_ref";
    return "text";
  }
  const explicit = trimmed(req.mode).toLowerCase();
  if (explicit === "separate" || explicit === "separate_audio") return "separate";
  if (explicit === "dubbing" || explicit === "dubbing_video" || req.dubbing_video || req.dubbing_config) return "dubbing";
  if (req.separate_audio) return "separate";
  const videos = collectMedia(req.reference_videos !== undefined ? req.reference_videos : req.videos);
  if (videos.length > 0) return "video_ref";
  return "text";
}

function buildAudio15Payload(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const body = { model: model };
  const format = normalizeFormat(req);
  if (req.output_format || req.format || req.response_format) {
    body.output_format = format;
  }

  if (Array.isArray(req.content) && req.content.length > 0) {
    body.content = req.content;
  } else {
    const content = [];
    const prompt = trimmed(req.prompt !== undefined ? req.prompt : req.input);
    const images = collectMedia(req.reference_images !== undefined ? req.reference_images : req.images);
    const audios = collectMedia(req.reference_audios !== undefined ? req.reference_audios : req.audios);
    const videos = collectMedia(req.reference_videos !== undefined ? req.reference_videos : req.videos);
    const separate = collectMedia(req.separate_audio);
    const dubbing = collectMedia(req.dubbing_video);
    if (!prompt && separate.length === 0 && dubbing.length === 0) {
      throw new Error("prompt or input is required");
    }
    if (prompt) content.push({ type: "text", text: prompt });
    for (const url of images) content.push({ type: "image_url", role: "reference_image", image_url: { url: url } });
    for (const url of audios) content.push({ type: "audio_url", role: "reference_audio", audio_url: { url: url } });
    for (const url of videos) content.push({ type: "video_url", role: "reference_video", video_url: { url: url } });
    for (const url of separate) content.push({ type: "audio_url", role: "separate_audio", audio_url: { url: url } });
    for (const url of dubbing) content.push({ type: "video_url", role: "dubbing_video", video_url: { url: url } });
    body.content = content;
  }

  if (req.dubbing_config && typeof req.dubbing_config === "object") {
    body.dubbing_config = req.dubbing_config;
  }
  const audioConfig = req.audio_config && typeof req.audio_config === "object" ? Object.assign({}, req.audio_config) : {};
  if (!audioConfig.format && (req.format || req.response_format || req.output_format)) {
    audioConfig.format = format;
  }
  if (req.sample_rate !== undefined && Number.isFinite(Number(req.sample_rate))) {
    audioConfig.sample_rate = Math.round(Number(req.sample_rate));
  }
  if (req.speed !== undefined) {
    const speed = Number(req.speed);
    if (!Number.isFinite(speed) || speed <= 0) throw new Error("speed must be a positive number");
    const rate = Math.round(speed * 100 - 100);
    if (rate !== 0) audioConfig.speech_rate = rate;
  } else if (req.speech_rate !== undefined && Number.isFinite(Number(req.speech_rate))) {
    audioConfig.speech_rate = Math.round(Number(req.speech_rate));
  }
  if (req.loudness_rate !== undefined && Number.isFinite(Number(req.loudness_rate))) {
    audioConfig.loudness_rate = Math.round(Number(req.loudness_rate));
  }
  if (req.pitch_rate !== undefined && Number.isFinite(Number(req.pitch_rate))) {
    audioConfig.pitch_rate = Math.round(Number(req.pitch_rate));
  }
  if (Object.keys(audioConfig).length > 0) {
    body.audio_config = audioConfig;
  }
  if (Array.isArray(req.include) && req.include.length > 0) {
    body.include = req.include;
  }
  return body;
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
    const headers = {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    };
    return {
      url: baseURL(ctx) + "/api/v3/contents/generations",
      method: "POST",
      headers: headers,
      body: buildAudio15Payload(ctx),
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
  const format = normalizeFormat(ctx.requestBody || {});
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
      taskData: Object.assign({}, body, { _model: AUDIO_15_MODEL, _format: format }),
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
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
  const seconds = estimateSeconds(req);
  if (isAudio15Model(model)) {
    return { seconds: seconds, mode: detectAudio15Mode(req) };
  }
  return { seconds: seconds };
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
    const durationMs = Number(payload.usage && payload.usage.duration_ms);
    if (Number.isFinite(durationMs) && durationMs > 0) {
      return { seconds: Math.min(3600, Math.max(1, Math.ceil(durationMs / 1000))) };
    }
    return {};
  }
  const origDuration = Number(payload.original_duration);
  if (Number.isFinite(origDuration) && origDuration > 0) {
    return { seconds: Math.min(3600, Math.max(1, Math.ceil(origDuration))) };
  }
  return {};
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const data = task.data && typeof task.data === "object" ? task.data : {};
  const entries = isAudio15Model(data._model) || data.content ? audio15Entries(data) : audio10Entries(data);
  const artifacts = [];
  for (let i = 0; i < entries.length; i++) {
    if (trimmed(entries[i].url)) {
      artifacts.push({
        key: "audio-" + i,
        type: "audio",
        mimeType: mimeForFormat(entries[i].format || data._format || "mp3"),
      });
    }
  }
  return artifacts;
}

export function buildContentRequest(ctx) {
  const key = trimmed(ctx.artifactKey);
  const match = /^audio-(\d+)$/.exec(key);
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  const data = ctx.data && typeof ctx.data === "object" ? ctx.data : {};
  const entries = isAudio15Model(data._model) || data.content ? audio15Entries(data) : audio10Entries(data);
  if (!Number.isInteger(index) || index < 0 || index >= entries.length || !trimmed(entries[index].url)) {
    throw new Error("artifact_not_found");
  }
  return {
    url: trimmed(entries[index].url),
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
      if (isAudio15Model(ctx.model)) {
        buildAudio15Payload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      } else {
        buildAudio10Payload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      }
      if (req.seconds !== undefined || req.duration !== undefined) {
        estimateSeconds(req);
      }
      return {
        kind: "submit",
        model: ctx.model,
        action: "generate_audio",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const data = task.data && typeof task.data === "object" ? task.data : {};
      if (isAudio15Model(data._model) || data.content) {
        const output = { data: audio15Entries(data) };
        if (data.content && data.content.video_url) output.video_url = data.content.video_url;
        if (data.content && data.content.subtitles) output.subtitles = data.content.subtitles;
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

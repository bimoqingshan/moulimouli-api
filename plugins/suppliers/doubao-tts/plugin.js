export const meta = {
  apiVersion: 1,
  key: "doubao-tts",
  name: "Doubao TTS",
  icon: "text:DT",
  description: {
    en: "Doubao seed-audio TTS via unified Audio API",
    zh: "豆包音频生成统一协议适配",
  },
  version: "1.0.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://token.xinhankr.com",
  models: ["seed-audio-1.0"],
  fetchMode: "per_task",
  protocols: ["openai_audio"],
  usageSchema: {
    count: {
      type: "number",
      unit: "count",
      unitLabel: { en: "request", zh: "次" },
      description: { en: "Audio generation unit price", zh: "音频生成单价" },
    },
  },
};

function trimmed(value) {
  return String(value || "").trim();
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

function buildPayload(ctx) {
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

export function buildSubmitRequest(ctx) {
  const body = buildPayload(ctx);
  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    "X-Api-Key": ctx.apiKey,
  };
  if (ctx.publicTaskId) headers["X-Api-Request-Id"] = ctx.publicTaskId;
  return {
    url: baseURL(ctx) + "/api/v3/tts/create",
    method: "POST",
    headers: headers,
    body: body,
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  if (body.code !== undefined && body.code !== 0 && body.code !== "0" && body.code !== "success") {
    throw new Error(trimmed(body.message) || "audio generation failed");
  }
  const url = trimmed(body.url);
  const audio = trimmed(body.audio);
  if (!url && !audio) {
    throw new Error(trimmed(body.message) || "audio generation returned no audio output");
  }
  const format = normalizeFormat(ctx.requestBody || {});
  return {
    taskId: ctx.publicTaskId,
    taskData: Object.assign({}, body, { _format: format }),
    immediate: { status: "SUCCESS", progress: "100%" },
  };
}

export function extractUsage() {
  return { count: 1 };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/api/v3/tts/query/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: { Accept: "application/json", "X-Api-Key": ctx.apiKey },
  };
}

export function parseTaskResult() {
  return { status: "SUCCESS", progress: "100%" };
}

export function extractUsageOnComplete() {
  return { count: 1 };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const data = task.data && typeof task.data === "object" ? task.data : {};
  if (!trimmed(data.url)) return [];
  const format = trimmed(data._format) || "mp3";
  return [{ key: "audio-0", type: "audio", mimeType: mimeForFormat(format) }];
}

export function buildContentRequest(ctx) {
  if (ctx.artifactKey !== "audio-0") throw new Error("artifact_not_found");
  const data = ctx.data && typeof ctx.data === "object" ? ctx.data : {};
  const url = trimmed(data.url);
  if (!url) throw new Error("artifact_not_found");
  return {
    url: url,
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
      buildPayload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      return {
        kind: "submit",
        model: ctx.model,
        action: "generate_audio",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const data = task.data && typeof task.data === "object" ? task.data : {};
      const format = trimmed(data._format) || "mp3";
      const entry = { format: format };
      if (trimmed(data.url)) {
        entry.url = trimmed(data.url);
      } else if (trimmed(data.audio)) {
        const audio = trimmed(data.audio);
        entry.b64_json = audio.startsWith("data:") ? audio : "data:" + mimeForFormat(format) + ";base64," + audio;
      }
      return { data: entry.url || entry.b64_json ? [entry] : [] };
    },
  },
};

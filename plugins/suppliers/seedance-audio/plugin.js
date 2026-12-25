export const meta = {
  apiVersion: 1,
  key: "seedance-audio",
  name: "Seedance Audio",
  icon: "text:SA",
  description: {
    en: "Seedance async audio generation via unified Audio API",
    zh: "Seedance 异步音频生成统一协议适配",
  },
  version: "1.0.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://api.seedance.nz",
  models: ["doubao-seed-audio-1.0"],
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

function collectUrls(value) {
  const list = Array.isArray(value) ? value : value !== undefined && value !== null ? [value] : [];
  const result = [];
  for (const item of list) {
    if (typeof item === "string" && trimmed(item)) result.push(trimmed(item));
    else if (item && typeof item === "object" && trimmed(item.url)) result.push(trimmed(item.url));
  }
  return result;
}

function extractAudioURLs(payload) {
  const candidates = [
    payload && payload.data && payload.data.data && payload.data.data.content && payload.data.data.content.audio_urls,
    payload && payload.data && payload.data.content && payload.data.content.audio_urls,
    payload && payload.content && payload.content.audio_urls,
    payload && payload.data && payload.data.audio_urls,
    payload && payload.audio_urls,
    payload && payload.data && payload.data.audio_url,
    payload && payload.audio_url,
  ];
  for (const candidate of candidates) {
    const urls = collectUrls(candidate);
    if (urls.length > 0) return urls;
  }
  return [];
}

function normalizeFormat(req) {
  const raw = trimmed(req.format || req.output_format || (req.metadata && req.metadata.format)).toLowerCase();
  if (raw === "opus") return "ogg_opus";
  if (raw === "wav" || raw === "mp3" || raw === "pcm" || raw === "ogg_opus") return raw;
  return "wav";
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "audio generation failed";
  if (body.data && typeof body.data === "object" && trimmed(body.data.fail_reason)) return trimmed(body.data.fail_reason);
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.fail_reason)) return trimmed(body.fail_reason);
  if (trimmed(body.message)) return trimmed(body.message);
  return "audio generation failed";
}

function buildPayload(ctx) {
  const req = ctx.requestBody || {};
  const prompt = trimmed(req.prompt !== undefined ? req.prompt : req.input);
  if (!prompt) throw new Error("prompt or input is required");
  const promptLength = [...prompt].length;
  if (promptLength < 5 || promptLength > 2048) {
    throw new Error("prompt must contain 5 to 2048 characters");
  }
  const images = collectUrls(req.reference_images !== undefined ? req.reference_images : req.images);
  const audios = collectUrls(req.reference_audios !== undefined ? req.reference_audios : req.audios);
  const rawVoice = trimmed(req.voice || (req.metadata && req.metadata.speaker));
  const speaker = rawVoice && rawVoice.toLowerCase() !== "alloy" ? rawVoice : "";
  const activeRefs = (images.length > 0 ? 1 : 0) + (audios.length > 0 ? 1 : 0) + (speaker ? 1 : 0);
  if (activeRefs > 1) {
    throw new Error("reference images, reference audios, and voice speaker cannot be combined");
  }
  if (audios.length > 3) {
    throw new Error("at most 3 reference audios are supported");
  }
  const metadata = {
    format: normalizeFormat(req),
  };
  const sampleRate = req.sample_rate !== undefined ? req.sample_rate : req.metadata && req.metadata.sample_rate;
  if (sampleRate !== undefined && sampleRate !== null && trimmed(sampleRate)) {
    metadata.sample_rate = String(sampleRate);
  } else {
    metadata.sample_rate = "24000";
  }
  if (speaker) metadata.speaker = speaker;
  if (audios.length > 0) metadata.audio_url = audios;
  if (req.speech_rate !== undefined) {
    metadata.speech_rate = Math.max(-50, Math.min(100, Math.round(Number(req.speech_rate))));
  } else if (req.speed !== undefined) {
    const speed = Number(req.speed);
    if (!Number.isFinite(speed) || speed < 0.25 || speed > 4) throw new Error("speed must be between 0.25 and 4");
    metadata.speech_rate = Math.max(-50, Math.min(100, Math.round(speed * 100 - 100)));
  }
  if (req.loudness_rate !== undefined) {
    metadata.loudness_rate = Math.max(-50, Math.min(100, Math.round(Number(req.loudness_rate))));
  }
  if (req.pitch_rate !== undefined) {
    metadata.pitch_rate = Math.max(-12, Math.min(12, Math.round(Number(req.pitch_rate))));
  }
  const body = {
    model: ctx.upstreamModel || ctx.model,
    prompt: prompt,
    metadata: metadata,
  };
  if (images.length > 0) body.images = [images[0]];
  return body;
}

export function buildSubmitRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/audio/generations",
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
  const taskId = trimmed(body.task_id || (body.data && body.data.task_id) || body.id);
  const format = normalizeFormat(ctx.requestBody || {});
  const immediateUrls = extractAudioURLs(body);
  if (immediateUrls.length > 0) {
    return {
      taskId: taskId || ctx.publicTaskId,
      taskData: body,
      state: { format: format },
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  if (!taskId) throw new Error(errorMessage(body));
  return { taskId: taskId, taskData: body, state: { format: format } };
}

export function extractUsage() {
  return { count: 1 };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/audio/generations/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
  };
}

export function parseTaskResult(ctx, body) {
  const payload = body && typeof body === "object" ? body : {};
  const inner = payload.data && typeof payload.data === "object" ? payload.data : payload;
  const nested = inner.data && typeof inner.data === "object" ? inner.data : null;
  const status = trimmed(inner.status || (nested && nested.status) || payload.status).toLowerCase();
  if (status === "queued" || status === "pending" || status === "submitted" || status === "not_start" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    return { status: "IN_PROGRESS", progress: "50%" };
  }
  if (status === "success" || status === "succeeded" || status === "completed") {
    if (extractAudioURLs(payload).length === 0) {
      return { status: "FAILURE", progress: "100%", reason: "audio generation completed without audio URL" };
    }
    return { status: "SUCCESS", progress: "100%" };
  }
  if (status === "failure" || status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function extractUsageOnComplete() {
  return { count: 1 };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  return extractAudioURLs(task.data).map(function (_, index) {
    return { key: "audio-" + index, type: "audio", mimeType: "audio/wav" };
  });
}

export function buildContentRequest(ctx) {
  const urls = extractAudioURLs(ctx.data);
  const match = /^audio-(\d+)$/.exec(String(ctx.artifactKey || ""));
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  if (!Number.isInteger(index) || index < 0 || index >= urls.length) throw new Error("artifact_not_found");
  return {
    url: urls[index],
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
      const reqBody = ctx && ctx.body && ctx.body.kind === "json" && ctx.body.value ? ctx.body.value : {};
      const format = normalizeFormat(reqBody);
      const urls = extractAudioURLs(task.data);
      return {
        data: urls.map(function (url) {
          return { url: url, format: format };
        }),
      };
    },
  },
};

const ELEVENLABS_MUSIC_MODELS = ["elevenlabs-music"];
const ALL_MUSIC_MODELS = [
  "ace-step-v1.5",
  "elevenlabs-music",
  "minimax-music-3.0",
  "mureka-v9.5",
  "sonauto-v3",
  "su2-suno-v6",
  "su2-suno-v6-mini",
  "suno-v6",
  "suno-v6-mini",
  "suno-v6-wild",
];

const DEFAULT_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Music generation unit price", zh: "音乐生成单价" },
  },
};

const ELEVENLABS_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Music generation unit price", zh: "音乐生成单价" },
  },
  duration: {
    enum: ["10", "30", "60", "120", "180"],
    description: { en: "Music duration tier", zh: "音乐时长档位" },
  },
  output_format: {
    enum: ["mp3", "mp3_hq"],
    description: { en: "Output audio format", zh: "输出音频格式" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "cangyuan-music",
  name: "Cangyuan Music",
  icon: "text:CM",
  description: {
    en: "Cangyuan music generation via unified Music API",
    zh: "沧元音乐生成统一协议适配",
  },
  version: "1.1.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: ALL_MUSIC_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_music"],
  usageSchema: DEFAULT_USAGE_SCHEMA,
  usageProfiles: [
    { models: ELEVENLABS_MUSIC_MODELS, schema: ELEVENLABS_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function isElevenLabsMusic(model) {
  return ELEVENLABS_MUSIC_MODELS.indexOf(trimmed(model)) >= 0;
}

function normalizeDurationTier(req) {
  const raw = req && (req.duration !== undefined ? req.duration : req.seconds);
  if (raw === undefined || raw === null || raw === "") return "30";
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 10) return "10";
  if (num <= 30) return "30";
  if (num <= 60) return "60";
  if (num <= 120) return "120";
  return "180";
}

function normalizeOutputFormat(req) {
  const raw = trimmed(req && (req.output_format || req.format)).toLowerCase();
  if (raw === "mp3_hq" || raw === "hq" || raw === "wav" || raw === "flac") return "mp3_hq";
  return "mp3";
}

function extractTracks(data) {
  if (!data || typeof data !== "object") return [];
  const tracks = [];
  if (Array.isArray(data.data)) {
    for (const item of data.data) {
      if (!item || typeof item !== "object") continue;
      const url = trimmed(item.url || item.audio_url);
      if (!url) continue;
      const kind = trimmed(item.kind).toLowerCase();
      if (kind && kind !== "audio") continue;
      const metaObj = item.metadata && typeof item.metadata === "object" ? item.metadata : {};
      const track = { url: url };
      if (trimmed(metaObj.audio_id || item.id)) track.id = trimmed(metaObj.audio_id || item.id);
      if (trimmed(metaObj.job_id)) track.job_id = trimmed(metaObj.job_id);
      if (trimmed(metaObj.title || item.title)) track.title = trimmed(metaObj.title || item.title);
      if (trimmed(metaObj.mime_type)) track.mimeType = trimmed(metaObj.mime_type);
      if (metaObj.duration !== undefined) track.duration = Number(metaObj.duration);
      else if (item.duration !== undefined) track.duration = Number(item.duration);
      if (trimmed(metaObj.lyrics || item.lyrics)) track.lyrics = trimmed(metaObj.lyrics || item.lyrics);
      if (trimmed(metaObj.image_url || item.image_url)) track.image_url = trimmed(metaObj.image_url || item.image_url);
      tracks.push(track);
    }
    if (tracks.length > 0) return tracks;
  }
  const raw = data.music_url;
  if (typeof raw === "string" && trimmed(raw)) return [{ url: trimmed(raw) }];
  if (Array.isArray(raw)) {
    return raw.map(trimmed).filter(Boolean).map(function (url) { return { url: url }; });
  }
  return [];
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "music generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.message)) return trimmed(body.message);
  if (trimmed(body.msg)) return trimmed(body.msg);
  return "music generation failed";
}

function buildPayload(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const prompt = trimmed(req.prompt);
  if (!prompt) throw new Error("prompt is required");
  const body = {
    model: model,
    prompt: prompt,
  };
  body["async"] = true;
  if (req.n !== undefined) {
    const n = Number(req.n);
    if (!Number.isInteger(n) || n < 1 || n > 128) throw new Error("n must be an integer between 1 and 128");
    body.n = n;
  } else {
    body.n = 1;
  }
  if (typeof req.instrumental === "boolean") {
    body.instrumental = req.instrumental;
    if (isElevenLabsMusic(model) && req.force_instrumental === undefined) {
      body.force_instrumental = req.instrumental;
    }
  }
  if (typeof req.force_instrumental === "boolean") body.force_instrumental = req.force_instrumental;
  if (trimmed(req.title)) body.title = trimmed(req.title);
  if (trimmed(req.lyrics)) body.lyrics = trimmed(req.lyrics);
  const styleText = trimmed(req.style_text || req.style);
  if (styleText) body.style_text = styleText;
  if (req.duration !== undefined && req.duration !== null && req.duration !== "") {
    const dur = Number(req.duration);
    if (!Number.isFinite(dur) || dur <= 0 || dur > 3600) throw new Error("duration must be between 1 and 3600");
    body.duration = Math.round(dur);
  } else if (req.seconds !== undefined && req.seconds !== null && req.seconds !== "") {
    const sec = Number(req.seconds);
    if (!Number.isFinite(sec) || sec <= 0 || sec > 3600) throw new Error("seconds must be between 1 and 3600");
    body.duration = Math.round(sec);
  }
  if (trimmed(req.output_format)) body.output_format = trimmed(req.output_format);
  if (trimmed(req.source_task_id)) body.source_task_id = trimmed(req.source_task_id);
  if (trimmed(req.source_audio_id)) body.source_audio_id = trimmed(req.source_audio_id);
  if (trimmed(req.audio_url)) body.audio_url = trimmed(req.audio_url);
  if (trimmed(req.negative_tags)) body.negative_tags = trimmed(req.negative_tags);
  if (trimmed(req.vocal_gender)) body.vocal_gender = trimmed(req.vocal_gender);
  if (req.seed !== undefined && req.seed !== null && req.seed !== "") {
    const seed = Number(req.seed);
    if (Number.isInteger(seed)) body.seed = seed;
  }
  return body;
}

export function buildSubmitRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/music",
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
  if ((status === "completed" || status === "succeeded" || status === "success") && extractTracks(body).length > 0) {
    return { taskId: taskId, taskData: body, immediate: { status: "SUCCESS", progress: "100%" } };
  }
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const req = ctx.requestBody || {};
  const n = req.n !== undefined ? Number(req.n) : 1;
  const count = Number.isInteger(n) && n >= 1 && n <= 128 ? n : 1;
  if (isElevenLabsMusic(model)) {
    return {
      count: count,
      duration: normalizeDurationTier(req),
      output_format: normalizeOutputFormat(req),
    };
  }
  return { count: count };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/music/" + encodeURIComponent(ctx.taskId),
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
    return { status: "QUEUED", progress: progress || "0%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    return { status: "IN_PROGRESS", progress: progress || "50%" };
  }
  if (status === "completed" || status === "succeeded" || status === "success") {
    const tracks = extractTracks(payload);
    if (!tracks.length) return { status: "FAILURE", progress: "100%", reason: "music generation completed without audio URL" };
    return { status: "SUCCESS", progress: "100%", url: tracks[0].url };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  return extractTracks(task.data).map(function (track, index) {
    return {
      key: "audio-" + index,
      type: "audio",
      mimeType: track.mimeType || "audio/mpeg",
    };
  });
}

export function buildContentRequest(ctx) {
  const tracks = extractTracks(ctx.data);
  const match = /^audio-(\d+)$/.exec(String(ctx.artifactKey || ""));
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  if (!Number.isInteger(index) || index < 0 || index >= tracks.length) throw new Error("artifact_not_found");
  return {
    url: tracks[index].url,
    method: ctx.clientRequest.method,
    credentialless: true,
  };
}

export function extractUsageOnComplete() {
  return {};
}

export const protocols = {
  openai_music: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      buildPayload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      return {
        kind: "submit",
        model: ctx.model,
        action: "generate_music",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const output = {};
      if (task.status === "SUCCESS") {
        output.data = extractTracks(task.data).map(function (track, index) {
          const item = {
            index: index,
            audio_url: "/v1/music/" + encodeURIComponent(task.task_id) + "/content?index=" + index,
          };
          if (track.id) item.id = track.id;
          if (track.title) item.title = track.title;
          if (track.image_url) item.image_url = track.image_url;
          if (Number.isFinite(track.duration) && track.duration > 0) item.duration = track.duration;
          if (track.lyrics) item.lyrics = track.lyrics;
          return item;
        });
      }
      if (task.status === "FAILURE") {
        output.error = { code: "music_generation_failed", message: task.fail_reason || "music generation failed" };
      }
      return output;
    },
  },
};

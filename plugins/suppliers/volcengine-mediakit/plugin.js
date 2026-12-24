export const meta = {
  apiVersion: 1,
  key: "volcengine-mediakit",
  name: "Volcengine MediaKit",
  icon: "text:MK",
  description: {
    en: "Volcengine MediaKit video enhancement via unified Video API",
    zh: "火山 MediaKit 视频增强统一协议适配",
  },
  version: "1.0.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://mediakit.cn-beijing.volces.com",
  models: ["enhance-video"],
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: {
    count: {
      type: "number",
      unit: "count",
      unitLabel: { en: "request", zh: "次" },
      description: { en: "Video enhancement unit price", zh: "视频增强单价" },
    },
    resolution: {
      enum: ["720p", "1080p", "2k", "4k"],
      description: { en: "Output video resolution", zh: "输出视频分辨率" },
    },
  },
};

function trimmed(value) {
  return String(value || "").trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function extractVideoInput(req) {
  if (Array.isArray(req.videos) && req.videos.length > 0) {
    const first = req.videos[0];
    if (typeof first === "string" && trimmed(first)) return trimmed(first);
    if (first && typeof first === "object" && trimmed(first.url)) return trimmed(first.url);
  }
  if (typeof req.video_url === "string" && trimmed(req.video_url)) return trimmed(req.video_url);
  if (typeof req.input_reference === "string" && trimmed(req.input_reference)) return trimmed(req.input_reference);
  return "";
}

function normalizeResolution(req) {
  const raw = trimmed(req.resolution || (req.metadata && req.metadata.resolution)).toLowerCase();
  if (raw === "4k" || raw === "2160p") return "4k";
  if (raw === "2k" || raw === "1440p") return "2k";
  if (raw === "1080p") return "1080p";
  if (raw === "720p") return "720p";
  const size = trimmed(req.size).toLowerCase();
  if (size === "4k" || size === "4096x4096") return "4k";
  if (size === "2k" || size === "2048x2048") return "2k";
  if (size === "1920x1080" || size === "1080x1920") return "1080p";
  return "720p";
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "video enhancement failed";
  if (body.error && typeof body.error === "object") {
    if (trimmed(body.error.message)) return trimmed(body.error.message);
    if (trimmed(body.error.code)) return trimmed(body.error.code);
  }
  if (trimmed(body.message)) return trimmed(body.message);
  return "video enhancement failed";
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const videoUrl = extractVideoInput(req);
  if (!videoUrl) throw new Error("video_url or videos[0] is required for enhance-video");
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const body = {
    video_url: videoUrl,
    resolution: normalizeResolution(req),
  };
  if (metadata.fps !== undefined) {
    const fps = Number(metadata.fps);
    if (!Number.isFinite(fps) || fps < 15 || fps > 120) throw new Error("metadata.fps must be between 15 and 120");
    body.fps = fps;
  }
  if (trimmed(metadata.bitrate_level)) body.bitrate_level = trimmed(metadata.bitrate_level);
  if (metadata.bitrate !== undefined) {
    const bitrate = Math.round(Number(metadata.bitrate));
    if (!Number.isFinite(bitrate) || bitrate < 10 || bitrate > 150000) throw new Error("metadata.bitrate must be between 10 and 150000");
    body.bitrate = bitrate;
  }
  if (ctx.publicTaskId) body.client_token = ctx.publicTaskId;
  return {
    url: baseURL(ctx) + "/api/v1/tools/enhance-video-generative",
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
  const taskId = trimmed(body.task_id || body.id);
  if (!taskId) throw new Error(errorMessage(body));
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  return { count: 1, resolution: normalizeResolution(ctx.requestBody || {}) };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/api/v1/tasks/" + encodeURIComponent(ctx.taskId),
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
  if (status === "queued" || status === "pending" || !status) return { status: "QUEUED", progress: "10%" };
  if (status === "processing" || status === "running" || status === "in_progress") return { status: "IN_PROGRESS", progress: "50%" };
  if (status === "completed" || status === "succeeded" || status === "success") {
    const url = trimmed(payload.result && payload.result.video_url);
    if (!url) return { status: "FAILURE", progress: "100%", reason: "video enhancement completed without video URL" };
    return { status: "SUCCESS", progress: "100%", url: url };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const url = trimmed(task.data && task.data.result && task.data.result.video_url);
  return url ? [{ key: "video", type: "video", mimeType: "video/mp4" }] : [];
}

export function buildContentRequest(ctx) {
  const url = trimmed(ctx.data && ctx.data.result && ctx.data.result.video_url);
  if (!url) throw new Error("artifact_not_found");
  return { url: url, method: ctx.clientRequest.method, credentialless: true };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const res = trimmed(body && body.result && body.result.resolution).toLowerCase();
  if (["720p", "1080p", "2k", "4k"].includes(res)) return { count: 1, resolution: res };
  return { count: 1 };
}

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      if (!extractVideoInput(req)) throw new Error("video_url or videos[0] is required for enhance-video");
      return {
        kind: "submit",
        model: ctx.model,
        action: "enhance_video",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const output = {};
      if (task.status === "FAILURE") {
        output.error = { code: "video_generation_failed", message: task.fail_reason || "video enhancement failed" };
      }
      return output;
    },
  },
};

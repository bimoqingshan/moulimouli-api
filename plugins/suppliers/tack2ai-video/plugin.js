export const meta = {
  apiVersion: 1,
  key: "tack2ai-video",
  name: "Tack2AI Video",
  icon: "text:T2",
  description: {
    en: "Tack2AI video generation via unified Video API",
    zh: "源点视频生成统一协议适配",
  },
  version: "1.0.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://ai.tack2ai.cn",
  models: ["minimax h3", "wan3.0-video", "wan3.0-video-prime", "seedance-2.5 jm", "seedance-2.5-flash single"],
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: {
    count: {
      type: "number",
      unit: "count",
      unitLabel: { en: "request", zh: "次" },
      description: { en: "Video generation unit price", zh: "视频生成单价" },
    },
    seconds: {
      type: "number",
      unit: "second",
      description: { en: "Video generation duration unit price", zh: "视频生成时长单价" },
    },
    resolution: {
      enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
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

function normalizeResolution(req) {
  const raw = trimmed(req.resolution || (req.metadata && req.metadata.resolution)).toLowerCase();
  if (raw === "4k" || raw === "2160p") return "4k";
  if (raw === "2k" || raw === "1440p") return "2k";
  if (raw === "1080p") return "1080p";
  if (raw === "768p") return "768p";
  if (raw === "480p") return "480p";
  if (raw === "720p") return "720p";
  const size = trimmed(req.size).toLowerCase();
  if (size === "4k" || size === "4096x4096") return "4k";
  if (size === "2k" || size === "2048x2048") return "2k";
  if (size === "1920x1080" || size === "1080x1920") return "1080p";
  return "720p";
}

function normalizeSeconds(req) {
  const raw = req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : req.metadata && req.metadata.duration;
  if (raw === undefined || raw === null || raw === "") return 5;
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > 3600) throw new Error("seconds must be between 1 and 3600");
  return Math.round(num);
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
  return trimmed(data.video_url || data.url || (data.data && data.data.video_url) || (data.output && data.output.url));
}

function lastFrameURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  return trimmed(
    data.last_frame_url ||
      (data.content && data.content.last_frame_url) ||
      (data.output && data.output.last_frame_url) ||
      (data.data && data.data.last_frame_url)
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
  const prompt = trimmed(req.prompt);
  const draftTaskId = validateDraftOptions(req);
  if (!prompt && !draftTaskId) throw new Error("prompt is required");
  const firstFrame = trimmed(req.first_frame || req.first_frame_image || req.first_frame_url);
  const lastFrame = trimmed(req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail);
  const body = {
    model: ctx.upstreamModel || ctx.model,
    seconds: normalizeSeconds(req),
    resolution: normalizeResolution(req),
  };
  if (prompt) body.prompt = prompt;
  if (trimmed(req.size)) body.size = trimmed(req.size);
  if (trimmed(req.ratio || req.aspect_ratio)) body.ratio = trimmed(req.ratio || req.aspect_ratio);
  if (trimmed(req.input_reference)) body.input_reference = trimmed(req.input_reference);
  if (firstFrame) body.first_frame = firstFrame;
  if (lastFrame) body.last_frame = lastFrame;
  if (Array.isArray(req.images)) body.images = req.images;
  if (Array.isArray(req.videos)) body.videos = req.videos;
  if (Array.isArray(req.audios)) body.audios = req.audios;
  if (typeof req.generate_audio === "boolean") body.generate_audio = req.generate_audio;
  if (typeof req.watermark === "boolean") body.watermark = req.watermark;
  if (typeof req.return_last_frame === "boolean") body.return_last_frame = req.return_last_frame;
  if (typeof req.draft === "boolean") body.draft = req.draft;
  if (draftTaskId) body.draft_task_id = resolveOriginTaskId(draftTaskId, ctx.originTasks);
  if (req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata)) body.metadata = req.metadata;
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
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  return {
    count: 1,
    seconds: normalizeSeconds(req),
    resolution: normalizeResolution(req),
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

export function extractUsageOnComplete() {
  return { count: 1 };
}

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      const draftTaskId = validateDraftOptions(req);
      if (!trimmed(req.prompt) && !draftTaskId) throw new Error("prompt is required");
      normalizeSeconds(req);
      const hasFrames =
        Boolean(trimmed(req.first_frame || req.first_frame_image || req.first_frame_url)) ||
        Boolean(trimmed(req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail)) ||
        Boolean(trimmed(req.input_reference));
      const intent = {
        kind: "submit",
        model: ctx.model,
        action: hasFrames || (Array.isArray(req.images) && req.images.length > 0) || draftTaskId ? "image_to_video" : "text_to_video",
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

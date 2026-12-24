export const meta = {
  apiVersion: 1,
  key: "yuxibox-video",
  name: "YuxiBox Video",
  icon: "text:YX",
  description: {
    en: "YuxiBox video generation via unified Video API",
    zh: "YuxiBox 视频生成统一协议适配",
  },
  version: "1.0.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://yuxibox.xyz",
  models: [
    "happywan",
    "kling4.5-w",
    "seedance2.0-Y",
    "seedance2.0-fast-Y",
    "seedance2.0-mini-Y",
    "seedance2.5-Y",
    "seedance2.5-flash-Y",
    "seedance2.5-jw",
    "seedance2.6-flash-s-w",
    "seedance2.6-stable",
    "minimax-h3-15s",
    "minimax-h3-fast",
    "minimax-h3-quality",
  ],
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
  if (size === "854x480" || size === "480x854") return "480p";
  return "720p";
}

function normalizeSeconds(req) {
  const raw = req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : req.metadata && req.metadata.duration;
  if (raw === undefined || raw === null || raw === "") return 5;
  const num = Number(raw);
  if (!Number.isFinite(num) || num <= 0 || num > 3600) throw new Error("seconds must be between 1 and 3600");
  return Math.round(num);
}

function collectMedia(req) {
  const media = [];
  let hasFrameRole = false;
  let hasFirstFrame = false;
  let hasLastFrame = false;
  const push = function (entry, defaultRole) {
    if (typeof entry === "string" && trimmed(entry)) {
      if (defaultRole === "first_frame") hasFirstFrame = hasFrameRole = true;
      else if (defaultRole === "last_frame") hasLastFrame = hasFrameRole = true;
      media.push({ type: defaultRole, url: trimmed(entry) });
    } else if (entry && typeof entry === "object" && trimmed(entry.url)) {
      const role = trimmed(entry.role || entry.type) || defaultRole;
      if (role === "first_frame") {
        if (hasFirstFrame) return;
        hasFirstFrame = hasFrameRole = true;
      } else if (role === "last_frame") {
        if (hasLastFrame) return;
        hasLastFrame = hasFrameRole = true;
      }
      media.push({ type: role, url: trimmed(entry.url) });
    }
  };
  const firstFrame = trimmed(req.first_frame || req.first_frame_image || req.first_frame_url);
  const lastFrame = trimmed(req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail);
  if (firstFrame) push(firstFrame, "first_frame");
  if (lastFrame) push(lastFrame, "last_frame");
  if (trimmed(req.input_reference)) push(req.input_reference, "reference_image");
  if (Array.isArray(req.images)) req.images.forEach((e) => push(e, "reference_image"));
  if (Array.isArray(req.videos)) req.videos.forEach((e) => push(e, "reference_video"));
  if (Array.isArray(req.audios)) req.audios.forEach((e) => push(e, "reference_voice"));
  return { media: media, hasFrameRole: hasFrameRole };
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
  return trimmed(
    data.video_url ||
      data.videoUrl ||
      data.result_url ||
      data.url ||
      (data.data && data.data.video_url) ||
      (data.output && data.output.url)
  );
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
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const collected = collectMedia(req);
  const input = {};
  if (prompt) input.prompt = prompt;
  if (collected.media.length > 0) input.media = collected.media;
  const resolution = normalizeResolution(req);
  const ratio = collected.hasFrameRole ? "adaptive" : trimmed(req.ratio || req.aspect_ratio || metadata.ratio) || "16:9";
  const parameters = {
    resolution: resolution.toUpperCase(),
    ratio: ratio,
    duration: normalizeSeconds(req),
    prompt_extend: metadata.prompt_extend === true,
  };
  if (typeof req.watermark === "boolean") parameters.watermark = req.watermark;
  if (typeof req.return_last_frame === "boolean") parameters.return_last_frame = req.return_last_frame;
  if (typeof req.draft === "boolean") parameters.draft = req.draft;
  if (draftTaskId) parameters.draft_task_id = resolveOriginTaskId(draftTaskId, ctx.originTasks);
  return {
    url: baseURL(ctx) + "/v1/videos",
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
    body: {
      model: ctx.upstreamModel || ctx.model,
      input: input,
      parameters: parameters,
    },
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

export function extractUsageOnComplete(task, taskResult, body) {
  const facts = { count: 1 };
  const seconds = Number(body && (body.seconds || body.duration));
  if (Number.isFinite(seconds) && seconds > 0 && seconds <= 3600) facts.seconds = Math.round(seconds);
  return facts;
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
      const intent = {
        kind: "submit",
        model: ctx.model,
        action: collectMedia(req).media.length > 0 || draftTaskId ? "image_to_video" : "text_to_video",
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

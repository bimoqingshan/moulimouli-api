export const meta = {
  apiVersion: 1,
  key: "cangyuan-music",
  name: "Cangyuan Music",
  icon: "text:CM",
  description: {
    en: "Cangyuan music generation via unified Music API",
    zh: "沧元音乐生成统一协议适配",
  },
  version: "1.0.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: ["su2-suno-v6", "su2-suno-v6-mini"],
  fetchMode: "per_task",
  protocols: ["openai_music"],
  usageSchema: {
    count: {
      type: "number",
      unit: "count",
      unitLabel: { en: "request", zh: "次" },
      description: { en: "Music generation unit price", zh: "音乐生成单价" },
    },
  },
};

function trimmed(value) {
  return String(value || "").trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function buildPrompt(req) {
  const parts = [];
  if (trimmed(req.prompt)) parts.push(trimmed(req.prompt));
  if (trimmed(req.title)) parts.push("Title: " + trimmed(req.title));
  if (trimmed(req.style)) parts.push("Style: " + trimmed(req.style));
  if (trimmed(req.lyrics)) parts.push("Lyrics:\n" + trimmed(req.lyrics));
  return parts.join("\n").trim();
}

function extractAudioURLs(data) {
  const raw = data && typeof data === "object" ? data.music_url : null;
  if (typeof raw === "string" && trimmed(raw)) return [trimmed(raw)];
  if (Array.isArray(raw)) {
    return raw.map(trimmed).filter(Boolean);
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

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const prompt = buildPrompt(req);
  if (!prompt) throw new Error("prompt is required");
  const body = {
    model: ctx.upstreamModel || ctx.model,
    prompt: prompt,
    n: 1,
  };
  if (typeof req.instrumental === "boolean") {
    body.instrumental = req.instrumental;
  }
  return {
    url: baseURL(ctx) + "/v1/music",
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
  const taskId = trimmed(body.id || body.task_id);
  if (!taskId) throw new Error(errorMessage(body));
  return { taskId: taskId, taskData: body };
}

export function extractUsage() {
  return { count: 1 };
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
    const urls = extractAudioURLs(payload);
    if (!urls.length) return { status: "FAILURE", progress: "100%", reason: "music generation completed without audio URL" };
    return { status: "SUCCESS", progress: "100%", url: urls[0] };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  return extractAudioURLs(task.data).map(function (_, index) {
    return { key: "audio-" + index, type: "audio", mimeType: "audio/mpeg" };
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

export function extractUsageOnComplete() {
  return { count: 1 };
}

export const protocols = {
  openai_music: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      const prompt = buildPrompt(req);
      if (!prompt) throw new Error("prompt is required");
      if (req.instrumental !== undefined && typeof req.instrumental !== "boolean") {
        throw new Error("instrumental must be a boolean");
      }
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
        output.data = extractAudioURLs(task.data).map(function (_, index) {
          return {
            index: index,
            audio_url: "/v1/music/" + encodeURIComponent(task.task_id) + "/content?index=" + index,
          };
        });
      }
      if (task.status === "FAILURE") {
        output.error = { code: "music_generation_failed", message: task.fail_reason || "music generation failed" };
      }
      return output;
    },
  },
};

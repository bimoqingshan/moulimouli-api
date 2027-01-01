const TRELLIS_MODELS = ["trellis"];
const TRIPO_MODELS = ["tripo3d-p1", "tripo3d-p2", "tripo3d-v3.1"];
const ALL_3D_MODELS = [].concat(TRELLIS_MODELS, TRIPO_MODELS);

const TRIPO_DEFAULT_POINTS = {
  "tripo3d-p1": 70,
  "tripo3d-p2": 130,
  "tripo3d-v3.1": 70,
};

const COUNT_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "model", zh: "个" },
    description: { en: "3D generation unit price", zh: "3D生成单价" },
  },
};

const POINTS_USAGE_SCHEMA = {
  points: {
    type: "number",
    unit: "credit",
    description: { en: "3D generation point unit price", zh: "3D生成积分单价" },
  },
};

const PASSTHROUGH_FIELDS = [
  "auto_size",
  "compress",
  "delight",
  "enable_image_autofix",
  "export_orientation",
  "export_uv",
  "face_limit",
  "generate_parts",
  "geometry_quality",
  "image_seed",
  "inputs",
  "mesh_simplify",
  "mode",
  "model_seed",
  "negative_prompt",
  "orientation",
  "pbr",
  "quad",
  "seed",
  "slat_guidance_strength",
  "slat_sampling_steps",
  "ss_guidance_strength",
  "ss_sampling_steps",
  "texture",
  "texture_alignment",
  "texture_quality",
  "texture_seed",
  "texture_size",
  "texture_version",
];

export const meta = {
  apiVersion: 1,
  key: "cangyuan-3d",
  name: "Cangyuan 3D",
  icon: "text:C3",
  description: {
    en: "Cangyuan 3D model generation via unified 3D API",
    zh: "沧元 3D 模型生成统一协议适配",
  },
  version: "1.0.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: ALL_3D_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_3d"],
  usageSchema: COUNT_USAGE_SCHEMA,
  usageProfiles: [
    { models: TRELLIS_MODELS, schema: COUNT_USAGE_SCHEMA },
    { models: TRIPO_MODELS, schema: POINTS_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function isTrellis(model) {
  return TRELLIS_MODELS.indexOf(trimmed(model)) >= 0;
}

function resolveImageURL(req) {
  if (trimmed(req.image_url)) return trimmed(req.image_url);
  if (typeof req.image === "string" && trimmed(req.image)) return trimmed(req.image);
  if (req.image && typeof req.image === "object" && trimmed(req.image.url)) return trimmed(req.image.url);
  if (Array.isArray(req.images) && req.images.length > 0) {
    const first = req.images[0];
    if (typeof first === "string" && trimmed(first)) return trimmed(first);
    if (first && typeof first === "object" && trimmed(first.url)) return trimmed(first.url);
  }
  return "";
}

function inferMimeType(url, format) {
  const fmt = trimmed(format).toLowerCase();
  const lower = trimmed(url).toLowerCase().split("?")[0];
  if (fmt === "glb" || lower.endsWith(".glb")) return "model/gltf-binary";
  if (fmt === "gltf" || lower.endsWith(".gltf")) return "model/gltf+json";
  if (fmt === "obj" || lower.endsWith(".obj")) return "model/obj";
  if (fmt === "usdz" || lower.endsWith(".usdz")) return "model/vnd.usdz+zip";
  if (fmt === "stl" || lower.endsWith(".stl")) return "model/stl";
  if (fmt === "png" || lower.endsWith(".png")) return "image/png";
  if (fmt === "jpg" || fmt === "jpeg" || lower.endsWith(".jpg") || lower.endsWith(".jpeg")) return "image/jpeg";
  if (fmt === "webp" || lower.endsWith(".webp")) return "image/webp";
  return "application/octet-stream";
}

function extractEntries(data) {
  if (!data || typeof data !== "object") return [];
  const items = Array.isArray(data.data) ? data.data : [];
  const entries = [];
  for (const item of items) {
    if (!item || typeof item !== "object") continue;
    const url = trimmed(item.url);
    if (!url) continue;
    const entry = { url: url };
    if (trimmed(item.format)) entry.format = trimmed(item.format);
    if (trimmed(item.kind)) entry.kind = trimmed(item.kind);
    if (trimmed(item.preview_url)) entry.preview_url = trimmed(item.preview_url);
    if (item.metadata && typeof item.metadata === "object" && !Array.isArray(item.metadata)) {
      entry.metadata = item.metadata;
    }
    entries.push(entry);
  }
  return entries;
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "3D generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.message)) return trimmed(body.message);
  return "3D generation failed";
}

function buildPayload(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const prompt = trimmed(req.prompt);
  const imageURL = resolveImageURL(req);
  const hasInputs = req.inputs !== undefined && req.inputs !== null && trimmed(typeof req.inputs === "string" ? req.inputs : JSON.stringify(req.inputs)) !== "" && trimmed(typeof req.inputs === "string" ? req.inputs : "") !== "[]";
  if (isTrellis(model)) {
    if (!imageURL) throw new Error("image_url is required for trellis");
  } else if (!prompt && !imageURL && !hasInputs) {
    throw new Error("prompt, image_url, or inputs is required");
  }
  const body = { model: model };
  if (prompt) body.prompt = prompt;
  if (imageURL) body.image_url = imageURL;
  for (const key of PASSTHROUGH_FIELDS) {
    if (req[key] !== undefined && req[key] !== null) {
      body[key] = req[key];
    }
  }
  return body;
}

export function buildSubmitRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/3d/generations",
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
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const model = trimmed(ctx.upstreamModel || ctx.model);
  if (isTrellis(model)) return { count: 1 };
  return { points: TRIPO_DEFAULT_POINTS[model] || 70 };
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/3d/generations/" + encodeURIComponent(ctx.taskId),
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
    const entries = extractEntries(payload);
    if (entries.length === 0) {
      return { status: "FAILURE", progress: "100%", reason: "3D generation completed without artifact URL" };
    }
    return { status: "SUCCESS", progress: "100%", url: entries[0].url };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const model = trimmed(task && (task.upstreamModel || task.model));
  if (isTrellis(model)) return { count: 1 };
  const payload = body && typeof body === "object" ? body : {};
  const usage = payload.usage && typeof payload.usage === "object" ? payload.usage : {};
  const candidates = [usage.points, usage.pts, usage.credits, payload.points, usage.total_tokens];
  for (const raw of candidates) {
    if (raw === undefined || raw === null || raw === "") continue;
    const val = Number(raw);
    if (Number.isFinite(val) && val > 0 && val <= 100000) {
      return { points: Math.ceil(val) };
    }
  }
  return {};
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  return extractEntries(task.data).map(function (entry, index) {
    return {
      key: "file-" + index,
      type: "file",
      mimeType: inferMimeType(entry.url, entry.format),
    };
  });
}

export function buildContentRequest(ctx) {
  const entries = extractEntries(ctx.data);
  const match = /^file-(\d+)$/.exec(String(ctx.artifactKey || ""));
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  if (!Number.isInteger(index) || index < 0 || index >= entries.length) throw new Error("artifact_not_found");
  return {
    url: entries[index].url,
    method: ctx.clientRequest.method,
    credentialless: true,
  };
}

export const protocols = {
  openai_3d: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      buildPayload({ model: ctx.model, upstreamModel: ctx.upstreamModel, requestBody: req });
      return {
        kind: "submit",
        model: ctx.model,
        action: "generate_3d",
        requestBody: Object.assign({}, req, { model: ctx.model }),
      };
    },
    render: function (ctx, task) {
      const output = {};
      if (task.status === "SUCCESS") {
        output.data = extractEntries(task.data).map(function (entry, index) {
          const item = {
            index: index,
            url: "/v1/3d/" + encodeURIComponent(task.task_id) + "/content?index=" + index,
          };
          if (entry.format) item.format = entry.format;
          if (entry.kind) item.kind = entry.kind;
          if (entry.preview_url) item.preview_url = entry.preview_url;
          if (entry.metadata) item.metadata = entry.metadata;
          return item;
        });
        if (task.data && typeof task.data === "object" && task.data.usage) {
          output.usage = task.data.usage;
        }
      }
      if (task.status === "FAILURE") {
        output.error = { code: "3d_generation_failed", message: task.fail_reason || "3D generation failed" };
      }
      return output;
    },
  },
};

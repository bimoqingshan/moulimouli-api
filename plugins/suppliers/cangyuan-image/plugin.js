export const meta = {
  apiVersion: 1,
  key: "cangyuan-image",
  name: "Cangyuan Image",
  icon: "text:CI",
  description: {
    en: "Cangyuan image generation via unified OpenAI Images API",
    zh: "沧元图片生成统一协议适配",
  },
  version: "1.0.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: [
    "gpt-image-2",
    "gpt-image-2-1k",
    "gpt-image-2.5-flare-1k",
    "gpt-image-2.5-sunburst-1k",
    "gpt-image-2.6-flare-1k",
    "gpt-image-2.6-sunburst-1k",
    "nano-banana2-1k",
    "nano-banana-pro-1k",
    "gemini-nano-banana-2.1",
  ],
  fetchMode: "per_task",
  protocols: ["openai_image"],
  usageSchema: {
    image_count: {
      type: "number",
      unit: "count",
      unitLabel: { en: "image", zh: "张" },
      description: { en: "Image generation unit price", zh: "图片生成单价" },
    },
    resolution: {
      enum: ["1k", "2k", "4k"],
      description: { en: "Output image resolution", zh: "输出图片分辨率" },
    },
  },
};

function trimmed(value) {
  return String(value || "").trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function collectImages(req) {
  const urls = [];
  const push = function (entry) {
    if (typeof entry === "string" && trimmed(entry)) {
      urls.push(trimmed(entry));
    } else if (entry && typeof entry === "object" && trimmed(entry.url)) {
      urls.push(trimmed(entry.url));
    }
  };
  if (req.image !== undefined) {
    if (Array.isArray(req.image)) req.image.forEach(push);
    else push(req.image);
  }
  if (Array.isArray(req.images)) req.images.forEach(push);
  return urls;
}

function normalizeResolution(req) {
  const raw = trimmed(req.resolution || req.tier).toLowerCase();
  if (raw === "4k" || raw === "2160p") return "4k";
  if (raw === "2k" || raw === "1440p") return "2k";
  if (raw === "1k" || raw === "1080p") return "1k";
  const size = trimmed(req.size).toLowerCase();
  if (size === "4k" || size === "4096x4096") return "4k";
  if (size === "2k" || size === "2048x2048") return "2k";
  return "1k";
}

function normalizeSizeRatio(req) {
  if (req.layer_decomposition === true && trimmed(req.size).toLowerCase() === "auto") return "auto";
  const ratio = trimmed(req.aspect_ratio || req.ratio);
  if (ratio) return ratio;
  const size = trimmed(req.size);
  if (!size) return "1:1";
  const lower = size.toLowerCase();
  if (lower === "1k" || lower === "2k" || lower === "4k") return "1:1";
  return size;
}

function validateLayerOptions(req) {
  if (req.layer_decomposition !== undefined && typeof req.layer_decomposition !== "boolean") {
    throw new Error("layer_decomposition must be a boolean");
  }
  const opts = req.layer_decomposition_options;
  if (opts !== undefined && opts !== null) {
    if (typeof opts !== "object" || Array.isArray(opts)) {
      throw new Error("layer_decomposition_options must be an object");
    }
    if (opts.max_images !== undefined) {
      if (!Number.isInteger(opts.max_images) || opts.max_images < 2 || opts.max_images > 128) {
        throw new Error("layer_decomposition_options.max_images must be an integer between 2 and 128");
      }
    }
    if (opts.text_recognition !== undefined && typeof opts.text_recognition !== "boolean") {
      throw new Error("layer_decomposition_options.text_recognition must be a boolean");
    }
  }
}

function countImagePayloads(data) {
  const items = Array.isArray(data && data.data) ? data.data : data && data.data && typeof data.data === "object" ? [data.data] : [];
  let urlCount = 0;
  let b64Count = 0;
  for (const item of items) {
    if (!item || typeof item !== "object") continue;
    if (trimmed(item.url)) urlCount++;
    if (trimmed(item.b64_json)) b64Count++;
  }
  return Math.max(urlCount, b64Count);
}

function extractEntries(data) {
  const items = Array.isArray(data && data.data) ? data.data : data && data.data && typeof data.data === "object" ? [data.data] : [];
  const result = [];
  for (const item of items) {
    if (!item || typeof item !== "object") continue;
    const entry = {};
    if (trimmed(item.url)) entry.url = trimmed(item.url);
    if (trimmed(item.b64_json)) entry.b64_json = trimmed(item.b64_json);
    if (trimmed(item.revised_prompt)) entry.revised_prompt = trimmed(item.revised_prompt);
    for (const key of ["size", "z_index", "name", "description", "bounding_box", "text_recognition"]) {
      if (item[key] !== undefined) entry[key] = item[key];
    }
    if (entry.url || entry.b64_json) result.push(entry);
  }
  return result;
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "image generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.message)) return trimmed(body.message);
  return "image generation failed";
}

function decodeBody(ctx) {
  if (!ctx.body || (ctx.body.kind !== "json" && ctx.body.kind !== "multipart")) {
    throw new Error("JSON or multipart body required");
  }
  if (ctx.body.kind === "json") {
    const req = ctx.body.value;
    if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
    if (req.stream === true) throw new Error("streaming is not supported");
    validateLayerOptions(req);
    const layered = req.layer_decomposition === true;
    const images = collectImages(req);
    if (layered) {
      if (images.length === 0) throw new Error("layer decomposition requires an input image");
    } else if (!trimmed(req.prompt)) {
      throw new Error("prompt is required");
    }
    if (req.n !== undefined && Number(req.n) !== 1) throw new Error("n must be 1");
    const edit = ctx.operation === "edit" || images.length > 0;
    if (edit && images.length === 0) throw new Error("image is required for edits");
    return {
      kind: "submit",
      model: ctx.model,
      action: edit ? "edit_image" : "generate_image",
      requestBody: Object.assign({}, req, { model: ctx.model, images: images }),
    };
  }
  const fields = ctx.body.fields || {};
  const first = function (name) {
    const values = fields[name];
    return Array.isArray(values) && values.length > 0 ? values[0] : undefined;
  };
  const req = {};
  for (const key of Object.keys(fields)) {
    req[key] = first(key);
  }
  if (req.layer_decomposition !== undefined) {
    if (req.layer_decomposition !== "true" && req.layer_decomposition !== "false") {
      throw new Error("layer_decomposition must be true or false");
    }
    req.layer_decomposition = req.layer_decomposition === "true";
  }
  if (req.layer_decomposition_options !== undefined) {
    try {
      req.layer_decomposition_options = JSON.parse(req.layer_decomposition_options);
    } catch (e) {
      throw new Error("layer_decomposition_options must be a JSON string");
    }
  }
  validateLayerOptions(req);
  const layered = req.layer_decomposition === true;
  if (!layered && !trimmed(req.prompt)) throw new Error("prompt is required");
  if (req.n !== undefined && Number(req.n) !== 1) throw new Error("n must be 1");
  const images = collectImages(req);
  if (images.length === 0) throw new Error(layered ? "layer decomposition requires an input image" : "image URL is required for Cangyuan image edits");
  return {
    kind: "submit",
    model: ctx.model,
    action: "edit_image",
    requestBody: Object.assign({}, req, { model: ctx.model, images: images }),
  };
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const images = collectImages(req);
  const layered = req.layer_decomposition === true;
  const edit = ctx.action === "edit_image" || images.length > 0;
  const body = {
    model: ctx.upstreamModel || ctx.model,
    n: 1,
    size: normalizeSizeRatio(req),
    tier: normalizeResolution(req),
  };
  const prompt = trimmed(req.prompt);
  if (prompt) body.prompt = prompt;
  else if (!layered) body.prompt = "";
  body["async"] = true;
  if (trimmed(req.quality)) body.quality = trimmed(req.quality);
  if (images.length > 0) body.images = images;
  if (req.layer_decomposition !== undefined) body.layer_decomposition = req.layer_decomposition;
  if (req.layer_decomposition_options && typeof req.layer_decomposition_options === "object" && !Array.isArray(req.layer_decomposition_options)) {
    body.layer_decomposition_options = req.layer_decomposition_options;
  }
  return {
    url: baseURL(ctx) + (edit ? "/v1/images/edits" : "/v1/images/generations"),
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
  const edit = ctx.action === "edit_image" || collectImages(ctx.requestBody || {}).length > 0;
  const immediateCount = countImagePayloads(body);
  const taskId = trimmed(body.id || body.task_id);
  if (immediateCount > 0) {
    return {
      taskId: taskId || ctx.publicTaskId,
      taskData: body,
      state: { edit: edit },
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  if (!taskId) throw new Error(errorMessage(body));
  return { taskId: taskId, taskData: body, state: { edit: edit } };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  let imageCount = 1;
  if (req.layer_decomposition === true) {
    const opts = req.layer_decomposition_options && typeof req.layer_decomposition_options === "object" ? req.layer_decomposition_options : {};
    const maxImages = Number.isInteger(opts.max_images) && opts.max_images >= 2 ? opts.max_images : 17;
    imageCount = Math.min(maxImages, 128);
  }
  return { image_count: imageCount, resolution: normalizeResolution(req) };
}

export function buildQueryRequest(ctx) {
  const state = ctx.state && typeof ctx.state === "object" ? ctx.state : {};
  const prefix = state.edit ? "/v1/images/edits/" : "/v1/images/generations/";
  return {
    url: baseURL(ctx) + prefix + encodeURIComponent(ctx.taskId),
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
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    return { status: "IN_PROGRESS", progress: "50%" };
  }
  if (status === "completed" || status === "succeeded" || status === "success") {
    if (countImagePayloads(payload) === 0) {
      return { status: "FAILURE", progress: "100%", reason: "image generation completed without image payload" };
    }
    return { status: "SUCCESS", progress: "100%" };
  }
  if (status === "failed" || status === "error" || status === "cancelled" || status === "canceled") {
    return { status: "FAILURE", progress: "100%", reason: errorMessage(payload) };
  }
  return { status: "UNKNOWN", reason: "unrecognized status: " + status };
}

export function extractUsageOnComplete(task, taskResult, body) {
  const count = countImagePayloads(body);
  if (count > 0) return { image_count: Math.min(count, 128) };
  return {};
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const artifacts = [];
  let index = 0;
  for (const item of extractEntries(task.data)) {
    if (trimmed(item.url)) {
      artifacts.push({ key: "image-" + index, type: "image" });
    }
    index++;
  }
  return artifacts;
}

export function buildContentRequest(ctx) {
  const match = /^image-(\d+)$/.exec(String(ctx.artifactKey || ""));
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  const entries = extractEntries(ctx.data);
  if (!Number.isInteger(index) || index < 0 || index >= entries.length) throw new Error("artifact_not_found");
  const url = trimmed(entries[index].url);
  if (!url) throw new Error("artifact_not_found");
  return {
    url: url,
    method: ctx.clientRequest.method,
    credentialless: true,
  };
}

export const protocols = {
  openai_image: {
    decodeRequest: decodeBody,
    render: function (ctx, task) {
      const output = {
        created: Number(task.created_at || 0) || Math.floor(Date.now() / 1000),
        data: extractEntries(task.data),
      };
      if (task.data && typeof task.data === "object" && task.data.usage) {
        output.usage = task.data.usage;
      }
      return output;
    },
  },
};

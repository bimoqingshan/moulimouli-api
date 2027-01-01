const STANDARD_IMAGE_MODELS = [
  "z-image-turbo",
  "doubao-seedream-5-0-pro",
  "doubao-seedream-5-5",
  "flux-1-dev",
  "flux-2-pro",
  "flux-3-image",
  "flux-3-klein",
  "gemini-3-pro-image",
  "gemini-3.1-flash-image",
  "gemini-nano-banana-2.1",
  "gemini-nano-banana-3",
  "gpt-image-2",
  "gpt-image-2-1k",
  "gpt-image-2.5-flare",
  "gpt-image-2.5-flare-1k",
  "gpt-image-2.5-sunburst",
  "gpt-image-2.5-sunburst-1k",
  "gpt-image-2.6-flare",
  "gpt-image-2.6-flare-1k",
  "gpt-image-2.6-sunburst",
  "gpt-image-2.6-sunburst-1k",
  "grok-imagine",
  "grok-imagine-2.0",
  "grok-imagine-image",
  "grok-imagine-image-2.0",
  "mai-image-2.6",
  "mai-image-2.6-flash",
  "minimax-h3-image",
  "muse-image-2.0",
  "nano-banana-pro-1k",
  "nano-banana2-1k",
];

const MIDJOURNEY_MODELS = ["midjourney", "midjourney-niji8"];

const TOPAZ_IMAGE_MODELS = [
  "topaz-denoise",
  "topaz-sharpen",
  "topaz-upscale-generative",
  "topaz-upscale-precision",
];

const ALL_IMAGE_MODELS = [].concat(STANDARD_IMAGE_MODELS, MIDJOURNEY_MODELS, TOPAZ_IMAGE_MODELS);

const STANDARD_USAGE_SCHEMA = {
  image_count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  },
  resolution: {
    enum: ["768sq", "1k", "1.5k", "2k", "4k", "8k"],
    description: { en: "Output image resolution", zh: "输出图片分辨率" },
  },
  quality: {
    enum: ["low", "medium", "high"],
    description: { en: "Output image quality", zh: "输出图片质量" },
  },
};

const MIDJOURNEY_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  },
  speed: {
    enum: ["relax", "fast"],
    description: { en: "Generation speed mode", zh: "生成速度档位" },
  },
  resolution: {
    enum: ["768sq", "1k", "1.5k", "2k", "4k", "8k"],
    description: { en: "Output image resolution", zh: "输出图片分辨率" },
  },
};

const TOPAZ_USAGE_SCHEMA = {
  points: {
    type: "number",
    unit: "credit",
    description: { en: "Image processing point unit price", zh: "图像处理点数单价" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "cangyuan-image",
  name: "Cangyuan Image",
  icon: "text:CI",
  description: {
    en: "Cangyuan image generation via unified OpenAI Images API",
    zh: "沧元图片生成统一协议适配",
  },
  version: "1.2.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://direct-api.cangyuansuanli.cn",
  models: ALL_IMAGE_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_image"],
  usageSchema: STANDARD_USAGE_SCHEMA,
  usageProfiles: [
    { models: STANDARD_IMAGE_MODELS, schema: STANDARD_USAGE_SCHEMA },
    { models: MIDJOURNEY_MODELS, schema: MIDJOURNEY_USAGE_SCHEMA },
    { models: TOPAZ_IMAGE_MODELS, schema: TOPAZ_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function isTopaz(model) {
  return TOPAZ_IMAGE_MODELS.indexOf(trimmed(model)) >= 0;
}

function isMidjourney(model) {
  return MIDJOURNEY_MODELS.indexOf(trimmed(model)) >= 0;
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
  if (trimmed(req.image_url)) push(req.image_url);
  if (req.image !== undefined) {
    if (Array.isArray(req.image)) req.image.forEach(push);
    else push(req.image);
  }
  if (Array.isArray(req.images)) req.images.forEach(push);
  return urls;
}

function normalizeImageN(req) {
  if (req.n === undefined || req.n === null || req.n === "") return 1;
  const n = Number(req.n);
  if (!Number.isInteger(n) || n < 1 || n > 128) {
    throw new Error("n must be an integer between 1 and 128");
  }
  return n;
}

function normalizeResolution(req) {
  let raw = trimmed(req && (req.resolution || req.tier)).toLowerCase();
  if (!raw) {
    const qual = trimmed(req && req.quality).toLowerCase();
    if (qual === "1k" || qual === "2k" || qual === "4k" || qual === "8k" || qual === "1.5k" || qual === "768sq") {
      raw = qual;
    }
  }
  if (raw === "8k" || raw === "4320p") return "8k";
  if (raw === "4k" || raw === "2160p" || raw === "3k") return "4k";
  if (raw === "2k" || raw === "1440p" || raw === "hd") return "2k";
  if (raw === "1.5k") return "1.5k";
  if (raw === "768sq" || raw === "768") return "768sq";
  if (raw === "1k" || raw === "1080p") return "1k";
  const size = trimmed(req && req.size).toLowerCase();
  if (size === "8k" || size === "8192x8192") return "8k";
  if (size === "4k" || size === "4096x4096") return "4k";
  if (size === "2k" || size === "2048x2048") return "2k";
  if (size === "1.5k") return "1.5k";
  if (size === "768sq" || size === "768x768") return "768sq";
  return "1k";
}

function normalizeQuality(req) {
  const raw = trimmed(req.quality).toLowerCase();
  if (raw === "low") return "low";
  if (raw === "high" || raw === "xhigh" || raw === "max") return "high";
  return "medium";
}

function normalizeSpeed(req) {
  const raw = trimmed(req.speed).toLowerCase();
  const prompt = trimmed(req.prompt).toLowerCase();
  if (raw === "fast" || raw === "turbo" || prompt.indexOf("--fast") >= 0 || prompt.indexOf("--turbo") >= 0) {
    return "fast";
  }
  return "relax";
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
    for (const key of ["size", "z_index", "name", "description", "bounding_box", "text_recognition", "metadata"]) {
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
  const model = trimmed(ctx.upstreamModel || ctx.model);
  if (!ctx.body || (ctx.body.kind !== "json" && ctx.body.kind !== "multipart")) {
    throw new Error("JSON or multipart body required");
  }
  let req;
  if (ctx.body.kind === "json") {
    req = ctx.body.value;
    if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
    if (req.stream === true) throw new Error("streaming is not supported");
  } else {
    const fields = ctx.body.fields || {};
    req = {};
    for (const key of Object.keys(fields)) {
      const values = fields[key];
      req[key] = Array.isArray(values) && values.length > 0 ? values[0] : undefined;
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
    if (req.n !== undefined && req.n !== "") req.n = Number(req.n);
    if (req.source_megapixels !== undefined && req.source_megapixels !== "") req.source_megapixels = Number(req.source_megapixels);
    if (req.output_megapixels !== undefined && req.output_megapixels !== "") req.output_megapixels = Number(req.output_megapixels);
  }
  validateLayerOptions(req);
  normalizeImageN(req);
  const images = collectImages(req);
  if (isTopaz(model)) {
    if (images.length === 0) throw new Error("image_url is required for topaz image processing");
    return {
      kind: "submit",
      model: ctx.model,
      action: "generate_image",
      requestBody: Object.assign({}, req, { model: ctx.model, image_url: images[0], images: images }),
    };
  }
  const layered = req.layer_decomposition === true;
  if (layered) {
    if (images.length === 0) throw new Error("layer decomposition requires an input image");
  } else if (!trimmed(req.prompt)) {
    throw new Error("prompt is required");
  }
  const edit = ctx.operation === "edit" || images.length > 0;
  if (edit && images.length === 0) throw new Error("image is required for edits");
  return {
    kind: "submit",
    model: ctx.model,
    action: edit ? "edit_image" : "generate_image",
    requestBody: Object.assign({}, req, { model: ctx.model, images: images }),
  };
}

const UPSTREAM_MODEL_MAP = {
  "z-image-turbo": "Z-Image-Turbo",
};

function upstreamModelName(model) {
  const m = trimmed(model);
  return UPSTREAM_MODEL_MAP[m] || m;
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const model = upstreamModelName(ctx.upstreamModel || ctx.model);
  const images = collectImages(req);
  if (isTopaz(model)) {
    if (images.length === 0) throw new Error("image_url is required for topaz image processing");
    const body = {
      model: model,
      image_url: images[0],
    };
    body["async"] = true;
    const srcMP = Number(req.source_megapixels);
    body.source_megapixels = Number.isFinite(srcMP) && srcMP > 0 ? srcMP : 1;
    if (model === "topaz-upscale-generative" || model === "topaz-upscale-precision") {
      const outMP = Number(req.output_megapixels);
      body.output_megapixels = Number.isFinite(outMP) && outMP > 0 ? outMP : body.source_megapixels * 4;
    }
    for (const key of ["output_format", "face_enhancement", "topaz_model", "upscale_factor"]) {
      if (req[key] !== undefined && req[key] !== null) body[key] = req[key];
    }
    return {
      url: baseURL(ctx) + "/v1/images/generations",
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Accept: "application/json",
        Authorization: "Bearer " + ctx.apiKey,
      },
      body: body,
    };
  }

  const layered = req.layer_decomposition === true;
  const edit = ctx.action === "edit_image" || images.length > 0;
  const n = normalizeImageN(req);
  const body = {
    model: model,
    n: n,
    size: normalizeSizeRatio(req),
  };
  body["async"] = true;
  if (!isMidjourney(model)) {
    const res = normalizeResolution(req);
    body.tier = res;
    body.resolution = res;
    if ((model === "gemini-nano-banana-2.1" || model === "gemini-nano-banana-3") && !trimmed(req.quality) && (res === "2k" || res === "4k" || res === "8k")) {
      body.quality = res;
    }
  } else {
    if (trimmed(req.resolution)) body.resolution = trimmed(req.resolution);
    if (trimmed(req.speed)) body.speed = trimmed(req.speed);
  }
  const prompt = trimmed(req.prompt);
  if (prompt) body.prompt = prompt;
  else if (!layered) body.prompt = "";
  if (trimmed(req.quality)) body.quality = trimmed(req.quality);
  if (images.length > 0) body.images = images;
  for (const key of [
    "background",
    "output_format",
    "output_compression",
    "moderation",
    "mask",
    "negative_prompt",
    "seed",
    "style",
    "version",
    "niji_version",
    "chaos",
    "cref",
    "cw",
    "hd",
    "iw",
    "no",
    "oref",
    "ow",
    "raw",
    "sref",
    "stop",
    "stylize",
    "sw",
    "tile",
    "weird",
    "variant",
    "layer_decomposition",
    "layer_decomposition_options",
    "optimize_prompt_options",
    "watermark",
  ]) {
    if (req[key] !== undefined && req[key] !== null) body[key] = req[key];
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
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const edit = !isTopaz(model) && (ctx.action === "edit_image" || collectImages(ctx.requestBody || {}).length > 0);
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
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const req = ctx.requestBody || {};
  if (isTopaz(model)) {
    const outMP = Number(req.output_megapixels);
    const srcMP = Number(req.source_megapixels);
    const mp = Number.isFinite(outMP) && outMP > 0 ? outMP : Number.isFinite(srcMP) && srcMP > 0 ? srcMP : 1;
    // Milli-credits: 1.12 CNY / 10.5 CNY per credit ≈ 0.10667 credits -> 107 milli-credits.
    return { points: Math.max(107, Math.min(100000, Math.ceil(mp * 107))) };
  }
  if (isMidjourney(model)) {
    return {
      count: 1,
      speed: normalizeSpeed(req),
      resolution: normalizeResolution(req),
    };
  }
  let imageCount = normalizeImageN(req);
  if (req.layer_decomposition === true) {
    const opts = req.layer_decomposition_options && typeof req.layer_decomposition_options === "object" ? req.layer_decomposition_options : {};
    const maxImages = Number.isInteger(opts.max_images) && opts.max_images >= 2 ? opts.max_images : 17;
    imageCount = Math.min(maxImages, 128);
  }
  return {
    image_count: imageCount,
    resolution: normalizeResolution(req),
    quality: normalizeQuality(req),
  };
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
  const model = trimmed(task && (task.upstreamModel || task.model));
  if (isTopaz(model)) {
    const payload = body && typeof body === "object" ? body : {};
    const metaObj = payload.metadata && typeof payload.metadata === "object" ? payload.metadata : {};
    const usage = payload.usage && typeof payload.usage === "object" ? payload.usage : {};
    const pts = Number(usage.points ?? usage.pts ?? usage.credits);
    if (Number.isFinite(pts) && pts > 0 && pts <= 100) {
      return { points: Math.max(1, Math.min(100000, Math.ceil(pts * 1000))) };
    }
    const mp = Number(metaObj.output_megapixels ?? metaObj.source_megapixels);
    if (Number.isFinite(mp) && mp > 0 && mp <= 10000) {
      return { points: Math.max(107, Math.min(100000, Math.ceil(mp * 107))) };
    }
    return {};
  }
  if (isMidjourney(model)) return {};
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

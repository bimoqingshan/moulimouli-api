const GPT_IMAGE_MODELS = [
  "gpt-image-2.6-sunburst",
  "gpt-image-2.6-flare",
  "image2.6-flare vol",
  "image2.6-sunburst vol",
  "image2.5-flare vol",
  "image2.5-sunburst vol",
  "gpt-image-2.5",
  "gpt-image-2.5-sunburst",
];

const SEEDREAM_MODELS = [
  "seedream-5.5",
  "doubao-seedream-5-5",
  "doubao-seedream-5-0-pro",
  "seedream-5.0-pro",
];

const BANANA_SYNC_MODELS = [
  "banana-2.1",
  "banana-pro",
  "banana2",
  "nano-banana-pro",
  "nano-banana-2.1",
  "nano-banana-2",
];

const BANANA3_MODELS = [
  "nano-banana-3",
  "banana-3",
];

const BANANA_ASYNC_MODELS = [
  "banana-2.1 async",
  "banana-2 async",
];

const ART_MJ_MODELS = [
  "midjourney-v8.2",
  "muse-image",
  "midjourney-niji-8",
  "muse-image-2.0",
];

const ALL_IMAGE_MODELS = [].concat(
  GPT_IMAGE_MODELS,
  SEEDREAM_MODELS,
  BANANA_SYNC_MODELS,
  BANANA3_MODELS,
  BANANA_ASYNC_MODELS,
  ART_MJ_MODELS,
);

const DEFAULT_USAGE_SCHEMA = {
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
};

const GPT_IMAGE_USAGE_SCHEMA = {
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
  quality: {
    enum: ["low", "medium", "high", "xhigh", "max"],
    description: { en: "Output image quality", zh: "输出图片质量" },
  },
};

const BANANA3_USAGE_SCHEMA = {
  image_count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  },
  resolution: {
    enum: ["1k", "2k", "4k", "8k"],
    description: { en: "Output image resolution", zh: "输出图片分辨率" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "tack2ai-image",
  name: "Tack2AI Image",
  icon: "text:T2",
  description: {
    en: "Tack2AI image generation via unified Images API",
    zh: "源点图片生成统一协议适配",
  },
  version: "1.1.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://ai.tack2ai.cn",
  models: ALL_IMAGE_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_image"],
  usageSchema: DEFAULT_USAGE_SCHEMA,
  usageProfiles: [
    { models: GPT_IMAGE_MODELS, schema: GPT_IMAGE_USAGE_SCHEMA },
    { models: BANANA3_MODELS, schema: BANANA3_USAGE_SCHEMA },
  ],
};

function trimmed(value) {
  return String(value === undefined || value === null ? "" : value).trim();
}

function baseURL(ctx) {
  return trimmed(ctx.baseUrl).replace(/\/+$/, "");
}

function hasModel(list, model) {
  return list.indexOf(trimmed(model)) >= 0;
}

function isWxHSize(value) {
  return /^\d{2,5}x\d{2,5}$/i.test(trimmed(value));
}

const GPT_IMAGE_SIZE_MAP = {
  "1k": {
    "1:1": "1024x1024",
    "16:9": "1536x864",
    "9:16": "864x1536",
    "4:3": "1024x768",
    "3:4": "768x1024",
    "3:2": "1536x1024",
    "2:3": "1024x1536",
    "5:4": "1280x1024",
    "4:5": "1024x1280",
    "21:9": "1568x672",
    "9:21": "672x1568",
    "2:1": "1536x768",
    "1:2": "768x1536",
    "3:1": "1536x512",
    "1:3": "512x1536",
  },
  "2k": {
    "1:1": "2048x2048",
    "16:9": "2048x1152",
    "9:16": "1152x2048",
    "4:3": "2048x1536",
    "3:4": "1536x2048",
    "3:2": "2304x1536",
    "2:3": "1536x2304",
    "5:4": "2240x1792",
    "4:5": "1792x2240",
    "21:9": "3136x1344",
    "9:21": "1344x3136",
    "2:1": "2560x1280",
    "1:2": "1280x2560",
    "3:1": "3072x1024",
    "1:3": "1024x3072",
  },
  "4k": {
    "1:1": "2880x2880",
    "16:9": "3840x2160",
    "9:16": "2160x3840",
    "4:3": "3264x2448",
    "3:4": "2448x3264",
    "3:2": "3456x2304",
    "2:3": "2304x3456",
    "5:4": "3200x2560",
    "4:5": "2560x3200",
    "21:9": "3808x1632",
    "9:21": "1632x3808",
    "2:1": "3840x1920",
    "1:2": "1920x3840",
    "3:1": "3840x1280",
    "1:3": "1280x3840",
  },
};

const NIJI_RATIOS = ["16:9", "1:1", "3:4", "4:3", "9:16"];

function collectImages(req) {
  const urls = [];
  const push = function (entry) {
    if (typeof entry === "string" && trimmed(entry)) {
      urls.push(trimmed(entry));
    } else if (entry && typeof entry === "object") {
      if (trimmed(entry.__fileRef)) {
        const ref = { __fileRef: trimmed(entry.__fileRef), encoding: trimmed(entry.encoding) || "dataUrl" };
        if (trimmed(entry.mimeType)) ref.mimeType = trimmed(entry.mimeType);
        urls.push(ref);
      } else if (trimmed(entry.url)) {
        urls.push(trimmed(entry.url));
      }
    }
  };
  if (req.image !== undefined) {
    if (Array.isArray(req.image)) req.image.forEach(push);
    else push(req.image);
  }
  if (Array.isArray(req.images)) req.images.forEach(push);
  return urls;
}

function parseMultipartImageURLs(fields) {
  const rawList = Array.isArray(fields && fields.image_urls) ? fields.image_urls : [];
  const urls = [];
  for (const raw of rawList) {
    const s = trimmed(raw);
    if (!s) continue;
    if (s.startsWith("[")) {
      try {
        const parsed = JSON.parse(s);
        if (Array.isArray(parsed)) {
          for (const item of parsed) {
            if (typeof item === "string" && trimmed(item)) urls.push(trimmed(item));
            else if (item && typeof item === "object" && trimmed(item.url)) urls.push(trimmed(item.url));
          }
          continue;
        }
      } catch (e) {
        // Ignore malformed JSON and treat as literal string if URL-like
      }
    }
    if (/^https?:\/\//i.test(s)) urls.push(s);
  }
  return urls;
}

function collectMultipartFileRefs(files) {
  if (!Array.isArray(files)) return [];
  const refs = [];
  for (const f of files) {
    if (!f || typeof f !== "object" || !trimmed(f.ref)) continue;
    const field = trimmed(f.field);
    if (field === "image" || field === "image[]" || field.startsWith("image[")) {
      refs.push({
        __fileRef: trimmed(f.ref),
        encoding: "dataUrl",
        mimeType: trimmed(f.mimeType) || "image/png",
      });
    }
  }
  return refs;
}

function normalizeResolution(req, model) {
  // These models submit the literal size even if a competing resolution was set.
  // A wide 3136x1344 canvas is 2K, while 2880x2880 is 4K.
  const size = trimmed(req.size).toLowerCase();
  if (isWxHSize(size) && (hasModel(GPT_IMAGE_MODELS, model) || model === "midjourney-v8.2")) {
    const [width, height] = size.split("x");
    const pixels = Number(width) * Number(height);
    if (pixels >= 1280 * 3840) return "4k";
    return pixels > 1536 * 1024 ? "2k" : "1k";
  }
  const raw = trimmed(req.resolution || req.tier).toLowerCase();
  const isBanana3 = hasModel(BANANA3_MODELS, model);
  if (isBanana3 && (raw === "8k" || raw === "4320p")) return "8k";
  if (raw === "4k" || raw === "2160p") return "4k";
  if (raw === "2k" || raw === "1440p") return "2k";
  if (raw === "1k" || raw === "1080p") return "1k";

  if (isBanana3 && (size === "8k" || size === "8192x8192")) return "8k";
  if (size === "4k" || size === "4096x4096" || size === "3840x2160" || size === "2160x3840") return "4k";
  if (size === "2k" || size === "2048x2048" || size === "2560x1440" || size === "1440x2560") return "2k";
  if (isWxHSize(size)) {
    const parts = size.split("x");
    const maxDim = Math.max(Number(parts[0]), Number(parts[1]));
    if (isBanana3 && maxDim >= 6000) return "8k";
    if (maxDim >= 3000) return "4k";
    if (maxDim >= 1800) return "2k";
  }
  return "1k";
}

function normalizeQuality(req) {
  const raw = trimmed(req.quality).toLowerCase();
  if (raw === "low" || raw === "medium" || raw === "high" || raw === "xhigh" || raw === "max") {
    return raw;
  }
  return "medium";
}

function normalizeWxHSize(req, model) {
  const size = trimmed(req.size);
  if (isWxHSize(size)) return size.toLowerCase();
  const resRaw = normalizeResolution(req, model || "");
  const res = resRaw === "4k" || resRaw === "2k" ? resRaw : "1k";
  let ratio = trimmed(req.aspect_ratio || req.ratio);
  if (!ratio && /^\d+:\d+$/.test(size)) ratio = size;
  if (!ratio || ratio.toLowerCase() === "auto") ratio = "1:1";
  const table = GPT_IMAGE_SIZE_MAP[res] || GPT_IMAGE_SIZE_MAP["1k"];
  return table[ratio] || table["1:1"];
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

function validateN(req) {
  if (req.n === undefined || req.n === null || req.n === "") return 1;
  const num = Number(req.n);
  if (!Number.isInteger(num) || num !== 1) {
    throw new Error("n must be 1");
  }
  return 1;
}

function countImagePayloads(data) {
  const items = Array.isArray(data && data.data)
    ? data.data
    : data && data.data && typeof data.data === "object"
      ? [data.data]
      : [];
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
  const items = Array.isArray(data && data.data)
    ? data.data
    : data && data.data && typeof data.data === "object"
      ? [data.data]
      : [];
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

function extractArtifactList(data) {
  if (!data || typeof data !== "object") return [];
  const raw = Array.isArray(data.artifacts) ? data.artifacts : [];
  const out = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const key = trimmed(item.key);
    const type = trimmed(item.type).toLowerCase();
    if (!key) continue;
    if (!type || type === "image") {
      const artifact = { key: key, type: "image" };
      if (trimmed(item.mime_type)) artifact.mimeType = trimmed(item.mime_type);
      if (trimmed(item.content_url)) artifact.url = trimmed(item.content_url);
      out.push(artifact);
    }
  }
  return out;
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "image generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.fail_reason)) return trimmed(body.fail_reason);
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
    validateN(req);
    const layered = req.layer_decomposition === true || req.layer === true;
    const images = collectImages(req);
    if (layered) {
      if (images.length === 0) throw new Error("layer decomposition requires an input image");
    } else if (!trimmed(req.prompt)) {
      throw new Error("prompt is required");
    }
    const edit = ctx.operation === "edit" || images.length > 0;
    if (edit && images.length === 0) throw new Error("image is required for edits");
  const normalized = Object.assign({}, req, { model: ctx.model, images: images });
  delete normalized.image;
  return {
    kind: "submit",
    model: ctx.model,
    action: edit ? "edit_image" : "generate_image",
    requestBody: normalized,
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
  validateN(req);
  const layered = req.layer_decomposition === true || req.layer === true;
  if (!layered && !trimmed(req.prompt)) throw new Error("prompt is required");
  let images = parseMultipartImageURLs(fields);
  if (images.length === 0) images = collectImages(req);
  if (images.length === 0) images = collectMultipartFileRefs(ctx.body.files);
  if (images.length === 0) {
    throw new Error(layered ? "layer decomposition requires an input image" : "image URL is required for image edits");
  }
  const normalized = Object.assign({}, req, { model: ctx.model, images: images });
  delete normalized.image;
  delete normalized.image_urls;
  return {
    kind: "submit",
    model: ctx.model,
    action: "edit_image",
    requestBody: normalized,
  };
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const images = collectImages(req);
  const layered = req.layer_decomposition === true || req.layer === true;
  const edit = ctx.action === "edit_image" || images.length > 0;
  const body = {
    model: model,
    n: 1,
  };
  const prompt = trimmed(req.prompt);
  if (prompt) body.prompt = prompt;
  else if (!layered) body.prompt = "";

  const aspectRatio = trimmed(req.aspect_ratio || req.ratio);
  const nonAutoRatio = aspectRatio && aspectRatio.toLowerCase() !== "auto" ? aspectRatio : "";
  const res = normalizeResolution(req, model);

  if (hasModel(GPT_IMAGE_MODELS, model)) {
    body.size = normalizeWxHSize(req, model);
    body.quality = normalizeQuality(req);
    body.output_format = "png";
    if (trimmed(req.background)) body.background = trimmed(req.background);
    if (trimmed(req.moderation)) body.moderation = trimmed(req.moderation);
    if (req.output_compression !== undefined && Number.isFinite(Number(req.output_compression))) {
      body.output_compression = Number(req.output_compression);
    }
  } else if (model === "midjourney-v8.2") {
    body.size = normalizeWxHSize(req, model);
    body.response_format = "url";
  } else if (hasModel(SEEDREAM_MODELS, model)) {
    body.size = res === "1k" ? "1K" : "2K";
    if (nonAutoRatio) body.aspect_ratio = nonAutoRatio;
    body.response_format = "url";
  } else if (hasModel(BANANA_SYNC_MODELS, model)) {
    body.size = res === "4k" ? "4K" : res === "2k" ? "2K" : "1K";
    if (nonAutoRatio) body.aspect_ratio = nonAutoRatio;
    body.response_format = "url";
    for (const key of ["thinking_level", "google_search", "google_image_search", "include_thoughts", "response_modalities"]) {
      if (req[key] !== undefined) body[key] = req[key];
    }
  } else if (hasModel(BANANA3_MODELS, model)) {
    body.size = res;
    if (aspectRatio) body.aspect_ratio = aspectRatio;
    if (layered) {
      body.layer = true;
      const opts = req.layer_decomposition_options && typeof req.layer_decomposition_options === "object"
        ? req.layer_decomposition_options
        : {};
      const maxImages = opts.max_images !== undefined ? opts.max_images : req.layer_max_count;
      if (Number.isInteger(maxImages) && maxImages >= 2 && maxImages <= 128) {
        body.layer_max_count = maxImages;
      }
    }
    for (const key of [
      "background",
      "output_format",
      "thinking_level",
      "google_search",
      "google_image_search",
      "image_search",
      "media_resolution",
      "generation_type",
      "document_urls",
      "system_instruction",
    ]) {
      if (req[key] !== undefined) body[key] = req[key];
    }
  } else if (hasModel(BANANA_ASYNC_MODELS, model)) {
    body.size = res === "8k" ? "4k" : res;
    if (nonAutoRatio) body.aspect_ratio = nonAutoRatio;
  } else if (model === "muse-image") {
    if (nonAutoRatio) body.aspect_ratio = nonAutoRatio;
    body.response_format = "url";
  } else if (model === "midjourney-niji-8") {
    if (nonAutoRatio && NIJI_RATIOS.indexOf(nonAutoRatio) >= 0) body.aspect_ratio = nonAutoRatio;
    if (trimmed(req.style)) body.style = trimmed(req.style);
    if (Array.isArray(req.style_reference_images) && req.style_reference_images.length > 0) {
      body.style_reference_images = req.style_reference_images;
    }
  }

  if (images.length > 0) {
    body.image = images;
  }

  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    Authorization: "Bearer " + ctx.apiKey,
    "X-TD-Contract": "td.image.v1",
  };
  if (trimmed(ctx.publicTaskId)) headers["Idempotency-Key"] = trimmed(ctx.publicTaskId);

  return {
    url: baseURL(ctx) + (edit ? "/v1/images/edits" : "/v1/images/generations"),
    method: "POST",
    headers: headers,
    body: body,
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  const immediateCount = countImagePayloads(body);
  const taskId = trimmed(body.id || body.task_id || body.taskId);
  if (immediateCount > 0) {
    return {
      taskId: taskId || ctx.publicTaskId,
      taskData: body,
      immediate: { status: "SUCCESS", progress: "100%" },
    };
  }
  if (!taskId) throw new Error(errorMessage(body));
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  let imageCount = 1;
  if (req.layer_decomposition === true || req.layer === true) {
    const opts = req.layer_decomposition_options && typeof req.layer_decomposition_options === "object"
      ? req.layer_decomposition_options
      : {};
    const rawMax = opts.max_images !== undefined ? opts.max_images : req.layer_max_count;
    const maxImages = Number.isInteger(rawMax) && rawMax >= 2 ? rawMax : 17;
    imageCount = Math.min(maxImages, 128);
  }
  const usage = {
    image_count: imageCount,
    resolution: normalizeResolution(req, model),
  };
  if (hasModel(GPT_IMAGE_MODELS, model)) {
    usage.quality = normalizeQuality(req);
  }
  return usage;
}

export function buildQueryRequest(ctx) {
  return {
    url: baseURL(ctx) + "/v1/tasks/" + encodeURIComponent(ctx.taskId),
    method: "GET",
    headers: {
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
    },
  };
}

export function parseTaskResult(ctx, body) {
  const payload = body && typeof body === "object" ? body : {};
  const status = trimmed(payload.status || payload.state).toLowerCase();
  const deliveryStatus = trimmed(payload.delivery_status).toLowerCase();
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    const prog = payload.progress !== undefined ? String(payload.progress).replace(/%$/, "") + "%" : "50%";
    return { status: "IN_PROGRESS", progress: prog };
  }
  if (status === "succeeded" || status === "completed" || status === "success") {
    if (deliveryStatus && deliveryStatus !== "ready") {
      return { status: "IN_PROGRESS", progress: "99%" };
    }
    if (countImagePayloads(payload) > 0 || deliveryStatus === "ready" || extractArtifactList(payload).length > 0) {
      return { status: "SUCCESS", progress: "100%" };
    }
    return { status: "FAILURE", progress: "100%", reason: "image generation completed without image payload" };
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
  const entries = extractEntries(task.data);
  if (entries.length > 0) {
    const artifacts = [];
    for (let i = 0; i < entries.length; i++) {
      if (trimmed(entries[i].url)) {
        artifacts.push({ key: "image-" + i, type: "image" });
      }
    }
    if (artifacts.length > 0) return artifacts;
  }
  const declared = extractArtifactList(task.data);
  if (declared.length > 0) {
    return declared.map(function (item) {
      const out = { key: item.key, type: "image" };
      if (item.mimeType) out.mimeType = item.mimeType;
      return out;
    });
  }
  const deliveryStatus = trimmed(task.data && task.data.delivery_status).toLowerCase();
  if (deliveryStatus === "ready") {
    return [{ key: "image-0", type: "image" }];
  }
  return [];
}

function metadataDirectURL(metadata) {
  if (!metadata || typeof metadata !== "object") return "";
  const url = trimmed(metadata.image_url || metadata.url);
  if (!url) return "";
  if (trimmed(metadata.delivery_mode) === "cos_private") {
    const expiresAt = trimmed(metadata.url_expires_at);
    if (expiresAt) {
      const expMs = Date.parse(expiresAt);
      const nowMs =
        typeof utils !== "undefined" && utils && typeof utils.unixNow === "function"
          ? utils.unixNow() * 1000
          : Date.now();
      if (Number.isFinite(expMs) && expMs <= nowMs) return "";
    }
  }
  return url;
}

export function buildContentRequest(ctx) {
  const key = trimmed(ctx.artifactKey);
  const match = /^image-(\d+)$/.exec(key);
  if (match) {
    const index = Number(match[1]);
    const entries = extractEntries(ctx.data);
    if (Number.isInteger(index) && index >= 0 && index < entries.length && trimmed(entries[index].url)) {
      return {
        url: trimmed(entries[index].url),
        method: ctx.clientRequest.method,
        credentialless: true,
      };
    }
  }
  const declared = extractArtifactList(ctx.data);
  for (const item of declared) {
    if (item.key === key && item.url) {
      return {
        url: item.url,
        method: ctx.clientRequest.method,
        credentialless: true,
      };
    }
  }
  const metaUrl = metadataDirectURL(ctx.data && ctx.data.metadata);
  if (metaUrl) {
    return {
      url: metaUrl,
      method: ctx.clientRequest.method,
      credentialless: true,
    };
  }
  if (!key) throw new Error("artifact_not_found");
  return {
    url: baseURL(ctx) + "/v1/tasks/" + encodeURIComponent(ctx.upstreamTaskId) + "/artifacts/" + encodeURIComponent(key) + "/content",
    method: ctx.clientRequest.method,
    headers: { Authorization: "Bearer " + ctx.apiKey },
  };
}

export const protocols = {
  openai_image: {
    decodeRequest: decodeBody,
    render: function (ctx, task) {
      const entries = extractEntries(task.data);
      let data = entries;
      if (data.length === 0) {
        const declared = extractArtifactList(task.data);
        if (declared.length > 0) {
          data = declared.map(function (_, index) {
            return { index: index };
          });
        } else if (trimmed(task.data && task.data.delivery_status).toLowerCase() === "ready") {
          data = [{ index: 0 }];
        }
      }
      const output = {
        created: Number(task.created_at || 0) || Math.floor(Date.now() / 1000),
        data: data,
      };
      if (task.data && typeof task.data === "object" && task.data.usage) {
        output.usage = task.data.usage;
      }
      return output;
    },
  },
};

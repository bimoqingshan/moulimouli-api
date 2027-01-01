const SEEDREAM_55_MODELS = ["doubao-seedream-5-5-261028", "seedream-5.5"];
const SEEDREAM_PRO_MODELS = ["doubao-seedream-5-0-pro-260628", "seedream-5.0-pro"];
const SEEDREAM_FLASH_MODELS = ["doubao-seedream-5-0-flash-260915", "seedream-5.0-flash"];
const SEEDREAM_LAYER_MODELS = SEEDREAM_55_MODELS.concat(SEEDREAM_PRO_MODELS, SEEDREAM_FLASH_MODELS);

const SEEDREAM_STD_MODELS = [
  "doubao-seedream-5-0-260128",
  "doubao-seedream-4-5-251128",
  "doubao-seedream-4-0-250828",
  "doubao-seedream-4-0-20260415",
  "doubao-seedream-4-0-260415",
  "seedream-5.0",
  "seedream-4.5",
  "seedream-4.0",
];

const QWEN_IMAGE_MODELS = ["qwen-image-3.0-pro"];
const STD_IMAGE_MODELS = SEEDREAM_STD_MODELS.concat(["hy-image-v3.5-preview"]);

const PER_REQUEST_IMAGE_MODELS = [
  "MJ-niji_8",
  "midjourney-niji-8",
];

const ALL_IMAGE_MODELS = [].concat(
  SEEDREAM_LAYER_MODELS,
  STD_IMAGE_MODELS,
  QWEN_IMAGE_MODELS,
  PER_REQUEST_IMAGE_MODELS,
);

const MAX_IMAGE_N = 128;

const INPUT_IMAGES = {
  type: "number",
  unit: "count",
  unitLabel: { en: "image", zh: "张" },
  description: { en: "Reference image unit price", zh: "参考图片单价" },
};

const SEEDREAM_LAYER_USAGE_SCHEMA = {
  image_count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  },
  resolution: {
    enum: ["1k", "1.5k", "2k"],
    description: { en: "Output image resolution", zh: "输出图片分辨率" },
  },
};

const SEEDREAM_PIXEL_USAGE_SCHEMA = Object.assign({}, SEEDREAM_LAYER_USAGE_SCHEMA, {
  input_images: INPUT_IMAGES,
  mode: {
    enum: ["generate", "layer"],
    enumLabels: {
      generate: { en: "Generate images", zh: "生成图片" },
      layer: { en: "Separate layers", zh: "拆分图层" },
    },
    description: { en: "Image operation", zh: "图片处理方式" },
  },
  image_count_261: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price up to 2.61 MP", zh: "不超过 261 万像素的图片生成单价" },
  },
});

const SEEDREAM_55_USAGE_SCHEMA = Object.assign({}, SEEDREAM_PIXEL_USAGE_SCHEMA, {
  image_count_463: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price above 2.61 to 4.63 MP", zh: "超过 261 万至 463 万像素的图片生成单价" },
  },
  image_count_830: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price above 4.63 to 8.3 MP", zh: "超过 463 万至 830 万像素的图片生成单价" },
  },
});

const SEEDREAM_PRO_USAGE_SCHEMA = Object.assign({}, SEEDREAM_PIXEL_USAGE_SCHEMA, {
  image_count_3600: {
    type: "number",
    unit: "count",
    unitLabel: { en: "image", zh: "张" },
    description: { en: "Image generation unit price above 2.61 to 36 MP", zh: "超过 261 万至 3600 万像素的图片生成单价" },
  },
});

const STD_IMAGE_USAGE_SCHEMA = {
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

const QWEN_IMAGE_USAGE_SCHEMA = {
  image_count: STD_IMAGE_USAGE_SCHEMA.image_count,
  input_images: INPUT_IMAGES,
  resolution: { enum: ["1k", "2k"], description: STD_IMAGE_USAGE_SCHEMA.resolution.description },
};

const PER_REQUEST_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  },
  resolution: {
    enum: ["1k", "2k"],
    description: { en: "Output image resolution", zh: "输出图片分辨率" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "kemei-image",
  name: "KeMei Image",
  icon: "text:KI",
  description: {
    en: "KeMei image generation via unified Images API",
    zh: "可美图片生成统一协议适配",
  },
  version: "1.1.0",
  author: { name: "MouliMouli" },
  baseUrl: "https://token.xinhankr.com",
  models: ALL_IMAGE_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_image"],
  usageSchema: STD_IMAGE_USAGE_SCHEMA,
  usageProfiles: [
    { models: SEEDREAM_55_MODELS, schema: SEEDREAM_55_USAGE_SCHEMA },
    { models: SEEDREAM_PRO_MODELS, schema: SEEDREAM_PRO_USAGE_SCHEMA },
    { models: SEEDREAM_FLASH_MODELS, schema: SEEDREAM_LAYER_USAGE_SCHEMA },
    { models: STD_IMAGE_MODELS, schema: STD_IMAGE_USAGE_SCHEMA },
    { models: QWEN_IMAGE_MODELS, schema: QWEN_IMAGE_USAGE_SCHEMA },
    { models: PER_REQUEST_IMAGE_MODELS, schema: PER_REQUEST_USAGE_SCHEMA },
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
  return /^\d{2,5}[x*]\d{2,5}$/i.test(trimmed(value));
}

function maxLayerImages(model) {
  const m = trimmed(model);
  return m === "doubao-seedream-5-5-261028" || m === "seedream-5.5" ? 100 : 17;
}

const SEEDREAM_NO_1K_MODELS = [
  "doubao-seedream-5-0-260128",
  "doubao-seedream-4-5-251128",
  "seedream-5.0",
  "seedream-4.5",
];

const SEEDREAM_SIZE_MAP = {
  "1k": {
    "1:1": "1024x1024",
    "16:9": "1280x720",
    "9:16": "720x1280",
    "4:3": "1152x864",
    "3:4": "864x1152",
    "3:2": "1248x832",
    "2:3": "832x1248",
    "21:9": "1512x648",
  },
  "1.5k": {
    "1:1": "1536x1536",
    "16:9": "1920x1080",
    "9:16": "1080x1920",
    "4:3": "1728x1296",
    "3:4": "1296x1728",
    "3:2": "1872x1248",
    "2:3": "1248x1872",
    "21:9": "2184x936",
  },
  "2k": {
    "1:1": "2048x2048",
    "16:9": "2560x1440",
    "9:16": "1440x2560",
    "4:3": "2304x1728",
    "3:4": "1728x2304",
    "3:2": "2496x1664",
    "2:3": "1664x2496",
    "21:9": "3024x1296",
  },
  "4k": {
    "1:1": "4096x4096",
    "16:9": "4096x2304",
    "9:16": "2304x4096",
    "4:3": "3648x2736",
    "3:4": "2736x3648",
    "3:2": "3936x2624",
    "2:3": "2624x3936",
    "21:9": "4096x1728",
  },
};

const SEEDREAM_55_4K_SIZE_MAP = {
  "1:1": "2880x2880",
  "16:9": "3840x2160",
  "9:16": "2160x3840",
  "4:3": "3264x2448",
  "3:4": "2448x3264",
  "3:2": "3456x2304",
  "2:3": "2304x3456",
  "21:9": "3808x1632",
};

function isRatioString(value) {
  return /^\d+:\d+$/.test(trimmed(value));
}

function isResolutionToken(value) {
  return /^(1|1\.5|2|3|4)k$|^(1080|1440|2160)p$/i.test(trimmed(value));
}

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
  if (Array.isArray(req.image_urls)) req.image_urls.forEach(push);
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

function pixelCount(size) {
  const match = /^(\d{2,5})[x*](\d{2,5})$/i.exec(trimmed(size));
  return match ? Number(match[1]) * Number(match[2]) : 0;
}

function normalizeResolution(req, model) {
  const rawSize = trimmed(req.size).toLowerCase();
  const size = (isWxHSize(rawSize) || rawSize === "auto" || isResolutionToken(rawSize))
    ? rawSize
    : trimmed(req.resolution).toLowerCase();
  const pixels = pixelCount(size);
  if (hasModel(SEEDREAM_LAYER_MODELS, model)) {
    if (pixels) {
      if (pixels > 2610000) return "2k";
      return pixels > 1500000 ? "1.5k" : "1k";
    }
    if (size === "1k" || size === "1080p") return "1k";
    if (size === "1.5k") return "1.5k";
    return "2k";
  }
  if (hasModel(QWEN_IMAGE_MODELS, model)) {
    if (pixels) return pixels > 2250000 ? "2k" : "1k";
    if (size === "4k" || size === "2160p") throw new Error("unsupported resolution for " + model);
    return size === "auto" || size === "2k" || size === "1440p" ? "2k" : "1k";
  }
  if (hasModel(PER_REQUEST_IMAGE_MODELS, model)) {
    if (size === "4k" || size === "2160p" || pixels > 4194304) throw new Error("unsupported resolution for " + model);
    return size === "2k" || size === "1440p" || size === "2048x2048" ? "2k" : "1k";
  }
  if (size === "4k" || size === "2160p") return "4k";
  if (size === "2k" || size === "1440p") return "2k";
  if (pixels) {
    const parts = size.split(/[x*]/);
    const maxDim = Math.max(Number(parts[0]), Number(parts[1]));
    if (maxDim >= 3000) return "4k";
    if (maxDim >= 1800) return "2k";
  }
  if (hasModel(SEEDREAM_NO_1K_MODELS, model)) return "2k";
  return "1k";
}

function seedreamSize(req, model) {
  const size = trimmed(req.size).toLowerCase();
  if (size === "auto" || isWxHSize(size)) return size;
  let ratio = trimmed(req.aspect_ratio || req.ratio);
  if (!ratio && isRatioString(size)) ratio = size;
  if (!trimmed(req.resolution) && !isResolutionToken(size) && req.layer_decomposition === true) return "auto";
  let res = normalizeResolution(req, model);
  if (size === "4k" || size === "2160p") res = "4k";
  else if (size === "3k") res = "4k";
  if (ratio && ratio.toLowerCase() !== "auto") {
    const map = res === "4k" && hasModel(SEEDREAM_55_MODELS, model)
      ? SEEDREAM_55_4K_SIZE_MAP
      : SEEDREAM_SIZE_MAP[res] || SEEDREAM_SIZE_MAP["2k"];
    if (map && map[ratio]) return map[ratio];
  }
  if (/^(1|1\.5|2|3|4)k$/.test(size)) {
    if (size === "1k" && hasModel(SEEDREAM_NO_1K_MODELS, model)) return "2K";
    return size.toUpperCase();
  }
  return res.toUpperCase();
}

function seedreamImageTier(model, size) {
  const pixels = pixelCount(size);
  const key = trimmed(size).toLowerCase();
  if ((pixels > 0 && pixels <= 2610000) || key === "1k" || key === "1.5k") return "image_count_261";
  if (hasModel(SEEDREAM_PRO_MODELS, model)) return "image_count_3600";
  // Auto-sized layers reserve the highest band and settle individually from data[].size.
  if ((pixels > 0 && pixels <= 4630000) || key === "2k") return "image_count_463";
  return "image_count_830";
}

function seedreamImageCounts(model) {
  return hasModel(SEEDREAM_55_MODELS, model)
    ? { image_count_261: 0, image_count_463: 0, image_count_830: 0 }
    : { image_count_261: 0, image_count_3600: 0 };
}

function validateN(req) {
  if (req.n === undefined || req.n === null || req.n === "") return 1;
  const num = Number(req.n);
  if (!Number.isInteger(num) || num < 1 || num > MAX_IMAGE_N) {
    throw new Error("n must be an integer between 1 and " + MAX_IMAGE_N);
  }
  return num;
}

function validateLayerOptions(req, model) {
  if (req.layer_decomposition !== undefined && typeof req.layer_decomposition !== "boolean") {
    throw new Error("layer_decomposition must be a boolean");
  }
  const opts = req.layer_decomposition_options;
  if (opts !== undefined && opts !== null) {
    if (typeof opts !== "object" || Array.isArray(opts)) {
      throw new Error("layer_decomposition_options must be an object");
    }
    if (opts.max_images !== undefined) {
      const cap = maxLayerImages(model);
      if (!Number.isInteger(opts.max_images) || opts.max_images < 2 || opts.max_images > cap) {
        throw new Error("layer_decomposition_options.max_images must be an integer between 2 and " + cap);
      }
    }
    if (opts.text_recognition !== undefined && typeof opts.text_recognition !== "boolean") {
      throw new Error("layer_decomposition_options.text_recognition must be a boolean");
    }
  }
}

function imagePayloadSizes(data) {
  const raw = data && data.data;
  const items = Array.isArray(raw) ? raw : raw && typeof raw === "object" ? [raw] : [];
  const urls = [];
  const encoded = [];
  for (const item of items) {
    if (!item || typeof item !== "object") continue;
    if (typeof item.url === "string" && item.url.trim()) urls.push(item.size);
    if (typeof item.b64_json === "string" && item.b64_json.trim()) encoded.push(item.size);
  }
  // Some responses split the URL and base64 representations of the same image.
  return urls.length >= encoded.length ? urls : encoded;
}

function extractEntries(data) {
  const raw = data && data.data;
  const items = Array.isArray(raw) ? raw : raw && typeof raw === "object" ? [raw] : [];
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
  if (trimmed(body.fail_reason)) return trimmed(body.fail_reason);
  if (trimmed(body.message)) return trimmed(body.message);
  return "image generation failed";
}

function decodeBody(ctx) {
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
      if (Array.isArray(values) && values.length > 0) req[key] = values[0];
    }
    if (req.n !== undefined && req.n !== "") req.n = Number(req.n);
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
  }

  const isLayerModel = hasModel(SEEDREAM_LAYER_MODELS, ctx.model);
  validateLayerOptions(req, ctx.model);
  const n = validateN(req);
  if (isLayerModel && n !== 1) throw new Error(ctx.model + " requires n=1");
  const layered = req.layer_decomposition === true;
  if (layered && !isLayerModel) {
    throw new Error("layer_decomposition is not supported by " + ctx.model);
  }
  let images = [];
  if (ctx.body.kind === "multipart") {
    images = parseMultipartImageURLs(ctx.body.fields || {});
    if (images.length === 0) images = collectImages(req);
    if (images.length === 0) images = collectMultipartFileRefs(ctx.body.files);
  } else {
    images = collectImages(req);
  }
  if (layered) {
    if (images.length !== 1) throw new Error("layer decomposition requires exactly one input image");
  } else if (!trimmed(req.prompt)) {
    throw new Error("prompt is required");
  }
  const edit = ctx.operation === "edit" || images.length > 0;
  if (ctx.operation === "edit" && images.length === 0) {
    throw new Error("image is required for edits");
  }
  const normalized = Object.assign({}, req, { model: ctx.model, images: images });
  delete normalized.image;
  delete normalized.image_urls;
  return {
    kind: "submit",
    model: ctx.model,
    action: edit ? "edit_image" : "generate_image",
    requestBody: normalized,
  };
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const images = collectImages(req);
  const isLayer = hasModel(SEEDREAM_LAYER_MODELS, model);
  const isSeedreamStd = hasModel(SEEDREAM_STD_MODELS, model);
  const isSeedream = isLayer || isSeedreamStd;
  const layered = req.layer_decomposition === true;
  const n = validateN(req);
  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    Authorization: "Bearer " + ctx.apiKey,
  };

  if (isSeedream) {
    const body = {
      model: model,
      response_format: "url",
      size: seedreamSize(req, model),
    };
    if (trimmed(req.prompt)) body.prompt = trimmed(req.prompt);
    if (images.length === 1) body.image = images[0];
    else if (images.length > 1) body.image = images;
    if (trimmed(req.background)) body.background = trimmed(req.background);
    if (trimmed(req.output_format)) body.output_format = trimmed(req.output_format);
    if (typeof req.watermark === "boolean") body.watermark = req.watermark;
    if (req.seed !== undefined && req.seed !== null && Number.isFinite(Number(req.seed))) body.seed = Number(req.seed);
    if (layered) {
      body.layer_decomposition = true;
      if (req.layer_decomposition_options && typeof req.layer_decomposition_options === "object") {
        body.layer_decomposition_options = req.layer_decomposition_options;
      }
    } else if (isSeedreamStd && n > 1) {
      body.sequential_image_generation = "auto";
      body.sequential_image_generation_options = { max_images: Math.min(n, 15) };
    }
    return {
      url: baseURL(ctx) + "/api/v3/images/generations",
      method: "POST",
      headers: headers,
      body: body,
    };
  }

  const edit = ctx.action === "edit_image" || images.length > 0;
  const body = {
    model: model,
    prompt: trimmed(req.prompt),
    response_format: "url",
  };
  if (hasModel(PER_REQUEST_IMAGE_MODELS, model)) {
    body.size = normalizeResolution(req, model).toUpperCase();
    const mjRatio = trimmed(req.aspect_ratio || req.ratio);
    if (mjRatio && mjRatio.toLowerCase() !== "auto") body.aspect_ratio = mjRatio;
  } else {
    body.n = n;
    if (isWxHSize(req.size)) body.size = trimmed(req.size);
    else body.resolution = normalizeResolution(req, model);
    const ratio = trimmed(req.aspect_ratio || req.ratio) || (isRatioString(req.size) ? trimmed(req.size) : "");
    if (ratio && ratio.toLowerCase() !== "auto") body.aspect_ratio = ratio;
    if (trimmed(req.negative_prompt)) body.negative_prompt = trimmed(req.negative_prompt);
    if (trimmed(req.output_format)) body.output_format = trimmed(req.output_format);
    if (typeof req.watermark === "boolean") body.watermark = req.watermark;
    if (req.seed !== undefined && req.seed !== null && Number.isFinite(Number(req.seed))) body.seed = Number(req.seed);
  }
  if (images.length > 0) body.images = images;

  return {
    url: baseURL(ctx) + (edit && !hasModel(PER_REQUEST_IMAGE_MODELS, model) ? "/v1/images/edits" : "/v1/images/generations"),
    method: "POST",
    headers: headers,
    body: body,
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  const taskId = trimmed(body.task_id || body.id || body.taskId);
  const result = { taskId: taskId, taskData: body };
  if (imagePayloadSizes(body).length > 0) {
    result.taskId = taskId || ctx.publicTaskId;
    result.immediate = { status: "SUCCESS", progress: "100%" };
  } else if (!taskId) {
    throw new Error(errorMessage(body));
  }
  const model = trimmed(ctx.upstreamModel || ctx.model);
  if (hasModel(SEEDREAM_55_MODELS, model) || hasModel(SEEDREAM_PRO_MODELS, model)) {
    result.state = { size: seedreamSize(ctx.requestBody || {}, model) };
  }
  return result;
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const model = trimmed(ctx.upstreamModel || ctx.model);
  const resolution = normalizeResolution(req, model);
  if (hasModel(PER_REQUEST_IMAGE_MODELS, model)) {
    return { count: 1, resolution: resolution };
  }
  let imageCount = validateN(req);
  if (req.layer_decomposition === true) {
    imageCount = hasModel(SEEDREAM_55_MODELS, model)
      ? (req.layer_decomposition_options && req.layer_decomposition_options.max_images) || 30
      : 17;
  } else if (hasModel(SEEDREAM_STD_MODELS, model)) {
    imageCount = Math.min(imageCount, 15);
  }
  const facts = { image_count: imageCount, resolution: resolution };
  if (hasModel(QWEN_IMAGE_MODELS, model)) {
    facts.input_images = collectImages(req).length;
  }
  const pro = hasModel(SEEDREAM_PRO_MODELS, model);
  if (pro || hasModel(SEEDREAM_55_MODELS, model)) {
    facts.input_images = Math.max(0, collectImages(req).length - (pro ? 1 : 0));
    facts.mode = req.layer_decomposition === true ? "layer" : "generate";
    Object.assign(facts, seedreamImageCounts(model));
    facts[seedreamImageTier(model, seedreamSize(req, model))] = imageCount;
  }
  return facts;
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
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "processing" || status === "in_progress" || status === "running") {
    const prog = payload.progress !== undefined ? String(payload.progress).replace(/%$/, "") + "%" : "50%";
    return { status: "IN_PROGRESS", progress: prog };
  }
  if (status === "succeeded" || status === "completed" || status === "success") {
    if (imagePayloadSizes(payload).length > 0) {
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
  const model = trimmed(task && (task.upstreamModel || task.model));
  if (hasModel(PER_REQUEST_IMAGE_MODELS, model)) {
    return { count: 1 };
  }
  const sizes = imagePayloadSizes(body);
  if (!sizes.length || sizes.length > MAX_IMAGE_N) return {};
  const facts = { image_count: sizes.length };
  if (hasModel(SEEDREAM_55_MODELS, model) || hasModel(SEEDREAM_PRO_MODELS, model)) {
    Object.assign(facts, seedreamImageCounts(model));
    for (const size of sizes) {
      const measured = pixelCount(size) ? size : task.state && task.state.size;
      if (!measured) return { image_count: sizes.length };
      facts[seedreamImageTier(model, measured)]++;
    }
  } else if (hasModel(QWEN_IMAGE_MODELS, model)) {
    const usage = body.usage || {};
    if (usage.output_image_count !== undefined && usage.output_image_count !== sizes.length) return {};
    if (usage.output_image_type === "qima_output_1k") facts.resolution = "1k";
    else if (usage.output_image_type === "qima_output_2k") facts.resolution = "2k";
    else {
      const size = pixelCount(sizes[0]) ? sizes[0] : usage.output_width + "x" + usage.output_height;
      if (pixelCount(size)) facts.resolution = normalizeResolution({ size: size }, model);
    }
    if (Number.isInteger(usage.input_image_count) && usage.input_image_count >= 0 && usage.input_image_count <= MAX_IMAGE_N) {
      facts.input_images = usage.input_image_count;
    }
  }
  return facts;
}

export function listArtifacts(task) {
  if (task.status !== "SUCCESS") return [];
  const entries = extractEntries(task.data);
  const artifacts = [];
  for (let i = 0; i < entries.length; i++) {
    if (trimmed(entries[i].url)) {
      artifacts.push({ key: "image-" + i, type: "image" });
    }
  }
  return artifacts;
}

export function buildContentRequest(ctx) {
  const key = trimmed(ctx.artifactKey);
  const match = /^image-(\d+)$/.exec(key);
  if (!match) throw new Error("artifact_not_found");
  const index = Number(match[1]);
  const entries = extractEntries(ctx.data);
  if (!Number.isInteger(index) || index < 0 || index >= entries.length || !trimmed(entries[index].url)) {
    throw new Error("artifact_not_found");
  }
  return {
    url: trimmed(entries[index].url),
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

export function buildBalanceRequest(ctx) {
  return {
    method: "GET",
    path: "/v1/balance",
    headers: { Accept: "application/json", Authorization: "Bearer " + ctx.apiKey },
  };
}

export function parseBalance(ctx, resp) {
  if (!resp || resp.status !== 200) {
    return { error: "HTTP " + (resp ? resp.status : "error") };
  }
  let body;
  try {
    body = JSON.parse(resp.body || "{}");
  } catch (e) {
    return { error: "invalid balance JSON response" };
  }
  if (!body || typeof body !== "object" || body.success === false) {
    return { error: trimmed(body && body.message) || "balance query failed" };
  }
  if (body.is_active === 0 || body.is_active === false) {
    return { error: "upstream token is disabled" };
  }
  const windows = [];
  const pushWindow = function (nameEn, nameZh, limitVal, usedVal) {
    const limit = Number(limitVal);
    if (!Number.isFinite(limit) || limit <= 0) return;
    const used = Number(usedVal);
    windows.push({
      name: { en: nameEn, zh: nameZh },
      used: Number.isFinite(used) && used >= 0 ? used : 0,
      limit: limit,
      unit: "CNY",
    });
  };
  pushWindow("Total quota", "总配额", body.quota_limit, body.used_balance);
  pushWindow("Daily quota", "日配额", body.daily_quota_limit, body.daily_used_balance);
  pushWindow("Weekly quota", "周配额", body.weekly_quota_limit, body.weekly_used_balance);
  pushWindow("Monthly quota", "月配额", body.monthly_quota_limit, body.monthly_used_balance);
  const remain = Number(body.remain_balance);
  if (body.remain_balance !== undefined && body.remain_balance !== null && Number.isFinite(remain) && remain >= 0) {
    const result = { amount: remain, currency: "CNY" };
    if (windows.length > 0) result.windows = windows;
    return result;
  }
  if (body.unlimited_quota === true) {
    const result = { unlimited: true };
    if (windows.length > 0) result.windows = windows;
    return result;
  }
  return { error: "balance response missing remain_balance" };
}

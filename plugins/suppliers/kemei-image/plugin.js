const SEEDREAM_LAYER_MODELS = [
  "doubao-seedream-5-5-261028",
  "doubao-seedream-5-0-pro-260628",
  "doubao-seedream-5-0-flash-260915",
  "seedream-5.5",
  "seedream-5.0-pro",
  "seedream-5.0-flash",
];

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

const OPENAI_STD_IMAGE_MODELS = [
  "qwen-image-3.0-pro",
  "hy-image-v3.5-preview",
];

const PER_REQUEST_IMAGE_MODELS = [
  "MJ-niji_8",
  "midjourney-niji-8",
];

const ALL_IMAGE_MODELS = [].concat(
  SEEDREAM_LAYER_MODELS,
  SEEDREAM_STD_MODELS,
  OPENAI_STD_IMAGE_MODELS,
  PER_REQUEST_IMAGE_MODELS,
);

const MAX_IMAGE_N = 128;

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
  version: "1.0.2",
  author: { name: "MouliMouli" },
  baseUrl: "https://token.xinhankr.com",
  models: ALL_IMAGE_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_image"],
  usageSchema: STD_IMAGE_USAGE_SCHEMA,
  usageProfiles: [
    { models: SEEDREAM_LAYER_MODELS, schema: SEEDREAM_LAYER_USAGE_SCHEMA },
    { models: SEEDREAM_STD_MODELS, schema: STD_IMAGE_USAGE_SCHEMA },
    { models: OPENAI_STD_IMAGE_MODELS, schema: STD_IMAGE_USAGE_SCHEMA },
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
  return /^\d{2,5}x\d{2,5}$/i.test(trimmed(value));
}

function maxLayerImages(model) {
  const m = trimmed(model);
  return m === "doubao-seedream-5-5-261028" || m === "seedream-5.5" ? 100 : 17;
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
  if (Array.isArray(req.image_urls)) req.image_urls.forEach(push);
  return urls;
}

function normalizeResolution(req, model) {
  const raw = trimmed(req.resolution).toLowerCase();
  const isLayer = hasModel(SEEDREAM_LAYER_MODELS, model);
  const isMJ = hasModel(PER_REQUEST_IMAGE_MODELS, model);
  if (isLayer) {
    if (raw === "2k" || raw === "1440p" || raw === "4k") return "2k";
    if (raw === "1.5k") return "1.5k";
    if (raw === "1k" || raw === "1080p") return "1k";
  } else if (isMJ) {
    if (raw === "2k" || raw === "1440p") return "2k";
    if (raw === "1k" || raw === "1080p") return "1k";
  } else {
    if (raw === "4k" || raw === "2160p") return "4k";
    if (raw === "2k" || raw === "1440p") return "2k";
    if (raw === "1k" || raw === "1080p") return "1k";
  }

  const size = trimmed(req.size).toLowerCase();
  if (isLayer) {
    if (size === "2k" || size === "2048x2048" || size === "4k") return "2k";
    if (size === "1.5k") return "1.5k";
    if (size === "1k" || size === "1024x1024") return "1k";
    if (isWxHSize(size)) {
      const parts = size.split("x");
      const pixels = Number(parts[0]) * Number(parts[1]);
      if (pixels > 2610000) return "2k";
      if (pixels > 1500000) return "1.5k";
      return "1k";
    }
    return "2k";
  }
  if (isMJ) {
    if (size === "2k" || size === "2048x2048") return "2k";
    return "1k";
  }
  if (size === "4k" || size === "4096x4096" || size === "3840x2160" || size === "2160x3840") return "4k";
  if (size === "2k" || size === "2048x2048" || size === "2560x1440" || size === "1440x2560") return "2k";
  if (isWxHSize(size)) {
    const parts = size.split("x");
    const maxDim = Math.max(Number(parts[0]), Number(parts[1]));
    if (maxDim >= 3000) return "4k";
    if (maxDim >= 1800) return "2k";
  }
  return "1k";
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

function countImagePayloads(data) {
  const raw = data && data.data;
  if (raw && !Array.isArray(raw) && typeof raw === "object") {
    return trimmed(raw.url) || trimmed(raw.b64_json) ? 1 : 0;
  }
  const items = Array.isArray(raw) ? raw : [];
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
  validateN(req);
  const layered = req.layer_decomposition === true;
  if (layered && !isLayerModel) {
    throw new Error("layer_decomposition is not supported by " + ctx.model);
  }
  const images = collectImages(req);
  if (layered) {
    if (images.length === 0) throw new Error("layer decomposition requires an input image");
  } else if (!trimmed(req.prompt)) {
    throw new Error("prompt is required");
  }
  const edit = ctx.operation === "edit" || images.length > 0;
  if (ctx.operation === "edit" && images.length === 0) {
    throw new Error("image is required for edits");
  }
  return {
    kind: "submit",
    model: ctx.model,
    action: edit ? "edit_image" : "generate_image",
    requestBody: Object.assign({}, req, { model: ctx.model, images: images }),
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
  const res = normalizeResolution(req, model);
  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    Authorization: "Bearer " + ctx.apiKey,
  };

  if (isSeedream) {
    const body = {
      model: model,
      response_format: "url",
    };
    if (trimmed(req.prompt)) body.prompt = trimmed(req.prompt);
    const rawSize = trimmed(req.size);
    if (rawSize && (rawSize.toLowerCase() === "auto" || isWxHSize(rawSize) || /^(1|1\.5|2|3|4)k$/i.test(rawSize))) {
      body.size = rawSize.toLowerCase() === "auto" ? "auto" : rawSize.toUpperCase();
    } else if (isLayer) {
      body.size = res === "1k" ? "1K" : res === "1.5k" ? "1.5K" : "2K";
    } else {
      body.size = res === "4k" ? "4K" : res === "2k" ? "2K" : "1K";
    }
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
    body.size = res === "2k" ? "2K" : "1K";
  } else {
    body.n = n;
    if (trimmed(req.size)) body.size = trimmed(req.size);
    else body.resolution = res;
    if (trimmed(req.aspect_ratio || req.ratio)) body.aspect_ratio = trimmed(req.aspect_ratio || req.ratio);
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
  const count = countImagePayloads(body);
  const taskId = trimmed(body.task_id || body.id || body.taskId);
  if (count > 0) {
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
  const resolution = normalizeResolution(req, model);
  if (hasModel(PER_REQUEST_IMAGE_MODELS, model)) {
    return { count: 1, resolution: resolution };
  }
  let imageCount = validateN(req);
  if (req.layer_decomposition === true) {
    const opts = req.layer_decomposition_options && typeof req.layer_decomposition_options === "object"
      ? req.layer_decomposition_options
      : {};
    const maxImages = Number.isInteger(opts.max_images) && opts.max_images >= 2 ? opts.max_images : maxLayerImages(model);
    imageCount = Math.min(maxImages, MAX_IMAGE_N);
  }
  return { image_count: imageCount, resolution: resolution };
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
    if (countImagePayloads(payload) > 0) {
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
  const count = countImagePayloads(body);
  if (count > 0) return { image_count: Math.min(count, MAX_IMAGE_N) };
  return {};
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

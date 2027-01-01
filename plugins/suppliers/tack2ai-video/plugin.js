const PER_REQUEST_MODELS = [
  "Veo3.1-Lite",
  "Veo3.1-Lite-HD",
  "Gemini Omni Flash",
  "seedance-2-0-mini OR-t",
  "seedance-2.0-fast OR-t",
  "seedance-2.5 OR-t",
  "seedance-2.5-flash single",
  "seedance-2.6-flash OR-t",
  "veo-3.1-lite",
  "veo-3.1-lite-hd",
  "gemini-omni-flash",
];

const TOTAL_SECONDS_MODELS = [
  "wan3.0-video",
  "wan3.0-video-prime",
  "happywan",
  "HappyWan OR",
  "happywan-prime",
  "pixverse-v7",
  "PixVerse-V7 OR",
  "seedance-2.5 sec",
  "seedance-2.6 Special",
];

const TOKEN_VIDEO_MODELS = [
  "doubao-seedance-2-0-260128",
  "doubao-seedance-2-0-fast-260128",
  "doubao-seedance-2-0-mini-260615",
  "doubao-seedance-2-5-260628",
  "doubao-seedance-2-5-flash-261115",
  "doubao-seedance-2-6-261215",
  "doubao-seedance-2-6-flash-261215",
  "seedance-2.6",
  "seedance-2.6-flash",
  "seedance-2.5",
  "seedance-2.5-flash",
  "seedance-2.0",
  "seedance-2.0-fast",
  "seedance-2.0-mini",
];

const UPSCALE_MODELS = [
  "topaz-starlight2.6",
  "topaz-starlight-2.6",
];

const SECONDS_VIDEO_MODELS = [
  "minimax h3",
  "muse-video",
  "muse-2.0",
  "muse-video 2.0",
  "seedance-2.0-mini OR-s",
  "seedance-2.0-fast OR-s",
  "magi-2",
  "MAGI-2 OR",
  "kling-4.0-flash",
  "kling-4.0",
  "kling-4.5",
  "kling-4.5 OR",
  "Gemini Omni 1.2 Flash",
  "seedance-2.5 jm",
  "seedance-2.5-flash jm",
  "seedance-2.0-fast jm",
  "seedance-2.0-mini jm",
  "seedance-2.0 jm",
  "seedance-2.6 jm",
  "seedance-2.6-flash jm",
  "MiniMax-H3",
  "muse-video-2.0",
  "gemini-omni-1.2-flash",
];

const ALL_VIDEO_MODELS = [].concat(
  PER_REQUEST_MODELS,
  TOTAL_SECONDS_MODELS,
  TOKEN_VIDEO_MODELS,
  UPSCALE_MODELS,
  SECONDS_VIDEO_MODELS,
);

const UPSTREAM_MODEL_SPELLING = {
  "MiniMax-H3": "minimax-h3",
  happywan: "HappyWan",
  "happywan-prime": "HappyWan-prime",
  "magi-2": "MAGI-2",
  "pixverse-v7": "PixVerse-V7",
};

const SMART_DURATION_MAX = {
  "doubao-seedance-2-0-260128": 15,
  "doubao-seedance-2-0-fast-260128": 15,
  "doubao-seedance-2-0-mini-260615": 15,
  "seedance-2.0-fast jm": 15,
  "seedance-2.0-mini jm": 15,
  "seedance-2.0 jm": 15,
  "wan3.0-video": 30,
  "wan3.0-video-prime": 30,
  "doubao-seedance-2-5-260628": 30,
  "doubao-seedance-2-5-flash-261115": 30,
  "doubao-seedance-2-6-261215": 30,
  "doubao-seedance-2-6-flash-261215": 30,
  "seedance-2.5 jm": 30,
  "seedance-2.5-flash jm": 30,
  "seedance-2.5 OR-t": 30,
  "seedance-2.0": 15,
  "seedance-2.0-fast": 15,
  "seedance-2.0-mini": 15,
  "seedance-2.5": 30,
  "seedance-2.5-flash": 30,
  "seedance-2.6": 30,
  "seedance-2.6-flash": 30,
};

const PER_REQUEST_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "video", zh: "条" },
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

const TOTAL_SECONDS_USAGE_SCHEMA = {
  reference_duration_source: {
    enum: ["reserved", "reported", "declared"],
    description: { en: "Reference duration source", zh: "参考时长来源" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Output video generation unit price", zh: "输出视频生成单价" },
  },
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video billing unit price", zh: "参考视频计费单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

const TOKEN_VIDEO_USAGE_SCHEMA = {
  tokens: {
    type: "number",
    unit: "token",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "1080p", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  reference_video: {
    enum: ["no", "yes"],
    description: { en: "Reference video input", zh: "参考视频输入" },
    enumLabels: {
      no: { en: "Without reference video", zh: "不含参考视频" },
      yes: { en: "With reference video", zh: "含参考视频" },
    },
  },
};

const TOKEN_VIDEO_USAGE_EXAMPLES = [
  {
    label: "480p · 5s",
    facts: { tokens: 48600, resolution: "480p", reference_video: "no" },
  },
  {
    label: "720p · 5s",
    facts: { tokens: 108000, resolution: "720p", reference_video: "no" },
  },
  {
    label: "1080p · 5s · ref",
    facts: { tokens: 243000, resolution: "1080p", reference_video: "yes" },
  },
];

const UPSCALE_USAGE_SCHEMA = {
  duration_source: {
    enum: ["reserved", "reported", "declared"],
    description: { en: "Source duration origin", zh: "源视频时长来源" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video upscale unit price", zh: "视频超分单价" },
  },
};

const SECONDS_VIDEO_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  reference_video: {
    enum: ["no", "yes"],
    description: { en: "Reference video input", zh: "参考视频输入" },
    enumLabels: {
      no: { en: "Without reference video", zh: "不含参考视频" },
      yes: { en: "With reference video", zh: "含参考视频" },
    },
  },
};

const DEFAULT_USAGE_SCHEMA = {
  count: {
    type: "number",
    unit: "count",
    unitLabel: { en: "request", zh: "次" },
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  resolution: {
    enum: ["480p", "720p", "768p", "1080p", "2k", "4k"],
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
};

export const meta = {
  apiVersion: 1,
  key: "tack2ai-video",
  name: "Tack2AI Video",
  icon: "text:T2",
  description: {
    en: "Tack2AI video generation via unified Video API",
    zh: "源点视频生成统一协议适配",
  },
  version: "2.2.1",
  author: { name: "MouliMouli" },
  baseUrl: "https://ai.tack2ai.cn",
  models: ALL_VIDEO_MODELS,
  fetchMode: "per_task",
  protocols: ["openai_video"],
  usageSchema: DEFAULT_USAGE_SCHEMA,
  usageProfiles: [
    { models: PER_REQUEST_MODELS, schema: PER_REQUEST_USAGE_SCHEMA },
    { models: TOTAL_SECONDS_MODELS, schema: TOTAL_SECONDS_USAGE_SCHEMA },
    { models: TOKEN_VIDEO_MODELS, schema: TOKEN_VIDEO_USAGE_SCHEMA, examples: TOKEN_VIDEO_USAGE_EXAMPLES },
    { models: UPSCALE_MODELS, schema: UPSCALE_USAGE_SCHEMA },
    { models: SECONDS_VIDEO_MODELS, schema: SECONDS_VIDEO_USAGE_SCHEMA },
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

function currentModel(ctx) {
  return trimmed(ctx && (ctx.upstreamModel || ctx.model));
}

const MODES_ALL = ["text_to_video", "image_to_video", "first_last_frame", "multi_ref"];
const MODES_NO_FLF = ["text_to_video", "image_to_video", "multi_ref"];
const MODES_MULTI_ONLY = ["text_to_video", "multi_ref"];

const SEEDANCE_20_PARAMS = ["execution_expires_after", "generate_audio", "priority", "return_last_frame", "watermark"];
const SEEDANCE_25_PARAMS = ["draft", "execution_expires_after", "generate_audio", "omni_reference_task_type", "output_format", "priority", "return_last_frame", "watermark"];
const SEEDANCE_26_PARAMS = ["generate_audio", "return_last_frame", "watermark"];
const SEEDANCE_25_JM_PARAMS = ["draft", "generate_audio", "omni_reference_task_type", "output_format", "return_last_frame", "watermark"];
const SEEDANCE_25_FLASH_JM_PARAMS = ["generate_audio", "omni_reference_task_type", "output_format", "return_last_frame", "watermark"];

const VIDEO_MODEL_CONTRACTS = {
  "Veo3.1-Lite": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [8], defaultDuration: 8 },
  "Veo3.1-Lite-HD": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["1080p"], defaultResolution: "1080p", durationEnum: [8], defaultDuration: 8 },
  "veo-3.1-lite": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [8], defaultDuration: 8 },
  "veo-3.1-lite-hd": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["1080p"], defaultResolution: "1080p", durationEnum: [8], defaultDuration: 8 },
  "Gemini Omni Flash": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [10], defaultDuration: 10 },
  "gemini-omni-flash": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [10], defaultDuration: 10 },
  "Gemini Omni 1.2 Flash": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [10, 15], defaultDuration: 10 },
  "gemini-omni-1.2-flash": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [10, 15], defaultDuration: 10 },
  HappyWan: { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 45, defaultDuration: 5 },
  "HappyWan OR": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 45, defaultDuration: 5 },
  "HappyWan-prime": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 45, defaultDuration: 5 },
  "Kling-4.0 OR-s": { modes: MODES_MULTI_ONLY, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "kling-4.5": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "1080p"], defaultResolution: "480p", minDuration: 4, maxDuration: 45, defaultDuration: 5 },
  "kling-4.5 OR": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "1080p"], defaultResolution: "480p", minDuration: 4, maxDuration: 45, defaultDuration: 5 },
  "MAGI-2": { modes: MODES_MULTI_ONLY, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: ["enhance_prompt", "generate_audio", "seed", "storage_mode"], resolutions: ["1080p"], defaultResolution: "1080p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "magi-2 OR-t": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["1080p"], defaultResolution: "1080p", minDuration: 4, maxDuration: 28, defaultDuration: 5 },
  "MAGI-2 OR": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["1080p"], defaultResolution: "1080p", minDuration: 4, maxDuration: 28, defaultDuration: 5 },
  "magi2.5-a": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["1080p"], defaultResolution: "1080p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "minimax h3": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "768p"], defaultResolution: "768p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "minimax-h3": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "768p"], defaultResolution: "768p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "minimax-h3-max": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480P", "768P"], defaultResolution: "768P", minDuration: 5, maxDuration: 15, defaultDuration: 5 },
  "muse-2.0": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "muse-video": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", durationEnum: [10, 20, 30, 40, 50, 60], defaultDuration: 10 },
  "muse-video 2.0": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p", "1080p"], defaultResolution: "720p", durationEnum: [5, 10, 15, 20, 30, 40, 50, 60], defaultDuration: 5 },
  "muse-video-2.0": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p", "1080p"], defaultResolution: "720p", durationEnum: [5, 10, 15, 20, 30, 40, 50, 60], defaultDuration: 5 },
  "PixVerse-V7": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p", "2k"], defaultResolution: "720p", minDuration: 4, maxDuration: 60, defaultDuration: 5 },
  "PixVerse-V7 OR": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p", "2k"], defaultResolution: "720p", minDuration: 4, maxDuration: 60, defaultDuration: 5 },
  "wan3.0-video": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: ["audio", "prompt_extend", "seed", "watermark"], resolutions: ["480P", "720P", "1080P"], defaultResolution: "720P", minDuration: 2, maxDuration: 30, defaultDuration: 5 },
  "wan3.0-video-prime": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480P", "720P", "1080P"], defaultResolution: "1080P", minDuration: 2, maxDuration: 30, defaultDuration: 5 },
  "doubao-seedance-2-0-260128": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_20_PARAMS, resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "doubao-seedance-2-0-fast-260128": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_20_PARAMS, resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "doubao-seedance-2-0-mini-260615": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_20_PARAMS, resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "doubao-seedance-2-5-260628": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_25_PARAMS, resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "doubao-seedance-2-5-flash-261115": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: ["generate_audio"], resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "doubao-seedance-2-6-261215": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_26_PARAMS, resolutions: ["720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "doubao-seedance-2-6-flash-261215": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_26_PARAMS, resolutions: ["720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.0 jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_26_PARAMS, resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2.0-fast jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_26_PARAMS, resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2.0-mini jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_26_PARAMS, resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2.5 jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_25_JM_PARAMS, resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.5-flash jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: SEEDANCE_25_FLASH_JM_PARAMS, resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.6 jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.6-flash jm": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.0 OR-t": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2.0-fast OR-t": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p"], defaultResolution: "480p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2.0-mini OR-t": { modes: MODES_MULTI_ONLY, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480p", "720p"], defaultResolution: "480p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2-0-mini OR-t": { modes: MODES_MULTI_ONLY, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480p", "720p"], defaultResolution: "480p", minDuration: 4, maxDuration: 15, defaultDuration: 5 },
  "seedance-2.5 OR-t": { modes: MODES_ALL, supportsFrames: true, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.5 stable": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 5, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.5 OR-s": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 5, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.5-flash OR-s": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 5, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.5-flash OR-t": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.5-flash single": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.6 OR-s": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.6 OR-t": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
  "seedance-2.6 Special": { modes: MODES_MULTI_ONLY, supportsFrames: false, allowAdaptiveRatio: true, allowedParams: [], resolutions: ["720p", "1080p", "4k"], defaultResolution: "720p", minDuration: 10, maxDuration: 30, defaultDuration: 10 },
  "seedance-2.6-flash OR-t": { modes: MODES_NO_FLF, supportsFrames: false, allowAdaptiveRatio: false, allowedParams: [], resolutions: ["480p", "720p"], defaultResolution: "720p", minDuration: 4, maxDuration: 30, defaultDuration: 5 },
};

function modelContract(model) {
  const m = trimmed(model);
  return VIDEO_MODEL_CONTRACTS[upstreamModelName(m)] || VIDEO_MODEL_CONTRACTS[m] || null;
}

function upstreamModelName(model) {
  const m = trimmed(model);
  return UPSTREAM_MODEL_SPELLING[m] || m;
}

function isUpscaleModel(model) {
  return hasModel(UPSCALE_MODELS, model);
}

function isPerRequestModel(model) {
  return hasModel(PER_REQUEST_MODELS, model);
}

function isTotalSecondsModel(model) {
  return hasModel(TOTAL_SECONDS_MODELS, model);
}

function isTokenVideoModel(model) {
  return hasModel(TOKEN_VIDEO_MODELS, model);
}

function tokenResolutionDims(resolution) {
  if (resolution === "4k") return [3840, 2160];
  if (resolution === "1080p") return [1920, 1080];
  if (resolution === "480p") return [864, 480];
  return [1280, 720];
}

function estimateVideoTokens(seconds, resolution) {
  const dims = tokenResolutionDims(resolution);
  const raw = Math.round((seconds * dims[0] * dims[1] * 24) / 1024);
  if (!Number.isFinite(raw) || raw <= 0) return 108000;
  return Math.min(2147483647, raw);
}

function hasExplicitResolution(req) {
  if (trimmed(req.resolution || (req.metadata && req.metadata.resolution))) return true;
  if (trimmed(req.size)) return true;
  return false;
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
  if (size === "4k" || size === "4096x4096" || size === "3840x2160" || size === "2160x3840") return "4k";
  if (size === "2k" || size === "2048x2048" || size === "2560x1440" || size === "1440x2560") return "2k";
  if (size === "1920x1080" || size === "1080x1920") return "1080p";
  if (size === "854x480" || size === "480x854") return "480p";
  return "720p";
}

function upstreamResolution(req, model) {
  const m = trimmed(model);
  const explicit = hasExplicitResolution(req);
  const res = normalizeResolution(req);
  const contract = modelContract(m);
  if (contract && Array.isArray(contract.resolutions) && contract.resolutions.length > 0) {
    if (!explicit) return contract.defaultResolution || contract.resolutions[0];
    for (const candidate of contract.resolutions) {
      if (candidate.toLowerCase() === res) return candidate;
    }
    return contract.defaultResolution || contract.resolutions[0];
  }
  if (m === "wan3.0-video") {
    if (!explicit) return "720P";
    if (res === "1080p") return "1080P";
    if (res === "480p") return "480P";
    return "720P";
  }
  if (m === "wan3.0-video-prime") {
    if (!explicit) return "1080P";
    if (res === "1080p") return "1080P";
    if (res === "480p") return "480P";
    return "720P";
  }
  if (m === "minimax h3") {
    if (!explicit) return "768p";
    return res === "480p" ? "480p" : "768p";
  }
  if (m === "seedance-2-0-mini OR-t" || m === "seedance-2.0-fast OR-t") {
    return "480p";
  }
  if (m === "magi-2" || m === "MAGI-2" || m === "MAGI-2 OR" || m === "Veo3.1-Lite-HD") {
    return "1080p";
  }
  if (m === "kling-4.5" || m === "kling-4.5 OR") {
    if (!explicit) return "480p";
    return res === "1080p" ? "1080p" : "480p";
  }
  return res;
}

function rawDurationValue(req) {
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  return req.seconds !== undefined ? req.seconds : req.duration !== undefined ? req.duration : metadata.duration;
}

function smartMaxForModel(model) {
  const key = trimmed(model);
  return SMART_DURATION_MAX[key] || 0;
}

function normalizeSeconds(req, model, forBilling) {
  const raw = rawDurationValue(req);
  const contract = modelContract(model);
  if (model === "Gemini Omni 1.2 Flash" || model === "gemini-omni-1.2-flash") {
    if (raw === undefined || raw === null || raw === "") return 10;
    if (Number(raw) !== 10 && Number(raw) !== 15) throw new Error("seconds must be 10 or 15");
  }
  if (raw === undefined || raw === null || raw === "") {
    return (contract && contract.defaultDuration) || 5;
  }
  const num = Number(raw);
  const smartMax = smartMaxForModel(model);
  if (num === -1 && smartMax > 0) {
    return forBilling ? smartMax : -1;
  }
  if (!Number.isFinite(num) || num < 1 || num > 3600) {
    throw new Error("seconds must be between 1 and 3600");
  }
  let sec = Math.round(num);
  if (contract) {
    if (Array.isArray(contract.durationEnum) && contract.durationEnum.length > 0) {
      if (contract.durationEnum.indexOf(sec) < 0) {
        let nearest = contract.durationEnum[0];
        let bestDiff = Math.abs(sec - nearest);
        for (const cand of contract.durationEnum) {
          const diff = Math.abs(sec - cand);
          if (diff < bestDiff) {
            bestDiff = diff;
            nearest = cand;
          }
        }
        sec = nearest;
      }
    } else {
      if (contract.minDuration && sec < contract.minDuration) sec = contract.minDuration;
      if (contract.maxDuration && sec > contract.maxDuration) sec = contract.maxDuration;
    }
  }
  return sec;
}

function maxReferenceSeconds(model) {
  if (model === "wan3.0-video" || model === "wan3.0-video-prime") return 15;
  if (model === "seedance-2.6 Special") return 30.2;
  return 30;
}

function normalizeReferenceSeconds(req, model) {
  if (!hasReferenceVideo(req)) return { declared: 0, effective: 0 };
  const limit = maxReferenceSeconds(model);
  const metadata = req.metadata && typeof req.metadata === "object" && !Array.isArray(req.metadata) ? req.metadata : {};
  const raw = req.reference_seconds !== undefined ? req.reference_seconds : metadata.reference_seconds;
  if (raw !== undefined && raw !== null && raw !== "") {
    const sum = Number(raw);
    if (!Number.isFinite(sum) || sum <= 0 || sum > limit) {
      throw new Error("reference_seconds must be positive and at most " + limit);
    }
    return { declared: sum, effective: limit };
  }
  const media = req.input && Array.isArray(req.input.media) ? req.input.media : null;
  let sum = 0;
  let allHaveDuration = true;
  let count = 0;
  for (const entry of media || req.videos || []) {
    if (media && (!entry || entry.type !== "reference_video")) continue;
    count++;
    const dRaw = entry && typeof entry === "object" ? entry.duration : undefined;
    if (dRaw === undefined || dRaw === null || dRaw === "") {
      allHaveDuration = false;
      continue;
    }
    const d = Number(dRaw);
    if (!Number.isFinite(d) || d <= 0) {
      throw new Error("reference_seconds must be positive and at most " + limit);
    }
    sum += d;
  }
  if (count > 0 && allHaveDuration) {
    if (!Number.isFinite(sum) || sum <= 0 || sum > limit) {
      throw new Error("reference_seconds must be positive and at most " + limit);
    }
    return { declared: sum, effective: limit };
  }
  // No declared duration on reference video(s): reserve model max conservatively.
  return { declared: 0, effective: limit };
}

function collectInputMedia(req) {
  const media = [];
  if (req.input && typeof req.input === "object" && Array.isArray(req.input.media)) {
    for (const item of req.input.media) {
      if (item && typeof item === "object" && trimmed(item.type) && trimmed(item.url)) {
        media.push({ type: trimmed(item.type), url: trimmed(item.url) });
      }
    }
    if (media.length > 0) return media;
  }

  let firstFrame = trimmed(req.first_frame || req.first_frame_image || req.first_frame_url);
  let lastFrame = trimmed(req.last_frame || req.last_frame_image || req.last_frame_url || req.image_tail);
  const refImages = [];
  const refVideos = [];
  const refAudios = [];

  if (trimmed(req.input_reference)) {
    refImages.push(trimmed(req.input_reference));
  }
  if (Array.isArray(req.images)) {
    for (const entry of req.images) {
      if (typeof entry === "string" && trimmed(entry)) {
        refImages.push(trimmed(entry));
      } else if (entry && typeof entry === "object" && trimmed(entry.url)) {
        const role = trimmed(entry.role || entry.type).toLowerCase();
        const url = trimmed(entry.url);
        if (role === "first_frame") {
          if (!firstFrame) firstFrame = url;
        } else if (role === "last_frame") {
          if (!lastFrame) lastFrame = url;
        } else {
          refImages.push(url);
        }
      }
    }
  }
  if (Array.isArray(req.videos)) {
    for (const entry of req.videos) {
      if (typeof entry === "string" && trimmed(entry)) refVideos.push(trimmed(entry));
      else if (entry && typeof entry === "object" && trimmed(entry.url)) refVideos.push(trimmed(entry.url));
    }
  }
  if (Array.isArray(req.audios)) {
    for (const entry of req.audios) {
      if (typeof entry === "string" && trimmed(entry)) refAudios.push(trimmed(entry));
      else if (entry && typeof entry === "object" && trimmed(entry.url)) refAudios.push(trimmed(entry.url));
    }
  }

  if (firstFrame) media.push({ type: "first_frame", url: firstFrame });
  if (lastFrame) media.push({ type: "last_frame", url: lastFrame });
  for (const url of refImages) media.push({ type: "reference_image", url: url });
  for (const url of refVideos) media.push({ type: "reference_video", url: url });
  for (const url of refAudios) media.push({ type: "reference_audio", url: url });
  return media;
}

function normalizeMediaForModel(media, model) {
  const contract = modelContract(model);
  if (!Array.isArray(media) || media.length === 0 || !contract) return media;
  const out = media.map((item) => ({ type: item.type, url: item.url }));
  if (contract.supportsFrames === false) {
    for (const item of out) {
      if (item.type === "first_frame" || item.type === "last_frame") {
        item.type = "reference_image";
      }
    }
  }
  const supportsMultiRef = Array.isArray(contract.modes) ? contract.modes.indexOf("multi_ref") >= 0 : true;
  if (!supportsMultiRef) {
    const refImgs = out.filter((item) => item.type === "reference_image");
    const nonRefImgs = out.filter((item) => item.type !== "reference_image");
    if (refImgs.length > 0 && nonRefImgs.length === 0) {
      if (refImgs.length === 1) {
        refImgs[0].type = "first_frame";
      } else if (refImgs.length === 2) {
        refImgs[0].type = "first_frame";
        refImgs[1].type = "last_frame";
      }
      return refImgs;
    }
  }
  return out;
}

function inferVideoMode(req, media, model) {
  const explicit = trimmed(req.mode);
  if (explicit) return explicit;
  if (!media || media.length === 0) return "text_to_video";
  const contract = modelContract(model);
  const allowedModes = contract && Array.isArray(contract.modes) ? contract.modes : MODES_ALL;
  const hasMode = (name) => allowedModes.indexOf(name) >= 0;

  let hasFirst = false;
  let hasLast = false;
  let refImageCount = 0;
  let otherCount = 0;
  for (const item of media) {
    if (item.type === "first_frame") hasFirst = true;
    else if (item.type === "last_frame") hasLast = true;
    else if (item.type === "reference_image") refImageCount++;
    else otherCount++;
  }
  if (media.length === 1 && hasFirst && hasMode("image_to_video")) return "image_to_video";
  if (media.length === 2 && hasFirst && hasLast && refImageCount === 0 && otherCount === 0 && hasMode("first_last_frame")) {
    return "first_last_frame";
  }
  if (hasMode("multi_ref")) return "multi_ref";
  if (hasFirst && hasLast && hasMode("first_last_frame")) return "first_last_frame";
  if (hasMode("image_to_video")) return "image_to_video";
  return allowedModes[0] || "multi_ref";
}

function hasReferenceVideo(req) {
  return collectInputMedia(req).some((item) => item.type === "reference_video");
}

const UPSCALE_MAX_SECONDS = 180;

function upscaleSourceSeconds(req) {
  const video = Array.isArray(req.videos) && req.videos[0];
  const media = req.input && Array.isArray(req.input.media) && req.input.media[0];
  const raw = req.source_seconds !== undefined ? req.source_seconds : rawDurationValue(req);
  const seconds = Number(raw !== undefined ? raw : (video || media || {}).duration);
  if (!Number.isFinite(seconds) || seconds <= 0 || seconds > UPSCALE_MAX_SECONDS) {
    throw new Error("source_seconds is required for video upscaling and must be positive and at most 180");
  }
  return seconds;
}

function extractUpscaleVideoURL(req) {
  if (Array.isArray(req.videos) && req.videos.length > 0) {
    const first = req.videos[0];
    if (typeof first === "string" && trimmed(first)) return trimmed(first);
    if (first && typeof first === "object" && trimmed(first.url)) return trimmed(first.url);
  }
  if (typeof req.video_url === "string" && trimmed(req.video_url)) return trimmed(req.video_url);
  if (typeof req.input_reference === "string" && trimmed(req.input_reference)) return trimmed(req.input_reference);
  const media = req.input && typeof req.input === "object" && Array.isArray(req.input.media) ? req.input.media : [];
  for (const item of media) {
    if (item && typeof item === "object" && trimmed(item.url)) return trimmed(item.url);
  }
  return "";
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

function metadataDirectURL(metadata) {
  if (!metadata || typeof metadata !== "object") return "";
  const url = trimmed(metadata.video_url || metadata.url);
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

function videoURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  return trimmed(
    data.video_url ||
      data.url ||
      data.content_url ||
      data.download_url ||
      (data.data && data.data.video_url) ||
      (data.output && data.output.url) ||
      metadataDirectURL(data.metadata),
  );
}

function lastFrameURLFromData(data) {
  if (!data || typeof data !== "object") return "";
  return trimmed(
    data.last_frame_url ||
      (data.content && data.content.last_frame_url) ||
      (data.output && data.output.last_frame_url) ||
      (data.data && data.data.last_frame_url),
  );
}

function errorMessage(body) {
  if (!body || typeof body !== "object") return "video generation failed";
  if (body.error && typeof body.error === "object" && trimmed(body.error.message)) return trimmed(body.error.message);
  if (trimmed(body.fail_reason)) return trimmed(body.fail_reason);
  if (trimmed(body.message)) return trimmed(body.message);
  return "video generation failed";
}

function requestIdempotencyKey(ctx, required) {
  const pubId = trimmed(ctx && ctx.publicTaskId);
  if (pubId) return pubId;
  if (required && typeof utils !== "undefined" && utils && typeof utils.uuid === "function") {
    return utils.uuid();
  }
  return "";
}

export function buildSubmitRequest(ctx) {
  const req = ctx.requestBody || {};
  const model = currentModel(ctx);
  const upstreamModel = upstreamModelName(model);

  if (isUpscaleModel(model)) {
    const videoUrl = extractUpscaleVideoURL(req);
    if (!videoUrl) throw new Error("video_url or videos[0] is required for topaz-starlight2.6");
    const body = {
      model: upstreamModel,
      input: {
        media: [{ type: "reference_video", url: videoUrl }],
      },
    };
    const srcParams = req.parameters && typeof req.parameters === "object" && !Array.isArray(req.parameters) ? req.parameters : {};
    const outParams = {};
    const scale = req.scale !== undefined ? req.scale : srcParams.scale;
    if (scale !== undefined && scale !== null && Number.isFinite(Number(scale))) {
      outParams.scale = Number(scale);
    }
    const strength = req.enhancement_strength !== undefined ? req.enhancement_strength : srcParams.enhancement_strength;
    if (strength !== undefined && strength !== null && Number.isFinite(Number(strength))) {
      outParams.enhancement_strength = Number(strength);
    }
    if (Object.keys(outParams).length > 0) body.parameters = outParams;

    const headers = {
      "Content-Type": "application/json",
      Accept: "application/json",
      Authorization: "Bearer " + ctx.apiKey,
      "X-TD-Contract": "td.video-upscale.v1",
      "Idempotency-Key": requestIdempotencyKey(ctx, true),
    };
    return {
      url: baseURL(ctx) + "/v1/videos",
      method: "POST",
      headers: headers,
      body: body,
    };
  }

  const prompt = trimmed(req.prompt);
  const draftTaskId = validateDraftOptions(req);
  if (!prompt && !draftTaskId) throw new Error("prompt is required");

  const body = {
    model: upstreamModel,
  };
  const contract = modelContract(model);
  if (draftTaskId) {
    body.operation = "draft_finalize";
    body.draft_task_id = resolveOriginTaskId(draftTaskId, ctx.originTasks);
    if (hasExplicitResolution(req)) body.resolution = upstreamResolution(req, model);
  } else {
    const media = normalizeMediaForModel(collectInputMedia(req), model);
    body.duration = normalizeSeconds(req, model, false);
    body.resolution = upstreamResolution(req, model);
    body.mode = inferVideoMode(req, media, model);
    if (prompt) body.prompt = prompt;
    const ratio = trimmed(req.ratio || req.aspect_ratio);
    if (ratio && (ratio.toLowerCase() !== "adaptive" || !contract || contract.allowAdaptiveRatio)) {
      body.ratio = ratio;
    }
    if (media.length > 0) body.input = { media: media };
  }

  const candidateParams = {};
  if (req.parameters && typeof req.parameters === "object" && !Array.isArray(req.parameters)) {
    for (const key of Object.keys(req.parameters)) {
      candidateParams[key] = req.parameters[key];
    }
  }
  for (const boolKey of ["draft", "return_last_frame", "generate_audio", "watermark", "audio", "prompt_extend"]) {
    if (typeof req[boolKey] === "boolean") candidateParams[boolKey] = req[boolKey];
  }
  if (upstreamModel === "wan3.0-video" && typeof req.generate_audio === "boolean" && candidateParams.audio === undefined) {
    candidateParams.audio = req.generate_audio;
  }
  if (trimmed(req.negative_prompt)) candidateParams.negative_prompt = trimmed(req.negative_prompt);
  if (trimmed(req.output_format)) candidateParams.output_format = trimmed(req.output_format);
  if (req.seed !== undefined && req.seed !== null && Number.isFinite(Number(req.seed))) candidateParams.seed = Number(req.seed);
  if (req.priority !== undefined && req.priority !== null && Number.isFinite(Number(req.priority))) candidateParams.priority = Number(req.priority);

  const outParams = {};
  if (contract && Array.isArray(contract.allowedParams)) {
    for (const key of contract.allowedParams) {
      if (candidateParams[key] !== undefined) outParams[key] = candidateParams[key];
    }
  } else {
    for (const key of Object.keys(candidateParams)) {
      outParams[key] = candidateParams[key];
    }
  }
  if (Object.keys(outParams).length > 0) body.parameters = outParams;

  const headers = {
    "Content-Type": "application/json",
    Accept: "application/json",
    Authorization: "Bearer " + ctx.apiKey,
    "X-TD-Contract": "td.video.v1",
  };
  const idemKey = requestIdempotencyKey(ctx, false);
  if (idemKey) headers["Idempotency-Key"] = idemKey;

  return {
    url: baseURL(ctx) + "/v1/videos",
    method: "POST",
    headers: headers,
    body: body,
  };
}

export function parseSubmitResponse(ctx, resp) {
  const body = resp && resp.body && typeof resp.body === "object" ? resp.body : {};
  const taskId = trimmed(body.id || body.task_id || body.taskId || (body.data && body.data.id));
  if (!taskId) throw new Error(errorMessage(body));
  const model = currentModel(ctx);
  if (isUpscaleModel(model)) {
    return { taskId: taskId, taskData: body, state: { sourceSeconds: upscaleSourceSeconds(ctx.requestBody || {}) } };
  }
  if (isTotalSecondsModel(model)) {
    const ref = normalizeReferenceSeconds(ctx.requestBody || {}, model);
    if (ref.declared > 0) return { taskId: taskId, taskData: body, state: { referenceSeconds: ref.declared } };
  }
  return { taskId: taskId, taskData: body };
}

export function extractUsage(ctx) {
  const req = ctx.requestBody || {};
  const model = currentModel(ctx);
  if (isUpscaleModel(model)) {
    upscaleSourceSeconds(req);
    return { seconds: UPSCALE_MAX_SECONDS, duration_source: "reserved" };
  }
  if (isPerRequestModel(model)) {
    return {
      count: 1,
      resolution: upstreamResolution(req, model).toLowerCase(),
    };
  }
  if (isTotalSecondsModel(model)) {
    const ref = normalizeReferenceSeconds(req, model);
    const hasReference = ref.effective > 0;
    const usage = {
      seconds: normalizeSeconds(req, model, true),
      reference_seconds: hasReference ? ref.effective : 0,
      resolution: upstreamResolution(req, model).toLowerCase(),
    };
    if (hasReference) usage.reference_duration_source = "reserved";
    return usage;
  }
  if (isTokenVideoModel(model)) {
    const res = upstreamResolution(req, model).toLowerCase();
    const tokenRes = res === "4k" || res === "1080p" || res === "480p" ? res : "720p";
    const sec = normalizeSeconds(req, model, true);
    return {
      tokens: estimateVideoTokens(sec, tokenRes),
      resolution: tokenRes,
      reference_video: hasReferenceVideo(req) ? "yes" : "no",
    };
  }
  return {
    seconds: normalizeSeconds(req, model, true),
    resolution: upstreamResolution(req, model).toLowerCase(),
    reference_video: hasReferenceVideo(req) ? "yes" : "no",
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
  const deliveryStatus = trimmed(payload.delivery_status).toLowerCase();
  if (status === "queued" || status === "pending" || status === "submitted" || !status) {
    return { status: "QUEUED", progress: "10%" };
  }
  if (status === "in_progress" || status === "processing" || status === "running") {
    const prog = payload.progress !== undefined ? String(payload.progress).replace(/%$/, "") + "%" : "50%";
    return { status: "IN_PROGRESS", progress: prog };
  }
  if (status === "completed" || status === "succeeded" || status === "success") {
    if (deliveryStatus && deliveryStatus !== "ready") {
      return { status: "IN_PROGRESS", progress: "99%" };
    }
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
  const model = trimmed(task && (task.upstreamModel || task.model));
  if (isPerRequestModel(model)) {
    return { count: 1 };
  }
  const payload = body && typeof body === "object" ? body : {};
  const billing = payload.billing && typeof payload.billing === "object" ? payload.billing : {};
  if (isUpscaleModel(model)) {
    for (const raw of [billing.billed_seconds, billing.source_seconds, billing.input_seconds, payload.source_seconds, payload.seconds, payload.duration]) {
      const seconds = Number(raw);
      if (Number.isFinite(seconds) && seconds > 0 && seconds <= UPSCALE_MAX_SECONDS) {
        return { seconds: seconds, duration_source: "reported" };
      }
    }
    const declared = task.state && task.state.sourceSeconds;
    return declared ? { seconds: declared, duration_source: "declared" } : {};
  }
  if (isTokenVideoModel(model)) {
    const usage = payload.usage && typeof payload.usage === "object" ? payload.usage : {};
    const tokCandidates = [usage.completion_tokens, billing.completion_tokens];
    for (const raw of tokCandidates) {
      if (raw === undefined || raw === null || raw === "") continue;
      const num = Number(raw);
      if (Number.isFinite(num) && num > 0) {
        return { tokens: Math.min(2147483647, Math.round(num)) };
      }
    }
    return {};
  }
  const facts = {};
  const totalBasis = model === "wan3.0-video" || model === "wan3.0-video-prime";
  const secCandidates = [
    [billing.output_seconds, false], [billing.billed_seconds, totalBasis],
    [billing.raw_total_seconds, true], [payload.seconds, false], [payload.duration, false],
  ];
  let secondsIncludeInput = false;
  for (const [raw, includesInput] of secCandidates) {
    if (raw === undefined || raw === null || raw === "") continue;
    const num = Number(raw);
    if (Number.isFinite(num) && num > 0 && num <= 3600) {
      facts.seconds = num;
      secondsIncludeInput = includesInput;
      break;
    }
  }
  if (isTotalSecondsModel(model)) {
    const declared = task.state && task.state.referenceSeconds;
    if (declared) {
      facts.reference_seconds = declared;
      facts.reference_duration_source = "declared";
    }
    const refCandidates = [billing.input_seconds, billing.input_video_seconds, payload.reference_seconds];
    for (const raw of refCandidates) {
      if (raw === undefined || raw === null || raw === "") continue;
      const num = Number(raw);
      if (Number.isFinite(num) && num >= 0 && num <= 3600) {
        facts.reference_seconds = num;
        facts.reference_duration_source = "reported";
        break;
      }
    }
    // Never count the reference twice when WAN reports combined billed time.
    if (secondsIncludeInput) {
      const inputSeconds = Math.min(facts.seconds, facts.reference_seconds || 0);
      facts.seconds -= inputSeconds;
      facts.reference_seconds = inputSeconds;
    }
  }
  return facts;
}

export const protocols = {
  openai_video: {
    decodeRequest: function (ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const req = ctx.body.value;
      if (!req || typeof req !== "object" || Array.isArray(req)) throw new Error("request body must be an object");
      if (isUpscaleModel(ctx.model)) {
        if (!extractUpscaleVideoURL(req)) {
          throw new Error("video_url or videos[0] is required for topaz-starlight2.6");
        }
        upscaleSourceSeconds(req);
        return {
          kind: "submit",
          model: ctx.model,
          action: "upscale_video",
          requestBody: Object.assign({}, req, { model: ctx.model }),
        };
      }
      const draftTaskId = validateDraftOptions(req);
      if (!trimmed(req.prompt) && !draftTaskId) throw new Error("prompt is required");
      normalizeSeconds(req, ctx.model, false);
      if (isTotalSecondsModel(ctx.model)) normalizeReferenceSeconds(req, ctx.model);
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

/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { PricingModel } from '../types'

export type ModelCategory =
  | 'Text'
  | 'Image'
  | 'Video'
  | 'Audio'
  | 'Music'
  | '3D'
  | 'Embeddings'

export const CATEGORY_ORDER: ModelCategory[] = [
  'Video',
  'Image',
  'Text',
  'Audio',
  'Music',
  '3D',
  'Embeddings',
]

export function getModelCategory(model: PricingModel): ModelCategory {
  const endpoints = model.supported_endpoint_types ?? []
  const modelName = model.model_name.toLowerCase()
  const usageSchema = JSON.stringify(
    model.billing_usage_schema ?? {}
  ).toLowerCase()
  if (
    endpoints.includes('openai-video') ||
    modelName.includes('video') ||
    /^(seedance|sd-?2[.-]|minimax-h3|omni-flash-720p|veo|kling|sora|vidu)/.test(
      modelName.slice(modelName.lastIndexOf('/') + 1)
    ) ||
    usageSchema.includes('video')
  ) {
    return 'Video'
  }
  if (
    endpoints.includes('image-generation') ||
    /(?:^|[/_-])(image|seedream|midjourney|nan[ao]-banana|dall-e|flux)(?:[-_.]|$)/.test(
      modelName
    )
  ) {
    return 'Image'
  }
  if (
    endpoints.includes('openai-music') ||
    modelName.includes('music') ||
    modelName.includes('suno')
  ) {
    return 'Music'
  }
  if (
    endpoints.includes('openai-3d') ||
    /(?:^|[/_-])(tripo3d|trellis)(?:[-_.]|$)/.test(modelName)
  ) {
    return '3D'
  }
  if (
    endpoints.includes('openai-audio') ||
    /(?:^|[/_-])(whisper|tts|audio|asr)(?:[-_.]|$)/.test(modelName)
  ) {
    return 'Audio'
  }
  if (model.audio_ratio != null || model.audio_completion_ratio != null) {
    return 'Audio'
  }
  if (endpoints.includes('embeddings') || modelName.includes('embedding')) {
    return 'Embeddings'
  }
  return 'Text'
}

// Group display aliases only. Routing, copying and pricing always use the original ID.
export function modelFamily(name: string): string {
  const id = name.slice(name.lastIndexOf('/') + 1).toLowerCase()
  const seedance = /^(?:seedance|sd)-?(2)[.-](\d+)(?:-(fast|mini|flash))?/.exec(
    id
  )
  if (seedance) {
    const [, major, minor, variant] = seedance
    return `Seedance ${major}.${minor}${variant ? ` ${variant[0].toUpperCase()}${variant.slice(1)}` : ''}`
  }
  const image = /^(g[pb]t)-image-(\d+(?:\.\d+)?[a-z]?)(?:-|$)/.exec(id)
  if (image) return `${image[1].toUpperCase()} Image ${image[2]}`
  const gpt = /^gpt-(\d+(?:\.\d+)?)(?:-|$)/.exec(id)
  if (gpt) return `GPT-${gpt[1]}`
  for (const [prefix, label] of Object.entries(familyNames)) {
    if (id.startsWith(prefix)) return label
  }
  return name
}

const familyNames = {
  'claude-fable-': 'Claude Fable',
  'claude-opus-': 'Claude Opus',
  'claude-sonnet-': 'Claude Sonnet',
  'gemini-4-': 'Gemini 4',
  'nano-banana-': 'Nano Banana',
  'nana-banana-': 'Nana Banana',
  'seedream-5.0-': 'Seedream 5.0',
  'minimax-h3-': 'MiniMax H3',
  'wan3.0-video': 'Wan 3.0',
  'kimi-k3': 'Kimi K3',
  'qwen3.': 'Qwen 3',
  'deepseek-v4.': 'DeepSeek V4',
}

export function modelResolutions(name: string): string[] {
  return [
    ...new Set(
      name.toUpperCase().match(/(?:480P|720P|1080P|1440P|2160P|[1248]K)\b/g) ??
        []
    ),
  ]
}

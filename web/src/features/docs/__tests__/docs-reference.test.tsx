import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { describe, expect, it } from 'vitest'

import { legacyOperationAliases, referenceGroups } from '../reference'

const referenceDir = resolve(process.cwd(), 'src/features/docs/reference')

describe('unified API reference groups', () => {
  it('exposes six modality groups with one unified article for each non-text modality', () => {
    expect(referenceGroups.map((group) => group.title)).toEqual([
      'Quick Start',
      'Text',
      'Images',
      'Video',
      'Audio',
      'Music',
    ])

    const byTitle = new Map(
      referenceGroups.map((group) => [group.title, group.articles])
    )
    expect(byTitle.get('Text')).toHaveLength(4)
    expect(byTitle.get('Images')?.map((item) => item.id)).toEqual([
      'openai-image',
    ])
    expect(byTitle.get('Video')?.map((item) => item.id)).toEqual([
      'openai-video',
    ])
    expect(byTitle.get('Audio')?.map((item) => item.id)).toEqual(['audio'])
    expect(byTitle.get('Music')?.map((item) => item.id)).toEqual(['music'])
  })

  it('maps removed vendor-specific operation IDs to unified standards', () => {
    const validIds = new Set(
      referenceGroups.flatMap((group) => group.articles.map((item) => item.id))
    )
    for (const [legacyId, targetId] of Object.entries(legacyOperationAliases)) {
      expect(validIds.has(legacyId)).toBe(false)
      expect(validIds.has(targetId)).toBe(true)
    }
    expect(legacyOperationAliases['seedance-25']).toBe('openai-video')
    expect(legacyOperationAliases['kling-video']).toBe('openai-video')
    expect(legacyOperationAliases['seedream-55']).toBe('openai-image')
    expect(legacyOperationAliases['alibaba-image']).toBe('openai-image')
  })

  it('keeps public docs free of supplier lists and routing slogans', () => {
    const forbidden = [
      '无论底层上游',
      '无论底层接入',
      '沧元',
      'Prompt Hubs',
      '影策',
      'YuxiBox',
      '米粒',
      '源点',
      'MediaKit',
      '卡藏',
      '可美',
      'SunoAPI',
      'Ark',
      '阿里百炼',
      '豆包',
      'Seedance',
      'Seedream',
      'SeedAudio',
      'Kling',
      'Veo',
      'Vidu',
      'Hailuo',
      '即梦',
      'Sora',
      'su2-suno',
      'seedance2.5',
      'seed-audio',
    ]
    const publicFiles = [
      'quick-start.md',
      'openai-image.md',
      'openai-video.md',
      'audio.md',
      'music.md',
    ]
    for (const file of publicFiles) {
      const content = readFileSync(resolve(referenceDir, file), 'utf8')
      for (const term of forbidden) {
        expect(content, `${file} must not contain "${term}"`).not.toContain(
          term
        )
      }
    }
  })

  it('documents unified first/last frame and draft fields for video API', () => {
    const videoDoc = readFileSync(
      resolve(referenceDir, 'openai-video.md'),
      'utf8'
    )
    for (const field of [
      'first_frame',
      'last_frame',
      'return_last_frame',
      'draft',
      'draft_task_id',
      'last_frame_url',
    ]) {
      expect(videoDoc).toContain(field)
    }
  })

  it('documents unified layer decomposition fields for image API', () => {
    const imageDoc = readFileSync(
      resolve(referenceDir, 'openai-image.md'),
      'utf8'
    )
    for (const field of [
      'layer_decomposition',
      'layer_decomposition_options',
      'max_images',
      'text_recognition',
      'z_index',
      'bounding_box',
    ]) {
      expect(imageDoc).toContain(field)
    }
  })

  it('documents async task lifecycle endpoints for images and audio', () => {
    const quickStart = readFileSync(
      resolve(referenceDir, 'quick-start.md'),
      'utf8'
    )
    const imageDoc = readFileSync(
      resolve(referenceDir, 'openai-image.md'),
      'utf8'
    )
    const audioDoc = readFileSync(resolve(referenceDir, 'audio.md'), 'utf8')

    expect(quickStart).toContain('GET /v1/images/{id}')
    expect(quickStart).toContain('GET /v1/images/{id}/content')
    expect(quickStart).toContain('GET /v1/audio/{id}')
    expect(quickStart).toContain('GET /v1/audio/{id}/content')
    expect(quickStart).toContain('异步接口（图片、视频、音频、音乐）')

    expect(imageDoc).toContain('GET /v1/images/{id}')
    expect(imageDoc).toContain('/v1/images/$IMAGE_ID/content?index=0')
    expect(imageDoc).toContain('"object": "image"')

    expect(audioDoc).toContain('GET /v1/audio/{id}')
    expect(audioDoc).toContain('/v1/audio/$AUDIO_ID/content?index=0')
    expect(audioDoc).toContain('"object": "audio"')
  })
})

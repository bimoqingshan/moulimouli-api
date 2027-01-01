import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { STATUS_QUERY_KEY } from '@/lib/status-query'

import { Docs } from '..'
import { legacyOperationAliases, referenceGroups } from '../reference'

const referenceDir = resolve(process.cwd(), 'src/features/docs/reference')

async function renderDocs(status: Record<string, unknown> = {}, url = '/docs') {
  vi.stubGlobal('scrollTo', vi.fn())
  const client = new QueryClient({
    defaultOptions: { queries: { enabled: false } },
  })
  client.setQueryData(STATUS_QUERY_KEY, status)
  const root = createRootRoute()
  const docs = createRoute({
    getParentRoute: () => root,
    path: '/docs/',
    component: Docs,
  })
  const router = createRouter({
    history: createMemoryHistory({ initialEntries: [url] }),
    routeTree: root.addChildren([docs]),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  return within(await screen.findByRole('main'))
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('API documentation', () => {
  it('offers both getting a key and checking model prices next to the origin fallback', async () => {
    const page = await renderDocs()
    expect(page.getByText(window.location.origin)).toHaveClass('truncate')
    expect(page.getByRole('link', { name: 'Get API Key' })).toHaveAttribute(
      'href',
      '/keys'
    )
    expect(page.getByRole('link', { name: 'View Pricing' })).toHaveAttribute(
      'href',
      '/pricing'
    )
  })

  it('omits actions for modules disabled by the administrator', async () => {
    const page = await renderDocs({
      HeaderNavModules: JSON.stringify({ pricing: false }),
      SidebarModulesAdmin: JSON.stringify({ console: { token: false } }),
    })
    expect(page.queryByRole('link', { name: 'Get API Key' })).toBeNull()
    expect(page.queryByRole('link', { name: 'View Pricing' })).toBeNull()
  })

  it('uses the configured public gateway for both the address and copied quick start', async () => {
    const user = userEvent.setup()
    const page = await renderDocs({
      server_address: 'https://gateway.test/edge///',
    })

    expect(page.getByText('https://gateway.test/edge')).toBeVisible()
    await user.click(page.getByRole('button', { name: 'Copy base URL' }))
    expect(await navigator.clipboard.readText()).toBe(
      'https://gateway.test/edge'
    )
    await user.click(page.getByRole('button', { name: 'Copy code' }))
    expect(await navigator.clipboard.readText()).toContain(
      "export BASE_URL='https://gateway.test/edge'"
    )
  })

  it('quotes paths with apostrophes in the shell example without altering the displayed address', async () => {
    const page = await renderDocs({
      data: { server_address: "https://gateway.test/team's/api/v1" },
    })
    expect(page.getByText("https://gateway.test/team's/api")).toBeVisible()
    expect(page.getByRole('figure')).toHaveTextContent(
      "export BASE_URL='https://gateway.test/team'\\''s/api'"
    )
  })

  it('opens a unified article from a legacy link and wraps long response examples independently', async () => {
    const user = userEvent.setup()
    const page = await renderDocs({}, '/docs?operation=kling-video')
    const nav = within(page.getByRole('navigation'))
    expect(
      nav.getByRole('link', { name: 'Video API', current: 'page' })
    ).toBeVisible()
    const response = page.getByRole('figure', { name: 'JSON' })
    const toggle = within(response).getByRole('button', {
      name: 'Wrap lines',
      pressed: true,
    })
    const code = response.querySelector('pre')
    expect(code).toHaveClass('whitespace-pre-wrap')
    expect(code).not.toHaveAttribute('tabindex')
    toggle.focus()
    await user.keyboard('{Enter}')
    expect(toggle).toHaveAttribute('aria-pressed', 'false')
    expect(code).not.toHaveClass('whitespace-pre-wrap')
    expect(code).toHaveClass('overflow-x-auto')
    await user.tab()
    expect(
      within(response).getByRole('button', { name: 'Copy code' })
    ).toHaveFocus()
    await user.tab()
    expect(code).toHaveFocus()
    expect(
      page.getAllByRole('button', { name: 'Wrap lines', pressed: true }).length
    ).toBeGreaterThan(0)
    await user.click(
      within(response).getByRole('button', { name: 'Copy code' })
    )
    expect(await navigator.clipboard.readText()).toEqual(code?.textContent)
  })

  it('filters by endpoint and navigates to its protocol via the keyboard', async () => {
    const user = userEvent.setup()
    const page = await renderDocs()
    const nav = within(page.getByRole('navigation'))
    await user.type(nav.getByRole('searchbox'), '/v1/audio/transcriptions')
    expect(nav.queryByRole('link', { name: 'Video API' })).toBeNull()
    const audio = nav.getByRole('link', { name: 'Audio API' })
    audio.focus()
    await user.keyboard('{Enter}')
    expect(
      await nav.findByRole('link', { name: 'Audio API', current: 'page' })
    ).toBeVisible()
    expect(page.getByRole('article')).toHaveTextContent(
      '/v1/audio/transcriptions'
    )
  })

  it('finds Chat Completions even when the sample constructs the URL from a suffix', async () => {
    const user = userEvent.setup()
    const page = await renderDocs({}, '/docs?operation=unknown')
    const nav = within(page.getByRole('navigation'))
    expect(
      nav.getByRole('link', { name: 'Quick Start', current: 'page' })
    ).toBeVisible()
    await user.type(nav.getByRole('searchbox'), '/v1/chat/completions')
    expect(
      nav.getByRole('link', { name: 'OpenAI Chat Completions' })
    ).toBeVisible()
    expect(nav.queryByRole('link', { name: 'OpenAI Responses' })).toBeNull()
  })

  it('restores the directory and search focus when clearing an empty result', async () => {
    const user = userEvent.setup()
    const page = await renderDocs()
    const nav = within(page.getByRole('navigation'))
    const search = nav.getByRole('searchbox')
    await user.type(search, 'not-an-endpoint')
    expect(nav.getByText('No results found')).toBeVisible()
    expect(nav.queryAllByRole('link')).toHaveLength(0)
    await user.click(nav.getByRole('button', { name: 'Clear search' }))
    expect(search).toHaveFocus()
    expect(search).toHaveValue('')
    expect(
      nav.getByRole('link', { name: 'Quick Start', current: 'page' })
    ).toBeVisible()
  })

  it('keeps the mobile directory collapsed until requested and closes it after selection', async () => {
    const matchMedia = window.matchMedia
    vi.stubGlobal('matchMedia', (query: string) => ({
      ...matchMedia(query),
      matches: query.includes('width') || matchMedia(query).matches,
    }))
    const user = userEvent.setup()
    const page = await renderDocs()
    const nav = within(page.getByRole('navigation'))
    const toggle = nav.getByRole('button', {
      name: 'API Reference',
      expanded: false,
    })
    expect(toggle).toHaveClass('min-h-11')
    expect(toggle).toAppearBefore(page.getByRole('article'))
    expect(nav.queryByRole('searchbox')).toBeNull()
    toggle.focus()
    await user.keyboard('{Enter}')
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    const search = nav.getByRole('searchbox')
    expect(search).toBeVisible()
    expect(nav.getByRole('list')).toHaveClass('overflow-y-auto')
    expect(search).toAppearBefore(nav.getByRole('list'))
    search.focus()
    await user.keyboard('{Escape}')
    expect(toggle).toHaveFocus()
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await user.keyboard('{Enter}')
    await user.click(nav.getByRole('link', { name: 'OpenAI Responses' }))
    expect(
      await page.findByRole('heading', { level: 1, name: 'OpenAI Responses' })
    ).toBeVisible()
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).toHaveFocus()
  })
})

describe('unified API reference groups', () => {
  it('exposes six modality groups with one unified article for each non-text modality', () => {
    expect(referenceGroups.map((group) => group.title)).toEqual([
      'Quick Start',
      'Text',
      'Images',
      'Video',
      'Audio',
      'Music',
      '3D',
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
    expect(byTitle.get('3D')?.map((item) => item.id)).toEqual(['openai-3d'])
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
      'openai-3d.md',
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

  it('shows a valid JSON request for each audio generation mode', () => {
    const audioDoc = readFileSync(resolve(referenceDir, 'audio.md'), 'utf8')
    const requests = Array.from(
      audioDoc.matchAll(/-d '(\{[^']+\})'/g),
      ([, body]) => JSON.parse(body) as Record<string, unknown>
    )

    expect(requests).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          mode: 'generate',
          prompt: expect.any(String),
        }),
        expect.objectContaining({
          mode: 'reference',
          prompt: expect.any(String),
          reference_audios: [expect.any(String)],
        }),
        expect.objectContaining({
          mode: 'separate_audio',
          prompt: expect.any(String),
          reference_audios: [expect.any(String)],
        }),
      ])
    )
    const dubbing = requests.find((body) => body.mode === 'dub_video')
    expect(dubbing).toMatchObject({
      reference_video: expect.any(String),
      dubbing_config: { target_language: expect.any(String) },
      include: expect.arrayContaining([
        'video_url',
        'subtitles.srt',
        'subtitles_source.srt',
      ]),
    })
    expect(dubbing).not.toHaveProperty('prompt')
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
    expect(quickStart).toContain('异步接口（图片、视频、音频、音乐、3D）')
    expect(quickStart).toContain('POST /v1/3d')
    expect(quickStart).toContain('GET /v1/3d/{id}')
    expect(quickStart).toContain('GET /v1/3d/{id}/content')

    expect(imageDoc).toContain('GET /v1/images/{id}')
    expect(imageDoc).toContain('/v1/images/$IMAGE_ID/content?index=0')
    expect(imageDoc).toContain('"object": "image"')

    expect(audioDoc).toContain('GET /v1/audio/{id}')
    expect(audioDoc).toContain('/v1/audio/$AUDIO_ID/content?index=0')
    expect(audioDoc).toContain('/content?asset=video')
    expect(audioDoc).toContain('/content?asset=subtitles&index=0')
    expect(audioDoc).toContain('/content?asset=subtitles_source&index=0')
    expect(audioDoc).toContain('"object": "audio"')

    const threeDDoc = readFileSync(
      resolve(referenceDir, 'openai-3d.md'),
      'utf8'
    )
    expect(threeDDoc).toContain('POST /v1/3d')
    expect(threeDDoc).toContain('GET /v1/3d/{id}')
    expect(threeDDoc).toContain('/v1/3d/$MODEL_3D_ID/content?index=0')
    expect(threeDDoc).toContain('"object": "3d"')
  })
})

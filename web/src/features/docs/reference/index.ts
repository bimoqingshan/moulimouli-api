import anthropicMessages from './anthropic-messages.md?raw'
import audio from './audio.md?raw'
import googleGemini from './google-gemini.md?raw'
import music from './music.md?raw'
import openai3d from './openai-3d.md?raw'
import openaiChat from './openai-chat.md?raw'
import openaiImage from './openai-image.md?raw'
import openaiResponses from './openai-responses.md?raw'
import openaiVideo from './openai-video.md?raw'
import quickStart from './quick-start.md?raw'

// Each article is a standalone wire-contract reference, linked through operation IDs.

export type ReferenceArticle = { id: string; title: string; body: string }
export type ReferenceGroup = { title: string; articles: ReferenceArticle[] }

export const legacyOperationAliases: Record<string, string> = {
  'seedance-25': 'openai-video',
  'alibaba-video': 'openai-video',
  'kling-video': 'openai-video',
  'google-video': 'openai-video',
  'xai-video': 'openai-video',
  'vidu-video': 'openai-video',
  'hailuo-video': 'openai-video',
  'jimeng-video': 'openai-video',
  'seedream-55': 'openai-image',
  'alibaba-image': 'openai-image',
}

export const referenceGroups: ReferenceGroup[] = [
  {
    title: 'Quick Start',
    articles: [{ id: 'quick-start', title: 'Quick Start', body: quickStart }],
  },
  {
    title: 'Text',
    articles: [
      { id: 'openai-chat', title: 'OpenAI Chat Completions', body: openaiChat },
      {
        id: 'openai-responses',
        title: 'OpenAI Responses',
        body: openaiResponses,
      },
      {
        id: 'anthropic-messages',
        title: 'Anthropic Messages',
        body: anthropicMessages,
      },
      { id: 'google-gemini', title: 'Google Gemini', body: googleGemini },
    ],
  },
  {
    title: 'Images',
    articles: [{ id: 'openai-image', title: 'Images API', body: openaiImage }],
  },
  {
    title: 'Video',
    articles: [{ id: 'openai-video', title: 'Video API', body: openaiVideo }],
  },
  {
    title: 'Audio',
    articles: [{ id: 'audio', title: 'Audio API', body: audio }],
  },
  {
    title: 'Music',
    articles: [{ id: 'music', title: 'Music API', body: music }],
  },
  {
    title: '3D',
    articles: [{ id: 'openai-3d', title: '3D API', body: openai3d }],
  },
]

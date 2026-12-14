import alibabaImage from './alibaba-image.md?raw'
import alibabaVideo from './alibaba-video.md?raw'
import anthropicMessages from './anthropic-messages.md?raw'
import audio from './audio.md?raw'
import googleGemini from './google-gemini.md?raw'
import googleVideo from './google-video.md?raw'
import hailuoVideo from './hailuo-video.md?raw'
import jimengVideo from './jimeng-video.md?raw'
import klingVideo from './kling-video.md?raw'
import openaiChat from './openai-chat.md?raw'
import openaiImage from './openai-image.md?raw'
import openaiResponses from './openai-responses.md?raw'
import openaiVideo from './openai-video.md?raw'
import quickStart from './quick-start.md?raw'
import seedance from './seedance-25.md?raw'
import seedream from './seedream-55.md?raw'
import viduVideo from './vidu-video.md?raw'
import xaiVideo from './xai-video.md?raw'

// Each article is a standalone wire-contract reference, linked through operation IDs.

export type ReferenceArticle = { id: string; title: string; body: string }
export type ReferenceGroup = { title: string; articles: ReferenceArticle[] }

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
    title: 'Video',
    articles: [
      { id: 'openai-video', title: 'OpenAI Video API', body: openaiVideo },
      { id: 'seedance-25', title: 'Volcengine Seedance 2.5', body: seedance },
      { id: 'alibaba-video', title: 'Alibaba Wan', body: alibabaVideo },
      { id: 'kling-video', title: 'Kling', body: klingVideo },
      {
        id: 'google-video',
        title: 'Google Veo / Vertex AI',
        body: googleVideo,
      },
      { id: 'xai-video', title: 'xAI Grok Imagine', body: xaiVideo },
      { id: 'vidu-video', title: 'Vidu', body: viduVideo },
      { id: 'hailuo-video', title: 'MiniMax Hailuo', body: hailuoVideo },
      { id: 'jimeng-video', title: '即梦', body: jimengVideo },
    ],
  },
  {
    title: 'Images',
    articles: [
      { id: 'seedream-55', title: 'Volcengine Seedream 5.5', body: seedream },
      { id: 'openai-image', title: 'OpenAI Images', body: openaiImage },
      {
        id: 'alibaba-image',
        title: 'Alibaba Wan / Qwen Image',
        body: alibabaImage,
      },
    ],
  },
  {
    title: 'Audio',
    articles: [{ id: 'audio', title: 'OpenAI Audio / SeedAudio', body: audio }],
  },
]

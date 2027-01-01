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
import { ArrowUpRight, ScrollText, TriangleAlert, Zap } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { BundledLanguage } from 'shiki/bundle/web'

import {
  CodeBlock,
  CodeBlockCopyButton,
} from '@/components/ai-elements/code-block'
import { CopyButton } from '@/components/copy-button'
import { DocumentationLink } from '@/components/documentation-link'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { buttonVariants } from '@/components/ui/button'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useStatus } from '@/hooks/use-status'
import { getDocumentationUrl } from '@/hooks/use-top-nav-links'
import { getGatewayAddress } from '@/lib/gateway-address'
import { cn } from '@/lib/utils'

import { getModelCategory } from '../lib/model-category'
import { replaceModelInPath } from '../lib/model-helpers'
import type { PricingModel } from '../types'

// ---------------------------------------------------------------------------
// Code-sample registry
// ---------------------------------------------------------------------------
//
// Each sample is keyed by language and endpoint type. The endpoint type comes
// from the model's `supported_endpoint_types`; we render samples only for the
// types the model actually supports. This keeps copy-pasted code accurate and
// provider-shaped (OpenAI vs Anthropic vs Gemini, etc.).

type Lang = 'curl' | 'python' | 'typescript' | 'javascript'

const LANG_LABELS: Record<Lang, string> = {
  curl: 'cURL',
  python: 'Python',
  typescript: 'TypeScript',
  javascript: 'JavaScript',
}

const LANG_HIGHLIGHT: Record<Lang, BundledLanguage> = {
  curl: 'bash',
  python: 'python',
  typescript: 'typescript',
  javascript: 'javascript',
}

type SampleContext = {
  baseUrl: string
  apiKeyEnv: string
  modelName: string
  endpointType: string
  endpointPath: string
}

function shellArgument(value: string): string {
  return `'${value.replaceAll("'", "'\"'\"'")}'`
}

function buildChatSample(lang: Lang, ctx: SampleContext): string {
  const url = `${ctx.baseUrl}${ctx.endpointPath}`
  const isResponses = ctx.endpointType === 'openai-response'
  const userMessage = 'Explain quantum entanglement in one paragraph.'

  const bodyJson = isResponses
    ? JSON.stringify({ model: ctx.modelName, input: userMessage }, null, 2)
    : JSON.stringify(
        {
          model: ctx.modelName,
          messages: [{ role: 'user', content: userMessage }],
        },
        null,
        2
      )

  const fnCall = isResponses ? 'responses.create' : 'chat.completions.create'

  if (lang === 'curl') {
    return [
      `curl ${shellArgument(url)} \\`,
      `  -H "Authorization: Bearer $${ctx.apiKeyEnv}" \\`,
      `  -H "Content-Type: application/json" \\`,
      `  -d ${shellArgument(bodyJson)}`,
    ].join('\n')
  }

  if (lang === 'python') {
    return [
      'import os',
      'from openai import OpenAI',
      '',
      'client = OpenAI(',
      `    base_url=${JSON.stringify(`${ctx.baseUrl}/v1`)},`,
      `    api_key=os.environ["${ctx.apiKeyEnv}"],`,
      ')',
      '',
      isResponses
        ? `response = client.${fnCall}(\n    model=${JSON.stringify(ctx.modelName)},\n    input="${userMessage}",\n)\n\nprint(response.output_text)`
        : `completion = client.${fnCall}(\n    model=${JSON.stringify(ctx.modelName)},\n    messages=[\n        {"role": "user", "content": "${userMessage}"}\n    ],\n)\n\nprint(completion.choices[0].message.content)`,
    ].join('\n')
  }

  if (lang === 'typescript') {
    return [
      `import OpenAI from 'openai'`,
      '',
      `const client = new OpenAI({`,
      `  baseURL: ${JSON.stringify(`${ctx.baseUrl}/v1`)},`,
      `  apiKey: process.env.${ctx.apiKeyEnv},`,
      `})`,
      '',
      isResponses
        ? `const response = await client.${fnCall}({\n  model: ${JSON.stringify(ctx.modelName)},\n  input: '${userMessage}',\n})\n\nconsole.log(response.output_text)`
        : `const completion = await client.${fnCall}({\n  model: ${JSON.stringify(ctx.modelName)},\n  messages: [{ role: 'user', content: '${userMessage}' }],\n})\n\nconsole.log(completion.choices[0].message.content)`,
    ].join('\n')
  }

  return [
    `const response = await fetch(${JSON.stringify(url)}, {`,
    `  method: 'POST',`,
    `  headers: {`,
    `    Authorization: \`Bearer \${process.env.${ctx.apiKeyEnv}}\`,`,
    `    'Content-Type': 'application/json',`,
    `  },`,
    `  body: JSON.stringify(${bodyJson}),`,
    `})`,
    '',
    `const data = await response.json()`,
    `console.log(data)`,
  ].join('\n')
}

function buildAnthropicSample(lang: Lang, ctx: SampleContext): string {
  const url = `${ctx.baseUrl}${ctx.endpointPath}`
  const userMessage = 'Explain quantum entanglement in one paragraph.'

  if (lang === 'curl') {
    const body = JSON.stringify(
      {
        model: ctx.modelName,
        max_tokens: 1024,
        messages: [{ role: 'user', content: userMessage }],
      },
      null,
      2
    )
    return [
      `curl ${shellArgument(url)} \\`,
      `  -H "x-api-key: $${ctx.apiKeyEnv}" \\`,
      `  -H "anthropic-version: 2023-06-01" \\`,
      `  -H "Content-Type: application/json" \\`,
      `  -d ${shellArgument(body)}`,
    ].join('\n')
  }
  if (lang === 'python') {
    return [
      'import os',
      'import anthropic',
      '',
      'client = anthropic.Anthropic(',
      `    base_url=${JSON.stringify(ctx.baseUrl)},`,
      `    api_key=os.environ["${ctx.apiKeyEnv}"],`,
      ')',
      '',
      `message = client.messages.create(`,
      `    model=${JSON.stringify(ctx.modelName)},`,
      `    max_tokens=1024,`,
      `    messages=[{"role": "user", "content": "${userMessage}"}],`,
      ')',
      '',
      'print(message.content[0].text)',
    ].join('\n')
  }
  if (lang === 'typescript') {
    return [
      `import Anthropic from '@anthropic-ai/sdk'`,
      '',
      `const client = new Anthropic({`,
      `  baseURL: ${JSON.stringify(ctx.baseUrl)},`,
      `  apiKey: process.env.${ctx.apiKeyEnv},`,
      `})`,
      '',
      `const message = await client.messages.create({`,
      `  model: ${JSON.stringify(ctx.modelName)},`,
      `  max_tokens: 1024,`,
      `  messages: [{ role: 'user', content: '${userMessage}' }],`,
      `})`,
      '',
      `console.log(message.content[0].text)`,
    ].join('\n')
  }
  return [
    `const response = await fetch(${JSON.stringify(url)}, {`,
    `  method: 'POST',`,
    `  headers: {`,
    `    'x-api-key': process.env.${ctx.apiKeyEnv},`,
    `    'anthropic-version': '2023-06-01',`,
    `    'Content-Type': 'application/json',`,
    `  },`,
    `  body: JSON.stringify({`,
    `    model: ${JSON.stringify(ctx.modelName)},`,
    `    max_tokens: 1024,`,
    `    messages: [{ role: 'user', content: '${userMessage}' }],`,
    `  }),`,
    `})`,
    '',
    `const data = await response.json()`,
    `console.log(data.content[0].text)`,
  ].join('\n')
}

function buildGeminiSample(lang: Lang, ctx: SampleContext): string {
  const url = `${ctx.baseUrl}${ctx.endpointPath}`
  const body = JSON.stringify(
    {
      contents: [
        {
          role: 'user',
          parts: [{ text: 'Explain quantum entanglement in one paragraph.' }],
        },
      ],
    },
    null,
    2
  )
  if (lang === 'curl') {
    return [
      `curl ${shellArgument(url)} \\`,
      `  -H "x-goog-api-key: $${ctx.apiKeyEnv}" \\`,
      `  -H "Content-Type: application/json" \\`,
      `  -d ${shellArgument(body)}`,
    ].join('\n')
  }
  if (lang === 'python') {
    return [
      'import os',
      'import requests',
      '',
      `response = requests.post(${JSON.stringify(url)},`,
      `    headers={"x-goog-api-key": os.environ["${ctx.apiKeyEnv}"]},`,
      `    json=${body.replaceAll('\n', '\n    ')},`,
      ')',
      'response.raise_for_status()',
      'print(response.json())',
    ].join('\n')
  }
  return [
    `const apiKey = process.env.${ctx.apiKeyEnv}`,
    `if (!apiKey) throw new Error('Missing ${ctx.apiKeyEnv}')`,
    `const response = await fetch(${JSON.stringify(url)}, {`,
    `  method: 'POST',`,
    `  headers: { 'Content-Type': 'application/json', 'x-goog-api-key': apiKey },`,
    `  body: JSON.stringify(${body.replaceAll('\n', '\n  ')}),`,
    '})',
    'console.log(await response.json())',
  ].join('\n')
}

function buildEmbeddingSample(lang: Lang, ctx: SampleContext): string {
  const url = `${ctx.baseUrl}${ctx.endpointPath}`
  const text = 'The food was delicious and the waiter…'

  if (lang === 'curl') {
    const body = JSON.stringify({ model: ctx.modelName, input: text }, null, 2)
    return [
      `curl ${shellArgument(url)} \\`,
      `  -H "Authorization: Bearer $${ctx.apiKeyEnv}" \\`,
      `  -H "Content-Type: application/json" \\`,
      `  -d ${shellArgument(body)}`,
    ].join('\n')
  }
  if (lang === 'python') {
    return [
      'import os',
      'from openai import OpenAI',
      '',
      `client = OpenAI(base_url=${JSON.stringify(`${ctx.baseUrl}/v1`)}, api_key=os.environ["${ctx.apiKeyEnv}"])`,
      '',
      'response = client.embeddings.create(',
      `    model=${JSON.stringify(ctx.modelName)},`,
      `    input="${text}",`,
      ')',
      '',
      'print(response.data[0].embedding[:8])',
    ].join('\n')
  }
  if (lang === 'typescript') {
    return [
      `import OpenAI from 'openai'`,
      '',
      `const client = new OpenAI({`,
      `  baseURL: ${JSON.stringify(`${ctx.baseUrl}/v1`)},`,
      `  apiKey: process.env.${ctx.apiKeyEnv},`,
      `})`,
      '',
      `const response = await client.embeddings.create({`,
      `  model: ${JSON.stringify(ctx.modelName)},`,
      `  input: '${text}',`,
      `})`,
      '',
      `console.log(response.data[0].embedding.slice(0, 8))`,
    ].join('\n')
  }
  return [
    `const response = await fetch(${JSON.stringify(url)}, {`,
    `  method: 'POST',`,
    `  headers: {`,
    `    Authorization: \`Bearer \${process.env.${ctx.apiKeyEnv}}\`,`,
    `    'Content-Type': 'application/json',`,
    `  },`,
    `  body: JSON.stringify({`,
    `    model: ${JSON.stringify(ctx.modelName)},`,
    `    input: '${text}',`,
    `  }),`,
    `})`,
    '',
    `const data = await response.json()`,
    `console.log(data.data[0].embedding.slice(0, 8))`,
  ].join('\n')
}

function buildSample(lang: Lang, ctx: SampleContext): string {
  const endpointType = ctx.endpointType
  if (endpointType === 'anthropic') return buildAnthropicSample(lang, ctx)
  if (endpointType === 'gemini') return buildGeminiSample(lang, ctx)
  if (endpointType === 'embeddings') {
    return buildEmbeddingSample(lang, ctx)
  }
  return buildChatSample(lang, ctx)
}

// ---------------------------------------------------------------------------
// Code samples section
// ---------------------------------------------------------------------------

const mediaReferences = {
  Image: {
    operation: 'openai-image',
    base: '/v1/images',
    create: ['/generations', '/edits'],
  },
  Video: { operation: 'openai-video', base: '/v1/videos', create: [''] },
  Audio: {
    operation: 'audio',
    base: '/v1/audio',
    create: ['/generations', '/speech', '/transcriptions', '/translations'],
  },
  Music: { operation: 'music', base: '/v1/music', create: [''] },
  '3D': { operation: 'openai-3d', base: '/v1/3d', create: [''] },
}
const textReferences = new Map([
  ['openai', 'openai-chat'],
  ['openai-response', 'openai-responses'],
  ['anthropic', 'anthropic-messages'],
  ['gemini', 'google-gemini'],
])

export function ModelDetailsApi(props: {
  model: PricingModel
  endpointMap: Record<string, { path?: string; method?: string }>
}) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const baseUrl = getGatewayAddress(status)
  const endpoints = useMemo(
    () =>
      (props.model.supported_endpoint_types ?? []).flatMap((type) => {
        const path = props.endpointMap[type]?.path
        if (!path || (!textReferences.has(type) && type !== 'embeddings')) {
          return []
        }
        return [
          {
            type,
            path: replaceModelInPath(
              path,
              encodeURIComponent(props.model.model_name)
            ),
          },
        ]
      }),
    [props.model, props.endpointMap]
  )
  const [endpointType, setEndpointType] = useState('')
  const [lang, setLang] = useState<Lang>('curl')
  const activeEndpoint =
    endpoints.find((item) => item.type === endpointType) ?? endpoints[0]
  const category = getModelCategory(props.model)
  const media =
    category === 'Text' || category === 'Embeddings'
      ? null
      : mediaReferences[category]
  const operation =
    media?.operation ??
    textReferences.get(activeEndpoint?.type) ??
    'quick-start'
  const docsUrl = getDocumentationUrl(status)
  const docs = docsUrl && (
    <DocumentationLink
      href={docsUrl}
      operation={operation}
      className={cn(buttonVariants({ variant: 'outline' }), 'h-9 px-3')}
    >
      {t('API Reference')}
      <ArrowUpRight aria-hidden='true' />
    </DocumentationLink>
  )

  if (media) {
    const routes = [
      ...media.create.map((suffix) => ({
        method: 'POST',
        path: media.base + suffix,
      })),
      { method: 'GET', path: `${media.base}/{id}` },
      { method: 'GET', path: `${media.base}/{id}/content` },
    ]
    return (
      <section className='bg-card flex min-w-0 flex-col items-start gap-4 rounded-2xl border p-4 shadow-xs'>
        <p className='text-muted-foreground text-sm'>
          {t('Create a task, poll its status, then download the result.')}
        </p>
        <ul className='w-full divide-y'>
          {routes.map(({ method, path }) => (
            <li
              className='flex w-full min-w-0 items-center gap-3 py-2'
              key={path}
            >
              <span
                className={cn(
                  'w-10 shrink-0 font-mono text-xs font-semibold',
                  method === 'POST'
                    ? 'text-brand-accent-ink'
                    : 'text-muted-foreground'
                )}
              >
                {method}
              </span>
              <code className='min-w-0 flex-1 text-sm wrap-anywhere'>
                {path}
              </code>
              <CopyButton
                value={baseUrl + path}
                className='text-muted-foreground hover:text-brand-accent-ink size-10 rounded-xl sm:size-9'
                aria-label={`${t('Copy')} ${path}`}
              />
            </li>
          ))}
        </ul>
        {docs}
      </section>
    )
  }
  if (!activeEndpoint) return docs

  const apiKeyEnv = 'NEW_API_KEY'
  const mediaPath = Object.values(mediaReferences).some(
    ({ base }) =>
      activeEndpoint.path === base || activeEndpoint.path.startsWith(`${base}/`)
  )
  const code = mediaPath
    ? null
    : buildSample(lang, {
        baseUrl,
        apiKeyEnv,
        modelName: props.model.model_name,
        endpointType: activeEndpoint.type,
        endpointPath: activeEndpoint.path,
      })

  return (
    <section className='flex min-w-0 flex-col gap-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <h3 className='flex items-center gap-2 text-sm font-semibold'>
          <ScrollText
            aria-hidden='true'
            className='text-brand-accent-ink size-4'
          />
          {t('Code samples')}
        </h3>
        {docs}
      </div>
      <div className='flex min-w-0 flex-wrap items-center gap-2'>
        {endpoints.length > 1 && (
          <Tabs
            value={activeEndpoint.type}
            onValueChange={setEndpointType}
            className='max-w-full overflow-x-auto'
          >
            <TabsList
              aria-label={t('Endpoints')}
              className='bg-muted/50 gap-1 p-1 group-data-horizontal/tabs:h-auto'
            >
              {endpoints.map((ep) => (
                <TabsTrigger
                  key={ep.type}
                  value={ep.type}
                  className='data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-10 rounded-lg px-3 text-[13px] sm:h-9'
                >
                  {ep.type}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        )}
        {code && (
          <Tabs
            value={lang}
            onValueChange={(v) => setLang(v as Lang)}
            className='ms-auto max-w-full overflow-x-auto'
          >
            <TabsList
              aria-label={t('Select Language')}
              className='bg-muted/50 gap-1 p-1 group-data-horizontal/tabs:h-auto'
            >
              {(Object.keys(LANG_LABELS) as Lang[]).map((l) => (
                <TabsTrigger
                  key={l}
                  value={l}
                  className='data-active:text-brand-accent-ink dark:data-active:text-brand-accent-ink h-10 rounded-lg px-3 text-[13px] sm:h-9'
                >
                  {LANG_LABELS[l]}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        )}
      </div>
      {code ? (
        <>
          <CodeBlock
            key={code}
            className='my-0 rounded-2xl'
            showToolbar
            title={activeEndpoint.path}
            code={code}
            language={LANG_HIGHLIGHT[lang]}
          >
            <CodeBlockCopyButton />
          </CodeBlock>
          <p className='text-muted-foreground text-xs'>
            {t('Set {{variable}} to your gateway API key.', {
              variable: apiKeyEnv,
            })}
          </p>
        </>
      ) : (
        <Alert>
          <TriangleAlert aria-hidden />
          <AlertDescription>
            {t(
              'The configured path {{path}} is for media tasks. A text example cannot be generated for this protocol.',
              { path: activeEndpoint.path }
            )}
          </AlertDescription>
        </Alert>
      )}
    </section>
  )
}

export { Zap as ApiTabIcon }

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
import {
  ArrowUpRight,
  AudioLines,
  CodeXml,
  Image as ImageIcon,
  MessageSquareText,
  Music2,
  Video,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { DocumentationLink } from '@/components/documentation-link'
import { Button } from '@/components/ui/button'

import { GatewayChip } from './gateway-chip'

// The six keys and their traces use the same 720 × 480 coordinate system.
// Each route uses an operation ID from the built-in API reference.
const ports = [
  {
    operation: 'openai-chat',
    icon: MessageSquareText,
    path: '/v1/chat/completions',
    x: 173,
    y: 81,
    trace: 'M173 81v37q0 8 8 13l113 65',
  },
  {
    operation: 'openai-image',
    icon: ImageIcon,
    path: '/v1/images/generations',
    x: 82,
    y: 224,
    trace: 'M82 224l59 34q8 5 17 0l88-51',
  },
  {
    operation: 'openai-video',
    icon: Video,
    path: '/v1/videos',
    x: 147,
    y: 381,
    trace: 'M147 381l135-78',
  },
  {
    operation: 'openai-responses',
    icon: CodeXml,
    path: '/v1/responses',
    x: 547,
    y: 81,
    trace: 'M547 81v37q0 8-8 13l-113 65',
  },
  {
    operation: 'audio',
    icon: AudioLines,
    path: '/v1/audio/generations',
    x: 638,
    y: 224,
    trace: 'M638 224l-59 34q-8 5-17 0l-88-51',
  },
  {
    operation: 'music',
    icon: Music2,
    path: '/v1/music',
    x: 573,
    y: 381,
    trace: 'M573 381l-135-78',
  },
]

export function NetworkTopology(props: { docsUrl?: string }) {
  const { t } = useTranslation()
  const [active, setActive] = useState(ports[0])
  const labels: Record<string, string> = {
    'openai-chat': t('Chat'),
    'openai-responses': t('Responses API'),
    'openai-image': t('Image'),
    'openai-video': t('Video'),
    audio: t('Audio'),
    music: t('Music'),
  }
  const endpoint = (
    <>
      <span className='text-brand-accent-ink font-semibold'>POST</span>
      <code key={active.operation} className='discovery-endpoint wrap-anywhere'>
        {active.path}
      </code>
      {props.docsUrl && (
        <ArrowUpRight
          aria-hidden='true'
          className='size-4 shrink-0 motion-safe:transition-transform motion-safe:group-hover/endpoint:translate-x-0.5 motion-safe:group-hover/endpoint:-translate-y-0.5'
        />
      )}
    </>
  )
  return (
    <div className='gateway-map relative isolate mx-auto w-full max-w-[44rem]'>
      <div
        className='relative aspect-[3/2]'
        role='group'
        aria-label={t('API endpoints')}
      >
        <svg
          viewBox='0 0 720 480'
          aria-hidden='true'
          className='absolute inset-0 size-full overflow-visible'
        >
          <defs>
            <pattern
              id='gateway-grid'
              width='48'
              height='27.72'
              patternUnits='userSpaceOnUse'
            >
              <path
                d='M0 0 48 27.72M0 27.72 48 0'
                stroke='currentColor'
                strokeWidth='.65'
                fill='none'
                opacity='.08'
              />
              <circle
                cx='24'
                cy='13.86'
                r='1.25'
                fill='currentColor'
                opacity='.2'
              />
            </pattern>
            <g
              id='gateway-lanes'
              fill='none'
              stroke='currentColor'
              strokeWidth='1.2'
            >
              <path d='M-52 119 128 223q10 6 20 0L278 148M-65 102 128 213q10 6 20 0L278 138M-78 29 124 146q8 5 8 13v15q0 8 8 13l20 12' />
              <path d='M-50 396 121 297q8-5 16 0l14 8q8 5 16 0l88-51M-43 431 278 246M-9 422 278 256M134 494 278 411q8-4 8-12v-31q0-8 8-12l58-33M173 485l122-70q8-4 8-12v-30q0-8 8-12l47-27' />
              <path d='M358 134 209 48M345 108 196 22M129 65 2-8M323 411 200 482M66 265l-89 51' />
              <g fill='var(--background)' strokeWidth='2'>
                <circle cx='160' cy='199' r='3' />
                <circle cx='209' cy='48' r='3' />
                <circle cx='66' cy='265' r='3' />
                <circle cx='323' cy='411' r='3' />
              </g>
            </g>
          </defs>
          <g className='gateway-map__grid'>
            <rect
              x='-160'
              y='-100'
              width='1040'
              height='680'
              fill='url(#gateway-grid)'
            />
            <g opacity='.28'>
              <use href='#gateway-lanes' />
              <use
                href='#gateway-lanes'
                transform='translate(720 0) scale(-1 1)'
              />
            </g>
          </g>
          {ports.map((port) => (
            <g key={port.operation} fill='none' strokeLinecap='round'>
              <path
                d={port.trace}
                stroke='currentColor'
                strokeOpacity='.18'
                strokeWidth='5'
              />
              <path
                d={port.trace}
                stroke='var(--gateway-signal)'
                strokeOpacity={port === active ? 1 : 0.55}
                strokeWidth={port === active ? 2 : 1.25}
              />
              {port === active && (
                <path
                  key={port.operation}
                  className='gateway-map__pulse'
                  d={port.trace}
                  pathLength='100'
                  stroke='var(--gateway-signal)'
                  strokeWidth='5'
                  strokeDasharray='6 100'
                />
              )}
            </g>
          ))}
          <GatewayChip />
        </svg>
        {ports.map((port) => (
          <Button
            key={port.operation}
            variant='ghost'
            size='icon'
            className='gateway-port absolute aspect-square h-auto w-[11.5%] min-w-11 -translate-1/2 rounded-[23%] p-0 focus-visible:ring-offset-4'
            aria-pressed={port === active}
            aria-label={labels[port.operation]}
            title={labels[port.operation]}
            onClick={() => setActive(port)}
            style={{
              left: `${(port.x / 720) * 100}%`,
              top: `${(port.y / 480) * 100}%`,
            }}
          >
            <port.icon
              aria-hidden='true'
              strokeWidth={1.8}
              className='size-1/2'
            />
          </Button>
        ))}
      </div>
      <div
        className='relative mt-2 flex justify-center font-mono text-xs sm:mt-0 sm:text-[13px]'
        role='status'
      >
        {!props.docsUrl && (
          <span className='inline-flex items-center gap-2'>{endpoint}</span>
        )}
        {props.docsUrl && (
          <DocumentationLink
            className='gateway-route group/endpoint focus-visible:ring-ring/60 min-h-11 max-w-full shadow-xs focus-visible:ring-2 motion-reduce:transition-none'
            href={props.docsUrl}
            operation={active.operation}
          >
            {endpoint}
          </DocumentationLink>
        )}
      </div>
    </div>
  )
}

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
import { Link, useNavigate } from '@tanstack/react-router'
import { ArrowUp, BookOpen, KeyRound } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  PromptInput,
  PromptInputFooter,
  PromptInputSubmit,
  PromptInputTextarea,
  type PromptInputMessage,
} from '@/components/ai-elements/prompt-input'
import { Button } from '@/components/ui/button'
import { setPendingHomePrompt } from '@/features/playground/lib/storage/prompt-handoff'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import type { PricingVendor } from '@/features/pricing/types'
import { useStatus } from '@/hooks/use-status'
import { getLobeIcon } from '@/lib/lobe-icon'
import { isSidebarModuleEnabled } from '@/lib/nav-modules'

export function Hero() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { status } = useStatus()
  const docsUrl =
    (status?.docs_link as string | undefined) || 'https://docs.newapi.pro'
  const { vendors } = usePricingData()
  const enabled = isSidebarModuleEnabled('chat', 'playground', status)
  const [text, setText] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const featuredVendors = vendors.slice(0, 4)

  async function handleSubmit(message: PromptInputMessage) {
    const prompt = message.text?.trim()
    if (!enabled || submitting || !prompt) return

    setSubmitting(true)
    setError('')
    try {
      setPendingHomePrompt(prompt)
      await navigate({ to: '/playground' })
    } catch {
      setPendingHomePrompt('')
      setError(t('Unable to open chat'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className='home-topology relative isolate flex min-h-svh flex-col overflow-hidden px-4 pt-24 pb-10 sm:px-6 lg:px-8'>
      <NetworkTopology vendors={featuredVendors} />
      <div className='relative z-10 mx-auto flex w-full max-w-6xl flex-1 flex-col items-center justify-center pb-12 text-center'>
        <h1 className='text-[clamp(2.5rem,4.5vw,4.5rem)] leading-[1.1] font-medium tracking-[-0.04em] text-balance'>
          <span className='block'>{t('Think clearly.')}</span>
        </h1>
        <p className='text-muted-foreground mt-5 max-w-xl text-[clamp(1rem,1.25vw,1.125rem)] leading-relaxed text-balance'>
          {t(
            'An AI workspace that structures your reasoning, not just your answers.'
          )}
        </p>
        <div className='relative mt-8 w-full max-w-[52rem] sm:mt-10'>
          <PromptInput
            className='relative w-full'
            groupClassName='home-prompt rounded-[20px] transition-colors has-disabled:opacity-100 motion-reduce:transition-none'
            maxFiles={0}
            onError={() => setError(t('Enter text only.'))}
            onSubmit={handleSubmit}
          >
            <PromptInputTextarea
              aria-label={t('Ask anything')}
              aria-describedby='home-agent-status'
              className='min-h-28 px-5 py-5 break-words sm:px-7 sm:py-6 sm:text-base'
              disabled={!enabled}
              placeholder={t('Break down a decision, problem, or idea…')}
              value={text}
              onChange={(event) => {
                setText(event.currentTarget.value)
                setError('')
              }}
            />
            <PromptInputFooter className='px-4 pb-4 sm:px-5 sm:pb-5'>
              <span
                id='home-agent-status'
                className='text-muted-foreground text-xs sm:text-sm'
              >
                {enabled
                  ? t('Continue in Playground')
                  : t('Playground is disabled')}
              </span>
              <PromptInputSubmit
                aria-label={t('Continue in Playground')}
                className='size-11 rounded-full bg-[#141414] text-white hover:bg-[#1d1d1d]'
                disabled={!enabled || submitting || !text.trim()}
              >
                <ArrowUp aria-hidden='true' />
              </PromptInputSubmit>
            </PromptInputFooter>
          </PromptInput>
          {error && (
            <p role='alert' className='mt-3 text-left text-sm text-rose-300'>
              {error}
            </p>
          )}
          <div className='mt-5 flex flex-wrap justify-center gap-3'>
            <Button size='lg' render={<Link to='/keys' />}>
              <KeyRound data-icon='inline-start' />
              {t('Get API Key')}
            </Button>
            <Button
              size='lg'
              variant='outline'
              render={
                <a href={docsUrl} target='_blank' rel='noopener noreferrer' />
              }
            >
              <BookOpen data-icon='inline-start' />
              {t('Quick Integration')}
            </Button>
          </div>
        </div>
      </div>
      {vendors.length > 0 && (
        <div
          role='region'
          aria-label={t('Connected providers')}
          className='home-provider-marquee relative z-10 mx-auto w-full max-w-5xl overflow-hidden py-3'
        >
          <div className='home-provider-track flex w-max'>
            {[false, true].map((isDuplicate) => (
              <div
                key={String(isDuplicate)}
                aria-hidden={isDuplicate}
                className='flex shrink-0 items-center gap-3 pr-3 sm:gap-5 sm:pr-5'
              >
                {vendors.map((vendor) => (
                  <div
                    key={vendor.id}
                    className='text-muted-foreground/75 bg-card/35 border-border/50 flex shrink-0 items-center gap-2.5 rounded-full border px-4 py-2.5 text-sm font-medium'
                  >
                    <span className='flex size-5 items-center justify-center'>
                      {vendor.icon ? (
                        getLobeIcon(vendor.icon, 20)
                      ) : (
                        <span className='text-xs font-semibold'>
                          {vendor.name.slice(0, 1)}
                        </span>
                      )}
                    </span>
                    <span>{vendor.name}</span>
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>
      )}
    </section>
  )
}

interface NetworkTopologyProps {
  vendors: PricingVendor[]
}

interface TopologyPoint {
  id: number
  x: number
  y: number
  radius: number
}

function createTopologyPoints(): TopologyPoint[] {
  let seed = 17031
  const random = () => {
    seed = (seed * 48271) % 2147483647
    return seed / 2147483647
  }

  return Array.from({ length: 68 }, (_, index) => {
    const radiusRoll = random()
    let radius = 1.35
    if (radiusRoll > 0.87) radius = 3.2
    else if (radiusRoll > 0.44) radius = 2

    return {
      x: 24 + random() * 952,
      y: 24 + random() * 652,
      radius,
      id: index,
    }
  })
}

const TOPOLOGY_POINTS = createTopologyPoints()

function NetworkTopology(props: NetworkTopologyProps) {
  const edges = TOPOLOGY_POINTS.flatMap((point, pointIndex) => {
    const nearest = TOPOLOGY_POINTS.map((candidate, candidateIndex) => ({
      candidate,
      candidateIndex,
      distance: Math.hypot(point.x - candidate.x, point.y - candidate.y),
    }))
      .filter(({ candidateIndex, distance }) => {
        return candidateIndex > pointIndex && distance < 192
      })
      .sort((left, right) => left.distance - right.distance)
      .slice(0, 2)

    return nearest.map(({ candidate, candidateIndex }) => ({
      from: point,
      to: candidate,
      key: `${pointIndex}-${candidateIndex}`,
    }))
  })
  const labeledPoints = [5, 19, 42, 60]

  return (
    <div aria-hidden='true' className='home-topology__canvas'>
      <svg
        className='home-topology__graph'
        viewBox='0 0 1000 700'
        preserveAspectRatio='xMidYMid slice'
      >
        <defs>
          <radialGradient id='topology-fade'>
            <stop offset='0%' stopColor='white' stopOpacity='.9' />
            <stop offset='62%' stopColor='white' stopOpacity='.42' />
            <stop offset='100%' stopColor='black' stopOpacity='0' />
          </radialGradient>
          <mask id='topology-mask'>
            <rect width='1000' height='700' fill='url(#topology-fade)' />
          </mask>
        </defs>
        <g className='home-topology__edges' mask='url(#topology-mask)'>
          {edges.map((edge) => (
            <line
              key={edge.key}
              x1={edge.from.x}
              y1={edge.from.y}
              x2={edge.to.x}
              y2={edge.to.y}
            />
          ))}
        </g>
        <g className='home-topology__points' mask='url(#topology-mask)'>
          {TOPOLOGY_POINTS.map((point, index) => (
            <circle
              key={point.id}
              cx={point.x}
              cy={point.y}
              r={point.radius}
              className={index % 9 === 0 ? 'is-bright' : undefined}
            />
          ))}
        </g>
        <g className='home-topology__packets' mask='url(#topology-mask)'>
          {edges
            .filter((_, index) => index % 19 === 0)
            .map((edge, index) => (
              <circle key={edge.key} r='2'>
                <animateMotion
                  dur={`${6 + index * 0.8}s`}
                  begin={`${index * 1.3}s`}
                  repeatCount='indefinite'
                  path={`M ${edge.from.x} ${edge.from.y} L ${edge.to.x} ${edge.to.y}`}
                />
              </circle>
            ))}
        </g>
      </svg>
      {props.vendors.map((vendor, index) => {
        const point = TOPOLOGY_POINTS[labeledPoints[index]]
        return (
          <div
            key={vendor.id}
            className='home-topology__provider'
            style={{
              left: `${(point.x / 1000) * 100}%`,
              top: `${(point.y / 700) * 100}%`,
            }}
          >
            <span className='home-topology__provider-icon'>
              {vendor.icon ? (
                getLobeIcon(vendor.icon, 15)
              ) : (
                <span>{vendor.name.slice(0, 1)}</span>
              )}
            </span>
            <span>{vendor.name}</span>
          </div>
        )
      })}
    </div>
  )
}

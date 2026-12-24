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
import { useId } from 'react'

import { cn } from '@/lib/utils'

import { MOULI_MASCOT_HEAD_PATH } from './mouli-mascot-logo'
import './mouli-orb.css'

export type MouliOrbState = 'idle' | 'work' | 'done'

export type MouliOrbProps = {
  size: number
  state?: MouliOrbState
  className?: string
}

export function MouliOrb(props: MouliOrbProps) {
  const uid = useId().replaceAll(':', '')
  const state = props.state ?? 'idle'
  const bgGradId = `mouli-orb-bg-${uid}`
  const workGradId = `mouli-orb-work-${uid}`
  const doneGradId = `mouli-orb-done-${uid}`

  return (
    <span
      data-slot='mouli-orb'
      data-state={state}
      className={cn('mouli-orb', `is-${state}`, props.className)}
      style={{ width: props.size, height: props.size }}
      aria-hidden='true'
    >
      <svg viewBox='0 0 64 64' fill='none'>
        <defs>
          <linearGradient
            id={bgGradId}
            x1='12'
            y1='6'
            x2='52'
            y2='58'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='var(--mouli-orb-bg-top)' />
            <stop offset='100%' stopColor='var(--mouli-orb-bg-bottom)' />
          </linearGradient>
          <linearGradient
            id={workGradId}
            x1='6'
            y1='6'
            x2='58'
            y2='58'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#e8a87c' />
            <stop offset='50%' stopColor='#d9854f' />
            <stop offset='100%' stopColor='#fbbf24' />
          </linearGradient>
          <linearGradient
            id={doneGradId}
            x1='58'
            y1='6'
            x2='6'
            y2='58'
            gradientUnits='userSpaceOnUse'
          >
            <stop offset='0%' stopColor='#f3be99' />
            <stop offset='50%' stopColor='#e8a87c' />
            <stop offset='100%' stopColor='#6ee7b7' />
          </linearGradient>
        </defs>

        <circle
          className='mouli-orb-shell'
          cx='32'
          cy='32'
          r='28.5'
          fill={`url(#${bgGradId})`}
        />
        <path className='mouli-orb-sheen' d='M 16 14 A 24 24 0 0 1 48 14' />

        <circle
          className='mouli-orb-ambient-ring'
          cx='32'
          cy='32'
          r='29'
          stroke={`url(#${workGradId})`}
          strokeDasharray='34 44 18 86'
        />
        <circle
          className='mouli-orb-work-ring'
          cx='32'
          cy='32'
          r='29.4'
          stroke={`url(#${workGradId})`}
        />
        <circle
          className='mouli-orb-done-ring'
          cx='32'
          cy='32'
          r='29.2'
          stroke={`url(#${doneGradId})`}
        />

        <g className='mouli-orb-mascot'>
          <g transform='translate(13.5 13.5) scale(0.37)'>
            <path d={MOULI_MASCOT_HEAD_PATH} fill='currentColor' />
            <g className='mouli-orb-eyes' fill='currentColor'>
              <rect x='37.89' y='73.39' width='8.69' height='13.09' rx='4.35' />
              <rect x='53.42' y='73.39' width='8.69' height='13.09' rx='4.35' />
            </g>
            <g className='mouli-orb-play'>
              <path
                d='M 44.8 73.1 L 57.9 79.9 L 44.8 86.7 Z'
                fill={`url(#${workGradId})`}
                stroke={`url(#${workGradId})`}
                strokeWidth='2.4'
                strokeLinejoin='round'
              />
            </g>
            <g className='mouli-orb-smile'>
              <path
                d='M 37.6 82.8 Q 42.2 74.6 46.8 82.8'
                stroke='currentColor'
                strokeWidth='3.8'
                strokeLinecap='round'
                fill='none'
              />
              <path
                d='M 53.2 82.8 Q 57.8 74.6 62.4 82.8'
                stroke='currentColor'
                strokeWidth='3.8'
                strokeLinecap='round'
                fill='none'
              />
            </g>
          </g>
        </g>

        <g className='mouli-orb-spark'>
          <path
            d='M 51 8.5 L 52.3 12.7 L 56.5 14 L 52.3 15.3 L 51 19.5 L 49.7 15.3 L 45.5 14 L 49.7 12.7 Z'
            fill={`url(#${doneGradId})`}
          />
        </g>
      </svg>
    </span>
  )
}

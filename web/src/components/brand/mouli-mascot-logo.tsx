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
import { useState } from 'react'

import { DEFAULT_LOGO } from '@/lib/constants'
import { cn } from '@/lib/utils'

import './mouli-orb.css'

/** Optically centered, bilaterally symmetric vector silhouette of the MouliMouli mascot. */
export const MOULI_MASCOT_HEAD_PATH =
  'M 50.00 42.43 C 45.31 36.96 38.87 33.06 29.10 32.67 C 23.44 32.37 22.95 22.51 27.73 13.72 C 28.03 13.04 26.27 12.84 24.02 13.33 C 11.33 16.55 5.08 25.83 5.37 33.84 C 5.47 38.13 7.23 41.46 9.67 43.80 C 6.45 48.10 4.88 53.96 4.88 61.57 C 4.88 67.14 4.88 72.51 4.88 77.29 C 4.88 82.76 9.18 86.96 14.55 86.96 C 19.92 86.96 24.22 82.76 24.22 77.29 C 24.22 72.51 24.22 67.63 24.22 63.23 C 24.22 57.28 27.73 54.44 32.62 54.44 C 39.06 54.44 44.53 62.35 50.00 64.01 C 55.47 62.35 60.94 54.44 67.38 54.44 C 72.27 54.44 75.78 57.28 75.78 63.23 C 75.78 67.63 75.78 72.51 75.78 77.29 C 75.78 82.76 80.08 86.96 85.45 86.96 C 90.82 86.96 95.12 82.76 95.12 77.29 C 95.12 72.51 95.12 67.14 95.12 61.57 C 95.12 53.96 93.55 48.10 90.33 43.80 C 92.77 41.46 94.53 38.13 94.63 33.84 C 94.92 25.83 88.67 16.55 75.98 13.33 C 73.73 12.84 71.97 13.04 72.27 13.72 C 77.05 22.51 76.56 32.37 70.90 32.67 C 61.13 33.06 54.69 36.96 50.00 42.43 Z'

type MouliLogoMarkProps = {
  className?: string
  animated?: boolean
  alt?: string
}

export function MouliLogoMark(props: MouliLogoMarkProps) {
  const animated = props.animated ?? true

  return (
    <svg
      viewBox='0 0 100 100'
      fill='none'
      xmlns='http://www.w3.org/2000/svg'
      role='img'
      aria-label={props.alt || 'MouliMouli'}
      data-slot='mouli-logo-mark'
      className={cn(
        'text-foreground block size-6 shrink-0 select-none',
        animated && 'mouli-logo-mark--animated',
        props.className
      )}
    >
      <path d={MOULI_MASCOT_HEAD_PATH} fill='currentColor' />
      <g className='mouli-logo-mark__eyes' fill='currentColor'>
        <rect x='37.89' y='73.39' width='8.69' height='13.09' rx='4.35' />
        <rect x='53.42' y='73.39' width='8.69' height='13.09' rx='4.35' />
      </g>
    </svg>
  )
}

type MouliBrandLogoProps = {
  src?: string
  alt?: string
  className?: string
  loading?: boolean
  logoLoaded?: boolean
}

export function MouliBrandLogo(props: MouliBrandLogoProps) {
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const trimmedSrc = props.src?.trim()
  const isCustomLogo =
    Boolean(trimmedSrc) &&
    trimmedSrc !== DEFAULT_LOGO &&
    failedSrc !== trimmedSrc

  if (!isCustomLogo || !trimmedSrc) {
    return (
      <MouliLogoMark
        className={cn('size-full', props.className)}
        alt={props.alt || 'MouliMouli'}
      />
    )
  }

  return (
    <img
      src={trimmedSrc}
      alt={props.alt || 'Logo'}
      className={cn(
        'size-full rounded-lg object-contain transition-opacity duration-200',
        props.loading === true && props.logoLoaded === false
          ? 'opacity-0'
          : 'opacity-100',
        props.className
      )}
      onError={() => setFailedSrc(trimmedSrc)}
    />
  )
}

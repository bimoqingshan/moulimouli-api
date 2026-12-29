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
import type { LucideIcon } from 'lucide-react'
import { useId, type ReactNode } from 'react'

import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

type StatCardTone = 'accent-1' | 'accent-2' | 'accent-3'
type StatCardSparklineVariant = 'bars' | 'line'
type StatCardDetailTone =
  | 'default'
  | 'muted'
  | 'success'
  | 'warning'
  | 'destructive'

export interface StatCardDetail {
  label: string
  value: string
  tone?: StatCardDetailTone
}

interface StatCardProps {
  title: string
  value: string | number
  compact?: boolean
  fullValue?: string
  description: string
  descriptionAtBottom?: boolean
  icon: LucideIcon
  sparkline?: number[]
  sparklineVariant?: StatCardSparklineVariant
  details?: StatCardDetail[]
  tone?: StatCardTone
  loading?: boolean
  error?: boolean
  action?: ReactNode
  iconTone?: IconBadgeTone
  sparklineLabel?: string
}

const TONE_CLASSES: Record<StatCardTone, string> = {
  'accent-1': 'from-overview-accent-1/20 to-overview-accent-1/90',
  'accent-2': 'from-overview-accent-2/20 to-overview-accent-2/90',
  'accent-3': 'from-overview-accent-3/20 to-overview-accent-3/90',
}

const LINE_TONE_CLASSES: Record<StatCardTone, string> = {
  'accent-1': 'text-overview-accent-1',
  'accent-2': 'text-overview-accent-2',
  'accent-3': 'text-overview-accent-3',
}

const ICON_TONE_BY_STAT_TONE: Record<StatCardTone, IconBadgeTone> = {
  'accent-1': 'chart-1',
  'accent-2': 'chart-2',
  'accent-3': 'chart-3',
}

const DETAIL_TONE_CLASSES: Record<StatCardDetailTone, string> = {
  default: 'text-foreground',
  muted: 'text-muted-foreground',
  success: 'text-success',
  warning: 'text-warning',
  destructive: 'text-destructive',
}

interface SparklineBucket {
  position: number
  height: number
}

function normalizeSparkline(values?: number[]): SparklineBucket[] {
  if (!values?.length) return []

  const sanitized = values.map((value) => Math.max(0, Number(value) || 0))
  const max = Math.max(...sanitized)
  if (max <= 0) {
    return sanitized.map((_, position) => ({ position, height: 0 }))
  }

  return sanitized.map((value, position) => ({
    position,
    height: (value / max) * 100,
  }))
}

function buildLineSparkline(values?: number[]) {
  if (!values?.length) return null

  const sanitized = values.map((value) => Math.max(0, Number(value) || 0))
  const width = 160
  const height = 36
  const padding = 3
  const max = Math.max(...sanitized)
  const min = Math.min(...sanitized)
  const range = max - min

  const points = sanitized.map((value, index) => {
    const x =
      sanitized.length === 1
        ? width / 2
        : (index / (sanitized.length - 1)) * width
    let normalized = 0
    if (range > 0) {
      normalized = (value - min) / range
    } else if (max > 0) {
      normalized = 0.5
    }
    const y = height - padding - normalized * (height - padding * 2)

    return { x, y }
  })

  const linePath = points
    .map((point, index) => `${index === 0 ? 'M' : 'L'} ${point.x} ${point.y}`)
    .join(' ')
  const firstPoint = points.at(0)
  const lastPoint = points.at(-1)
  if (!firstPoint || !lastPoint) return null
  const areaPath = `${linePath} L ${lastPoint.x} ${height} L ${firstPoint.x} ${height} Z`

  return {
    areaPath,
    linePath,
  }
}

function LineSparkline(props: { values?: number[]; tone: StatCardTone }) {
  const rawGradientId = useId()
  const gradientId = `stat-card-line-${rawGradientId.replaceAll(':', '')}`
  const paths = buildLineSparkline(props.values)

  if (!paths) return <div className='h-8' aria-hidden='true' />

  return (
    <div
      className={cn(
        'relative h-9 overflow-hidden @xs/stat:h-10',
        LINE_TONE_CLASSES[props.tone]
      )}
      aria-hidden='true'
    >
      <svg
        viewBox='0 0 160 36'
        preserveAspectRatio='none'
        className='size-full'
      >
        <defs>
          <linearGradient id={gradientId} x1='0' x2='0' y1='0' y2='1'>
            <stop offset='0%' stopColor='currentColor' stopOpacity='0.32' />
            <stop offset='100%' stopColor='currentColor' stopOpacity='0' />
          </linearGradient>
        </defs>
        <path d={paths.areaPath} fill={`url(#${gradientId})`} />
        <path
          d={paths.linePath}
          fill='none'
          stroke='currentColor'
          strokeLinecap='round'
          strokeLinejoin='round'
          strokeWidth='2.25'
          vectorEffect='non-scaling-stroke'
        />
      </svg>
    </div>
  )
}

function BarSparkline(props: { values?: number[]; tone: StatCardTone }) {
  const sparkline = normalizeSparkline(props.values)

  return (
    <div className='flex h-9 items-end gap-1 @xs/stat:h-10' aria-hidden='true'>
      {sparkline.map((bucket) => (
        <span
          key={bucket.position}
          className={cn(
            'flex-1 rounded-t-sm bg-linear-to-t',
            TONE_CLASSES[props.tone]
          )}
          style={{ height: `${bucket.height}%` }}
        />
      ))}
    </div>
  )
}

function StatCardDetails(props: { details: StatCardDetail[] }) {
  return (
    <div className='grid grid-cols-2 gap-2'>
      {props.details.map((detail) => (
        <div
          key={detail.label}
          className='bg-muted/40 rounded-lg border border-transparent px-2.5 py-2'
        >
          <div className='text-muted-foreground truncate text-[11px] leading-none font-medium'>
            {detail.label}
          </div>
          <div
            className={cn(
              'mt-1.5 truncate text-xs font-semibold tabular-nums',
              DETAIL_TONE_CLASSES[detail.tone ?? 'default']
            )}
            title={detail.value}
          >
            {detail.value}
          </div>
        </div>
      ))}
    </div>
  )
}

export function StatCard(props: StatCardProps) {
  const Icon = props.icon
  const tone = props.tone ?? 'accent-3'
  const iconTone = props.iconTone ?? ICON_TONE_BY_STAT_TONE[tone]
  const sparklineVariant = props.sparklineVariant ?? 'bars'
  let visualization: ReactNode
  if (props.details?.length) {
    visualization = <StatCardDetails details={props.details} />
  } else if (props.sparkline?.length) {
    visualization =
      sparklineVariant === 'line' ? (
        <LineSparkline values={props.sparkline} tone={tone} />
      ) : (
        <BarSparkline values={props.sparkline} tone={tone} />
      )
  }

  return (
    <div
      role='group'
      aria-label={props.title}
      aria-busy={props.loading}
      className='@container/stat flex h-full min-w-0 flex-col gap-3'
    >
      <div className='text-foreground/80 flex min-w-0 items-center gap-2 text-xs leading-snug font-medium @min-[12rem]/stat:text-sm'>
        <IconBadge tone={iconTone} size='stat'>
          <Icon />
        </IconBadge>
        <span className='wrap-anywhere'>{props.title}</span>
      </div>
      {props.loading ? (
        <>
          <Skeleton className='h-7 w-2/3' />
          <Skeleton className='h-3.5 w-3/4' />
        </>
      ) : (
        <>
          <div className='flex min-w-0 flex-1 flex-col gap-1.5'>
            <div
              title={props.fullValue}
              className={cn(
                'leading-tight font-semibold tracking-tight wrap-anywhere tabular-nums',
                props.compact
                  ? 'text-xl sm:text-2xl'
                  : 'text-[clamp(1.25rem,10cqi,2rem)]'
              )}
            >
              {props.error ? '—' : props.value}
            </div>
            <p
              className={cn(
                'text-muted-foreground text-xs leading-relaxed wrap-anywhere',
                props.descriptionAtBottom &&
                  'border-border/60 mt-auto border-t pt-2.5'
              )}
            >
              {props.description}
            </p>
          </div>
          {props.action}
          {visualization && (
            <div className='mt-auto flex items-end gap-2'>
              {props.sparklineLabel && (
                <span className='text-muted-foreground max-w-[45%] text-xs wrap-anywhere'>
                  {props.sparklineLabel}
                </span>
              )}
              <div className='min-w-0 flex-1'>{visualization}</div>
            </div>
          )}
        </>
      )}
    </div>
  )
}

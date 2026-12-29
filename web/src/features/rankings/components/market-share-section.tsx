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
import { VChart } from '@visactor/react-vchart'
import { PieChart } from 'lucide-react'
import { useReducedMotion } from 'motion/react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Card } from '@/components/ui/card'
import { useChartTheme } from '@/lib/use-chart-theme'
import { VCHART_OPTION } from '@/lib/vchart'

import { formatShare, formatTokens } from '../lib/format'
import type { RankingPeriod, VendorRanking, VendorShareSeries } from '../types'
import { ModelLink, VendorLink } from './entity-links'
import { RankingHistory } from './ranking-history'

/** Stable colour palette for vendors, used in both the share chart and the
 * legend dots. Falls back to a neutral palette for unknown vendors so that
 * future additions still render. */
const VENDOR_COLOURS: Record<string, string> = {
  OpenAI: '#10a37f',
  Anthropic: '#d97757',
  Google: '#4285f4',
  DeepSeek: '#7c5cff',
  Alibaba: '#ff9900',
  xAI: '#1f2937',
  Meta: '#1877f2',
  Moonshot: '#ec4899',
  Zhipu: '#06b6d4',
  Mistral: '#ff7000',
  ByteDance: '#3b82f6',
  Tencent: '#22c55e',
  MiniMax: '#a855f7',
  Cohere: '#fb923c',
  Baidu: '#ef4444',
  Others: '#94a3b8',
}

const FALLBACK_PALETTE = [
  '#0ea5e9',
  '#22c55e',
  '#a855f7',
  '#f97316',
  '#14b8a6',
  '#eab308',
  '#ec4899',
  '#84cc16',
  '#6366f1',
  '#10b981',
  '#f43f5e',
  '#0891b2',
  '#94a3b8',
]

function buildVendorColourMap(names: string[]): Record<string, string> {
  const result: Record<string, string> = Object.create(null)
  let fallbackIdx = 0
  for (const name of names) {
    if (Object.hasOwn(VENDOR_COLOURS, name)) {
      result[name] = VENDOR_COLOURS[name]
    } else {
      result[name] = FALLBACK_PALETTE[fallbackIdx % FALLBACK_PALETTE.length]
      fallbackIdx += 1
    }
  }
  return result
}

const MAX_VENDORS_IN_LIST = 12

type MarketShareSectionProps = {
  history: VendorShareSeries
  rows: VendorRanking[]
  period: RankingPeriod
}

/**
 * Combined "Market Share" card: a 100%-stacked bar chart showing each
 * vendor's slice of total token volume, paired below with a two-column
 * vendor list.
 */
export function MarketShareSection(props: MarketShareSectionProps) {
  const { t } = useTranslation()
  const { resolvedTheme, themeReady } = useChartTheme()
  const reduceMotion = useReducedMotion()
  const descriptions = {
    today: t('Token share by model author across the last 24 hours'),
    week: t('Provider token share over the past 7 days'),
    month: t('Token share by model author across the past month'),
    year: t('Token share by model author across the past year'),
  }
  const chartTextColor =
    resolvedTheme === 'dark'
      ? 'rgba(255, 255, 255, 0.68)'
      : 'rgba(15, 23, 42, 0.58)'
  const chartGridColor =
    resolvedTheme === 'dark'
      ? 'rgba(255, 255, 255, 0.12)'
      : 'rgba(15, 23, 42, 0.12)'

  const colourMap = useMemo(
    () => buildVendorColourMap(props.history.vendors.map((v) => v.name)),
    [props.history]
  )

  const orderedPoints = useMemo(() => {
    const order = new Map(
      props.history.vendors.map((v, idx) => [v.name, idx] as const)
    )
    return [...props.history.points].sort((a, b) => {
      const tsCmp = a.ts.localeCompare(b.ts)
      if (tsCmp !== 0) return tsCmp
      return (order.get(a.vendor) ?? 999) - (order.get(b.vendor) ?? 999)
    })
  }, [props.history])

  const spec = useMemo(() => {
    if (orderedPoints.length === 0) return null
    return {
      type: 'bar' as const,
      data: [{ id: 'vendor-share', values: orderedPoints }],
      xField: 'label',
      yField: 'share',
      seriesField: 'vendor',
      stack: true,
      paddingInner: 0.12,
      legends: { visible: false },
      color: { specified: colourMap },
      axes: [
        {
          orient: 'bottom',
          label: {
            style: { fill: chartTextColor, fontSize: 10 },
            autoHide: true,
            autoLimit: true,
          },
          tick: { visible: false },
        },
        {
          orient: 'left',
          min: 0,
          max: 1,
          label: {
            formatMethod: (val: number | string) =>
              `${Math.round(Number(val) * 100)}%`,
            style: { fill: chartTextColor, fontSize: 10 },
          },
          grid: {
            visible: true,
            style: { lineDash: [3, 3], stroke: chartGridColor },
          },
        },
      ],
      tooltip: {
        mark: {
          content: [
            {
              key: (datum: Record<string, unknown>) =>
                String(datum?.vendor ?? ''),
              value: (datum: Record<string, unknown>) =>
                `${(Number(datum?.share) * 100).toFixed(1)}% · ${formatTokens(Number(datum?.tokens) || 0)}`,
            },
          ],
        },
        dimension: {
          title: {
            value: (datum: Record<string, unknown>) =>
              String(datum?.label ?? ''),
          },
          content: [
            {
              key: (datum: Record<string, unknown>) =>
                String(datum?.vendor ?? ''),
              value: (datum: Record<string, unknown>) =>
                Number(datum?.share) || 0,
            },
          ],
          updateContent: (
            array: Array<{ key: string; value: string | number }>
          ) => {
            return array
              .filter((item) => Number(item.value) > 0.001)
              .sort((a, b) => Number(b.value) - Number(a.value))
              .map((item) => ({
                key: item.key,
                value: `${(Number(item.value) * 100).toFixed(1)}%`,
              }))
          },
        },
      },
      animation: !reduceMotion,
      animationAppear: { duration: 320 },
    }
  }, [chartGridColor, chartTextColor, colourMap, orderedPoints, reduceMotion])

  const visible = props.rows.slice(0, MAX_VENDORS_IN_LIST)
  return (
    <Card
      role='region'
      aria-label={t('Market Share')}
      data-card-hover='false'
      className='min-w-0 gap-0 rounded-3xl p-0 shadow-xs'
    >
      <header className='p-4 sm:p-6'>
        <h2 className='display-heading inline-flex items-center gap-2 text-xl'>
          <PieChart
            aria-hidden='true'
            className='text-brand-accent-ink size-5'
          />
          {t('Market Share')}
        </h2>
        <p className='text-muted-foreground mt-1 text-sm'>
          {descriptions[props.period]}
        </p>
      </header>
      <RankingHistory
        description={descriptions[props.period]}
        kind='vendors'
        ready={themeReady}
        series={props.history.vendors}
        colours={colourMap}
      >
        {spec && (
          <VChart
            key={`vendor-share-${resolvedTheme}-${props.period}`}
            spec={{
              ...spec,
              theme: resolvedTheme === 'dark' ? 'dark' : 'light',
              background: 'transparent',
            }}
            option={VCHART_OPTION}
          />
        )}
      </RankingHistory>
      <div className='min-w-0 border-t px-4 pt-4 pb-2 sm:px-6 sm:pt-5 sm:pb-3'>
        <header className='mb-2 flex flex-wrap items-center justify-between gap-1'>
          <h3 className='text-base font-semibold'>{t('By model author')}</h3>
          <p className='text-muted-foreground text-xs'>
            {t('Top model and share of all tokens')}
          </p>
        </header>
        {visible.length === 0 ? (
          <p className='text-muted-foreground py-4 text-sm'>
            {t('No vendor data available')}
          </p>
        ) : (
          <ol className='grid min-w-0 gap-x-8 md:grid-cols-2'>
            {visible.map((vendor) => (
              <li
                key={vendor.vendor}
                value={vendor.rank}
                className='border-border/65 focus-within:bg-muted/45 hover:bg-muted/45 -mx-2 flex min-w-0 items-center gap-2.5 border-t px-2 py-3 motion-safe:transition-colors sm:gap-3'
              >
                <span className='bg-muted text-muted-foreground grid size-7 shrink-0 place-items-center rounded-lg text-xs font-semibold tabular-nums'>
                  {vendor.rank}
                </span>
                <div className='min-w-0 flex-1 space-y-0.5'>
                  <VendorLink
                    vendor={vendor.vendor}
                    className='block w-fit text-sm font-semibold'
                  />
                  {vendor.top_model && (
                    <ModelLink
                      modelName={vendor.top_model}
                      className='text-muted-foreground block w-fit text-xs'
                    />
                  )}
                </div>
                <div className='shrink-0 text-right tabular-nums'>
                  <div className='text-sm font-semibold'>
                    {formatShare(vendor.share)}
                  </div>
                  <div className='text-muted-foreground text-xs'>
                    {formatTokens(vendor.total_tokens)} {t('tokens')}
                  </div>
                </div>
              </li>
            ))}
          </ol>
        )}
      </div>
    </Card>
  )
}

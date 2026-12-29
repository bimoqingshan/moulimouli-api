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
import { BarChart3, Trophy } from 'lucide-react'
import { useReducedMotion } from 'motion/react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Card } from '@/components/ui/card'
import { useChartTheme } from '@/lib/use-chart-theme'
import { VCHART_OPTION } from '@/lib/vchart'

import { formatTokens } from '../lib/format'
import type { ModelHistorySeries, ModelRanking, RankingPeriod } from '../types'
import { ModelLeaderboard } from './model-leaderboard'
import { RankingHistory } from './ranking-history'

const MODEL_COLOURS = [
  '#f2662b',
  '#278d89',
  '#5479b9',
  '#e6a136',
  '#b76d92',
  '#748b51',
  '#7c66ad',
  '#4698b7',
  '#a55b3c',
  '#d96562',
]

const TOOLTIP_MAX_ROWS = 10

type ModelsSectionProps = {
  history: ModelHistorySeries
  rows: ModelRanking[]
  period: RankingPeriod
}

/**
 * Combined "Top Models" card: a stacked bar chart showing token usage by
 * model over time, paired below with a two-column LLM Leaderboard. The
 * chart anchors the eye while the leaderboard provides the detailed key.
 */
export function ModelsSection(props: ModelsSectionProps) {
  const { t } = useTranslation()
  const { resolvedTheme, themeReady } = useChartTheme()
  const reduceMotion = useReducedMotion()
  const descriptions = {
    today: t('Hourly token usage by model across the last 24 hours'),
    week: t('Daily token usage by model over the past 7 days'),
    month: t('Daily token usage by model across the past month'),
    year: t('Weekly token usage by model across the past year'),
  }
  const colours = useMemo(
    () =>
      Object.fromEntries(
        props.history.models.map(({ name }, index) => [
          name,
          name === 'Others'
            ? '#92969c'
            : MODEL_COLOURS[index % MODEL_COLOURS.length],
        ])
      ),
    [props.history.models]
  )
  const chartTextColor =
    resolvedTheme === 'dark'
      ? 'rgba(255, 255, 255, 0.68)'
      : 'rgba(15, 23, 42, 0.58)'
  const chartGridColor =
    resolvedTheme === 'dark'
      ? 'rgba(255, 255, 255, 0.12)'
      : 'rgba(15, 23, 42, 0.12)'

  // Order points so the largest model appears at the bottom of every stack.
  const orderedPoints = useMemo(() => {
    const order = new Map(
      props.history.models.map((m, idx) => [m.name, idx] as const)
    )
    return [...props.history.points].sort((a, b) => {
      const tsCmp = a.ts.localeCompare(b.ts)
      if (tsCmp !== 0) return tsCmp
      return (order.get(a.model) ?? 999) - (order.get(b.model) ?? 999)
    })
  }, [props.history])

  // The leaderboard is capped. The history summary includes the remaining
  // models in the Others bucket, even when the chart has no data points.
  const totalTokens = props.history.models.reduce(
    (sum, model) => sum + model.total,
    0
  )

  const spec = useMemo(() => {
    if (orderedPoints.length === 0) return null
    return {
      type: 'bar' as const,
      data: [{ id: 'models-history', values: orderedPoints }],
      xField: 'label',
      yField: 'tokens',
      seriesField: 'model',
      stack: true,
      color: { specified: colours },
      legends: { visible: false },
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
          label: {
            formatMethod: (val: number | string) => formatTokens(Number(val)),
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
                String(datum?.model ?? ''),
              value: (datum: Record<string, unknown>) =>
                formatTokens(Number(datum?.tokens) || 0),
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
                String(datum?.model ?? ''),
              value: (datum: Record<string, unknown>) =>
                Number(datum?.tokens) || 0,
            },
          ],
          updateContent: (
            array: Array<{ key: string; value: string | number }>
          ) => {
            array.sort((a, b) => Number(b.value) - Number(a.value))
            const sum = array.reduce((s, x) => s + (Number(x.value) || 0), 0)
            const visible = array.slice(0, TOOLTIP_MAX_ROWS)
            const overflow = array.slice(TOOLTIP_MAX_ROWS)
            const result = visible.map((item) => ({
              key: item.key,
              value: formatTokens(Number(item.value) || 0),
            }))
            if (overflow.length > 0) {
              const otherSum = overflow.reduce(
                (s, item) => s + (Number(item.value) || 0),
                0
              )
              result.push({
                key: t('+{{count}} more', { count: overflow.length }),
                value: formatTokens(otherSum),
              })
            }
            result.unshift({ key: t('Total:'), value: formatTokens(sum) })
            return result
          },
        },
      },
      animation: !reduceMotion,
      animationAppear: { duration: 320 },
    }
  }, [chartGridColor, chartTextColor, colours, orderedPoints, reduceMotion, t])

  return (
    <Card
      role='region'
      aria-label={t('Top Models')}
      data-card-hover='false'
      className='min-w-0 gap-0 rounded-3xl p-0 shadow-xs'
    >
      <header className='flex flex-wrap items-start justify-between gap-3 p-4 sm:p-6'>
        <div className='min-w-0 flex-1 basis-48'>
          <h2 className='display-heading inline-flex items-center gap-2 text-xl'>
            <BarChart3
              aria-hidden='true'
              className='text-brand-accent-ink size-5'
            />
            {t('Top Models')}
          </h2>
          <p className='text-muted-foreground mt-1 text-sm'>
            {descriptions[props.period]}
          </p>
        </div>
        {props.history.models.length > 0 && (
          <div className='flex flex-wrap items-baseline gap-x-2 text-right sm:flex-col sm:items-end'>
            <strong className='text-2xl font-semibold tracking-tight tabular-nums sm:text-3xl'>
              {formatTokens(totalTokens)}
            </strong>
            <span className='text-muted-foreground text-xs font-medium'>
              {t('Total tokens')}
            </span>
          </div>
        )}
      </header>
      <RankingHistory
        description={descriptions[props.period]}
        kind='models'
        ready={themeReady}
        series={props.history.models}
        colours={colours}
      >
        {spec && (
          <VChart
            key={`models-history-${resolvedTheme}-${props.period}`}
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
          <h3 className='inline-flex items-center gap-2 text-base font-semibold'>
            <Trophy
              className='text-brand-accent-ink size-4'
              aria-hidden='true'
            />
            {t('LLM Leaderboard')}
          </h3>
          <p className='text-muted-foreground text-xs'>
            {t('Token growth vs. the previous period')}
          </p>
        </header>
        {props.rows.length > 0 ? (
          <ModelLeaderboard rows={props.rows} />
        ) : (
          <p className='text-muted-foreground py-4 text-sm'>
            {t('No models found')}
          </p>
        )}
      </div>
    </Card>
  )
}

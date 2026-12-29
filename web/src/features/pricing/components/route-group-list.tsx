import { Link } from '@tanstack/react-router'
import { GitBranch, Play, Star } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
import { GroupRatioBadge } from '@/features/keys/components/auto-group-visuals'
import {
  groupSamples,
  lineHealth,
  summarizeRoutes,
  type RouteMetricsIndex,
  type RouteMetricsState,
} from '@/features/performance-metrics/lib/route-metrics'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { memberGroupLabel } from '@/lib/member-group'
import { isSidebarModuleEnabled } from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

import { getModelCategory } from '../lib/model-category'
import type { RouteGroup } from '../lib/route-families'
import type { ChannelRoute } from '../types'
import { ModelPerfStrip } from './model-perf-strip'
import { ModelPriceCell, type ModelPriceCellOptions } from './model-price-cell'

interface RouteGroupListProps {
  groups: RouteGroup[]
  root: string
  options: ModelPriceCellOptions
  metrics?: RouteMetricsIndex
  metricState?: RouteMetricsState
  onDetails?: (name: string, channel?: ChannelRoute) => void
  onFavorite?: (name: string) => void
  favorites?: string[]
  lowestRatio?: number
  ordered?: boolean
  showGroups?: boolean
}

export function RouteCounts({ routes }: { routes: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return routes === 1
    ? t('1 route')
    : t('{{amount}} routes', { amount: formatNumber(routes, locale) })
}

export function RouteGroupList(props: RouteGroupListProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const grouped = props.groups.map(({ group, lines }) => ({
    group,
    entries: lines.map((model) => ({ group, model })),
  }))
  // A single pool is the normal view. Each candidate keeps its own price
  // and health key even when an ID is available from several groups.
  const candidates = grouped.flatMap((section) => section.entries)
  const sections = props.showGroups
    ? grouped
    : [{ group: null, entries: candidates }]
  const constraints = {
    standard_image: t('1K · low / medium / high'),
    text_video: t('Text to video · 720p'),
    long_video: t('Text to video · 720p · 10s or longer'),
    min_five_seconds: t('5s or longer'),
  }
  const grid = cn(
    'grid min-w-0 grid-cols-2 items-center gap-x-4 gap-y-2.5 px-4 sm:px-5',
    props.onDetails
      ? '@min-[48rem]:grid-cols-[minmax(0,1.3fr)_minmax(14rem,1.1fr)_minmax(0,0.8fr)_9.5rem]'
      : '@min-[48rem]:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)_minmax(0,0.8fr)]'
  )
  const showTry =
    !!props.onDetails && isSidebarModuleEnabled('chat', 'playground')
  return (
    <div className='motion-safe:animate-in motion-safe:fade-in @container min-w-0 motion-safe:duration-200'>
      {!props.groups.length && (
        <p className='text-muted-foreground p-4 text-sm'>
          {t('No available routes')}
        </p>
      )}
      {candidates.length > 0 &&
        sections.map(({ group, entries }, i) => {
          const ratio = group
            ? entries[0].model.group_ratio?.[group]
            : undefined
          const stats =
            group && entries.length > 1
              ? summarizeRoutes(
                  props.root,
                  groupSamples(
                    props.metrics,
                    group,
                    entries.map(({ model }) => model)
                  )
                )
              : undefined
          const label = group
            ? memberGroupLabel(group, t)
            : t('Candidate routes')
          return (
            <section key={group} aria-label={label} className='border-t'>
              <div
                className={cn(
                  grid,
                  'bg-muted/40 text-muted-foreground py-2.5 text-xs font-medium'
                )}
              >
                <div className='col-span-full flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 @min-[48rem]:col-auto'>
                  <span className='sr-only'>{t('Model ID')}</span>
                  {group && props.ordered ? (
                    <span className='bg-background text-muted-foreground grid size-5 place-items-center rounded-md border text-xs tabular-nums'>
                      {formatNumber(i + 1, locale)}
                    </span>
                  ) : (
                    <GitBranch
                      className='text-brand-accent-ink size-3.5'
                      aria-hidden='true'
                    />
                  )}
                  <h4 className='text-foreground text-sm font-semibold wrap-anywhere'>
                    {label}
                  </h4>
                  {ratio !== undefined && <GroupRatioBadge ratio={ratio} />}
                  {group && (
                    <span className='text-muted-foreground text-xs'>
                      <RouteCounts routes={entries.length} />
                    </span>
                  )}
                </div>
                <span className='hidden @min-[48rem]:block'>{t('Price')}</span>
                <div
                  className={cn(
                    'col-span-full flex-wrap items-center gap-x-2 @min-[48rem]:col-auto @min-[48rem]:flex',
                    stats ? 'flex' : 'hidden'
                  )}
                >
                  <span className='hidden @min-[48rem]:block'>
                    {t('7-day success rate')}
                  </span>
                  {stats && (
                    <ModelPerfStrip
                      variant='inline'
                      perf={stats}
                      state={props.metricState}
                    />
                  )}
                </div>
                {props.onDetails && (
                  <span className='hidden text-end @min-[48rem]:block'>
                    {t('Actions')}
                  </span>
                )}
              </div>
              <ul className='divide-border/60 divide-y'>
                {entries.map(({ group: source, model }, index) => {
                  const ratio = model.group_ratio?.[source]
                  const lowest =
                    props.lowestRatio !== undefined &&
                    ratio === props.lowestRatio
                  const id = model.model_name
                  const favored = props.favorites?.includes(id) ?? false
                  const perf = lineHealth(props.metrics, source, model)
                  return (
                    <li
                      key={JSON.stringify([source, id, model.channel_id])}
                      className={cn(
                        grid,
                        'hover:bg-muted/30 focus-within:bg-muted/30 py-3.5 motion-safe:transition-colors'
                      )}
                    >
                      <div className='col-span-full min-w-0 @min-[48rem]:col-auto'>
                        <div className='flex min-w-0 items-center gap-1'>
                          {!group && entries.length > 1 && (
                            <span
                              aria-hidden='true'
                              className='text-muted-foreground bg-muted me-1 grid size-5 shrink-0 place-items-center rounded-md text-[11px] tabular-nums'
                            >
                              {formatNumber(index + 1, locale)}
                            </span>
                          )}
                          <code className='min-w-0 text-[13px] leading-relaxed font-medium wrap-anywhere'>
                            {id}
                          </code>
                          {model.channel_id !== undefined && (
                            <span className='bg-muted text-muted-foreground shrink-0 rounded-md px-1.5 py-0.5 font-mono text-xs'>
                              <span className='sr-only'>
                                {t('Channel ID')}{' '}
                              </span>
                              #{model.channel_id}
                            </span>
                          )}
                          <CopyButton
                            value={id}
                            className='text-muted-foreground hover:text-brand-accent-ink size-9 rounded-lg @min-[48rem]:size-8'
                            iconClassName='size-3.5'
                            tooltip={t('Copy model ID')}
                          />
                        </div>
                        {(model.route_constraint || lowest) && (
                          <div className='text-muted-foreground mt-0.5 flex flex-wrap items-center gap-1.5 text-xs'>
                            {lowest && (
                              <span className='font-medium text-emerald-700 dark:text-emerald-400'>
                                {t('Lowest route price')}
                              </span>
                            )}
                            {model.route_constraint && (
                              <span>{constraints[model.route_constraint]}</span>
                            )}
                          </div>
                        )}
                      </div>
                      <div className='col-span-full min-w-0 @min-[31rem]:col-auto'>
                        {ratio !== undefined ? (
                          <ModelPriceCell
                            compact
                            model={model}
                            options={{
                              ...props.options,
                              selectedGroup: source,
                            }}
                            showExpression={false}
                          />
                        ) : (
                          <span className='text-muted-foreground text-xs'>
                            {t('No data')}
                          </span>
                        )}
                      </div>
                      <div className='min-w-0 @min-[48rem]:max-w-none'>
                        <span className='text-muted-foreground mb-1 block text-xs @min-[48rem]:hidden'>
                          {t('7-day success rate')}
                        </span>
                        <ModelPerfStrip
                          variant='compact'
                          state={props.metricState}
                          perf={perf}
                        />
                      </div>
                      {props.onDetails && (
                        <div className='flex min-w-0 flex-wrap items-center justify-end gap-1 @min-[31rem]:col-span-full @min-[48rem]:col-auto'>
                          {props.onFavorite && (
                            <Button
                              size='icon-sm'
                              variant='ghost'
                              aria-label={`${t('Favorites')} · ${id}`}
                              title={t('Favorites')}
                              className='size-10 rounded-xl aria-pressed:bg-amber-500/10 @min-[48rem]:size-8'
                              aria-pressed={favored}
                              onClick={() => props.onFavorite?.(id)}
                            >
                              <Star
                                aria-hidden='true'
                                className={
                                  favored
                                    ? 'fill-amber-400 text-amber-600'
                                    : 'text-muted-foreground'
                                }
                              />
                            </Button>
                          )}
                          {showTry && getModelCategory(model) === 'Text' && (
                            <Button
                              size='icon-sm'
                              variant='ghost'
                              aria-label={`${t('Try now')} · ${id}`}
                              title={t('Try now')}
                              className='hover:text-brand-accent-ink size-10 rounded-xl @min-[48rem]:size-8'
                              render={
                                <Link
                                  to='/playground'
                                  preload={false}
                                  onClick={promptForSignIn}
                                  search={{ model: id }}
                                />
                              }
                            >
                              <Play
                                aria-hidden='true'
                                className='text-muted-foreground'
                              />
                            </Button>
                          )}
                          <Button
                            size='sm'
                            variant='ghost'
                            className='hover:text-brand-accent-ink h-10 rounded-xl px-2.5 text-[13px] @min-[48rem]:h-9'
                            aria-haspopup='dialog'
                            onClick={() =>
                              props.onDetails?.(
                                id,
                                model.channel_id === undefined
                                  ? undefined
                                  : {
                                      channel_id: model.channel_id,
                                      group: source,
                                    }
                              )
                            }
                          >
                            {t('Details')}
                          </Button>
                        </div>
                      )}
                    </li>
                  )
                })}
              </ul>
            </section>
          )
        })}
    </div>
  )
}

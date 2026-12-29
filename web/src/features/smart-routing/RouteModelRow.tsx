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
import { Boxes, ChevronDown, ListOrdered } from 'lucide-react'
import { useLayoutEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'
import { AutoGroupOrderEditor } from '@/features/keys/components/auto-group-order-editor'
import type {
  RouteMetricsIndex,
  RouteMetricsState,
} from '@/features/performance-metrics/lib/route-metrics'
import { ModelPerfStrip } from '@/features/pricing/components/model-perf-strip'
import {
  RouteCounts,
  RouteGroupList,
} from '@/features/pricing/components/route-group-list'
import { getLobeIcon } from '@/lib/lobe-icon'
import { memberGroupLabel } from '@/lib/member-group'
import { cn } from '@/lib/utils'

import type { RoutingModel } from './routing-catalog'

export interface ModelRouteSettings {
  rules: ReadonlyMap<string, string[]>
  changeRule: (name: string, groups: string[]) => void
  dynamic: boolean
  strategyLabel: string
  maxCount: number
  priceRate: number
  usdExchangeRate: number
  metrics?: RouteMetricsIndex
  metricState: RouteMetricsState
}

interface RouteModelRowProps extends ModelRouteSettings {
  model: RoutingModel
  open: boolean
  onToggle: () => void
  editing: boolean
  onEdit: () => void
}

export function RouteModelRow(props: RouteModelRowProps) {
  const { t } = useTranslation()
  const { model, open, dynamic, metrics, metricState, rules, changeRule } =
    props
  const {
    model_name: name,
    groups,
    routes,
    routeCount,
    health,
    override,
    aliases,
  } = model
  const icon = model.icon || model.vendor_icon || model.providerIcon
  const item = useRef<HTMLLIElement>(null)
  useLayoutEffect(() => {
    if (open) item.current?.scrollIntoView({ block: 'nearest' })
  }, [open])
  const ordered = !!override || !dynamic
  const description = override
    ? groups.map((g) => memberGroupLabel(g.group, t)).join(' → ')
    : ''
  const vendor =
    model.providerName === 'Other' ? t('Other') : model.providerName
  const customized = !!override || aliases.length > 0
  let explanation: string
  if (!routeCount) {
    explanation = t('No available routes')
  } else if (routeCount === 1) {
    explanation = t('Only one route matches the current rules.')
  } else if (!dynamic) {
    explanation = t(
      'Fixed order uses the first compatible route. Choose a dynamic strategy for automatic selection.'
    )
  } else if (ordered) {
    explanation = t(
      'Your group order comes first. Within each group, {{strategy}} selects a compatible ID.',
      { strategy: props.strategyLabel }
    )
  } else {
    explanation = t(
      'Use the root model ID. {{strategy}} automatically selects a compatible route for each request.',
      { strategy: props.strategyLabel }
    )
  }
  return (
    <li ref={item} className={cn('min-w-0', open && 'bg-muted/15')}>
      <Button
        variant='ghost'
        aria-expanded={open}
        className='aria-expanded:bg-brand-accent/6 hover:bg-muted/45 grid h-auto w-full min-w-0 grid-cols-[minmax(0,1fr)_1rem] items-center gap-x-4 gap-y-2 rounded-none border-0 px-4 py-3 text-start whitespace-normal focus-visible:ring-inset @min-[36rem]/catalog:grid-cols-(--route-cols) @min-[36rem]/catalog:px-5 @min-[52rem]/catalog:grid-cols-(--route-cols-wide)'
        onClick={props.onToggle}
      >
        <span className='flex min-w-0 items-center gap-3'>
          <span
            className='bg-background border-border/70 grid size-9 shrink-0 place-items-center rounded-xl border'
            aria-hidden='true'
          >
            {icon ? (
              getLobeIcon(icon, 20)
            ) : (
              <Boxes
                aria-hidden='true'
                className='text-muted-foreground size-5'
              />
            )}
          </span>
          <span className='min-w-0'>
            <span className='block text-sm font-semibold wrap-anywhere'>
              {name}
            </span>
            <span
              className='text-muted-foreground mt-0.5 block text-xs font-normal wrap-anywhere'
              title={vendor}
            >
              {vendor} · {t(model.modality)}
              <span className='@min-[52rem]/catalog:hidden'>
                {' '}
                · <RouteCounts routes={routeCount} />
              </span>
            </span>
          </span>
        </span>
        <span className='order-3 col-span-full flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-xs @min-[36rem]/catalog:order-none @min-[36rem]/catalog:col-span-1 @min-[36rem]/catalog:block'>
          <span
            className={cn(
              'inline-flex max-w-full items-center gap-1.5 font-medium wrap-anywhere',
              customized && 'text-brand-accent-ink'
            )}
          >
            {customized && (
              <ListOrdered className='size-3.5' aria-hidden='true' />
            )}
            {override ? t('Group priority') : props.strategyLabel}
          </span>
          {(override || !routeCount) && (
            <span
              className='text-muted-foreground block min-w-0 truncate font-normal @min-[36rem]/catalog:mt-0.5'
              title={description}
            >
              {description || t('No available routes')}
            </span>
          )}
        </span>
        <span className='hidden min-w-0 text-xs font-normal @min-[52rem]/catalog:block'>
          <RouteCounts routes={routeCount} />
        </span>
        <span className='order-5 col-span-full flex min-w-0 flex-wrap items-center gap-2 @min-[36rem]/catalog:order-none @min-[36rem]/catalog:col-span-1'>
          <span
            aria-hidden='true'
            className='text-muted-foreground text-xs font-normal @min-[36rem]/catalog:hidden'
          >
            {t('7-day success rate')}
          </span>
          <ModelPerfStrip
            variant='trend'
            state={metricState}
            perf={health}
            windowStart={metrics?.start}
          />
        </span>
        <ChevronDown
          aria-hidden='true'
          className={cn(
            'text-muted-foreground order-2 size-4 motion-safe:transition-transform @min-[36rem]/catalog:order-none',
            open && 'text-brand-accent-ink rotate-180'
          )}
        />
      </Button>
      {open && (
        <div>
          <div className='border-brand-accent/50 space-y-3 border-s-2 px-4 py-4 sm:px-5'>
            <div className='flex flex-wrap items-center justify-between gap-3'>
              <div className='flex min-w-0 flex-[1_1_12rem] flex-wrap items-center gap-1.5'>
                <span className='text-muted-foreground text-xs'>
                  {t('Root model')}
                </span>
                <code className='text-[13px] font-medium wrap-anywhere'>
                  {name}
                </code>
                <CopyButton
                  value={name}
                  className='text-muted-foreground size-7'
                  iconClassName='size-3.5'
                  tooltip={t('Copy root model ID')}
                />
              </div>
              {(routes.length > 1 || override) && (
                <Button
                  variant='outline'
                  size='sm'
                  className='h-auto min-h-8 max-w-full whitespace-normal'
                  aria-expanded={props.editing}
                  onClick={props.onEdit}
                >
                  <ListOrdered aria-hidden='true' />
                  {props.editing ? t('Done') : t('Advanced Settings')}
                </Button>
              )}
            </div>
            <p className='text-muted-foreground text-xs leading-relaxed'>
              {explanation}
            </p>
            {health && (
              <ModelPerfStrip
                state={metricState}
                perf={health}
                windowStart={metrics?.start}
              />
            )}
            {aliases.map((alias) => (
              <div
                className='flex flex-wrap items-center gap-2 text-xs'
                key={alias.model_name}
              >
                <code className='wrap-anywhere'>{alias.model_name}</code>
                <span className='wrap-anywhere'>
                  {rules
                    .get(alias.model_name)
                    ?.map((g) => memberGroupLabel(g, t))
                    .join(' → ')}
                </span>
                <Button
                  size='xs'
                  variant='outline'
                  onClick={() => changeRule(alias.model_name, [])}
                >
                  {t('Reset')}
                </Button>
              </div>
            ))}
            {props.editing && (routes.length > 1 || override) && (
              <AutoGroupOrderEditor
                className='bg-background rounded-xl border p-3'
                options={routes}
                globalOptions={routes}
                mode={override ? 'custom' : 'inherit'}
                value={override ?? []}
                maxCount={props.maxCount}
                onChange={(v) => changeRule(name, v.groups)}
              />
            )}
          </div>
          {routeCount > 0 && (
            <RouteGroupList
              root={name}
              groups={groups}
              options={{
                priceRate: props.priceRate,
                usdExchangeRate: props.usdExchangeRate,
              }}
              metrics={metrics}
              metricState={metricState}
              ordered={ordered}
              showGroups={props.editing}
            />
          )}
        </div>
      )}
    </li>
  )
}

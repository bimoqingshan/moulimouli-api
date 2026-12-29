import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Compass,
  ShieldCheck,
  Gauge,
  Coins,
  ListOrdered,
  ChevronDown,
  Route,
  Check,
  Save,
  AlertCircle,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { PageFooterPortal } from '@/components/layout/components/page-footer'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { updateApiKey } from '@/features/keys/api'
import type { ApiKey, TokenAutoGroupsConfig } from '@/features/keys/types'
import type {
  RouteMetricsIndex,
  RouteMetricsState,
} from '@/features/performance-metrics/lib/route-metrics'
import type { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { useMediaQuery } from '@/hooks/use-media-query'
import { useStatus } from '@/hooks/use-status'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { RouteCatalog } from './RouteCatalog'
import { buildRoutingCatalog } from './routing-catalog'

type Strategy =
  | NonNullable<NonNullable<ApiKey['routing']>['strategy']>
  | 'inherit'
  | 'custom'
interface Props {
  keySelector?: ReactNode
  token: ApiKey
  config: TokenAutoGroupsConfig
  pricing: ReturnType<typeof usePricingData>
  metrics?: RouteMetricsIndex
  metricState?: RouteMetricsState
  initialModel?: string
}
function initialStrategy(token: ApiKey): Strategy {
  if (token.group !== 'auto') return 'balanced'
  if (token.routing?.strategy) return token.routing.strategy
  return token.auto_groups?.length || token.routing?.groups?.length
    ? 'custom'
    : 'inherit'
}
export function RoutingEditor({
  token,
  keySelector,
  config,
  pricing,
  initialModel,
  metrics,
  metricState = 'ready',
}: Props) {
  const { t } = useTranslation()
  const stacked = useMediaQuery('(width < 75rem), (height < 38rem)')
  const [settingsOpen, setSettingsOpen] = useState(true)
  const roomy = useMediaQuery('(min-height: 58rem) and (min-width: 75rem)')
  const { status } = useStatus()
  const client = useQueryClient()
  const globalDefaultStrategy =
    status?.default_routing_strategy ||
    status?.data?.default_routing_strategy ||
    'balanced'
  const [strategy, setStrategy] = useState(() => initialStrategy(token))
  const [retry, setRetry] = useState(
    token.group !== 'auto' || token.cross_group_retry
  )
  const [rules, setRules] = useState(
    () => new Map(Object.entries(token.routing?.models ?? {}))
  )
  const options = Object.keys(pricing.groupRatio)
    .filter((g) => g !== 'auto')
    .sort()
  const hasMultipleGroups = options.length > 1
  const siteStrategy: Strategy =
    globalDefaultStrategy === 'balanced' ||
    globalDefaultStrategy === 'cost' ||
    globalDefaultStrategy === 'stability' ||
    globalDefaultStrategy === 'speed' ||
    globalDefaultStrategy === 'all'
      ? globalDefaultStrategy
      : 'inherit'
  const activeStrategy = strategy === 'inherit' ? siteStrategy : strategy
  const dynamic =
    activeStrategy === 'balanced' ||
    activeStrategy === 'cost' ||
    activeStrategy === 'stability' ||
    activeStrategy === 'speed'
  const globalOrder = config.groups.filter((g) =>
    Object.hasOwn(pricing.groupRatio, g)
  )
  let order = [
    ...globalOrder,
    ...options.filter((g) => !globalOrder.includes(g)),
  ]
  if (activeStrategy === 'cost' || activeStrategy === 'balanced') {
    order.sort((a, b) => pricing.groupRatio[a] - pricing.groupRatio[b])
  }
  if (activeStrategy === 'inherit') order = globalOrder
  if (activeStrategy === 'custom') {
    order = token.auto_groups ?? token.routing?.groups ?? []
  }
  const allowed = new Set((token.model_limits ?? '').split(','))
  const authorizedModels = pricing.models.filter(
    (m) => !token.model_limits_enabled || allowed.has(m.model_name)
  )
  const models = buildRoutingCatalog(authorizedModels, order, rules, metrics)
  const invalid = [...rules].filter(([name, groups]) => {
    const model =
      models.find((m) => m.model_name === name) ??
      authorizedModels.find((m) => m.model_name === name)
    return (
      !model ||
      groups.length > config.max_count ||
      groups.some((g) => !order.includes(g) || !model.enable_groups.includes(g))
    )
  })
  const save = useMutation({
    mutationFn: async () =>
      requireServerSuccess(
        await updateApiKey({
          id: token.id,
          cross_group_retry: retry,
          routing: {
            strategy:
              strategy === 'inherit' || strategy === 'custom'
                ? undefined
                : strategy,
            groups: [],
            models: Object.fromEntries(rules),
          },
        })
      ),
    onSuccess: async (result) => {
      client.setQueryData(['api-key', token.id], result)
      await client.invalidateQueries({ queryKey: ['keys'] })
      toast.success(t('Saved successfully'))
    },
  })
  if (!Object.hasOwn(pricing.usableGroup, 'auto')) {
    return (
      <>
        {keySelector}
        <EmptyState
          title={t('Smart routing is unavailable for this account.')}
        />
      </>
    )
  }
  const strategies = {
    balanced: {
      id: 'balanced',
      label: t('Smart balance'),
      icon: Compass,
      description: t(
        'Balances reference price (60%) and 7-day success rate (40%).'
      ),
    },
    cost: {
      id: 'cost',
      label: t('Price first'),
      icon: Coins,
      description: t(
        'Prefers the lowest reference price. Actual charges depend on the selected route and usage.'
      ),
    },
    stability: {
      id: 'stability',
      label: t('Stability first'),
      icon: ShieldCheck,
      description: t(
        'Prefers the highest 7-day success rate. Without samples, the platform order applies.'
      ),
    },
    speed: {
      id: 'speed',
      label: t('Speed first'),
      icon: Gauge,
      description: t(
        'Prefers the lowest 7-day time to first token, then average latency.'
      ),
    },
  } as const
  const presets = [
    strategies.balanced,
    strategies.cost,
    strategies.stability,
    strategies.speed,
  ]
  const selected = dynamic
    ? strategies[activeStrategy]
    : {
        icon: ListOrdered,
        label: t('Fixed order'),
        description: t(
          'This key uses a fixed route order. Choose a strategy and save to enable smart routing.'
        ),
      }

  const dirty =
    token.group !== 'auto' ||
    strategy !== initialStrategy(token) ||
    retry !== token.cross_group_retry ||
    JSON.stringify(Object.fromEntries(rules)) !==
      JSON.stringify(token.routing?.models ?? {})
  function resetRule(name: string) {
    const next = new Map(rules)
    next.delete(name)
    setRules(next)
  }
  const saveControls = (
    <div
      className={cn(
        'flex min-w-0 items-center gap-3',
        stacked ? 'pe-16 sm:pe-12' : 'shrink-0 border-t px-4 py-3'
      )}
    >
      <div className='min-w-0 flex-1'>
        <p className='truncate text-sm font-medium' title={token.name}>
          {token.name}
        </p>
        {dirty ? (
          <span
            className='text-brand-accent-ink flex items-center gap-1.5 text-xs wrap-anywhere'
            role='status'
          >
            <span
              aria-hidden='true'
              className='bg-brand-accent size-1.5 shrink-0 rounded-full'
            />
            {t('Unsaved changes')}
          </span>
        ) : (
          <span className='text-muted-foreground block truncate text-xs'>
            {selected.label}
          </span>
        )}
      </div>
      <Button
        className='h-auto min-h-10 max-w-[60%] rounded-xl px-3 py-2 wrap-anywhere whitespace-normal'
        disabled={
          save.isPending || !dynamic || !order.length || invalid.length > 0
        }
        onClick={() => save.mutate()}
      >
        <Save className='hidden sm:block' aria-hidden='true' />
        {save.isPending ? t('Saving...') : t('Save changes')}
      </Button>
    </div>
  )
  return (
    <fieldset
      disabled={save.isPending}
      className={cn(
        'grid min-w-0 gap-4',
        stacked
          ? 'shrink-0 pb-4'
          : 'min-h-[24rem] flex-1 grid-cols-[clamp(19rem,26%,23rem)_minmax(0,1fr)] grid-rows-[minmax(0,1fr)]'
      )}
    >
      <section className='bg-card text-card-foreground border-border/80 flex min-h-0 min-w-0 flex-col rounded-2xl border'>
        <div
          className={cn(
            'min-w-0 p-4',
            !stacked && 'min-h-0 flex-1 overflow-y-auto sm:p-5'
          )}
        >
          {keySelector && (
            <div className='space-y-2'>
              {!stacked && (
                <h2 className='text-sm font-semibold'>{t('API Key')}</h2>
              )}
              {keySelector}
              {roomy && (
                <p className='text-muted-foreground text-xs'>
                  {t('Each key has its own routing rules.')}
                </p>
              )}
            </div>
          )}
          {token.group !== 'auto' && (
            <div className='mt-3 flex items-start gap-2 rounded-lg bg-amber-500/10 p-2.5 text-xs leading-relaxed text-amber-800 dark:text-amber-300'>
              <AlertCircle
                className='mt-0.5 size-3.5 shrink-0'
                aria-hidden='true'
              />
              <p className='wrap-anywhere'>
                {t(
                  'Saving enables smart routing for this key. Model limits still apply.'
                )}
              </p>
            </div>
          )}
          <Collapsible
            open={!stacked || settingsOpen}
            onOpenChange={setSettingsOpen}
            className={cn(
              keySelector && (stacked ? 'mt-2' : 'mt-4 border-t pt-4')
            )}
          >
            {stacked && (
              <CollapsibleTrigger
                render={
                  <Button
                    variant='ghost'
                    className='h-auto min-h-10 w-full flex-wrap justify-between gap-2 px-0 text-start whitespace-normal'
                  />
                }
              >
                <span className='font-semibold'>
                  {t('Default scheduling strategy')}
                </span>
                <span className='text-brand-accent-ink flex min-w-0 items-center gap-1.5 text-sm'>
                  <selected.icon aria-hidden='true' />
                  {selected.label}
                  <ChevronDown
                    aria-hidden='true'
                    className={cn(
                      'motion-safe:transition-transform',
                      settingsOpen && 'rotate-180'
                    )}
                  />
                </span>
              </CollapsibleTrigger>
            )}
            <CollapsibleContent
              className={cn(
                'space-y-2.5',
                roomy && 'space-y-4',
                stacked && 'pt-2'
              )}
            >
              {!stacked && (
                <h2 className='text-base font-semibold'>
                  {t('Default scheduling strategy')}
                </h2>
              )}
              <ToggleGroup
                aria-label={t('Default scheduling strategy')}
                spacing={2}
                className={cn(
                  'grid w-full grid-cols-2 items-stretch',
                  stacked && 'sm:grid-cols-4'
                )}
                variant='outline'
                value={dynamic ? [activeStrategy] : []}
                onValueChange={(values) => {
                  const next = presets.find((item) => item.id === values[0])
                  if (next) setStrategy(next.id)
                }}
              >
                {presets.map(({ id, label, icon: Icon }) => (
                  <ToggleGroupItem
                    key={id}
                    value={id}
                    className={cn(
                      'border-border hover:border-brand-accent/40 aria-pressed:border-brand-accent/70 aria-pressed:bg-brand-accent/8 aria-pressed:text-brand-accent-ink relative h-auto min-h-12 min-w-0 justify-start gap-2 rounded-xl px-2.5 py-2 text-start whitespace-normal',
                      roomy &&
                        'min-h-20 flex-col items-start justify-center px-3'
                    )}
                  >
                    {activeStrategy === id && !roomy ? (
                      <Check aria-hidden='true' className='size-[18px]' />
                    ) : (
                      <Icon aria-hidden='true' className='size-[18px]' />
                    )}
                    <span className='min-w-0 text-sm font-semibold wrap-anywhere'>
                      {label}
                    </span>
                    {activeStrategy === id && roomy && (
                      <Check
                        className='absolute end-2.5 top-2.5 size-3.5'
                        aria-hidden='true'
                      />
                    )}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
              <div className='bg-muted/55 space-y-1 rounded-xl px-3 py-2 text-xs leading-relaxed'>
                <div className='flex items-center gap-1.5 font-medium'>
                  <Route
                    aria-hidden='true'
                    className='text-brand-accent-ink size-4 shrink-0'
                  />
                  <span>
                    {dynamic ? t('Automatic selection') : t('Fixed order')}
                  </span>
                </div>
                <p
                  className='text-muted-foreground wrap-anywhere'
                  aria-live='polite'
                >
                  {selected.description}
                </p>
              </div>
              {hasMultipleGroups && (
                <div className='space-y-1 pt-0.5'>
                  <label className='flex min-h-7 items-center justify-between gap-3 text-sm font-medium'>
                    {t('Retry on another route')}
                    <Switch checked={retry} onCheckedChange={setRetry} />
                  </label>
                  <p className='text-muted-foreground text-xs leading-relaxed'>
                    {t('Retries use the same model ID.')}
                  </p>
                </div>
              )}
            </CollapsibleContent>
          </Collapsible>
        </div>
        {stacked ? (
          <PageFooterPortal>{saveControls}</PageFooterPortal>
        ) : (
          saveControls
        )}
      </section>
      <RouteCatalog
        models={models}
        invalid={invalid}
        resetRule={resetRule}
        initialModel={initialModel}
        strategyLabel={selected.label}
        dynamic={dynamic}
        priceRate={pricing.priceRate}
        usdExchangeRate={pricing.usdExchangeRate}
        metrics={metrics}
        metricState={metricState}
        stacked={stacked}
      />
    </fieldset>
  )
}

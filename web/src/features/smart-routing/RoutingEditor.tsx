import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Compass,
  ShieldCheck,
  Gauge,
  Network,
  Coins,
  ListOrdered,
  Workflow,
  ChevronDown,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { updateApiKey } from '@/features/keys/api'
import { AutoGroupOrderEditor } from '@/features/keys/components/auto-group-order-editor'
import type { ApiKey, TokenAutoGroupsConfig } from '@/features/keys/types'
import { SearchBar } from '@/features/pricing/components/search-bar'
import type { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import {
  getModelCategory,
  type ModelCategory,
} from '@/features/pricing/lib/model-category'
import { useStatus } from '@/hooks/use-status'
import { getLobeIcon } from '@/lib/lobe-icon'
import { memberGroupLabel } from '@/lib/member-group'
import {
  classifyModel,
  groupModelsByProvider,
  MODEL_MODALITY_ORDER,
} from '@/lib/model-classification'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

type Strategy =
  | NonNullable<NonNullable<ApiKey['routing']>['strategy']>
  | 'inherit'
  | 'custom'
interface Props {
  token: ApiKey
  config: TokenAutoGroupsConfig
  pricing: ReturnType<typeof usePricingData>
  initialModel?: string
}
function initialStrategy(token: ApiKey): Strategy {
  if (token.group !== 'auto') return 'all'
  if (token.routing?.strategy) return token.routing.strategy
  return token.auto_groups?.length ? 'custom' : 'inherit'
}
export function RoutingEditor({ token, config, pricing, initialModel }: Props) {
  const { t } = useTranslation()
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
  const [manual, setManual] = useState(token.auto_groups ?? [])
  const [rules, setRules] = useState(
    () => new Map(Object.entries(token.routing?.models ?? {}))
  )
  const [search, setSearch] = useState(initialModel ?? '')
  const [selectedModality, setSelectedModality] = useState<
    'all' | ModelCategory
  >('all')
  const [selectedProvider, setSelectedProvider] = useState('all')
  const [expanded, setExpanded] = useState(initialModel)
  const options = Object.keys(pricing.groupRatio)
    .filter((g) => g !== 'auto')
    .sort()
    .map((value) => ({
      value,
      label: memberGroupLabel(value, t),
      ratio: pricing.groupRatio[value],
    }))
  const hasMultipleGroups = options.length > 1
  const normalizedGlobalStrategy: Strategy =
    globalDefaultStrategy === 'balanced' ||
    globalDefaultStrategy === 'cost' ||
    globalDefaultStrategy === 'stability' ||
    globalDefaultStrategy === 'speed'
      ? globalDefaultStrategy
      : 'balanced'
  const effectiveStrategy: Strategy =
    !hasMultipleGroups &&
    (strategy === 'all' || strategy === 'inherit' || strategy === 'custom')
      ? normalizedGlobalStrategy
      : strategy
  const globalOrder = config.groups.filter((g) =>
    Object.hasOwn(pricing.groupRatio, g)
  )
  let order = [
    ...globalOrder,
    ...options.map((o) => o.value).filter((g) => !globalOrder.includes(g)),
  ]
  if (effectiveStrategy === 'cost') {
    order.sort((a, b) => pricing.groupRatio[a] - pricing.groupRatio[b])
  }
  if (effectiveStrategy === 'inherit') order = globalOrder
  if (effectiveStrategy === 'custom') order = manual
  const pool = order.map((value) => ({
    value,
    label: memberGroupLabel(value, t),
    ratio: pricing.groupRatio[value],
  }))
  const allowed = new Set((token.model_limits ?? '').split(','))
  const models = pricing.models.filter(
    (m) => !token.model_limits_enabled || allowed.has(m.model_name)
  )
  const modalityCounts = new Map<ModelCategory, number>()
  const providerCounts = new Map<string, number>()
  for (const m of models) {
    const mod = getModelCategory(m)
    modalityCounts.set(mod, (modalityCounts.get(mod) ?? 0) + 1)
    const { providerName } = classifyModel(m.model_name, m.vendor_name, m)
    providerCounts.set(providerName, (providerCounts.get(providerName) ?? 0) + 1)
  }
  const availableModalities = MODEL_MODALITY_ORDER.filter((mod) =>
    modalityCounts.has(mod)
  ).map((mod) => ({ modality: mod, count: modalityCounts.get(mod) ?? 0 }))
  const availableProviders = [...providerCounts.entries()]
    .sort(([a], [b]) => {
      if (a === 'Other') return 1
      if (b === 'Other') return -1
      return a.localeCompare(b)
    })
    .map(([name, count]) => ({ name, count }))

  const visible = models.filter((m) => {
    if (selectedModality !== 'all' && getModelCategory(m) !== selectedModality) {
      return false
    }
    const { providerName } = classifyModel(m.model_name, m.vendor_name, m)
    if (selectedProvider !== 'all' && providerName !== selectedProvider) {
      return false
    }
    return `${m.model_name} ${m.vendor_name ?? ''} ${providerName}`
      .toLowerCase()
      .includes(search.trim().toLowerCase())
  })
  const groupedVisible = groupModelsByProvider(visible, (m) => ({
    name: m.model_name,
    vendorName: m.vendor_name,
  }))
  const invalid = [...rules].filter(([name, groups]) => {
    const model = models.find((m) => m.model_name === name)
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
              effectiveStrategy === 'inherit' || effectiveStrategy === 'custom'
                ? undefined
                : effectiveStrategy,
            groups: effectiveStrategy === 'custom' ? manual : [],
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
      <EmptyState title={t('Ask an administrator to enable the Auto group.')} />
    )
  }
  const strategies = {
    balanced: {
      id: 'balanced',
      label: t('Smart balance'),
      icon: Compass,
      description: t(
        'Balances price (60%) and 7-day success rate (40%). Without samples, lower multipliers come first.'
      ),
    },
    cost: {
      id: 'cost',
      label: t('Price first'),
      icon: Coins,
      description: t('Sort all authorized groups by their current multiplier.'),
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
        'Prefers the lowest 7-day average latency. Without samples, the platform order applies.'
      ),
    },

    all: {
      id: 'all',
      label: t('All authorized groups'),
      icon: Network,
      description: t('Try platform groups first, then the remaining groups.'),
    },
    inherit: {
      id: 'inherit',
      label: t('Inherit global Auto order'),
      icon: Workflow,
      description:
        globalDefaultStrategy && globalDefaultStrategy !== 'inherit'
          ? t('Follows site-wide default strategy: {{strategy}}', {
              strategy: globalDefaultStrategy,
            })
          : globalOrder.join(' → ') || t('No data'),
    },
    custom: {
      id: 'custom',
      label: t('Auto group order'),
      icon: ListOrdered,
      description: t('Choose and order the groups this API key will try.'),
    },
  } as const
  const presets = [
    strategies.balanced,
    strategies.cost,
    strategies.stability,
    strategies.speed,
  ]
  const fixed = [strategies.all, strategies.inherit, strategies.custom]
  const selected = strategies[effectiveStrategy]
  const dynamic =
    effectiveStrategy === 'balanced' ||
    effectiveStrategy === 'speed' ||
    effectiveStrategy === 'stability'
  function changeRule(name: string, groups: string[]) {
    const next = new Map(rules)
    if (groups.length) next.set(name, groups)
    else next.delete(name)
    setRules(next)
  }
  return (
    <fieldset disabled={save.isPending} className='min-w-0 space-y-4'>
      <section className='bg-card text-card-foreground border-border/80 space-y-3 rounded-2xl border p-5'>
        <div className='flex flex-wrap items-center gap-x-5 gap-y-3'>
          <h2 className='font-semibold'>{t('Default scheduling strategy')}</h2>
          <ToggleGroup
            aria-label={t('Default scheduling strategy')}
            spacing={2}
            className='max-w-full flex-wrap'
            variant='outline'
            size='lg'
            value={
              dynamic || effectiveStrategy === 'cost' ? [effectiveStrategy] : []
            }
            onValueChange={(values) => {
              const next = presets.find((item) => item.id === values[0])
              if (next) setStrategy(next.id)
            }}
          >
            {presets.map(({ id, label, icon: Icon }) => (
              <ToggleGroupItem
                key={id}
                value={id}
                className='bg-background hover:bg-muted aria-pressed:border-primary aria-pressed:bg-primary/15 aria-pressed:text-foreground aria-pressed:hover:bg-primary/20 gap-2 rounded-lg px-3'
              >
                <Icon aria-hidden='true' />
                {label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </div>
        <p
          className='text-muted-foreground text-sm leading-6'
          aria-live='polite'
        >
          {selected.description}
        </p>
        {hasMultipleGroups && (
          <div className='flex flex-wrap items-center justify-between gap-3 border-t pt-3'>
            <div className='flex min-w-0 flex-wrap gap-1'>
              {fixed.map(({ id, label, icon: Icon }) => (
                <Button
                  key={id}
                  size='sm'
                  variant={strategy === id ? 'secondary' : 'ghost'}
                  aria-pressed={strategy === id}
                  disabled={
                    id === 'inherit' &&
                    !globalOrder.length &&
                    globalDefaultStrategy === 'inherit'
                  }
                  className='aria-pressed:bg-primary/15 aria-pressed:text-foreground rounded-lg'
                  onClick={() => setStrategy(id)}
                >
                  <Icon aria-hidden='true' />
                  {label}
                </Button>
              ))}
            </div>
            <label className='flex items-center gap-2 text-sm'>
              {t('Cross-group retry')}
              <Switch checked={retry} onCheckedChange={setRetry} />
            </label>
          </div>
        )}
        {token.group !== 'auto' && (
          <p className='text-muted-foreground text-sm'>
            {t('Saving switches this key to Auto. Model limits still apply.')}
          </p>
        )}
        {hasMultipleGroups && effectiveStrategy === 'custom' && (
          <AutoGroupOrderEditor
            options={options}
            globalOptions={options.filter((o) => globalOrder.includes(o.value))}
            mode='custom'
            value={manual}
            maxCount={config.max_count}
            onChange={(v) => {
              setManual(v.groups)
              if (v.mode === 'inherit') setStrategy('inherit')
            }}
          />
        )}
      </section>
      <section className='bg-card border-border/80 overflow-hidden rounded-2xl border'>
        <div className='space-y-3 p-4 sm:p-5'>
          <div className='flex flex-wrap items-center justify-between gap-3'>
            <h2 className='font-semibold'>{t('Model routes')}</h2>
            <SearchBar
              className='w-full sm:w-80'
              value={search}
              onChange={setSearch}
              onClear={() => setSearch('')}
            />
          </div>
          {availableModalities.length > 1 && (
            <div className='hover-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5'>
              <Button
                size='sm'
                variant={selectedModality === 'all' ? 'secondary' : 'ghost'}
                className='h-7 shrink-0 rounded-full px-3 text-xs'
                aria-pressed={selectedModality === 'all'}
                onClick={() => setSelectedModality('all')}
              >
                {t('All')} · {models.length}
              </Button>
              {availableModalities.map(({ modality, count }) => (
                <Button
                  key={modality}
                  size='sm'
                  variant={
                    selectedModality === modality ? 'secondary' : 'ghost'
                  }
                  className='h-7 shrink-0 rounded-full px-3 text-xs'
                  aria-pressed={selectedModality === modality}
                  onClick={() => setSelectedModality(modality)}
                >
                  {t(modality)} · {count}
                </Button>
              ))}
            </div>
          )}
          {availableProviders.length > 1 && (
            <div className='hover-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5'>
              <Button
                size='sm'
                variant={selectedProvider === 'all' ? 'outline' : 'ghost'}
                className='h-7 shrink-0 rounded-full px-2.5 text-xs'
                aria-pressed={selectedProvider === 'all'}
                onClick={() => setSelectedProvider('all')}
              >
                {t('All Vendors')}
              </Button>
              {availableProviders.map(({ name, count }) => (
                <Button
                  key={name}
                  size='sm'
                  variant={selectedProvider === name ? 'outline' : 'ghost'}
                  className='h-7 shrink-0 rounded-full px-2.5 text-xs'
                  aria-pressed={selectedProvider === name}
                  onClick={() => setSelectedProvider(name)}
                >
                  {name === 'Other' ? t('Other') : name} · {count}
                </Button>
              ))}
            </div>
          )}
        </div>
        {invalid.map(([name]) => (
          <div
            className='text-destructive flex flex-wrap items-center gap-2 p-4 text-sm'
            key={name}
          >
            {name} · {t('Invalid routing rules')}
            <Button variant='outline' onClick={() => changeRule(name, [])}>
              {t('Reset')}
            </Button>
          </div>
        ))}
        {!visible.length && <EmptyState title={t('No models found')} />}
        {groupedVisible.map((providerGroup) => (
          <div key={providerGroup.providerName}>
            {(groupedVisible.length > 1 ||
              providerGroup.providerName !== 'Other') && (
              <div className='bg-muted/40 border-border/60 text-muted-foreground flex items-center gap-2 border-t px-4 py-2 text-xs font-medium'>
                {providerGroup.providerIcon && (
                  <span className='flex shrink-0' aria-hidden='true'>
                    {getLobeIcon(providerGroup.providerIcon, 14)}
                  </span>
                )}
                <span>
                  {providerGroup.providerName === 'Other'
                    ? t('Other')
                    : providerGroup.providerName}
                </span>
                <span className='bg-background/70 rounded-full px-2 py-0.5 font-mono text-[10px] tabular-nums'>
                  {providerGroup.items.length}
                </span>
              </div>
            )}
            {providerGroup.items.map((model) => {
              const name = model.model_name
              const modality = getModelCategory(model)
              const routes = pool.filter((o) =>
                model.enable_groups.includes(o.value)
              )
              const override = rules.get(name)
              const open = expanded === name
              return (
                <div key={name} className='border-border/50 scroll-mb-20 border-t'>
                  <Button
                    className='h-auto w-full flex-wrap justify-start gap-3 rounded-none px-4 py-3 text-left whitespace-normal'
                    variant='ghost'
                    aria-expanded={open}
                    onClick={() => setExpanded(open ? undefined : name)}
                  >
                    <span className='min-w-44 flex-1 wrap-anywhere'>
                      <span className='flex flex-wrap items-center gap-2'>
                        <span>{name}</span>
                        <span className='bg-muted text-muted-foreground rounded-md px-1.5 py-0.5 text-[10px] font-medium'>
                          {t(modality)}
                        </span>
                      </span>
                      {model.vendor_name && (
                        <span className='text-muted-foreground block text-xs'>
                          {model.vendor_name}
                        </span>
                      )}
                    </span>
                    <span className='text-muted-foreground max-w-full truncate text-xs'>
                      {(override ?? routes.map((o) => o.value))
                        .map((g) => memberGroupLabel(g, t))
                        .join(dynamic && !override ? ' · ' : ' → ') ||
                        t('No available routes')}
                    </span>
                    <span className='bg-muted rounded-full px-2.5 py-0.5 text-xs'>
                      {override ? t('Custom') : selected.label}
                    </span>
                    <ChevronDown className={cn('size-4', open && 'rotate-180')} />
                  </Button>
                  {open && routes.length === 1 && !override && (
                    <p className='text-muted-foreground px-4 pb-4 text-sm'>
                      {t(
                        'Only one group serves this model. Dynamic strategies still optimize channel selection inside it.'
                      )}
                    </p>
                  )}
                  {open &&
                    (routes.length > 1 || (override && routes.length > 0)) && (
                      <AutoGroupOrderEditor
                        className='bg-muted/25 p-4'
                        options={routes}
                        globalOptions={routes}
                        mode={override ? 'custom' : 'inherit'}
                        value={override ?? []}
                        maxCount={config.max_count}
                        onChange={(v) => changeRule(name, v.groups)}
                      />
                    )}
                </div>
              )
            })}
          </div>
        ))}
      </section>
      <div className='bg-card border-border/80 sticky bottom-0 z-10 flex items-center justify-between gap-3 rounded-2xl border px-4 py-3 shadow-sm'>
        <span className='text-muted-foreground min-w-0 truncate text-sm'>
          {token.name} · {dynamic ? selected.label : order.join(' → ')}
        </span>
        <Button
          className='rounded-full px-5'
          disabled={
            save.isPending ||
            !order.length ||
            invalid.length > 0 ||
            order.some((g) => !Object.hasOwn(pricing.groupRatio, g)) ||
            (effectiveStrategy === 'custom' && order.length > config.max_count)
          }
          onClick={() => save.mutate()}
        >
          {t('Save changes')}
        </Button>
      </div>
    </fieldset>
  )
}

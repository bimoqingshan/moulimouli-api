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
import { memberGroupLabel } from '@/lib/member-group'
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
  const client = useQueryClient()
  const [strategy, setStrategy] = useState(() => initialStrategy(token))
  const [retry, setRetry] = useState(
    token.group !== 'auto' || token.cross_group_retry
  )
  const [manual, setManual] = useState(token.auto_groups ?? [])
  const [rules, setRules] = useState(
    () => new Map(Object.entries(token.routing?.models ?? {}))
  )
  const [search, setSearch] = useState(initialModel ?? '')
  const [expanded, setExpanded] = useState(initialModel)
  const options = Object.keys(pricing.groupRatio)
    .filter((g) => g !== 'auto')
    .sort()
    .map((value) => ({
      value,
      label: memberGroupLabel(value, t),
      ratio: pricing.groupRatio[value],
    }))
  const globalOrder = config.groups.filter((g) =>
    Object.hasOwn(pricing.groupRatio, g)
  )
  let order = [
    ...globalOrder,
    ...options.map((o) => o.value).filter((g) => !globalOrder.includes(g)),
  ]
  if (strategy === 'cost') {
    order.sort((a, b) => pricing.groupRatio[a] - pricing.groupRatio[b])
  }
  if (strategy === 'inherit') order = globalOrder
  if (strategy === 'custom') order = manual
  const pool = order.map((value) => ({
    value,
    label: memberGroupLabel(value, t),
    ratio: pricing.groupRatio[value],
  }))
  const allowed = new Set((token.model_limits ?? '').split(','))
  const models = pricing.models.filter(
    (m) => !token.model_limits_enabled || allowed.has(m.model_name)
  )
  const visible = models.filter((m) =>
    `${m.model_name} ${m.vendor_name ?? ''}`
      .toLowerCase()
      .includes(search.trim().toLowerCase())
  )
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
              strategy === 'inherit' || strategy === 'custom'
                ? undefined
                : strategy,
            groups: strategy === 'custom' ? manual : [],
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
      description: globalOrder.join(' → ') || t('No data'),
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
  const selected = strategies[strategy]
  const dynamic =
    strategy === 'balanced' || strategy === 'speed' || strategy === 'stability'
  function changeRule(name: string, groups: string[]) {
    const next = new Map(rules)
    if (groups.length) next.set(name, groups)
    else next.delete(name)
    setRules(next)
  }
  return (
    <fieldset disabled={save.isPending} className='min-w-0 space-y-4'>
      <section className='bg-card text-card-foreground space-y-3 rounded-xl border p-4'>
        <div className='flex flex-wrap items-center gap-x-5 gap-y-3'>
          <h2 className='font-semibold'>{t('Default scheduling strategy')}</h2>
          <ToggleGroup
            aria-label={t('Default scheduling strategy')}
            spacing={2}
            className='max-w-full flex-wrap'
            variant='outline'
            size='lg'
            value={dynamic || strategy === 'cost' ? [strategy] : []}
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
        <div className='flex flex-wrap items-center justify-between gap-3 border-t pt-3'>
          <div className='flex min-w-0 flex-wrap gap-1'>
            {fixed.map(({ id, label, icon: Icon }) => (
              <Button
                key={id}
                size='sm'
                variant={strategy === id ? 'secondary' : 'ghost'}
                aria-pressed={strategy === id}
                disabled={id === 'inherit' && !globalOrder.length}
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
        {token.group !== 'auto' && (
          <p className='text-muted-foreground text-sm'>
            {t('Saving switches this key to Auto. Model limits still apply.')}
          </p>
        )}
        {strategy === 'custom' && (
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
      <section className='bg-card rounded-xl border'>
        <div className='flex flex-wrap items-center justify-between gap-3 p-4'>
          <h2 className='font-semibold'>{t('Model routes')}</h2>
          <SearchBar
            className='w-full sm:w-80'
            value={search}
            onChange={setSearch}
            onClear={() => setSearch('')}
          />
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
        {visible.map((model) => {
          const name = model.model_name
          const routes = pool.filter((o) =>
            model.enable_groups.includes(o.value)
          )
          const override = rules.get(name)
          const open = expanded === name
          return (
            <div key={name} className='scroll-mb-20 border-t'>
              <Button
                className='h-auto w-full flex-wrap justify-start gap-3 rounded-none px-4 py-3 text-left whitespace-normal'
                variant='ghost'
                aria-expanded={open}
                onClick={() => setExpanded(open ? undefined : name)}
              >
                <span className='min-w-44 flex-1 wrap-anywhere'>
                  {name}
                  <span className='text-muted-foreground block text-xs'>
                    {model.vendor_name}
                  </span>
                </span>
                <span className='text-muted-foreground max-w-full truncate text-xs'>
                  {(override ?? routes.map((o) => o.value))
                    .map((g) => memberGroupLabel(g, t))
                    .join(dynamic && !override ? ' · ' : ' → ') ||
                    t('No available routes')}
                </span>
                <span className='bg-muted rounded-md px-2 py-1 text-xs'>
                  {override ? t('Custom') : selected.label}
                </span>
                <ChevronDown className={cn(open && 'rotate-180')} />
              </Button>
              {open && routes.length === 1 && !override && (
                <p className='text-muted-foreground px-4 pb-4 text-sm'>
                  {t(
                    'Only one group serves this model. All strategies use it.'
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
      </section>
      <div className='bg-card sticky bottom-0 z-10 flex items-center justify-between gap-3 rounded-xl border px-4 py-3 shadow-sm'>
        <span className='text-muted-foreground min-w-0 truncate text-sm'>
          {token.name} · {dynamic ? selected.label : order.join(' → ')}
        </span>
        <Button
          disabled={
            save.isPending ||
            !order.length ||
            invalid.length > 0 ||
            order.some((g) => !Object.hasOwn(pricing.groupRatio, g)) ||
            (strategy === 'custom' && order.length > config.max_count)
          }
          onClick={() => save.mutate()}
        >
          {t('Save changes')}
        </Button>
      </div>
    </fieldset>
  )
}

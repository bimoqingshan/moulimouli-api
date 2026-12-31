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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { TFunction } from 'i18next'
import { AlertTriangle, Loader2, Lock, RefreshCw, Unlock } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  formatPricingAmount,
  getSitePricingCurrency,
  USD_PRICING_CURRENCY,
  type PricingCurrency,
} from '@/features/model-pricing/currency'
import { parseDisplayTiersFromExpr } from '@/features/pricing/lib/billing-expr'
import { toIntlLocale } from '@/i18n/languages'
import { formatCurrencyFromUSD } from '@/lib/currency'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'
import { useSystemConfigStore } from '@/stores/system-config-store'

import {
  getChannelPriceMaintenance,
  probeChannelPrices,
  updateChannelBalance,
  updateChannelPriceMaintenance,
} from '../../api'
import { channelsQueryKeys } from '../../lib'
import type { Channel, ChannelPriceMaintenanceModelRow } from '../../types'

type ChannelMaintenanceDialogProps = {
  channel: Channel
  onClose: () => void
}

function formatExprMoney(
  raw: string | number,
  factor: number,
  currency: PricingCurrency
): string {
  const num = Number(raw)
  if (!Number.isFinite(num)) return String(raw)
  return formatPricingAmount(num * factor, currency)
}

function scaleExpressionNumbers(
  expr: string,
  factor: number,
  currency: PricingCurrency
): string {
  const fmt = (raw: string) => formatExprMoney(raw, factor, currency)
  return expr
    .replaceAll(
      /\bfixed(\s*\(\s*)([0-9]+(?:\.[0-9]+)?)(\s*\))/g,
      (_, p1: string, num: string, p3: string) => `fixed${p1}${fmt(num)}${p3}`
    )
    .replaceAll(
      /(u\(\s*"[^"]+"\s*\)\s*\*\s*)([0-9]+(?:\.[0-9]+)?)/g,
      (_, p1: string, num: string) => `${p1}${fmt(num)}`
    )
    .replaceAll(
      /([0-9]+(?:\.[0-9]+)?)(\s*\*\s*u\(\s*"[^"]+"\s*\))/g,
      (_, num: string, p2: string) => `${fmt(num)}${p2}`
    )
    .replaceAll(
      /\b(p|cr|cc12h|cc1h|cc|img_cr|img_o|img|ai|ao|c)(\s*\*\s*)([0-9]+(?:\.[0-9]+)?)/g,
      (_, v: string, sep: string, num: string) => `${v}${sep}${fmt(num)}`
    )
}

function extractTierCalls(
  rawExpr: string
): Array<{ name: string; body: string }> {
  const results: Array<{ name: string; body: string }> = []
  const marker = /tier\(\s*"([^"]+)"\s*,\s*/g
  let match: RegExpExecArray | null
  while ((match = marker.exec(rawExpr)) !== null) {
    let depth = 1
    let idx = marker.lastIndex
    while (idx < rawExpr.length && depth > 0) {
      const ch = rawExpr[idx]
      if (ch === '(') depth++
      else if (ch === ')') depth--
      idx++
    }
    if (depth === 0) {
      results.push({
        name: match[1],
        body: rawExpr.slice(marker.lastIndex, idx - 1).trim(),
      })
      marker.lastIndex = idx
    }
  }
  return results
}

function summarizeBillingExpr(
  rawExpr: string,
  factor: number,
  currency: PricingCurrency,
  t: TFunction
): { summary: string; tooltip: string } {
  const tooltip = scaleExpressionNumbers(rawExpr, factor, currency)
  const fmt = (raw: string) => formatExprMoney(raw, factor, currency)
  const tierMatches = extractTierCalls(rawExpr)
  if (tierMatches.length === 0) {
    return { summary: tooltip, tooltip }
  }
  const parts: string[] = []
  for (const { name: tierName, body } of tierMatches) {
    const fixedMatch = /fixed\(\s*([0-9]+(?:\.[0-9]+)?)\s*\)/.exec(body)
    if (fixedMatch) {
      const amount = fmt(fixedMatch[1])
      if (rawExpr.includes('image_count')) {
        parts.push(
          tierMatches.length === 1 &&
            (tierName === 'image' ||
              tierName === 'base' ||
              tierName === 'request')
            ? `${amount} / image`
            : `${tierName}: ${amount}`
        )
      } else {
        parts.push(
          tierMatches.length === 1 &&
            (tierName === 'base' || tierName === 'request')
            ? `${amount}`
            : `${tierName}: ${amount}`
        )
      }
      continue
    }
    const countMatch =
      /u\(\s*"(count|video_count|image_count)"\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)/.exec(
        body
      )
    const secMatches = [
      ...body.matchAll(
        /u\(\s*"(seconds|reference_seconds)"\s*\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)/g
      ),
    ]
    if (secMatches.length > 0) {
      const outSec = secMatches.find((m) => m[1] === 'seconds')
      const refSec = secMatches.find((m) => m[1] === 'reference_seconds')
      if (countMatch && countMatch[1] !== 'image_count' && refSec && !outSec) {
        const amount = t(
          '{{price}} per video + {{reference}} per reference second',
          {
            price: fmt(countMatch[2]),
            reference: fmt(refSec[2]),
          }
        )
        parts.push(tierMatches.length === 1 ? amount : `${tierName}: ${amount}`)
      } else if (outSec && refSec && Number(outSec[2]) === Number(refSec[2])) {
        parts.push(`${tierName}: ${fmt(outSec[2])}/s`)
      } else if (outSec) {
        parts.push(`${tierName}: ${fmt(outSec[2])}/s`)
      } else if (refSec) {
        parts.push(`${tierName}: ref ${fmt(refSec[2])}/s`)
      }
      continue
    }
    if (countMatch) {
      const amount = fmt(countMatch[2])
      parts.push(
        tierMatches.length === 1 &&
          (tierName === 'base' || tierName === 'request')
          ? `${amount}`
          : `${tierName}: ${amount}`
      )
      continue
    }
    const tokenIn = /\bp\s*\*\s*([0-9]+(?:\.[0-9]+)?)/.exec(body)
    const tokenOut = /\bc\s*\*\s*([0-9]+(?:\.[0-9]+)?)/.exec(body)
    if (tokenIn && tokenOut) {
      parts.push(`${tierName}: ${fmt(tokenIn[1])}/${fmt(tokenOut[1])}`)
      continue
    }
    parts.push(`${tierName}: ${scaleExpressionNumbers(body, factor, currency)}`)
  }
  return { summary: parts.join(' · '), tooltip }
}

function formatScaledPrice(
  row: ChannelPriceMaintenanceModelRow,
  currency: PricingCurrency,
  factor: number,
  t: TFunction
): { summary: string; tooltip?: string } {
  const cost = row.cost
  if (!cost) return { summary: '—' }
  if (cost.billing_expr && cost.input_per_m === 0 && cost.output_per_m === 0) {
    return summarizeBillingExpr(cost.billing_expr, factor, currency, t)
  }
  // A flat expression retains the original unit prices. The summary fields
  // can be rounded to six USD decimals, and multi-tier costs have no single rate.
  const tiers = cost.billing_expr
    ? parseDisplayTiersFromExpr(cost.billing_expr)
    : []
  const tier = tiers.length === 1 ? tiers[0] : undefined
  const input =
    typeof tier?.inputPrice === 'number' ? tier.inputPrice : cost.input_per_m
  const output =
    typeof tier?.outputPrice === 'number' ? tier.outputPrice : cost.output_per_m
  const cache =
    typeof tier?.cacheReadPrice === 'number'
      ? tier.cacheReadPrice
      : cost.cache_read_per_m
  const parts = [
    `In ${formatPricingAmount(input * factor, currency)}`,
    `Out ${formatPricingAmount(output * factor, currency)}`,
  ]
  if (cache && cache > 0) {
    parts.push(`Cache ${formatPricingAmount(cache * factor, currency)}`)
  }
  return { summary: `${parts.join(' / ')} / 1M` }
}

export function ChannelMaintenanceDialog(props: ChannelMaintenanceDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const currentUser = useAuthStore((s) => s.auth.user)
  const currencyConfig = useSystemConfigStore((s) => s.config.currency)
  const siteCurrency =
    getSitePricingCurrency(currencyConfig) ?? USD_PRICING_CURRENCY
  const isRoot = (currentUser?.role ?? 0) >= 100

  const [autoSyncEnabled, setAutoSyncEnabled] = useState(false)
  const [upstreamCurrency, setUpstreamCurrency] = useState<'USD' | 'CNY'>('USD')
  const [markupInput, setMarkupInput] = useState('0')
  const [thresholdInput, setThresholdInput] = useState('')
  const [lockedModels, setLockedModels] = useState<string[]>([])
  const [activeProbeConfirmOpen, setActiveProbeConfirmOpen] = useState(false)

  const maintenanceQuery = useQuery({
    queryKey: ['channel-price-maintenance', props.channel.id],
    queryFn: () => getChannelPriceMaintenance(props.channel.id),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  })

  useEffect(() => {
    const data = maintenanceQuery.data
    if (!data) return
    setAutoSyncEnabled(data.price_auto_sync_enabled)
    setUpstreamCurrency(data.upstream_currency === 'CNY' ? 'CNY' : 'USD')
    setMarkupInput(String(data.price_markup_percent ?? 0))
    if (
      typeof data.balance_alert_threshold === 'number' &&
      data.balance_alert_threshold > 0
    ) {
      const displayThreshold =
        Math.round(
          data.balance_alert_threshold * siteCurrency.exchangeRate * 100
        ) / 100
      setThresholdInput(String(displayThreshold))
    } else {
      setThresholdInput('')
    }
    setLockedModels(data.price_locked_models ?? [])
  }, [maintenanceQuery.data, siteCurrency.exchangeRate])

  const invalidate = () => {
    void queryClient.invalidateQueries({
      queryKey: ['channel-price-maintenance', props.channel.id],
    })
    void queryClient.invalidateQueries({
      queryKey: channelsQueryKeys.lists(),
    })
  }

  const saveMutation = useMutation({
    mutationFn: (applySellingPrices: boolean) => {
      const markup = Number(markupInput.trim())
      if (!Number.isFinite(markup) || markup <= -100 || markup > 10000) {
        throw new Error(t('Markup percentage must be between -100 and 10000.'))
      }
      const trimmedThreshold = thresholdInput.trim()
      const hasThreshold = trimmedThreshold !== ''
      const displayThreshold = hasThreshold ? Number(trimmedThreshold) : 0
      if (
        hasThreshold &&
        (!Number.isFinite(displayThreshold) || displayThreshold < 0)
      ) {
        throw new Error(t('Alert threshold must be a non-negative number.'))
      }
      const internalThreshold =
        hasThreshold && displayThreshold > 0
          ? displayThreshold / siteCurrency.exchangeRate
          : undefined
      return updateChannelPriceMaintenance(props.channel.id, {
        price_auto_sync_enabled: autoSyncEnabled,
        upstream_currency: upstreamCurrency,
        price_markup_percent: markup,
        price_locked_models: lockedModels,
        balance_alert_threshold: internalThreshold,
        clear_balance_threshold: !hasThreshold || displayThreshold === 0,
        apply_selling_prices: applySellingPrices,
      })
    },
    onSuccess: (data, applySellingPrices) => {
      invalidate()
      if (applySellingPrices) {
        const updated = data.sync_summary?.updated_models.length ?? 0
        toast.success(
          t('Saved and updated {{count}} model prices', { count: updated })
        )
      } else {
        toast.success(t('Maintenance settings saved'))
      }
    },
    onError: (error) => {
      handleServerError(error, t('Failed to save maintenance settings'))
    },
  })

  const probeMutation = useMutation({
    mutationFn: (activeProbe: boolean) =>
      probeChannelPrices(props.channel.id, {
        active_probe: activeProbe,
        apply_selling_prices: false,
      }),
    onSuccess: () => {
      invalidate()
      toast.success(t('Upstream cost probe completed'))
    },
    onError: (error) => {
      handleServerError(error, t('Failed to probe upstream prices'))
    },
  })

  const balanceMutation = useMutation({
    mutationFn: () => updateChannelBalance(props.channel.id),
    onSuccess: () => {
      invalidate()
      toast.success(t('Balance refreshed'))
    },
    onError: (error) => {
      handleServerError(error, t('Failed to update balance'))
    },
  })

  const busy =
    saveMutation.isPending ||
    probeMutation.isPending ||
    balanceMutation.isPending

  const data = maintenanceQuery.data
  const hasThreshold =
    typeof data?.balance_alert_threshold === 'number' &&
    data.balance_alert_threshold > 0
  const isLowBalance =
    hasThreshold &&
    (data?.balance_updated_time ?? 0) > 0 &&
    (data?.balance ?? 0) < (data?.balance_alert_threshold ?? 0)

  const parsedMarkup = Number(markupInput.trim())
  const previewFactor =
    Number.isFinite(parsedMarkup) && parsedMarkup > -100
      ? 1 + parsedMarkup / 100
      : 1

  const toggleLock = (modelName: string) => {
    setLockedModels((prev) =>
      prev.includes(modelName)
        ? prev.filter((item) => item !== modelName)
        : [...prev, modelName]
    )
  }

  let dialogBody = null
  if (maintenanceQuery.isLoading) {
    dialogBody = <LoadingState />
  } else if (maintenanceQuery.isError) {
    dialogBody = (
      <ErrorState
        title={t('Failed to load maintenance data')}
        onRetry={() => maintenanceQuery.refetch()}
      />
    )
  } else if (data) {
    const formattedBalance = formatCurrencyFromUSD(data.balance, {
      digitsLarge: 2,
      digitsSmall: 4,
      abbreviate: false,
      locale,
    })
    dialogBody = (
      <div className='space-y-4'>
        <div className='bg-muted/40 flex flex-wrap items-center justify-between gap-3 rounded-lg border px-4 py-3 text-sm'>
          <div className='flex flex-wrap items-center gap-3'>
            <div>
              <span className='text-muted-foreground mr-1.5'>
                {t('Upstream balance')}:
              </span>
              <span className='font-semibold tabular-nums'>
                {formattedBalance}
              </span>
            </div>
            {isLowBalance && (
              <StatusBadge
                variant='danger'
                size='sm'
                icon={AlertTriangle}
                showDot={false}
                copyable={false}
                label={t('Low balance alert')}
              />
            )}
            {data.price_last_sync_time > 0 && (
              <span className='text-muted-foreground text-xs'>
                {t('Last probe')}:{' '}
                {formatTimestampToDate(data.price_last_sync_time)}
              </span>
            )}
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Button
              type='button'
              size='sm'
              variant='outline'
              disabled={busy}
              onClick={() => balanceMutation.mutate()}
            >
              <RefreshCw className='mr-1.5 h-3.5 w-3.5' />
              {t('Refresh balance')}
            </Button>
            <Button
              type='button'
              size='sm'
              variant='outline'
              disabled={busy}
              onClick={() => probeMutation.mutate(false)}
            >
              {t('Probe upstream costs')}
            </Button>
            {props.channel.type !== 61 && (
              <Button
                type='button'
                size='sm'
                variant='outline'
                disabled={busy}
                onClick={() => setActiveProbeConfirmOpen(true)}
              >
                {t('Active Sub2API probe')}
              </Button>
            )}
          </div>
        </div>

        {data.price_last_error ? (
          <div className='border-destructive/40 bg-destructive/10 text-destructive rounded-md border px-3 py-2 text-xs'>
            {t('Last probe error')}: {data.price_last_error}
          </div>
        ) : null}

        <div className='grid gap-4 rounded-lg border p-4 sm:grid-cols-2 lg:grid-cols-4'>
          <div className='flex items-center justify-between gap-2'>
            <div>
              <Label htmlFor='maintenance-auto-sync'>
                {t('Auto-sync prices')}
              </Label>
              <p
                id='maintenance-auto-sync-description'
                className='text-muted-foreground text-xs'
              >
                {t(
                  'Price sync queues new models for review and removes models dropped upstream. Cost probes leave the list unchanged.'
                )}
              </p>
            </div>
            <Switch
              id='maintenance-auto-sync'
              aria-describedby='maintenance-auto-sync-description'
              checked={autoSyncEnabled}
              disabled={busy}
              onCheckedChange={setAutoSyncEnabled}
            />
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='maintenance-currency'>
              {t('Upstream currency')}
            </Label>
            <Select
              value={upstreamCurrency}
              disabled={busy}
              onValueChange={(value) =>
                setUpstreamCurrency(value === 'CNY' ? 'CNY' : 'USD')
              }
            >
              <SelectTrigger id='maintenance-currency' className='w-full'>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value='USD'>USD ($)</SelectItem>
                <SelectItem value='CNY'>CNY (¥)</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='maintenance-markup'>
              {t('Selling price adjustment (%)')}
            </Label>
            <Input
              id='maintenance-markup'
              type='number'
              step='any'
              min={-99.99}
              max={10000}
              disabled={busy}
              value={markupInput}
              onChange={(e) => setMarkupInput(e.target.value)}
            />
          </div>

          <div className='space-y-1.5'>
            <Label htmlFor='maintenance-threshold'>
              {t('Low-balance alert threshold ({{currency}})', {
                currency: siteCurrency.label,
              })}
            </Label>
            <Input
              id='maintenance-threshold'
              type='number'
              step='any'
              min={0}
              placeholder={t('Leave empty to disable')}
              disabled={busy}
              value={thresholdInput}
              onChange={(e) => setThresholdInput(e.target.value)}
            />
          </div>
        </div>

        <div className='overflow-x-auto rounded-lg border'>
          <Table className='min-w-[760px]'>
            <TableHeader>
              <TableRow>
                <TableHead className='whitespace-nowrap'>
                  {t('Model')}
                </TableHead>
                <TableHead className='whitespace-nowrap'>
                  {t('Probed Cost')}
                </TableHead>
                <TableHead className='whitespace-nowrap'>
                  {t('Computed Selling Price')}
                </TableHead>
                <TableHead className='whitespace-nowrap'>
                  {t('Priority Status')}
                </TableHead>
                <TableHead className='w-24 text-right whitespace-nowrap'>
                  {t('Manual Lock')}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.models.map((row) => {
                const isLocked = lockedModels.includes(row.model_name)
                let priorityLabel = t('No probed cost')
                if (row.cost && row.is_priority_winner) {
                  priorityLabel = t('Winning channel')
                } else if (row.cost && row.winner_name) {
                  priorityLabel = t('Overridden by {{name}}', {
                    name: row.winner_name,
                  })
                }
                const savedCurrency =
                  data.upstream_currency === 'CNY' ? 'CNY' : 'USD'
                let rescalePreview = 1
                if (savedCurrency !== upstreamCurrency) {
                  rescalePreview =
                    upstreamCurrency === 'CNY'
                      ? 1 / siteCurrency.exchangeRate
                      : siteCurrency.exchangeRate
                }
                const costDisplay = formatScaledPrice(
                  row,
                  siteCurrency,
                  rescalePreview,
                  t
                )
                const modelFactor =
                  row.markup_override === undefined
                    ? previewFactor
                    : 1 + row.markup_override / 100
                let sellingDisplay: ReturnType<typeof formatScaledPrice>
                if (row.markup_error) {
                  sellingDisplay = {
                    summary: row.markup_error,
                    tooltip: row.markup_error,
                  }
                } else if (row.custom_price && row.selling_expr) {
                  sellingDisplay = summarizeBillingExpr(
                    row.selling_expr,
                    1,
                    siteCurrency,
                    t
                  )
                } else {
                  sellingDisplay = formatScaledPrice(
                    row,
                    siteCurrency,
                    rescalePreview * modelFactor,
                    t
                  )
                }
                return (
                  <TableRow key={row.model_name}>
                    <TableCell className='font-mono text-xs whitespace-nowrap'>
                      {row.model_name}
                    </TableCell>
                    <TableCell
                      className='max-w-[300px] truncate text-xs whitespace-nowrap'
                      title={costDisplay.tooltip || undefined}
                    >
                      {costDisplay.summary}
                    </TableCell>
                    <TableCell
                      className='max-w-[300px] truncate text-xs whitespace-nowrap'
                      title={
                        sellingDisplay.tooltip || row.selling_expr || undefined
                      }
                    >
                      {sellingDisplay.summary}
                    </TableCell>
                    <TableCell className='text-xs whitespace-nowrap'>
                      <StatusBadge
                        variant={row.is_priority_winner ? 'success' : 'neutral'}
                        size='sm'
                        showDot={false}
                        copyable={false}
                        label={priorityLabel}
                      />
                    </TableCell>
                    <TableCell className='text-right'>
                      <Button
                        type='button'
                        size='sm'
                        variant={isLocked ? 'default' : 'outline'}
                        disabled={busy}
                        aria-pressed={isLocked}
                        onClick={() => toggleLock(row.model_name)}
                      >
                        {isLocked ? (
                          <Lock className='h-3.5 w-3.5' />
                        ) : (
                          <Unlock className='h-3.5 w-3.5' />
                        )}
                      </Button>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </div>
      </div>
    )
  }

  return (
    <>
      <Dialog
        open
        onOpenChange={(open) => {
          if (!open && !busy) props.onClose()
        }}
        showCloseButton={!busy}
        contentClassName='max-h-[90dvh] sm:max-w-5xl'
        title={`${t('Price & Balance Maintenance')} · ${props.channel.name}`}
        description={t(
          'Automatically probe upstream costs, adjust selling prices by percentage, lock individual models, and configure low-balance alerts.'
        )}
        footer={
          <>
            <Button
              type='button'
              variant='outline'
              disabled={busy}
              onClick={props.onClose}
            >
              {t('Close')}
            </Button>
            {isRoot && (
              <Button
                type='button'
                variant='outline'
                disabled={busy || maintenanceQuery.isLoading || !data}
                onClick={() => saveMutation.mutate(true)}
              >
                {t('Apply selling prices')}
              </Button>
            )}
            <Button
              type='button'
              disabled={busy || maintenanceQuery.isLoading || !data}
              onClick={() => saveMutation.mutate(false)}
            >
              {saveMutation.isPending && (
                <Loader2 className='mr-1.5 h-3.5 w-3.5 animate-spin' />
              )}
              {t('Save settings')}
            </Button>
          </>
        }
      >
        {dialogBody}
      </Dialog>

      <ConfirmDialog
        open={activeProbeConfirmOpen}
        onOpenChange={setActiveProbeConfirmOpen}
        title={t('Active Sub2API probe')}
        desc={t(
          'This sends 2 minimal chat requests per model (up to 15 models) to solve exact upstream costs from /v1/usage deltas. This consumes a small amount of upstream balance.'
        )}
        confirmText={t('Start probe')}
        isLoading={probeMutation.isPending}
        handleConfirm={() => {
          setActiveProbeConfirmOpen(false)
          probeMutation.mutate(true)
        }}
      />
    </>
  )
}

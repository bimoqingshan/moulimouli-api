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
import { ArrowRightLeft, ChevronDown, ChevronUp, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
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
import { TitledCard } from '@/components/ui/titled-card'
import { isChineseLanguage } from '@/features/products/api'
import { useSystemConfig } from '@/hooks/use-system-config'
import { api } from '@/lib/api'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { handleServerError } from '@/lib/handle-server-error'

interface ClientV1Envelope<T> {
  code: number
  message?: string
  data?: T
}

export interface ProductTransferTarget {
  id: string
  name: string
  nameZh: string
  creditsPerUsd: number
  unitLabel: string
  unitLabelZh: string
  minUsd: number
  maxUsd: number
}

export interface ProductQuotaTransferRecord {
  transfer_id: string
  target_product: string
  quota_amount?: number
  usd_amount: number
  target_credits: number
  status: 'pending' | 'completed' | 'refunded'
  error_message?: string
  created_at: number
}

const DEFAULT_VISIBLE_HISTORY = 3

export function ProductQuotaTransferCard(props: {
  onTransferComplete?: () => void
}) {
  const { t, i18n } = useTranslation()
  const { currency } = useSystemConfig()
  const isCNY = currency?.quotaDisplayType === 'CNY'
  const quotaPerUnit =
    currency?.quotaPerUnit && currency.quotaPerUnit > 0
      ? currency.quotaPerUnit
      : 500000
  const queryClient = useQueryClient()
  const isZh = isChineseLanguage(i18n.resolvedLanguage || i18n.language)

  const [selectedTargetId, setSelectedTargetId] = useState('')
  const [usdInput, setUsdInput] = useState('10')
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [historyExpanded, setHistoryExpanded] = useState(false)

  const targetsQuery = useQuery({
    queryKey: ['wallet', 'product-transfer-targets'],
    queryFn: async () => {
      const res = await api.get<ClientV1Envelope<ProductTransferTarget[]>>(
        '/api/v1/transfers/targets',
        { skipErrorHandler: true }
      )
      return res.data.code === 0 && res.data.data ? res.data.data : []
    },
    staleTime: 60_000,
  })

  const targets = targetsQuery.data ?? []

  const historyQuery = useQuery({
    queryKey: ['wallet', 'product-transfers'],
    enabled: targets.length > 0,
    queryFn: async () => {
      const res = await api.get<ClientV1Envelope<ProductQuotaTransferRecord[]>>(
        '/api/v1/transfers',
        { skipErrorHandler: true }
      )
      return res.data.code === 0 && res.data.data ? res.data.data : []
    },
  })

  const createMutation = useMutation({
    mutationFn: async (payload: {
      target_product: string
      amount: number
      usd_amount: number
    }) => {
      const res = await api.post<ClientV1Envelope<ProductQuotaTransferRecord>>(
        '/api/v1/transfers',
        payload,
        { skipErrorHandler: true }
      )
      if (res.data.code !== 0 || !res.data.data) {
        throw new Error(res.data.message || t('Quota transfer failed'))
      }
      return res.data.data
    },
    onSuccess: (record) => {
      setConfirmOpen(false)
      void queryClient.invalidateQueries({
        queryKey: ['wallet', 'product-transfers'],
      })
      props.onTransferComplete?.()
      if (record.status === 'pending') {
        toast.warning(
          t('Transfer is pending remote confirmation. You can retry safely.')
        )
      } else {
        toast.success(t('Quota transferred successfully'))
      }
    },
    onError: (err) => {
      setConfirmOpen(false)
      void queryClient.invalidateQueries({
        queryKey: ['wallet', 'product-transfers'],
      })
      props.onTransferComplete?.()
      handleServerError(err, t('Quota transfer failed'))
    },
  })

  const retryMutation = useMutation({
    mutationFn: async (transferId: string) => {
      const res = await api.post<ClientV1Envelope<ProductQuotaTransferRecord>>(
        `/api/v1/transfers/${encodeURIComponent(transferId)}/retry`,
        {},
        { skipErrorHandler: true }
      )
      if (res.data.code !== 0 || !res.data.data) {
        throw new Error(res.data.message || t('Retry failed'))
      }
      return res.data.data
    },
    onSuccess: (record) => {
      void queryClient.invalidateQueries({
        queryKey: ['wallet', 'product-transfers'],
      })
      props.onTransferComplete?.()
      if (record.status === 'completed') {
        toast.success(t('Quota transferred successfully'))
      } else {
        toast.warning(
          t('Transfer is pending remote confirmation. You can retry safely.')
        )
      }
    },
    onError: (err) => {
      void queryClient.invalidateQueries({
        queryKey: ['wallet', 'product-transfers'],
      })
      props.onTransferComplete?.()
      handleServerError(err, t('Retry failed'))
    },
  })

  if (targets.length === 0) {
    return null
  }

  const activeTarget =
    targets.find((item) => item.id === selectedTargetId) ?? targets[0]
  const parsedUsd = Number.parseFloat(usdInput)
  const validAmount =
    Number.isFinite(parsedUsd) &&
    parsedUsd >= activeTarget.minUsd &&
    parsedUsd <= activeTarget.maxUsd
  const previewCredits = validAmount
    ? Math.round(parsedUsd * activeTarget.creditsPerUsd * 100) / 100
    : 0
  const targetName = isZh ? activeTarget.nameZh : activeTarget.name
  const unitLabel = isZh ? activeTarget.unitLabelZh : activeTarget.unitLabel
  const history = historyQuery.data ?? []
  const hasMoreHistory = history.length > DEFAULT_VISIBLE_HISTORY
  const visibleHistory = historyExpanded
    ? history
    : history.slice(0, DEFAULT_VISIBLE_HISTORY)

  return (
    <>
      <TitledCard
        title={<h3>{t('Transfer Quota to MouliMouli Products')}</h3>}
        icon={<ArrowRightLeft />}
        iconTone='info'
        iconClassName='rounded-xl'
        className='rounded-3xl'
        titleClassName='console-page-title text-lg sm:text-xl'
        description={t(
          'One-way transfer from your main gateway wallet to bound product accounts. Credits recharged directly on other platforms remain managed by those platforms.'
        )}
        descriptionClassName='mt-1 leading-5 text-pretty'
        contentClassName='space-y-4 p-4 sm:p-6'
        disableHoverEffect
      >
        <div className='grid items-end gap-4 @min-[40rem]/wallet:grid-cols-[1fr_1fr_auto]'>
          <div className='min-w-0 space-y-2.5'>
            <Label htmlFor='transfer-product'>{t('Target product')}</Label>
            <Select
              value={activeTarget.id}
              onValueChange={(value) => {
                if (value) setSelectedTargetId(value)
              }}
            >
              <SelectTrigger
                id='transfer-product'
                aria-label={t('Target product')}
                className='w-full rounded-xl data-[size=default]:h-11'
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {targets.map((item) => (
                  <SelectItem key={item.id} value={item.id}>
                    {isZh ? item.nameZh : item.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className='min-w-0 space-y-2.5'>
            <Label htmlFor='product-transfer-usd'>
              {isCNY ? t('Amount (CNY)') : t('Amount (USD)')}
            </Label>
            <div className='relative'>
              {isCNY && (
                <span className='text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm'>
                  ¥
                </span>
              )}
              <Input
                id='product-transfer-usd'
                type='number'
                min={activeTarget.minUsd}
                max={activeTarget.maxUsd}
                step='0.5'
                className={
                  isCNY
                    ? 'h-11 rounded-xl pl-7 tabular-nums'
                    : 'h-11 rounded-xl tabular-nums'
                }
                value={usdInput}
                onChange={(e) => setUsdInput(e.target.value)}
              />
            </div>
          </div>
          <div className='flex flex-col justify-end'>
            <Button
              type='button'
              className='h-auto min-h-11 rounded-xl px-5 py-2 whitespace-normal'
              disabled={!validAmount || createMutation.isPending}
              onClick={() => setConfirmOpen(true)}
            >
              {t('Transfer now')}
            </Button>
          </div>
        </div>

        <p className='bg-muted/40 text-muted-foreground rounded-xl px-4 py-3 text-sm leading-5 wrap-anywhere tabular-nums'>
          {isCNY
            ? t(
                'Estimated credit: {{credits}} {{unit}} (rate: 1 CNY = {{rate}} {{unit}})',
                {
                  credits: previewCredits,
                  unit: unitLabel,
                  rate: activeTarget.creditsPerUsd,
                }
              )
            : t(
                'Estimated credit: {{credits}} {{unit}} (rate: 1 USD = {{rate}} {{unit}})',
                {
                  credits: previewCredits,
                  unit: unitLabel,
                  rate: activeTarget.creditsPerUsd,
                }
              )}
        </p>

        {history.length > 0 && (
          <div className='border-border space-y-3 border-t pt-4'>
            <div className='flex items-center justify-between gap-2'>
              <p className='text-sm font-semibold'>
                {t('Recent product transfers')}
              </p>
              {hasMoreHistory && (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  aria-expanded={historyExpanded}
                  className='h-9 rounded-xl px-3 text-xs'
                  onClick={() => setHistoryExpanded((prev) => !prev)}
                >
                  {historyExpanded ? (
                    <>
                      <ChevronUp className='mr-1 size-3.5' aria-hidden='true' />
                      {t('Collapse')}
                    </>
                  ) : (
                    <>
                      <ChevronDown
                        className='mr-1 size-3.5'
                        aria-hidden='true'
                      />
                      {t('Show all ({{count}})', { count: history.length })}
                    </>
                  )}
                </Button>
              )}
            </div>
            <div className='min-w-0 space-y-2.5'>
              {visibleHistory.map((item) => (
                <div
                  key={item.transfer_id}
                  className='bg-muted/30 motion-safe:animate-in motion-safe:fade-in flex flex-wrap items-center justify-between gap-2 rounded-xl px-4 py-3 text-sm wrap-anywhere tabular-nums'
                >
                  <div className='min-w-0'>
                    <span className='font-medium'>{item.target_product}</span>
                    <span className='text-muted-foreground ml-2'>
                      {item.quota_amount && item.quota_amount > 0
                        ? formatBillingCurrencyFromUSD(
                            item.quota_amount / quotaPerUnit,
                            {
                              digitsLarge: 2,
                              digitsSmall: 2,
                              abbreviate: false,
                            }
                          )
                        : `$${item.usd_amount.toFixed(2)}`}{' '}
                      → {item.target_credits} {unitLabel}
                    </span>
                  </div>
                  <div className='flex items-center gap-2'>
                    <Badge
                      variant={
                        item.status === 'completed' ? 'default' : 'outline'
                      }
                    >
                      {item.status}
                    </Badge>
                    {item.status === 'pending' && (
                      <Button
                        type='button'
                        size='sm'
                        variant='ghost'
                        disabled={retryMutation.isPending}
                        onClick={() => retryMutation.mutate(item.transfer_id)}
                      >
                        <RefreshCw className='mr-1 size-3' aria-hidden='true' />
                        {t('Retry')}
                      </Button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </TitledCard>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('Confirm quota transfer')}
        desc={
          isCNY
            ? t(
                'Transfer ¥{{amount}} from your main wallet to {{product}} (approx. {{credits}} {{unit}})? This one-way transfer cannot be reversed.',
                {
                  amount: validAmount ? parsedUsd.toFixed(2) : '0.00',
                  product: targetName,
                  credits: previewCredits,
                  unit: unitLabel,
                }
              )
            : t(
                'Transfer ${{usd}} from your main wallet to {{product}} (approx. {{credits}} {{unit}})? This one-way transfer cannot be reversed.',
                {
                  usd: validAmount ? parsedUsd.toFixed(2) : '0.00',
                  product: targetName,
                  credits: previewCredits,
                  unit: unitLabel,
                }
              )
        }
        confirmText={t('Confirm transfer')}
        isLoading={createMutation.isPending}
        handleConfirm={() =>
          createMutation.mutate({
            target_product: activeTarget.id,
            amount: parsedUsd,
            usd_amount: parsedUsd,
          })
        }
      />
    </>
  )
}

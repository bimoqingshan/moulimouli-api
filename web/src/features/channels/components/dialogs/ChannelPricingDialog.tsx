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
import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import {
  getModelPricing,
  useSaveModelPricing,
} from '@/features/model-pricing/api'
import { fetchUpstreamRatios } from '@/features/system-settings/api'
import {
  describeSyncPrice,
  describeSyncPriceChange,
} from '@/features/system-settings/models/upstream-ratio-sync-helpers'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  channelPriceChanges,
  channelPriceRows,
  percentSchema,
  previewChannelPrice,
  type PriceBasis,
} from '../../lib/channel-pricing'
import type { Channel } from '../../types'

export function ChannelPricingDialog(props: {
  channel: Channel
  onClose: () => void
}) {
  const { t } = useTranslation()
  const { channel } = props
  const [basis, setBasis] = useState<PriceBasis>('upstream')
  const [percent, setPercent] = useState('0')
  const [selected, setSelected] = useState(new Set<string>())
  const save = useSaveModelPricing()
  const snapshot = useQuery({
    queryKey: ['model-pricing-config', 'channel', channel.id],
    queryFn: () => getModelPricing(),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const probe = useQuery({
    queryKey: ['channel-price-probe', channel.id],
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
    meta: { errorToast: false },
    queryFn: async () => {
      const result = requireServerSuccess(
        await fetchUpstreamRatios({
          channel_ids: [channel.id],
          timeout: 10,
          include_unchanged: true,
        })
      )
      const failure = result.data.test_results.find(
        (item) => item.status === 'error'
      )
      if (failure) {
        throw new Error(failure.error || t('Failed to fetch upstream prices'))
      }
      return result.data.prices
    },
  })
  const rows = useMemo(
    () =>
      snapshot.data
        ? channelPriceRows(channel, snapshot.data, probe.data ?? {})
        : [],
    [snapshot.data, channel, probe.data]
  )
  const parsed = percentSchema.safeParse(percent)
  const previews = rows.map((row) => ({
    row,
    preview: previewChannelPrice(row, basis, parsed.data ?? 0),
  }))
  const eligible = previews.filter(
    ({ preview }) => 'changed' in preview && preview.changed
  )
  const changes = eligible.flatMap(({ row, preview }) =>
    selected.has(row.name) && preview.values
      ? [{ row, price: preview.values }]
      : []
  )
  const busy =
    save.isPending ||
    snapshot.isFetching ||
    (basis === 'upstream' && probe.isFetching)
  function apply() {
    if (!snapshot.data || busy || !parsed.success || !changes.length) return
    try {
      const updates = channelPriceChanges(snapshot.data, changes, basis)
      if (!updates.length) {
        toast.info(t('No price differences found'))
        return
      }
      save.mutate(updates, {
        onSuccess: () => {
          toast.success(t('Prices synced successfully'))
          props.onClose()
        },
      })
    } catch (error) {
      handleServerError(error, t('Failed to sync prices'))
    }
  }
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) props.onClose()
      }}
      className='max-h-[90dvh] overflow-y-auto sm:max-w-5xl'
      title={`${t('Upstream price sync')} · ${channel.name}`}
      desc={t(
        'Base prices apply to all channels using the same model ID. Group multipliers still apply.'
      )}
      confirmText={`${t('Apply changes')} · ${formatNumber(changes.length)}`}
      disabled={busy || !parsed.success || !changes.length}
      isLoading={save.isPending}
      handleConfirm={apply}
    >
      <div className='flex flex-wrap items-center gap-2'>
        {(['upstream', 'current'] as const).map((key) => (
          <Button
            size='sm'
            key={key}
            aria-pressed={basis === key}
            variant={key === basis ? 'default' : 'outline'}
            disabled={save.isPending}
            onClick={() => {
              if (key !== basis) {
                setBasis(key)
                setSelected(new Set())
              }
            }}
          >
            {key === 'upstream' ? t('Upstream') : t('Current Price')}
          </Button>
        ))}
        <label className='flex items-center gap-2 text-sm'>
          {t('Adjustment (%)')}
          <Input
            className='w-24'
            type='number'
            step='any'
            value={percent}
            disabled={save.isPending}
            onChange={(event) => setPercent(event.target.value)}
            aria-invalid={!parsed.success}
          />
        </label>
        {[-10, 0, 10, 20].map((value) => (
          <Button
            size='sm'
            variant='outline'
            key={value}
            disabled={save.isPending}
            onClick={() => setPercent(String(value))}
          >
            {value > 0 ? '+' : ''}
            {value}%
          </Button>
        ))}
      </div>
      {!parsed.success && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Enter a percentage greater than -100.')}
        </p>
      )}
      {snapshot.isError && (
        <ErrorState
          onRetry={() => void snapshot.refetch()}
          title={t('Failed to load model pricing')}
        />
      )}
      {busy && !save.isPending && <LoadingState />}
      {basis === 'upstream' && probe.isError && (
        <ErrorState
          className='min-h-24'
          title={t('Failed to fetch upstream prices')}
          description={probe.error.message}
          onRetry={() => {
            setSelected(new Set())
            void probe.refetch()
          }}
        />
      )}
      {snapshot.data && (basis === 'current' || probe.isSuccess) && (
        <>
          <label className='flex items-center gap-2 text-sm'>
            <Checkbox
              checked={
                eligible.length > 0 && changes.length === eligible.length
              }
              disabled={busy || !parsed.success || !eligible.length}
              onCheckedChange={(checked) =>
                setSelected(
                  new Set(checked ? eligible.map(({ row }) => row.name) : [])
                )
              }
            />
            {t('Select all')} · {formatNumber(eligible.length)} /{' '}
            {formatNumber(rows.length)}
          </label>
          <div className='max-h-[50dvh] min-w-0 divide-y overflow-y-auto rounded-xl border'>
            {previews.map(({ row, preview }) => {
              const prices = describeSyncPriceChange(
                row.current,
                preview.values,
                t
              )
              const available =
                parsed.success && 'changed' in preview && !!preview.changed
              return (
                <div
                  key={row.name}
                  className='grid gap-3 p-3 text-xs wrap-anywhere sm:grid-cols-4'
                >
                  <label className='flex items-start gap-2 font-medium'>
                    <Checkbox
                      disabled={!available || busy}
                      checked={available && selected.has(row.name)}
                      onCheckedChange={(checked) => {
                        const next = new Set(selected)
                        if (checked) next.add(row.name)
                        else next.delete(row.name)
                        setSelected(next)
                      }}
                    />
                    {row.name}
                    {row.target !== row.name && ` → ${row.target}`}
                  </label>
                  <div className='whitespace-pre-line'>
                    <p className='text-muted-foreground'>
                      {t('Current Price')}
                    </p>
                    {prices.current}
                  </div>
                  <div className='whitespace-pre-line'>
                    <p className='text-muted-foreground'>{t('Upstream')}</p>
                    {row.upstream ? describeSyncPrice(row.upstream, t) : '—'}
                  </div>
                  <div className='font-medium whitespace-pre-line'>
                    <p className='text-muted-foreground'>
                      {t('Price after saving')}
                    </p>
                    {parsed.success && prices.newVal}
                    {preview.error && t(preview.error)}
                  </div>
                </div>
              )
            })}
          </div>
        </>
      )}
    </ConfirmDialog>
  )
}

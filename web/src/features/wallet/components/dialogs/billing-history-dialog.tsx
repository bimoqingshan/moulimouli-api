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
import { Search, ReceiptText, ChevronLeft, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { StatusBadge } from '@/components/status-badge'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'
import {
  formatCurrencyFromUSD,
  formatLocalCurrencyAmount,
} from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import { useBillingHistory } from '../../hooks/use-billing-history'
import {
  getStatusConfig,
  getPaymentMethodName,
  formatTimestamp,
} from '../../lib/billing'

interface BillingHistoryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function BillingHistoryDialog({
  open,
  onOpenChange,
}: BillingHistoryDialogProps) {
  const { t } = useTranslation()
  const { currency } = useSystemConfig()
  const isCNYMode = currency?.quotaDisplayType === 'CNY'
  const {
    records,
    total,
    page,
    pageSize,
    keyword,
    loading,
    completing,
    isAdmin,
    handlePageChange,
    handlePageSizeChange,
    handleSearch,
    handleCompleteOrder,
  } = useBillingHistory()

  const [confirmTradeNo, setConfirmTradeNo] = useState<string | null>(null)

  const totalPages = Math.ceil(total / pageSize)

  const handleConfirmComplete = async () => {
    if (confirmTradeNo) {
      const success = await handleCompleteOrder(confirmTradeNo)
      if (success) {
        setConfirmTradeNo(null)
      }
    }
  }

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={onOpenChange}
        title={t('Billing History')}
        description={t(
          'View your topup transaction records and payment history'
        )}
        contentClassName='flex max-h-(--dialog-available-height) flex-col max-sm:w-screen max-sm:max-w-none max-sm:rounded-none max-sm:p-4 sm:max-w-4xl'
        contentHeight='auto'
        footerClassName='sm:justify-between sm:px-6 sm:py-3'
        footer={
          !loading &&
          records.length > 0 && (
            <div className='flex w-full flex-wrap items-center justify-between gap-2'>
              <span className='text-muted-foreground text-xs tabular-nums sm:text-sm'>
                {t('Showing')} {(page - 1) * pageSize + 1}–
                {Math.min(page * pageSize, total)} {t('of')} {total}
              </span>
              <div className='flex items-center gap-2'>
                <Button
                  variant='outline'
                  size='icon-lg'
                  aria-label={t('Previous page')}
                  onClick={() => handlePageChange(page - 1)}
                  disabled={page <= 1}
                >
                  <ChevronLeft aria-hidden='true' />
                </Button>
                <span className='text-muted-foreground text-sm tabular-nums'>
                  <strong className='text-foreground font-medium'>
                    {page}
                  </strong>{' '}
                  / {totalPages}
                </span>
                <Button
                  variant='outline'
                  size='icon-lg'
                  aria-label={t('Next page')}
                  onClick={() => handlePageChange(page + 1)}
                  disabled={page >= totalPages}
                >
                  <ChevronRight aria-hidden='true' />
                </Button>
              </div>
            </div>
          )
        }
      >
        <div className='min-h-0 space-y-3'>
          {/* Search and Filter Bar */}
          <div className='bg-background sticky top-0 z-10 flex items-center gap-2 py-1'>
            <div className='relative min-w-0 flex-1'>
              <Search className='text-muted-foreground absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2' />
              <Input
                type='search'
                aria-label={t('Search by order number...')}
                placeholder={t('Search by order number...')}
                value={keyword}
                onChange={(e) => handleSearch(e.target.value)}
                className='h-10 pl-10'
              />
            </div>
            <Select
              items={[
                { value: '10', label: t('10 / page') },
                { value: '20', label: t('20 / page') },
                { value: '50', label: t('50 / page') },
                { value: '100', label: t('100 / page') },
              ]}
              value={pageSize.toString()}
              onValueChange={(value) =>
                value !== null && handlePageSizeChange(Number.parseInt(value))
              }
            >
              <SelectTrigger
                aria-label={t('Rows per page')}
                className='max-w-[44%] min-w-0 data-[size=default]:h-10 sm:w-32'
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  <SelectItem value='10'>{t('10 / page')}</SelectItem>
                  <SelectItem value='20'>{t('20 / page')}</SelectItem>
                  <SelectItem value='50'>{t('50 / page')}</SelectItem>
                  <SelectItem value='100'>{t('100 / page')}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>

          {/* Records List */}
          <div aria-busy={loading} className='min-w-0'>
            {loading && (
              <div className='space-y-3'>
                {['first', 'second', 'third', 'fourth', 'fifth'].map(
                  (placeholder) => (
                    <div
                      key={placeholder}
                      className='rounded-lg border p-3 sm:p-4'
                    >
                      <div className='flex items-start justify-between'>
                        <div className='min-w-0 flex-1 space-y-2'>
                          <Skeleton className='h-4 w-48 max-w-full' />
                          <Skeleton className='h-3 w-32 max-w-full' />
                        </div>
                        <Skeleton className='h-5 w-16' />
                      </div>
                      <div className='mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4'>
                        <Skeleton className='h-3 w-full' />
                        <Skeleton className='h-3 w-full' />
                        <Skeleton className='h-3 w-full' />
                      </div>
                    </div>
                  )
                )}
              </div>
            )}
            {!loading && records.length === 0 && (
              <EmptyState
                icon={ReceiptText}
                className='min-h-48'
                title={t('No billing records found')}
                description={
                  keyword
                    ? t('Try adjusting your search')
                    : t('Your transaction history will appear here')
                }
                action={
                  keyword ? (
                    <Button variant='outline' onClick={() => handleSearch('')}>
                      {t('Clear search')}
                    </Button>
                  ) : undefined
                }
              />
            )}
            {!loading && records.length > 0 && (
              <div className='space-y-3'>
                {records.map((record) => {
                  const statusConfig = getStatusConfig(record.status)
                  const provider = record.payment_provider?.trim() ?? ''
                  const isCNYLocalOrder =
                    isCNYMode &&
                    (provider === 'epay' ||
                      provider === 'xunhupay' ||
                      (provider === '' &&
                        !['stripe', 'waffo', 'waffo_pancake', 'creem'].includes(
                          record.payment_method
                        )))
                  return (
                    <article
                      key={record.id}
                      aria-label={record.trade_no}
                      className='bg-card min-w-0 rounded-xl border p-3.5 sm:p-4'
                    >
                      {/* Header Row */}
                      <div className='flex items-start justify-between gap-2'>
                        <div className='min-w-0 flex-1 space-y-1'>
                          <div className='flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1'>
                            <code className='text-foreground max-w-full font-mono text-sm font-medium wrap-anywhere'>
                              {record.trade_no}
                            </code>
                            <CopyButton
                              value={record.trade_no}
                              aria-label={t('Copy order number {{number}}', {
                                number: record.trade_no,
                              })}
                              tooltip={t('Copy')}
                              className='text-muted-foreground size-8'
                              iconClassName='size-3.5'
                            />
                            {isAdmin && record.user_id != null && (
                              <StatusBadge
                                label={`${t('User ID')}: ${record.user_id}`}
                                variant='neutral'
                                size='sm'
                                copyText={String(record.user_id)}
                              />
                            )}
                          </div>
                          <div className='text-muted-foreground text-xs'>
                            {formatTimestamp(record.create_time)}
                          </div>
                        </div>
                        <StatusBadge
                          label={t(statusConfig.label)}
                          variant={statusConfig.variant}
                          showDot
                          copyable={false}
                        />
                      </div>

                      {/* Details Grid */}
                      <dl className='mt-3 grid min-w-0 grid-cols-2 gap-3 border-t pt-3 tabular-nums sm:grid-cols-3 sm:gap-4'>
                        <div className='col-span-full min-w-0 space-y-1 wrap-anywhere sm:col-span-1'>
                          <dt className='text-muted-foreground text-xs'>
                            {t('Payment Method')}
                          </dt>
                          <dd className='text-sm font-medium'>
                            {getPaymentMethodName(record.payment_method, t)}
                          </dd>
                        </div>
                        <div className='min-w-0 space-y-1 wrap-anywhere'>
                          <dt className='text-muted-foreground text-xs'>
                            {t('Amount')}
                          </dt>
                          <dd className='text-sm font-semibold'>
                            {isCNYLocalOrder
                              ? formatLocalCurrencyAmount(record.amount, {
                                  digitsLarge: 2,
                                  digitsSmall: 2,
                                  abbreviate: false,
                                })
                              : formatCurrencyFromUSD(record.amount, {
                                  digitsLarge: 2,
                                  digitsSmall: 2,
                                  abbreviate: false,
                                })}
                          </dd>
                        </div>
                        <div className='min-w-0 space-y-1 wrap-anywhere'>
                          <dt className='text-muted-foreground text-xs'>
                            {t('Payment')}
                          </dt>
                          <dd className='text-foreground text-sm font-semibold'>
                            {isCNYLocalOrder
                              ? `¥${formatNumber(record.money)}`
                              : formatNumber(record.money)}
                          </dd>
                        </div>
                      </dl>

                      {/* Admin Actions */}
                      {isAdmin && record.status === 'pending' && (
                        <div className='mt-4 flex justify-end'>
                          <Button
                            size='sm'
                            variant='outline'
                            onClick={() => setConfirmTradeNo(record.trade_no)}
                            disabled={completing}
                          >
                            {t('Complete Order')}
                          </Button>
                        </div>
                      )}
                    </article>
                  )
                })}
              </div>
            )}
          </div>
        </div>
      </Dialog>

      {/* Confirm Complete Order Dialog */}
      <AlertDialog
        open={!!confirmTradeNo}
        onOpenChange={(open) => !open && setConfirmTradeNo(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('Complete Order')}</AlertDialogTitle>
            <AlertDialogDescription>
              {t(
                'Are you sure you want to manually complete this order? The user will be credited with the corresponding quota.'
              )}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={completing}>
              {t('Cancel')}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={handleConfirmComplete}
              disabled={completing}
            >
              {completing ? t('Processing...') : t('Confirm')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}

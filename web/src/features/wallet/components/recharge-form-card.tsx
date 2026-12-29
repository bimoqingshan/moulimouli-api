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
import {
  Check,
  ChevronRight,
  CreditCard,
  Ticket,
  Gift,
  ExternalLink,
  Loader2,
  WalletCards,
} from 'lucide-react'
import { useId, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { TitledCard } from '@/components/ui/titled-card'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  formatCurrency,
  getDiscountLabel,
  getPaymentIcon,
  getMinTopupAmount,
  calculatePresetPricing,
} from '../lib'
import type {
  PaymentMethod,
  PresetAmount,
  TopupInfo,
  CreemProduct,
  WaffoPayMethod,
} from '../types'
import { CreemProductsSection } from './creem-products-section'

interface RechargeFormCardProps {
  topupInfo: TopupInfo | null
  presetAmounts: PresetAmount[]
  selectedPreset: number | null
  onSelectPreset: (preset: PresetAmount) => void
  topupAmount: number
  onTopupAmountChange: (amount: number) => void
  quoteError?: string
  onRetry?: () => void
  paymentAmount: number
  calculating: boolean
  onPaymentMethodSelect: (method: PaymentMethod) => void
  paymentLoading: string | null
  redemptionCode: string
  onRedemptionCodeChange: (code: string) => void
  onRedeem: () => void
  redeeming: boolean
  topupLink?: string
  loading?: boolean
  priceRatio?: number
  usdExchangeRate?: number
  isCNY?: boolean
  creemProducts?: CreemProduct[]
  enableCreemTopup?: boolean
  onCreemProductSelect?: (product: CreemProduct) => void
  enableWaffoTopup?: boolean
  waffoPayMethods?: WaffoPayMethod[]
  waffoMinTopup?: number
  onWaffoMethodSelect?: (method: WaffoPayMethod, index: number) => void
  enableWaffoPancakeTopup?: boolean
}

export function RechargeFormCard({
  topupInfo,
  presetAmounts,
  selectedPreset,
  onSelectPreset,
  topupAmount,
  onTopupAmountChange,
  paymentAmount,
  quoteError,
  onRetry,
  calculating,
  onPaymentMethodSelect,
  paymentLoading,
  redemptionCode,
  onRedemptionCodeChange,
  onRedeem,
  redeeming,
  topupLink,
  loading,
  priceRatio = 1,
  usdExchangeRate = 1,
  isCNY = false,
  creemProducts,
  enableCreemTopup,
  onCreemProductSelect,
  enableWaffoTopup,
  waffoPayMethods,
  waffoMinTopup,
  onWaffoMethodSelect,
  enableWaffoPancakeTopup,
}: RechargeFormCardProps) {
  const { t } = useTranslation()
  const amountId = useId()
  const [invalidDraft, setInvalidDraft] = useState('')
  const handleAmountChange = (value: string) => {
    const amount = Number(value)
    const valid = Number.isSafeInteger(amount) && amount > 0
    setInvalidDraft(valid ? '' : value)
    onTopupAmountChange(valid ? amount : 0)
  }

  const hasConfigurableTopup =
    topupInfo?.enable_xunhupay_topup ||
    topupInfo?.enable_online_topup ||
    topupInfo?.enable_stripe_topup ||
    enableWaffoTopup ||
    enableWaffoPancakeTopup
  const hasAnyTopup = hasConfigurableTopup || enableCreemTopup
  const hasStandardPaymentMethods =
    Array.isArray(topupInfo?.pay_methods) && topupInfo.pay_methods.length > 0
  const hasWaffoPaymentMethods =
    Array.isArray(waffoPayMethods) && waffoPayMethods.length > 0
  const minTopup = getMinTopupAmount(topupInfo)
  const currencyPrefix = isCNY ? '¥' : ''
  const redemptionEnabled = topupInfo?.enable_redemption !== false

  if (loading) {
    return (
      <Card data-card-hover='false' className='gap-0 overflow-hidden py-0'>
        <CardHeader className='border-b p-3 !pb-3 sm:p-5 sm:!pb-5'>
          <Skeleton className='h-6 w-32' />
          <Skeleton className='mt-2 h-4 w-48' />
        </CardHeader>
        <CardContent className='space-y-4 p-3 sm:space-y-6 sm:p-5'>
          <div className='space-y-5'>
            {/* Preset Amounts Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-16' />
              <div className='grid grid-cols-2 gap-2 sm:grid-cols-3'>
                {Array.from({ length: 8 }, (_, index) => `preset-${index}`).map(
                  (key) => (
                    <Skeleton key={key} className='h-[72px] rounded-lg' />
                  )
                )}
              </div>
            </div>

            {/* Custom Amount Input Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-28' />
              <Skeleton className='h-[42px] w-full' />
            </div>

            {/* Payment Methods Skeleton */}
            <div className='space-y-3'>
              <Skeleton className='h-3 w-32' />
              <div className='flex flex-wrap gap-3'>
                {['primary', 'secondary', 'tertiary'].map((key) => (
                  <Skeleton key={key} className='h-10 w-24 rounded-lg' />
                ))}
              </div>
            </div>
          </div>

          {/* Redemption Code Section Skeleton */}
          <div className='space-y-3 border-t pt-8'>
            <Skeleton className='h-3 w-24' />
            <div className='flex gap-2'>
              <Skeleton className='h-10 flex-1' />
              <Skeleton className='h-10 w-20' />
            </div>
          </div>
        </CardContent>
      </Card>
    )
  }

  if (!topupInfo) {
    return (
      <ErrorState
        className='min-h-0 border'
        title={t('Could not load payment options')}
        onRetry={onRetry}
      />
    )
  }

  const invalidAmount = topupAmount <= 0 || topupAmount < minTopup
  return (
    <TitledCard
      title={<h3>{t('Recharge')}</h3>}
      description={
        hasConfigurableTopup
          ? t('Choose an amount and payment method')
          : undefined
      }
      icon={<WalletCards />}
      className='rounded-3xl'
      iconClassName='rounded-xl bg-brand-accent-wash text-brand-accent-ink'
      titleClassName='console-page-title text-lg sm:text-xl'
      disableHoverEffect
      contentClassName={cn(
        '@container/topup min-w-0 p-4 sm:p-6',
        !hasAnyTopup && !redemptionEnabled
          ? 'grid gap-3 @min-[44rem]/wallet:grid-cols-2'
          : 'space-y-5'
      )}
    >
      {/* Online Topup Section */}
      {hasAnyTopup ? (
        <div className='space-y-5'>
          {hasConfigurableTopup && (
            <>
              {presetAmounts.length > 0 && (
                <div className='space-y-2.5 sm:space-y-3'>
                  <div id='preset-label' className='text-sm font-medium'>
                    {t('Amount')}
                  </div>
                  <div
                    role='group'
                    aria-labelledby='preset-label'
                    className='grid grid-cols-2 gap-2.5 @min-[25rem]/topup:grid-cols-3 @min-[39rem]/topup:grid-cols-4'
                  >
                    {presetAmounts.map((preset) => {
                      const presetId = `${amountId}-${preset.value}`
                      const discount =
                        preset.discount ||
                        topupInfo?.discount?.[preset.value] ||
                        1.0
                      const {
                        displayValue,
                        actualPrice,
                        savedAmount,
                        hasDiscount,
                      } = calculatePresetPricing(
                        preset.value,
                        priceRatio,
                        discount,
                        usdExchangeRate,
                        isCNY
                      )
                      return (
                        <Button
                          key={preset.value}
                          aria-labelledby={`${presetId}-value ${hasDiscount ? `${presetId}-discount ` : ''}${presetId}-price`}
                          aria-pressed={selectedPreset === preset.value}
                          disabled={!!paymentLoading || preset.value < minTopup}
                          variant='outline'
                          className={cn(
                            'flex h-auto min-h-22 min-w-0 flex-col items-start justify-start gap-1.5 rounded-2xl px-3.5 py-3 text-left wrap-anywhere whitespace-normal motion-safe:hover:-translate-y-0.5',
                            selectedPreset === preset.value
                              ? 'border-brand-accent bg-brand-accent-wash/70 ring-brand-accent/15 hover:bg-brand-accent-wash dark:hover:bg-brand-accent-wash ring-2'
                              : 'border-border hover:border-brand-accent/60'
                          )}
                          onClick={() => onSelectPreset(preset)}
                        >
                          <span className='flex w-full flex-wrap items-center justify-between gap-1'>
                            <span
                              id={`${presetId}-value`}
                              className='console-page-title text-lg tabular-nums sm:text-xl'
                            >
                              {currencyPrefix}
                              {formatNumber(displayValue)}
                            </span>
                            {selectedPreset === preset.value && (
                              <Check
                                aria-hidden='true'
                                className='bg-brand-accent-ink text-background motion-safe:animate-in motion-safe:zoom-in-75 size-4.5 rounded-full p-0.5'
                              />
                            )}
                            {hasDiscount && (
                              <span
                                id={`${presetId}-discount`}
                                className='rounded-md bg-emerald-500/10 px-1.5 py-0.5 text-xs font-semibold text-emerald-800 dark:text-emerald-300'
                              >
                                {getDiscountLabel(discount, t)}
                              </span>
                            )}
                          </span>
                          <span
                            id={`${presetId}-price`}
                            className='text-muted-foreground w-full text-xs leading-5 tabular-nums'
                          >
                            {hasDiscount && savedAmount > 0 ? (
                              <Trans
                                t={t}
                                i18nKey='Pay {{amount}} <savings>• Save {{saved}}</savings>'
                                values={{
                                  amount: `${currencyPrefix}${formatCurrency(actualPrice)}`,
                                  saved: `${currencyPrefix}${formatCurrency(savedAmount)}`,
                                }}
                                components={{
                                  savings: (
                                    <span className='text-emerald-800 dark:text-emerald-300' />
                                  ),
                                }}
                              />
                            ) : (
                              t('Pay {{amount}}', {
                                amount: `${currencyPrefix}${formatCurrency(actualPrice)}`,
                              })
                            )}
                          </span>
                        </Button>
                      )
                    })}
                  </div>
                </div>
              )}

              <div className='space-y-2.5 sm:space-y-3'>
                <Label
                  htmlFor='topup-amount'
                  className='text-foreground text-sm font-medium'
                >
                  {t('Custom Amount')}
                </Label>
                <div className='grid min-w-0 gap-2 @min-[24rem]/topup:grid-cols-2'>
                  <div className='relative'>
                    {isCNY && (
                      <span className='text-muted-foreground pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-base sm:text-lg'>
                        ¥
                      </span>
                    )}
                    <Input
                      id='topup-amount'
                      type='number'
                      inputMode='numeric'
                      disabled={!!paymentLoading}
                      aria-invalid={invalidAmount}
                      aria-describedby='topup-guidance'
                      value={topupAmount > 0 ? topupAmount : invalidDraft}
                      onChange={(e) => handleAmountChange(e.target.value)}
                      min={minTopup}
                      placeholder={t('Minimum {{amount}}', {
                        amount: `${currencyPrefix}${minTopup}`,
                      })}
                      className={cn(
                        'h-12 rounded-xl text-base tabular-nums md:text-base',
                        isCNY && 'pl-7'
                      )}
                    />
                  </div>
                  <div
                    aria-live='polite'
                    aria-atomic='true'
                    aria-busy={calculating}
                    className='bg-brand-accent-wash/60 flex min-h-12 min-w-0 flex-wrap items-center justify-between gap-x-2 gap-y-0.5 rounded-xl px-3 py-1.5'
                  >
                    <span className='text-muted-foreground text-xs'>
                      {t('Amount to pay:')}
                    </span>
                    {calculating ? (
                      <Skeleton className='h-5 w-16' />
                    ) : (
                      <span className='text-brand-accent-ink console-page-title text-xl wrap-anywhere tabular-nums'>
                        {paymentAmount > 0
                          ? `${currencyPrefix}${formatCurrency(paymentAmount)}`
                          : '—'}
                      </span>
                    )}
                  </div>
                </div>
                <p
                  id='topup-guidance'
                  className={cn(
                    'text-xs',
                    invalidAmount ? 'text-destructive' : 'text-muted-foreground'
                  )}
                >
                  {t('Minimum topup amount: {{amount}}', {
                    amount: `${currencyPrefix}${minTopup}`,
                  })}{' '}
                  · {t('Select a payment method to review the final price.')}
                </p>
                {quoteError && (
                  <p role='alert' className='text-destructive text-sm'>
                    {quoteError}
                  </p>
                )}
              </div>

              <div className='space-y-2.5 sm:space-y-3'>
                <div id='payment-method-label' className='text-sm font-medium'>
                  {t('Payment Method')}
                </div>
                {hasStandardPaymentMethods ? (
                  <div
                    role='group'
                    aria-labelledby='payment-method-label'
                    className='grid grid-cols-[repeat(auto-fit,minmax(min(100%,9.5rem),1fr))] gap-2'
                  >
                    {topupInfo?.pay_methods?.map((method) => {
                      const minTopup = Math.max(
                        method.min_topup || 0,
                        getMinTopupAmount(topupInfo)
                      )
                      const disabled = invalidAmount || minTopup > topupAmount
                      const disabledReason = disabled
                        ? t('Minimum topup amount: {{amount}}', {
                            amount: `${currencyPrefix}${minTopup}`,
                          })
                        : undefined
                      const disabledLabel = disabled
                        ? `${t('Minimum:')} ${currencyPrefix}${minTopup}`
                        : undefined

                      const button = (
                        <Button
                          key={method.type}
                          variant='outline'
                          onClick={() => onPaymentMethodSelect(method)}
                          disabled={disabled || !!paymentLoading}
                          title={disabledReason}
                          aria-label={
                            disabledReason
                              ? `${method.name}. ${disabledReason}`
                              : method.name
                          }
                          aria-haspopup='dialog'
                          className='hover:border-brand-accent/60 hover:bg-brand-accent-wash/40 h-auto min-h-13 min-w-0 justify-start gap-2 rounded-xl px-3.5 py-2 text-left whitespace-normal hover:shadow-xs'
                        >
                          {paymentLoading === method.type ? (
                            <Loader2
                              aria-hidden='true'
                              className='size-4 motion-safe:animate-spin'
                            />
                          ) : (
                            getPaymentIcon(
                              method.type,
                              'h-4 w-4',
                              method.icon,
                              method.name
                            )
                          )}
                          <span className='flex min-w-0 flex-col items-start gap-0.5'>
                            <span className='max-w-full wrap-anywhere'>
                              {method.name}
                            </span>
                            {disabledLabel && (
                              <span className='text-muted-foreground max-w-full text-xs leading-4 font-normal wrap-anywhere'>
                                {disabledLabel}
                              </span>
                            )}
                          </span>
                          {!disabled && (
                            <ChevronRight
                              aria-hidden='true'
                              className='text-muted-foreground group-hover/button:text-brand-accent-ink ms-auto size-3.5 motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5'
                            />
                          )}
                        </Button>
                      )

                      return disabled ? (
                        <TooltipProvider key={method.type}>
                          <Tooltip>
                            <TooltipTrigger render={button} />
                            <TooltipContent>{disabledReason}</TooltipContent>
                          </Tooltip>
                        </TooltipProvider>
                      ) : (
                        button
                      )
                    })}
                  </div>
                ) : null}
                {!hasStandardPaymentMethods && !hasWaffoPaymentMethods && (
                  <Alert>
                    <AlertDescription>
                      {t(
                        'No payment methods available. Please contact administrator.'
                      )}
                    </AlertDescription>
                  </Alert>
                )}
              </div>

              {enableWaffoTopup &&
                hasWaffoPaymentMethods &&
                onWaffoMethodSelect && (
                  <div className='space-y-2.5 sm:space-y-3'>
                    <div
                      id='waffo-method-label'
                      className='text-sm font-medium'
                    >
                      {t('Waffo Payment')}
                    </div>
                    <div
                      role='group'
                      aria-labelledby='waffo-method-label'
                      className='grid grid-cols-[repeat(auto-fit,minmax(min(100%,9.5rem),1fr))] gap-2'
                    >
                      {waffoPayMethods?.map((method, index) => {
                        const loadingKey = `waffo-${index}`
                        const methodKey = `${method.payMethodType ?? 'unknown'}-${method.payMethodName ?? method.name}`
                        const waffoMin = waffoMinTopup || 0
                        const belowMin =
                          topupAmount <= 0 || waffoMin > topupAmount
                        const disabledReason = belowMin
                          ? t('Minimum topup amount: {{amount}}', {
                              amount: waffoMin,
                            })
                          : undefined
                        const disabledLabel = belowMin
                          ? `${t('Minimum:')} ${waffoMin}`
                          : undefined

                        let methodIcon = getPaymentIcon('waffo')
                        if (paymentLoading === loadingKey) {
                          methodIcon = (
                            <Loader2
                              aria-hidden='true'
                              className='size-4 motion-safe:animate-spin'
                            />
                          )
                        } else if (method.icon) {
                          methodIcon = (
                            <img
                              src={method.icon}
                              alt={method.name}
                              className='h-4 w-4 object-contain'
                            />
                          )
                        }

                        const button = (
                          <Button
                            key={methodKey}
                            variant='outline'
                            onClick={() => onWaffoMethodSelect(method, index)}
                            disabled={belowMin || !!paymentLoading}
                            title={disabledReason}
                            aria-label={
                              disabledReason
                                ? `${method.name}. ${disabledReason}`
                                : method.name
                            }
                            aria-haspopup='dialog'
                            className='hover:border-brand-accent/60 hover:bg-brand-accent-wash/40 h-auto min-h-13 min-w-0 justify-start gap-2 rounded-xl px-3.5 py-2 text-left whitespace-normal hover:shadow-xs'
                          >
                            {methodIcon}
                            <span className='flex min-w-0 flex-col items-start gap-0.5'>
                              <span className='max-w-full wrap-anywhere'>
                                {method.name}
                              </span>
                              {disabledLabel && (
                                <span className='text-muted-foreground max-w-full text-xs leading-4 font-normal wrap-anywhere'>
                                  {disabledLabel}
                                </span>
                              )}
                            </span>
                            {!belowMin && (
                              <ChevronRight
                                aria-hidden='true'
                                className='text-muted-foreground group-hover/button:text-brand-accent-ink ms-auto size-3.5 motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5'
                              />
                            )}
                          </Button>
                        )

                        return belowMin ? (
                          <TooltipProvider key={methodKey}>
                            <Tooltip>
                              <TooltipTrigger render={button} />
                              <TooltipContent>{disabledReason}</TooltipContent>
                            </Tooltip>
                          </TooltipProvider>
                        ) : (
                          button
                        )
                      })}
                    </div>
                  </div>
                )}
            </>
          )}
        </div>
      ) : (
        <Alert className='bg-muted/35 rounded-2xl border-transparent p-4'>
          <CreditCard aria-hidden='true' className='size-4.5' />
          <AlertDescription className='leading-6 text-pretty'>
            {t(
              'Online topup is not enabled. Please use redemption code or contact administrator.'
            )}
          </AlertDescription>
        </Alert>
      )}

      {/* Creem Products Section */}
      {enableCreemTopup &&
        Array.isArray(creemProducts) &&
        creemProducts.length > 0 &&
        onCreemProductSelect && (
          <div className='space-y-2.5 border-t pt-4 sm:space-y-3 sm:pt-6'>
            <Label className='text-foreground text-sm font-medium'>
              {t('Creem Payment')}
            </Label>
            <CreemProductsSection
              products={creemProducts}
              onProductSelect={onCreemProductSelect}
            />
          </div>
        )}

      {/* Redemption Code Section */}
      {redemptionEnabled ? (
        <div className='space-y-2.5 border-t pt-4 sm:space-y-3 sm:pt-6'>
          <div className='flex items-center gap-2'>
            <IconBadge tone='success' size='sm'>
              <Gift />
            </IconBadge>
            <Label
              htmlFor='redemption-code'
              className='text-foreground text-sm font-medium'
            >
              {t('Have a Code?')}
            </Label>
          </div>
          <div className='grid min-w-0 gap-2 @min-[21rem]/topup:grid-cols-[minmax(0,1fr)_auto]'>
            <Input
              id='redemption-code'
              value={redemptionCode}
              onChange={(e) => onRedemptionCodeChange(e.target.value)}
              placeholder={t('Enter your redemption code')}
              className='h-11 min-w-0 rounded-xl'
            />
            <Button
              onClick={onRedeem}
              disabled={redeeming || !redemptionCode.trim()}
              className='h-auto min-h-11 rounded-xl px-5 py-2 whitespace-normal'
            >
              {redeeming && (
                <Loader2
                  aria-hidden='true'
                  className='size-4 motion-safe:animate-spin'
                />
              )}
              {t('Redeem')}
            </Button>
          </div>
          {topupLink && (
            <p className='text-muted-foreground text-xs'>
              {t('Need a redemption code?')}{' '}
              <a
                href={topupLink}
                target='_blank'
                rel='noopener noreferrer'
                className='inline-flex items-center gap-1 underline-offset-4 hover:underline'
              >
                {t('Get one here')}
                <ExternalLink className='h-3 w-3' />
              </a>
            </p>
          )}
        </div>
      ) : (
        <Alert className='bg-muted/35 rounded-2xl border-transparent p-4'>
          <Ticket aria-hidden='true' className='size-4.5' />
          <AlertDescription className='leading-6 text-pretty'>
            {t(
              'Redemption codes are disabled until the administrator confirms compliance terms.'
            )}
          </AlertDescription>
        </Alert>
      )}
    </TitledCard>
  )
}

import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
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
import { ArrowUpRight, ReceiptText, RefreshCw } from 'lucide-react'
import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { ErrorState } from '@/components/error-state'
import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import { useSystemConfig } from '@/hooks/use-system-config'
import { getSelf } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import {
  isSidebarModuleEnabled,
  getModuleAccessFromStatus,
} from '@/lib/nav-modules'

import { queryXunHuPay, isApiSuccess } from './api'
import { AffiliateRewardsCard } from './components/affiliate-rewards-card'
import { BillingHistoryDialog } from './components/dialogs/billing-history-dialog'
import { CreemConfirmDialog } from './components/dialogs/creem-confirm-dialog'
import { PaymentConfirmDialog } from './components/dialogs/payment-confirm-dialog'
import { TransferDialog } from './components/dialogs/transfer-dialog'
import { ProductQuotaTransferCard } from './components/product-quota-transfer-card'
import { RechargeFormCard } from './components/recharge-form-card'
import { SubscriptionPlansCard } from './components/subscription-plans-card'
import {
  SavingsStatement,
  PurchasingPower,
  ReferralBenefits,
} from './components/ValuePanel'
import { WalletStatsCard } from './components/wallet-stats-card'
import { DEFAULT_DISCOUNT_RATE, PAYMENT_TYPES } from './constants'
import {
  useTopupInfo,
  usePayment,
  useAffiliate,
  useRedemption,
  useCreemPayment,
  useWaffoPayment,
  useWaffoPancakePayment,
} from './hooks'
import {
  getDefaultPaymentType,
  getMinTopupAmount,
  dispatchSelectedPayment,
} from './lib'
import type { UserWalletData, PaymentMethod, CreemProduct } from './types'

interface WalletProps {
  initialShowHistory?: boolean
}

export function Wallet(props: WalletProps) {
  const { t } = useTranslation()
  const [user, setUser] = useState<UserWalletData | null>(null)
  const [userLoading, setUserLoading] = useState(true)
  const [topupAmount, setTopupAmount] = useState(0)
  const [selectedPaymentMethod, setSelectedPaymentMethod] =
    useState<PaymentMethod>()
  const [selectedWaffoMethodIndex, setSelectedWaffoMethodIndex] = useState<
    number | null
  >(null)
  const [paymentLoading, setPaymentLoading] = useState<string | null>(null)
  const [confirmDialogOpen, setConfirmDialogOpen] = useState(false)
  const [transferDialogOpen, setTransferDialogOpen] = useState(false)
  const [billingDialogOpen, setBillingDialogOpen] = useState(false)
  const [redemptionCode, setRedemptionCode] = useState('')
  const [creemDialogOpen, setCreemDialogOpen] = useState(false)
  const [selectedCreemProduct, setSelectedCreemProduct] =
    useState<CreemProduct | null>(null)
  const [showSubscriptionPanel, setShowSubscriptionPanel] = useState(true)

  const { status } = useStatus()
  const { currency } = useSystemConfig()
  const [credited, setCredited] = useState(false)
  const {
    topupInfo,
    presetAmounts,
    loading: topupLoading,
    refetch: reloadTopup,
  } = useTopupInfo()
  const xunHuPayName =
    topupInfo?.pay_methods.find(
      (method) => method.type === PAYMENT_TYPES.XUNHUPAY
    )?.name ?? t('XunHuPay')

  // Calculate effective exchange rate - when display type is USD, use rate of 1
  const isCNYTopup = currency?.quotaDisplayType === 'CNY'
  const effectiveUsdExchangeRate = useMemo(() => {
    return currency?.quotaDisplayType === 'USD'
      ? 1
      : currency?.usdExchangeRate || 1
  }, [currency?.quotaDisplayType, currency?.usdExchangeRate])
  const {
    amount: paymentAmount,
    calculating,
    quoteError,
    processing,
    calculatePaymentAmount,
    processPayment,
    checkout,
    setCheckout,
  } = usePayment()
  const {
    affiliateLink,
    loading: affiliateLoading,
    transferQuota,
    transferring,
  } = useAffiliate()
  const { redeeming, redeemCode } = useRedemption()
  const { processing: creemProcessing, processCreemPayment } = useCreemPayment()
  const { processing: waffoProcessing, processWaffoPayment } = useWaffoPayment()
  const { processing: pancakeProcessing, processWaffoPancakePayment } =
    useWaffoPancakePayment()

  // Fetch and refresh user data
  const fetchUser = useCallback(async () => {
    try {
      setUserLoading(true)
      const response = await getSelf()
      if (!response.success || !response.data) {
        setUser(null)
        handleServerError(response)
        return
      }
      setUser(response.data as UserWalletData)
    } catch (error) {
      setUser(null)
      handleServerError(error)
    } finally {
      setUserLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchUser()
  }, [fetchUser])

  useEffect(() => {
    if (props.initialShowHistory) {
      setBillingDialogOpen(true)
      window.history.replaceState({}, '', window.location.pathname)
    }
  }, [props.initialShowHistory])

  const [qrExpired, setQrExpired] = useState(false)
  useEffect(() => {
    if (!checkout) return
    setQrExpired(false)
    const timer = window.setTimeout(
      () => setQrExpired(true),
      checkout.expires_at * 1000 - Date.now()
    )
    return () => window.clearTimeout(timer)
  }, [checkout])

  const checkPayment = useMutation({
    mutationFn: queryXunHuPay,
    onSuccess: (result, tradeNo) => {
      if (checkout?.trade_no !== tradeNo) return
      if (!isApiSuccess(result)) {
        handleServerError(result, t('Payment request failed'))
        return
      }
      if (result.data === 'success') {
        setCheckout(null)
        setCredited(true)
        void fetchUser()
      } else if (result.data === 'expired') setQrExpired(true)
      else toast.info(t('Pending'))
    },
    onError: (error) => handleServerError(error, t('Payment request failed')),
  })

  // Initialize topup amount when topup info is loaded
  const topupAmountInitializedRef = useRef(false)
  useEffect(() => {
    if (topupInfo && !topupAmountInitializedRef.current) {
      topupAmountInitializedRef.current = true
      const minTopup = getMinTopupAmount(topupInfo)
      setTopupAmount(minTopup)

      // Calculate initial payment amount with default payment type
      const defaultPaymentType = getDefaultPaymentType(topupInfo)
      if (topupInfo.pay_methods.length || topupInfo.waffo_pay_methods?.length) {
        void calculatePaymentAmount(minTopup, defaultPaymentType)
      }
    }
  }, [topupInfo, calculatePaymentAmount])

  // Get current payment type (selected or default)
  const getCurrentPaymentType = useCallback(() => {
    return selectedPaymentMethod?.type || getDefaultPaymentType(topupInfo)
  }, [selectedPaymentMethod, topupInfo])

  const handleAmountChange = (amount: number) => {
    setTopupAmount(amount)
    const validAmount = amount >= getMinTopupAmount(topupInfo) ? amount : 0
    void calculatePaymentAmount(validAmount, getCurrentPaymentType())
  }

  const handlePaymentMethodSelect = async (
    method: PaymentMethod,
    waffoIndex: number | null = null
  ) => {
    setSelectedPaymentMethod(method)
    setSelectedWaffoMethodIndex(waffoIndex)
    setPaymentLoading(waffoIndex === null ? method.type : `waffo-${waffoIndex}`)
    try {
      const quote = await calculatePaymentAmount(topupAmount, method.type)
      if (quote !== null) setConfirmDialogOpen(true)
    } finally {
      setPaymentLoading(null)
    }
  }

  // Handle payment confirmation
  const handlePaymentConfirm = async () => {
    if (!selectedPaymentMethod) return

    const success = await dispatchSelectedPayment(
      selectedPaymentMethod,
      topupAmount,
      selectedWaffoMethodIndex,
      {
        regular: processPayment,
        waffo: processWaffoPayment,
        waffoPancake: processWaffoPancakePayment,
      }
    )

    if (success) {
      setConfirmDialogOpen(false)
      await fetchUser()
    }
  }

  // Handle redemption
  const handleRedeem = async () => {
    if (!redemptionCode.trim()) return

    const success = await redeemCode(redemptionCode.trim())
    if (success) {
      setRedemptionCode('')
      setCredited(true)
      await fetchUser()
    }
  }

  // Handle transfer
  const handleTransfer = async (amount: number) => {
    const success = await transferQuota(amount)
    if (success) {
      await fetchUser()
    }
    return success
  }

  // Handle Creem product selection
  const handleCreemProductSelect = (product: CreemProduct) => {
    setSelectedCreemProduct(product)
    setCreemDialogOpen(true)
  }

  // Handle Creem payment confirmation
  const handleCreemConfirm = async () => {
    if (!selectedCreemProduct) return

    const success = await processCreemPayment(selectedCreemProduct.productId)
    if (success) {
      setCreemDialogOpen(false)
      setSelectedCreemProduct(null)
      await fetchUser()
    }
  }

  // Get discount rate for current topup amount
  const getDiscountRate = useCallback(() => {
    return topupInfo?.discount?.[topupAmount] || DEFAULT_DISCOUNT_RATE
  }, [topupInfo, topupAmount])

  const handleSubscriptionAvailabilityChange = useCallback(
    (available: boolean) => {
      setShowSubscriptionPanel(available)
    },
    []
  )

  return (
    <>
      <SectionPageLayout stackActionsOnMobile>
        <SectionPageLayout.Title>{t('Wallet')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          {getModuleAccessFromStatus(status, 'pricing').enabled && (
            <Button
              size='sm'
              className='h-10 gap-1.5 rounded-xl px-3'
              variant='ghost'
              render={<Link to='/pricing' />}
            >
              {t('View Pricing')}
              <ArrowUpRight
                aria-hidden='true'
                className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5 motion-safe:group-hover/button:-translate-y-0.5'
              />
            </Button>
          )}
          <Button
            size='sm'
            className='h-10 gap-2 rounded-xl px-3 shadow-xs'
            variant='outline'
            aria-haspopup='dialog'
            onClick={() => setBillingDialogOpen(true)}
          >
            <ReceiptText aria-hidden='true' />
            {t('Order History')}
          </Button>
          <Button
            size='sm'
            variant='outline'
            className='h-10 gap-2 rounded-xl px-3 max-md:w-10 max-md:px-0'
            title={t('Refresh balance')}
            disabled={userLoading}
            onClick={() => void fetchUser()}
          >
            <RefreshCw
              aria-hidden='true'
              className={
                userLoading
                  ? 'motion-safe:animate-spin'
                  : 'motion-safe:transition-transform motion-safe:duration-300 motion-safe:group-hover/button:rotate-45'
              }
            />
            <span className='max-md:sr-only'>{t('Refresh balance')}</span>
          </Button>
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='@container/wallet mx-auto flex w-full max-w-7xl flex-col gap-4 pb-16 sm:gap-5'>
            {credited && (
              <Alert className='border-success/25 bg-success/5 motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-top-1 rounded-2xl p-4'>
                <AlertDescription className='flex flex-wrap items-center justify-between gap-2'>
                  <strong className='text-foreground'>
                    {t('Funds added')}
                  </strong>
                  <div className='flex flex-wrap gap-2'>
                    {isSidebarModuleEnabled('chat', 'playground', status) && (
                      <Button size='sm' render={<Link to='/playground' />}>
                        {t('Continue in Playground')}
                      </Button>
                    )}
                    {isSidebarModuleEnabled('console', 'token', status) && (
                      <Button
                        size='sm'
                        variant='outline'
                        render={<Link to='/keys' />}
                      >
                        {t('API Keys')}
                      </Button>
                    )}
                  </div>
                </AlertDescription>
              </Alert>
            )}
            {userLoading || user ? (
              <WalletStatsCard
                user={user}
                loading={userLoading}
                showPlans={showSubscriptionPanel}
              />
            ) : (
              <ErrorState
                className='min-h-0 border'
                title={t('Could not load your balance')}
                onRetry={() => void fetchUser()}
              />
            )}

            <div
              className={
                showSubscriptionPanel
                  ? 'grid items-start gap-4 sm:gap-5 @min-[55rem]/wallet:grid-cols-[minmax(0,1.05fr)_minmax(0,0.95fr)]'
                  : 'grid gap-4'
              }
            >
              <section
                id='wallet-add-funds'
                tabIndex={-1}
                aria-label={t('Recharge')}
                className='focus-visible:outline-ring min-w-0 scroll-mt-4 rounded-2xl'
              >
                <RechargeFormCard
                  topupInfo={topupInfo}
                  presetAmounts={presetAmounts}
                  selectedPreset={topupAmount}
                  onSelectPreset={(preset) => handleAmountChange(preset.value)}
                  topupAmount={topupAmount}
                  onTopupAmountChange={handleAmountChange}
                  quoteError={quoteError}
                  onRetry={() => void reloadTopup()}
                  paymentAmount={paymentAmount}
                  calculating={calculating}
                  onPaymentMethodSelect={handlePaymentMethodSelect}
                  paymentLoading={paymentLoading}
                  redemptionCode={redemptionCode}
                  onRedemptionCodeChange={setRedemptionCode}
                  onRedeem={handleRedeem}
                  redeeming={redeeming}
                  topupLink={topupInfo?.topup_link}
                  loading={topupLoading}
                  priceRatio={(status?.price as number) || 1}
                  usdExchangeRate={effectiveUsdExchangeRate}
                  isCNY={isCNYTopup}
                  creemProducts={topupInfo?.creem_products}
                  enableCreemTopup={topupInfo?.enable_creem_topup}
                  onCreemProductSelect={handleCreemProductSelect}
                  enableWaffoTopup={topupInfo?.enable_waffo_topup}
                  waffoPayMethods={topupInfo?.waffo_pay_methods}
                  waffoMinTopup={topupInfo?.waffo_min_topup}
                  onWaffoMethodSelect={(method, index) =>
                    handlePaymentMethodSelect(
                      {
                        name: method.name,
                        icon: method.icon,
                        type: PAYMENT_TYPES.WAFFO,
                      },
                      index
                    )
                  }
                  enableWaffoPancakeTopup={
                    topupInfo?.enable_waffo_pancake_topup
                  }
                />
                {topupInfo && (
                  <div className='mt-4 empty:hidden'>
                    <PurchasingPower amount={topupAmount} />
                  </div>
                )}
              </section>

              <section
                id='wallet-plans'
                tabIndex={-1}
                aria-label={t('Subscription Plans')}
                hidden={!showSubscriptionPanel}
                className='focus-visible:outline-ring min-w-0 scroll-mt-4 rounded-2xl'
              >
                <SubscriptionPlansCard
                  topupInfo={topupInfo}
                  onAvailabilityChange={handleSubscriptionAvailabilityChange}
                  userQuota={user?.quota}
                  onPurchaseSuccess={fetchUser}
                />
              </section>
            </div>

            {(userLoading || user) && <SavingsStatement />}
            <ProductQuotaTransferCard onTransferComplete={fetchUser} />
            <AffiliateRewardsCard
              benefits={
                topupInfo?.payment_compliance_confirmed && <ReferralBenefits />
              }
              user={user}
              affiliateLink={affiliateLink}
              onTransfer={() => setTransferDialogOpen(true)}
              complianceConfirmed={
                topupInfo?.payment_compliance_confirmed !== false
              }
              loading={affiliateLoading}
            />
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>

      {checkout && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) setCheckout(null)
          }}
          title={xunHuPayName}
          description={
            qrExpired
              ? t('Expired')
              : t('Scan to pay. The QR code is valid for 5 minutes.')
          }
          contentClassName='rounded-3xl sm:max-w-sm'
          titleClassName='console-page-title text-xl wrap-anywhere'
          footer={
            <Button
              className='h-auto min-h-11 rounded-xl px-4 py-2 whitespace-normal'
              disabled={checkPayment.isPending}
              onClick={() => checkPayment.mutate(checkout.trade_no)}
            >
              {t('Check payment status')}
            </Button>
          }
        >
          {!qrExpired && (
            <img
              className='mx-auto size-60 max-w-full rounded-2xl bg-white object-contain p-2'
              src={checkout.url}
              alt={t('Scan QR code')}
              referrerPolicy='no-referrer'
            />
          )}
        </Dialog>
      )}
      <PaymentConfirmDialog
        open={confirmDialogOpen}
        onOpenChange={setConfirmDialogOpen}
        onConfirm={handlePaymentConfirm}
        topupAmount={topupAmount}
        paymentAmount={paymentAmount}
        paymentMethod={selectedPaymentMethod}
        calculating={calculating}
        processing={processing || waffoProcessing || pancakeProcessing}
        discountRate={getDiscountRate()}
        usdExchangeRate={effectiveUsdExchangeRate}
        isCNY={isCNYTopup}
      />

      <TransferDialog
        open={transferDialogOpen}
        onOpenChange={setTransferDialogOpen}
        onConfirm={handleTransfer}
        availableQuota={user?.aff_quota ?? 0}
        transferring={transferring}
      />

      <BillingHistoryDialog
        open={billingDialogOpen}
        onOpenChange={setBillingDialogOpen}
        xunHuPayName={xunHuPayName}
      />

      <CreemConfirmDialog
        open={creemDialogOpen}
        onOpenChange={setCreemDialogOpen}
        onConfirm={handleCreemConfirm}
        product={selectedCreemProduct}
        processing={creemProcessing}
      />
    </>
  )
}

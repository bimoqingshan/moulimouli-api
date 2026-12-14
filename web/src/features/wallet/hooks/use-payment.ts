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
import i18next from 'i18next'
import { useState, useCallback, useRef } from 'react'
import { toast } from 'sonner'

import { handleServerError } from '@/lib/handle-server-error'
import {
  createServerError,
  getServerErrorMessage,
} from '@/lib/server-error-message'

import {
  calculateAmount,
  calculateStripeAmount,
  calculateWaffoAmount,
  calculateWaffoPancakeAmount,
  requestPayment,
  requestStripePayment,
  requestXunHuPay,
  isApiSuccess,
} from '../api'
import { PAYMENT_TYPES } from '../constants'
import {
  isStripePayment,
  isWaffoPayment,
  isWaffoPancakePayment,
  submitPaymentForm,
} from '../lib'
import type { AmountRequest, AmountResponse, XunHuPayCheckout } from '../types'

// ============================================================================
// Payment Hook
// ============================================================================

type AmountCalculator = (request: AmountRequest) => Promise<AmountResponse>

export interface PaymentAmountCalculators {
  regular: AmountCalculator
  stripe: AmountCalculator
  waffo: AmountCalculator
  waffoPancake: AmountCalculator
}

const defaultPaymentAmountCalculators: PaymentAmountCalculators = {
  regular: calculateAmount,
  stripe: calculateStripeAmount,
  waffo: calculateWaffoAmount,
  waffoPancake: calculateWaffoPancakeAmount,
}

export async function requestPaymentAmount(
  topupAmount: number,
  paymentType: string,
  calculators: PaymentAmountCalculators = defaultPaymentAmountCalculators
): Promise<number> {
  let calculator = calculators.regular
  if (isStripePayment(paymentType)) {
    calculator = calculators.stripe
  } else if (isWaffoPayment(paymentType)) {
    calculator = calculators.waffo
  } else if (isWaffoPancakePayment(paymentType)) {
    calculator = calculators.waffoPancake
  }

  const response = await calculator({ amount: topupAmount })
  if (!isApiSuccess(response)) {
    if (
      response.message === 'error' &&
      response.data &&
      !('message_key' in response)
    ) {
      throw createServerError(response.data)
    }
    throw createServerError(response, i18next.t('Payment request failed'))
  }
  const amount = Number(response.data)
  if (!Number.isFinite(amount) || amount <= 0) {
    throw new Error(i18next.t('Payment request failed'))
  }
  return amount
}

export function usePayment() {
  const [amount, setAmount] = useState<number>(0)
  const [calculating, setCalculating] = useState(false)
  const [checkout, setCheckout] = useState<XunHuPayCheckout | null>(null)
  const [processing, setProcessing] = useState(false)

  const latestQuote = useRef(0)
  const [quoteError, setQuoteError] = useState('')

  const calculatePaymentAmount = useCallback(
    async (topupAmount: number, paymentType: string) => {
      const request = ++latestQuote.current
      setQuoteError('')
      setAmount(0)
      if (!Number.isSafeInteger(topupAmount) || topupAmount <= 0) {
        setCalculating(false)
        return null
      }
      try {
        setCalculating(true)
        const calculatedAmount = await requestPaymentAmount(
          topupAmount,
          paymentType
        )
        if (request !== latestQuote.current) return null
        setAmount(calculatedAmount)
        return calculatedAmount
      } catch (error) {
        if (request === latestQuote.current) {
          setQuoteError(
            getServerErrorMessage(error, i18next.t('Payment request failed'))
          )
        }
        return null
      } finally {
        if (request === latestQuote.current) setCalculating(false)
      }
    },
    []
  )

  // Process payment
  const processPayment = useCallback(
    async (topupAmount: number, paymentType: string) => {
      try {
        setProcessing(true)

        const isStripe = isStripePayment(paymentType)
        const amount = Math.floor(topupAmount)

        if (paymentType === PAYMENT_TYPES.XUNHUPAY) {
          const response = await requestXunHuPay(amount)
          if (!isApiSuccess(response) || !response.data) {
            handleServerError(response, i18next.t('Payment request failed'))
            return false
          }
          if (response.data.mode === 'redirect') {
            window.location.assign(response.data.url)
          } else {
            setCheckout(response.data)
          }
          return true
        }

        const response = isStripe
          ? await requestStripePayment({
              amount,
              payment_method: 'stripe',
            })
          : await requestPayment({
              amount,
              payment_method: paymentType,
            })

        if (!isApiSuccess(response)) {
          handleServerError(response, i18next.t('Payment request failed'))
          return false
        }

        // Handle Stripe payment
        if (isStripe && response.data?.pay_link) {
          window.open(response.data.pay_link as string, '_blank')
          toast.success(i18next.t('Redirecting to payment page...'))
          return true
        }

        // Handle non-Stripe payment
        if (!isStripe && response.data) {
          const url = (response as unknown as { url?: string }).url
          if (url) {
            submitPaymentForm(url, response.data)
            toast.success(i18next.t('Redirecting to payment page...'))
            return true
          }
        }

        return false
      } catch (error) {
        handleServerError(error, i18next.t('Payment request failed'))
        return false
      } finally {
        setProcessing(false)
      }
    },
    []
  )

  return {
    amount,
    calculating,
    quoteError,
    processing,
    checkout,
    setCheckout,
    calculatePaymentAmount,
    processPayment,
    setAmount,
  }
}

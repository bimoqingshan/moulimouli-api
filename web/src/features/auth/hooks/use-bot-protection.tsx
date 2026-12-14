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
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Turnstile } from '@/components/turnstile'
import { useStatus } from '@/hooks/use-status'

import { requestGeetest } from '../geetest'
import type { BotProof } from '../types'

export function useBotProtection() {
  const { status } = useStatus()
  const { t, i18n } = useTranslation()
  const [token, setToken] = useState('')
  const [generation, setGeneration] = useState(0)
  const active = useRef<AbortController | null>(null)
  const captchaId = status?.geetest_captcha_id
  const turnstile = status?.turnstile_check
  const siteKey = status?.turnstile_site_key
  useEffect(
    () => () => {
      active.current?.abort()
    },
    [captchaId, status?.bot_protection_provider]
  )
  async function verify(): Promise<BotProof | null> {
    if (status?.bot_protection_provider === 'geetest') {
      if (active.current) return null
      if (!captchaId) {
        toast.error(t('Verification failed. Please try again.'))
        return null
      }
      const controller = new AbortController()
      active.current = controller
      try {
        const geetest = await requestGeetest(
          captchaId,
          i18n.resolvedLanguage || i18n.language,
          controller.signal
        )
        return geetest ? { geetest } : null
      } catch {
        if (!controller.signal.aborted) {
          toast.error(t('Verification failed. Please try again.'))
        }
        return null
      } finally {
        active.current = null
      }
    }
    if (!turnstile) return {}
    if (!token) {
      toast.info(t('Please wait a moment, human check is initializing...'))
      return null
    }
    setToken('')
    setGeneration((current) => current + 1)
    return { turnstile: token }
  }
  const widget =
    turnstile && siteKey ? (
      <Turnstile
        className='mt-2'
        key={generation}
        siteKey={siteKey}
        onVerify={setToken}
        onExpire={() => setToken('')}
      />
    ) : null
  return { verify, widget, ready: !turnstile || Boolean(token) }
}

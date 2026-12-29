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
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router'
import { AlertCircle, Loader2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import { PublicLayout } from '@/components/layout'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { authModalLink } from '@/features/auth/lib/auth-modal-link'
import { sanitizeAuthRedirect } from '@/features/auth/lib/auth-redirect'
import { api, applyAuthBundle } from '@/lib/api'
import type { AuthBundle } from '@/stores/auth-store'

const handoffSearchSchema = z.object({
  token: z.string().optional(),
  next: z.string().optional(),
})

interface HandoffConsumeResponse {
  success: boolean
  message?: string
  data?: AuthBundle & { next?: string }
}

// Guard against React StrictMode double-consuming single-use tokens.
const consumedTokens = new Set<string>()

export const Route = createFileRoute('/auth/handoff')({
  validateSearch: handoffSearchSchema,
  component: HandoffRoutePage,
})

function HandoffRoutePage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const search = Route.useSearch()
  const startedRef = useRef(false)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  useEffect(() => {
    const hashParams =
      typeof window !== 'undefined'
        ? new URLSearchParams(window.location.hash.replace(/^#/, ''))
        : null
    const token = hashParams?.get('token')?.trim() || search.token?.trim() || ''
    if (!token) {
      setErrorMessage(t('Missing handoff token. Please sign in manually.'))
      return
    }
    if (typeof window !== 'undefined') {
      window.history.replaceState(null, '', '/auth/handoff')
    }
    if (startedRef.current || consumedTokens.has(token)) {
      return
    }
    startedRef.current = true
    consumedTokens.add(token)

    void (async () => {
      try {
        const res = await api.post<HandoffConsumeResponse>(
          '/api/v1/auth/web-handoff/consume',
          { token },
          { skipErrorHandler: true }
        )
        if (!res.data.success || !res.data.data?.access_token) {
          setErrorMessage(
            res.data.message || t('Invalid or expired handoff token.')
          )
          return
        }
        applyAuthBundle(res.data.data)
        const candidate = res.data.data.next || search.next || '/wallet'
        const safeNext =
          sanitizeAuthRedirect(candidate, window.location.origin) ?? '/wallet'
        await navigate({ href: safeNext, replace: true })
      } catch {
        setErrorMessage(t('This sign-in link has expired or was already used.'))
      }
    })()
  }, [navigate, search.next, search.token, t])

  return (
    <PublicLayout>
      <div className='mx-auto flex min-h-[70vh] w-full max-w-md items-center justify-center py-10 sm:px-6 sm:py-16'>
        <Card className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 w-full min-w-0 rounded-3xl text-center shadow-sm motion-safe:duration-200'>
          <CardHeader>
            <CardTitle className='display-heading text-xl text-balance wrap-anywhere'>
              {errorMessage
                ? t('Unable to sign in')
                : t('Signing you in from Desktop...')}
            </CardTitle>
          </CardHeader>
          <CardContent className='space-y-4'>
            {errorMessage ? (
              <>
                <Alert variant='destructive' className='text-left'>
                  <AlertCircle className='size-4' />
                  <AlertTitle>{t('Handoff failed')}</AlertTitle>
                  <AlertDescription>{errorMessage}</AlertDescription>
                </Alert>
                <Button
                  className='gateway-action min-h-11 w-full rounded-xl'
                  render={<Link {...authModalLink('sign-in')} />}
                >
                  {t('Sign in manually')}
                </Button>
              </>
            ) : (
              <div className='text-muted-foreground flex flex-col items-center gap-3 py-4'>
                <Loader2 className='size-6 animate-spin' aria-hidden='true' />
                <p className='text-sm'>
                  {t('Exchanging secure handoff token...')}
                </p>
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </PublicLayout>
  )
}

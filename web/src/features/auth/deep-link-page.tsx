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
import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  AlertCircle,
  ArrowUpRight,
  CheckCircle2,
  Laptop,
  ShieldCheck,
  Smartphone,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PublicLayout } from '@/components/layout'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

export interface DeepLinkSearchParams {
  client_redirect?: string
  code_challenge?: string
  code_challenge_method?: string
  client?: string
  client_version?: string
  device_id?: string
  device_name?: string
  platform?: string
}

interface AuthorizeResponse {
  code: number
  message?: string
  data?: {
    redirect_url: string
    expires_in: number
  }
}

export function DeepLinkAuthorizePage(props: { search: DeepLinkSearchParams }) {
  const { t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const [redirectUrl, setRedirectUrl] = useState<string | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const missingParams =
    !props.search.client_redirect ||
    !props.search.code_challenge ||
    (props.search.code_challenge_method &&
      props.search.code_challenge_method.toUpperCase() !== 'S256')

  const authorizeMutation = useMutation({
    mutationFn: async () => {
      const res = await api.post<AuthorizeResponse>(
        '/api/v1/auth/deep-link/authorize',
        {
          client_redirect: props.search.client_redirect ?? '',
          code_challenge: props.search.code_challenge ?? '',
          code_challenge_method: props.search.code_challenge_method ?? 'S256',
          client: props.search.client ?? 'desktop',
          client_version: props.search.client_version ?? '',
          device_id: props.search.device_id ?? '',
          device_name: props.search.device_name ?? '',
          platform: props.search.platform ?? '',
        },
        { skipErrorHandler: true }
      )
      if (res.data.code !== 0 || !res.data.data?.redirect_url) {
        throw new Error(res.data.message || t('Authorization failed'))
      }
      return res.data.data.redirect_url
    },
    onSuccess: (url) => {
      setErrorMessage(null)
      setRedirectUrl(url)
      window.location.assign(url)
    },
    onError: (err) => {
      const msg =
        err instanceof Error
          ? err.message
          : t('Failed to authorize desktop app')
      setErrorMessage(msg)
      handleServerError(err, msg)
    },
  })

  const isMobile =
    (props.search.client ?? '').toLowerCase() === 'mobile' ||
    ['android', 'ios'].includes((props.search.platform ?? '').toLowerCase())

  const deviceLabel =
    props.search.device_name ||
    props.search.platform ||
    (isMobile ? t('Mobile device') : t('Desktop device'))

  const appTitle = isMobile
    ? t('Authorize MouliMouli Mobile')
    : t('Authorize MouliMouli Desktop')
  const appDescription = isMobile
    ? t('Confirm that you want to connect your mobile app to this account.')
    : t('Confirm that you want to connect your desktop app to this account.')
  const invalidParamsDesc = isMobile
    ? t(
        'Missing or unsupported OAuth PKCE parameters. Please start sign-in again from the MouliMouli app.'
      )
    : t(
        'Missing or unsupported OAuth PKCE parameters. Please start sign-in again from MouliMouli Desktop.'
      )
  const approvedDesc = isMobile
    ? t(
        'Redirecting back to MouliMouli. If your browser did not open the app automatically, click the button below.'
      )
    : t(
        'Redirecting back to MouliMouli Desktop. If your browser did not open the app automatically, click the button below.'
      )
  const openButtonLabel = isMobile
    ? t('Open MouliMouli')
    : t('Open MouliMouli Desktop')

  return (
    <PublicLayout>
      <div className='mx-auto flex min-h-[70vh] w-full max-w-lg items-center justify-center py-10 sm:px-6 sm:py-16'>
        <Card className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 w-full min-w-0 rounded-3xl shadow-sm motion-safe:duration-200'>
          <CardHeader className='space-y-3 text-center'>
            <div className='mx-auto flex size-14 items-center justify-center rounded-2xl bg-[var(--brand-accent-wash)] text-[var(--brand-accent-ink)]'>
              {isMobile ? (
                <Smartphone className='size-6' aria-hidden='true' />
              ) : (
                <Laptop className='size-6' aria-hidden='true' />
              )}
            </div>
            <CardTitle className='display-heading text-2xl text-balance wrap-anywhere'>
              {appTitle}
            </CardTitle>
            <CardDescription>{appDescription}</CardDescription>
          </CardHeader>

          <CardContent className='space-y-4'>
            {missingParams && (
              <Alert variant='destructive'>
                <AlertCircle className='size-4' />
                <AlertTitle>{t('Invalid authorization request')}</AlertTitle>
                <AlertDescription>{invalidParamsDesc}</AlertDescription>
              </Alert>
            )}

            {errorMessage && (
              <Alert variant='destructive'>
                <AlertCircle className='size-4' />
                <AlertTitle>{t('Authorization failed')}</AlertTitle>
                <AlertDescription>{errorMessage}</AlertDescription>
              </Alert>
            )}

            {redirectUrl && (
              <Alert>
                <CheckCircle2 className='size-4' />
                <AlertTitle>{t('Authorization approved')}</AlertTitle>
                <AlertDescription>{approvedDesc}</AlertDescription>
              </Alert>
            )}

            {user && (
              <div className='border-border bg-muted/40 space-y-2 rounded-xl border p-4 text-sm'>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-muted-foreground'>{t('Account')}</span>
                  <span className='truncate font-medium'>
                    {user.display_name || user.username}
                  </span>
                </div>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-muted-foreground'>{t('Device')}</span>
                  <span className='truncate font-medium'>{deviceLabel}</span>
                </div>
                {props.search.client_version && (
                  <div className='flex items-center justify-between gap-2'>
                    <span className='text-muted-foreground'>
                      {t('Version')}
                    </span>
                    <Badge variant='secondary'>
                      v{props.search.client_version}
                    </Badge>
                  </div>
                )}
              </div>
            )}

            <div className='text-muted-foreground flex items-start gap-2 text-xs leading-relaxed'>
              <ShieldCheck
                className='mt-0.5 size-4 shrink-0'
                aria-hidden='true'
              />
              <span>
                {t(
                  'Uses a single-use S256 PKCE authorization code that expires in 60 seconds. No plaintext tokens are placed in the redirect URL.'
                )}
              </span>
            </div>
          </CardContent>

          <CardFooter className='flex flex-col gap-2'>
            {redirectUrl ? (
              <Button className='w-full' render={<a href={redirectUrl} />}>
                <ArrowUpRight className='mr-2 size-4' aria-hidden='true' />
                {openButtonLabel}
              </Button>
            ) : (
              <Button
                className='w-full'
                disabled={missingParams || authorizeMutation.isPending}
                onClick={() => authorizeMutation.mutate()}
              >
                {authorizeMutation.isPending
                  ? t('Authorizing...')
                  : t('Confirm & Authorize')}
              </Button>
            )}
            <Button
              variant='ghost'
              className='w-full'
              render={<Link to='/dashboard' />}
            >
              {t('Cancel')}
            </Button>
          </CardFooter>
        </Card>
      </div>
    </PublicLayout>
  )
}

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
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { AlertCircle, ArrowUpRight, ShieldCheck } from 'lucide-react'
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
import { authModalLink } from '@/features/auth/lib/auth-modal-link'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

export interface OidcAuthorizeSearchParams {
  client_id?: string
  redirect_uri?: string
  response_type?: string
  scope?: string
  state?: string
  nonce?: string
  code_challenge?: string
  code_challenge_method?: string
}

interface OidcInfoResponse {
  code: number
  message?: string
  data?: {
    client_id: string
    client_name: string
    redirect_uri: string
    scopes: string[]
  }
}

interface OidcApproveResponse {
  code: number
  message?: string
  data?: {
    redirect_url: string
    expires_in: number
  }
}

export function OidcAuthorizePage(props: {
  search: OidcAuthorizeSearchParams
}) {
  const { t } = useTranslation()
  const user = useAuthStore((s) => s.auth.user)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const hasRequiredParams = Boolean(
    props.search.client_id &&
    props.search.redirect_uri &&
    props.search.code_challenge &&
    props.search.response_type === 'code'
  )

  const infoQuery = useQuery({
    queryKey: [
      'oidc-authorize-info',
      props.search.client_id,
      props.search.redirect_uri,
    ],
    enabled: hasRequiredParams,
    retry: false,
    queryFn: async () => {
      const res = await api.get<OidcInfoResponse>(
        '/api/v1/oidc/authorize/info',
        {
          params: props.search,
          skipErrorHandler: true,
        }
      )
      if (res.data.code !== 0 || !res.data.data) {
        throw new Error(
          res.data.message || t('Invalid OIDC authorization request')
        )
      }
      return res.data.data
    },
  })

  const approveMutation = useMutation({
    mutationFn: async () => {
      const res = await api.post<OidcApproveResponse>(
        '/api/v1/oidc/authorize/approve',
        {
          client_id: props.search.client_id ?? '',
          redirect_uri: props.search.redirect_uri ?? '',
          response_type: props.search.response_type ?? 'code',
          scope: props.search.scope ?? 'openid profile email',
          state: props.search.state ?? '',
          nonce: props.search.nonce ?? '',
          code_challenge: props.search.code_challenge ?? '',
          code_challenge_method: props.search.code_challenge_method ?? 'S256',
        },
        { skipErrorHandler: true }
      )
      if (res.data.code !== 0 || !res.data.data?.redirect_url) {
        throw new Error(res.data.message || t('Authorization failed'))
      }
      return res.data.data.redirect_url
    },
    onSuccess: (redirectUrl) => {
      setErrorMessage(null)
      window.location.assign(redirectUrl)
    },
    onError: (err) => {
      const msg = err instanceof Error ? err.message : t('Authorization failed')
      setErrorMessage(msg)
      handleServerError(err, msg)
    },
  })

  const clientName =
    infoQuery.data?.client_name || props.search.client_id || 'MouliMouli App'

  let footerAction = (
    <Button
      className='w-full'
      disabled={
        !hasRequiredParams || infoQuery.isError || approveMutation.isPending
      }
      onClick={() => approveMutation.mutate()}
    >
      <span>
        {approveMutation.isPending
          ? t('Authorizing...')
          : t('Authorize and continue')}
      </span>
      <ArrowUpRight className='ml-1.5 size-4' aria-hidden='true' />
    </Button>
  )
  if (!user) {
    const currentHref =
      typeof window !== 'undefined'
        ? `${window.location.pathname}${window.location.search}`
        : '/auth/oidc'
    footerAction = (
      <Button
        className='gateway-action min-h-11 w-full rounded-xl'
        render={<Link {...authModalLink('sign-in', currentHref)} />}
      >
        {t('Sign In to continue')}
      </Button>
    )
  }

  return (
    <PublicLayout>
      <div className='mx-auto flex min-h-[70vh] w-full max-w-lg items-center justify-center py-10 sm:px-6 sm:py-16'>
        <Card className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-2 w-full min-w-0 rounded-3xl shadow-sm motion-safe:duration-200'>
          <CardHeader className='space-y-3 text-center'>
            <div className='mx-auto flex size-14 items-center justify-center rounded-2xl bg-[var(--brand-accent-wash)] text-[var(--brand-accent-ink)]'>
              <ShieldCheck className='size-6' aria-hidden='true' />
            </div>
            <CardTitle className='display-heading text-xl text-balance wrap-anywhere'>
              {t('Sign in to {{app}}', { app: clientName })}
            </CardTitle>
            <CardDescription>
              {t(
                'Authorize this MouliMouli application to verify your account identity.'
              )}
            </CardDescription>
          </CardHeader>
          <CardContent className='space-y-4'>
            {(!hasRequiredParams || infoQuery.isError) && (
              <Alert variant='destructive'>
                <AlertCircle className='size-4' aria-hidden='true' />
                <AlertTitle>{t('Invalid authorization request')}</AlertTitle>
                <AlertDescription>
                  {infoQuery.error instanceof Error
                    ? infoQuery.error.message
                    : t('Missing or invalid OIDC parameters.')}
                </AlertDescription>
              </Alert>
            )}
            {errorMessage && (
              <Alert variant='destructive'>
                <AlertCircle className='size-4' aria-hidden='true' />
                <AlertTitle>{t('Authorization failed')}</AlertTitle>
                <AlertDescription>{errorMessage}</AlertDescription>
              </Alert>
            )}
            {infoQuery.data && (
              <div className='border-border bg-muted/40 space-y-2 rounded-xl border p-4 text-sm'>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-muted-foreground'>
                    {t('Application')}
                  </span>
                  <span className='min-w-0 font-medium wrap-anywhere'>
                    {infoQuery.data.client_name}
                  </span>
                </div>
                {user && (
                  <div className='flex items-center justify-between gap-2'>
                    <span className='text-muted-foreground'>
                      {t('Account')}
                    </span>
                    <span className='font-medium'>{user.username}</span>
                  </div>
                )}
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <span className='text-muted-foreground'>
                    {t('Permissions')}
                  </span>
                  <div className='flex flex-wrap gap-1'>
                    {infoQuery.data.scopes.map((sc) => (
                      <Badge key={sc} variant='secondary'>
                        {sc}
                      </Badge>
                    ))}
                  </div>
                </div>
              </div>
            )}
          </CardContent>
          <CardFooter>{footerAction}</CardFooter>
        </Card>
      </div>
    </PublicLayout>
  )
}

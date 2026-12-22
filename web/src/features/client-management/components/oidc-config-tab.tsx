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
import { KeyRound, Plus, Save, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { LoadingState } from '@/components/loading-state'
import { PasswordInput } from '@/components/password-input'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { handleServerError } from '@/lib/handle-server-error'

import { fetchAdminOIDCConfig, saveAdminOIDCConfig } from '../api'
import type { ClientV1OIDCClientView, ClientV1OIDCConfigView } from '../types'

interface OidcClientDraft extends ClientV1OIDCClientView {
  key: string
  clientSecret: string
  redirectUrisText: string
  allowedScopesText: string
}

interface OidcConfigDraft {
  issuer: string
  clients: OidcClientDraft[]
}

let draftKeySeq = 0

function nextDraftKey(): string {
  draftKeySeq += 1
  return `oidc-client-${draftKeySeq}`
}

function toDraft(view: ClientV1OIDCConfigView): OidcConfigDraft {
  return {
    issuer: view.issuer ?? '',
    clients: (view.clients ?? []).map((client) => ({
      ...client,
      key: nextDraftKey(),
      clientSecret: '',
      redirectUrisText: (client.redirectUris ?? []).join('\n'),
      allowedScopesText: (
        client.allowedScopes ?? ['openid', 'profile', 'email']
      ).join(' '),
    })),
  }
}

function generateHexSecret(byteLength = 24): string {
  const bytes = new Uint8Array(byteLength)
  crypto.getRandomValues(bytes)
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
}

function createEmptyClient(): OidcClientDraft {
  return {
    key: nextDraftKey(),
    clientId: '',
    name: '',
    hasSecret: false,
    redirectUris: [],
    allowedScopes: ['openid', 'profile', 'email'],
    enabled: false,
    clientSecret: '',
    redirectUrisText: '',
    allowedScopesText: 'openid profile email',
  }
}

export function OidcConfigTab() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<OidcConfigDraft | null>(null)

  const oidcQuery = useQuery({
    queryKey: ['admin', 'client-config', 'oidc'],
    queryFn: fetchAdminOIDCConfig,
  })

  useEffect(() => {
    if (oidcQuery.data && !draft) {
      setDraft(toDraft(oidcQuery.data))
    }
  }, [oidcQuery.data, draft])

  const saveMutation = useMutation({
    mutationFn: saveAdminOIDCConfig,
    onSuccess: (saved) => {
      setDraft(toDraft(saved))
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'oidc'],
      })
      toast.success(t('OIDC configuration saved'))
    },
    onError: (err) => handleServerError(err),
  })

  if (oidcQuery.isLoading || !draft) {
    return <LoadingState />
  }

  const fallbackOrigin =
    typeof window !== 'undefined' ? window.location.origin : ''
  const effectiveIssuer = (draft.issuer.trim() || fallbackOrigin).replace(
    /\/+$/,
    ''
  )

  const endpoints = [
    {
      label: t('Discovery URL'),
      value: `${effectiveIssuer}/.well-known/openid-configuration`,
    },
    {
      label: t('JWKS URL'),
      value: `${effectiveIssuer}/.well-known/jwks.json`,
    },
    {
      label: t('Authorization URL'),
      value: `${effectiveIssuer}/api/v1/oidc/authorize`,
    },
  ]

  const updateClient = (index: number, patch: Partial<OidcClientDraft>) => {
    const next = [...draft.clients]
    next[index] = { ...next[index], ...patch }
    setDraft({ ...draft, clients: next })
  }

  const handleSave = () => {
    saveMutation.mutate({
      issuer: draft.issuer.trim(),
      clients: draft.clients.map((client) => {
        const redirectUris = client.redirectUrisText
          .split(/\r?\n/)
          .map((line) => line.trim())
          .filter(Boolean)
        const allowedScopes = client.allowedScopesText
          .split(/\s+/)
          .map((scope) => scope.trim())
          .filter(Boolean)
        const trimmedSecret = client.clientSecret.trim()
        return {
          clientId: client.clientId.trim(),
          name: client.name.trim(),
          ...(trimmedSecret ? { clientSecret: trimmedSecret } : {}),
          redirectUris,
          allowedScopes,
          enabled: client.enabled,
        }
      }),
    })
  }

  return (
    <div className='space-y-6'>
      <Card>
        <CardHeader>
          <CardTitle>{t('OIDC Provider Endpoints')}</CardTitle>
          <CardDescription>
            {t(
              'Configure the issuer URL and share these endpoints with downstream MouliMouli apps such as MouliMouli AIGC.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-4'>
          <div className='space-y-1.5'>
            <Label htmlFor='oidc-issuer'>{t('Issuer URL')}</Label>
            <Input
              id='oidc-issuer'
              value={draft.issuer}
              onChange={(e) => setDraft({ ...draft, issuer: e.target.value })}
              placeholder='https://api.moulimouli.com'
            />
          </div>
          <div className='space-y-2'>
            {endpoints.map((ep) => (
              <div
                key={ep.label}
                className='border-border bg-muted/30 flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs'
              >
                <div className='min-w-0 flex-1'>
                  <span className='text-muted-foreground mr-2 font-medium'>
                    {ep.label}:
                  </span>
                  <code className='break-all font-mono'>{ep.value}</code>
                </div>
                <CopyButton
                  value={ep.value}
                  size='sm'
                  aria-label={`${t('Copy')} ${ep.label}`}
                />
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
          <div>
            <CardTitle>{t('OIDC Clients')}</CardTitle>
            <CardDescription>
              {t(
                'Register downstream clients authorized to sign in users with their MouliMouli account via Authorization Code + PKCE.'
              )}
            </CardDescription>
          </div>
          <Button
            type='button'
            variant='outline'
            size='sm'
            onClick={() =>
              setDraft({
                ...draft,
                clients: [...draft.clients, createEmptyClient()],
              })
            }
          >
            <Plus className='mr-1.5 size-4' aria-hidden='true' />
            {t('Add client')}
          </Button>
        </CardHeader>
        <CardContent className='space-y-4'>
          {draft.clients.map((client, idx) => {
            const idPrefix = `oidc-client-${idx}`
            return (
              <div
                key={client.key}
                className='border-border space-y-4 rounded-xl border p-4'
              >
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <div className='flex items-center gap-2'>
                    <span className='text-sm font-medium'>
                      {client.name || client.clientId || t('New OIDC client')}
                    </span>
                    <Badge variant={client.hasSecret ? 'default' : 'outline'}>
                      {client.hasSecret
                        ? t('Secret configured')
                        : t('Secret not set')}
                    </Badge>
                  </div>
                  <div className='flex items-center gap-3'>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={client.enabled}
                        onCheckedChange={(checked) =>
                          updateClient(idx, { enabled: checked })
                        }
                      />
                      <span>{t('Enabled')}</span>
                    </label>
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      onClick={() =>
                        setDraft({
                          ...draft,
                          clients: draft.clients.filter((_, i) => i !== idx),
                        })
                      }
                    >
                      <Trash2 className='size-4' aria-hidden='true' />
                      <span className='sr-only'>{t('Remove client')}</span>
                    </Button>
                  </div>
                </div>

                <div className='grid gap-4 sm:grid-cols-2'>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-id`}>{t('Client ID')}</Label>
                    <Input
                      id={`${idPrefix}-id`}
                      value={client.clientId}
                      onChange={(e) =>
                        updateClient(idx, { clientId: e.target.value })
                      }
                      placeholder='moulimouli-aigc'
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-name`}>
                      {t('Client name')}
                    </Label>
                    <Input
                      id={`${idPrefix}-name`}
                      value={client.name}
                      onChange={(e) =>
                        updateClient(idx, { name: e.target.value })
                      }
                      placeholder='MouliMouli AIGC'
                    />
                  </div>
                  <div className='space-y-1.5 sm:col-span-2'>
                    <Label htmlFor={`${idPrefix}-secret`}>
                      {t('Client secret')}
                    </Label>
                    <div className='flex flex-wrap items-center gap-2'>
                      <PasswordInput
                        id={`${idPrefix}-secret`}
                        className='min-w-[220px] flex-1'
                        value={client.clientSecret}
                        onChange={(e) =>
                          updateClient(idx, { clientSecret: e.target.value })
                        }
                        placeholder={t('Leave blank to keep existing secret')}
                      />
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={() =>
                          updateClient(idx, {
                            clientSecret: generateHexSecret(),
                          })
                        }
                      >
                        <KeyRound className='mr-1.5 size-4' aria-hidden='true' />
                        {t('Generate')}
                      </Button>
                      {client.clientSecret.trim() !== '' && (
                        <CopyButton
                          value={client.clientSecret.trim()}
                          variant='outline'
                          size='sm'
                          aria-label={t('Copy generated secret')}
                        />
                      )}
                    </div>
                  </div>
                  <div className='space-y-1.5 sm:col-span-2'>
                    <Label htmlFor={`${idPrefix}-redirects`}>
                      {t('Redirect URIs (one per line)')}
                    </Label>
                    <Textarea
                      id={`${idPrefix}-redirects`}
                      rows={3}
                      value={client.redirectUrisText}
                      onChange={(e) =>
                        updateClient(idx, { redirectUrisText: e.target.value })
                      }
                      placeholder='https://aigc.moulimouli.com/api/auth/oidc/callback'
                    />
                  </div>
                  <div className='space-y-1.5 sm:col-span-2'>
                    <Label htmlFor={`${idPrefix}-scopes`}>
                      {t('Allowed scopes')}
                    </Label>
                    <Input
                      id={`${idPrefix}-scopes`}
                      value={client.allowedScopesText}
                      onChange={(e) =>
                        updateClient(idx, { allowedScopesText: e.target.value })
                      }
                      placeholder='openid profile email'
                    />
                  </div>
                </div>
              </div>
            )
          })}
        </CardContent>
      </Card>

      <div className='flex justify-end'>
        <Button
          type='button'
          disabled={saveMutation.isPending}
          onClick={handleSave}
        >
          <Save className='mr-1.5 size-4' aria-hidden='true' />
          {saveMutation.isPending ? t('Saving...') : t('Save changes')}
        </Button>
      </div>
    </div>
  )
}

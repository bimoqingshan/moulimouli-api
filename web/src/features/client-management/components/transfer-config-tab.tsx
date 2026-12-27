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
import { useSystemConfig } from '@/hooks/use-system-config'
import { handleServerError } from '@/lib/handle-server-error'

import { fetchAdminTransferConfig, saveAdminTransferConfig } from '../api'
import type {
  ClientV1TransferConfigView,
  ClientV1TransferTargetView,
} from '../types'

interface TransferTargetDraft extends ClientV1TransferTargetView {
  key: string
  hmacSecret: string
}

interface TransferConfigDraft {
  targets: TransferTargetDraft[]
}

let targetKeySeq = 0

function nextTargetKey(): string {
  targetKeySeq += 1
  return `transfer-target-${targetKeySeq}`
}

function toDraft(view: ClientV1TransferConfigView): TransferConfigDraft {
  return {
    targets: (view.targets ?? []).map((target) => ({
      ...target,
      key: nextTargetKey(),
      hmacSecret: '',
    })),
  }
}

function generateHexSecret(byteLength = 24): string {
  const bytes = new Uint8Array(byteLength)
  crypto.getRandomValues(bytes)
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
}

function createEmptyTarget(isCNY: boolean): TransferTargetDraft {
  return {
    key: nextTargetKey(),
    id: '',
    name: '',
    nameZh: '',
    endpointUrl: '',
    hasSecret: false,
    creditsPerUsd: isCNY ? 1 : 7,
    unitLabel: 'Credits',
    unitLabelZh: '积分',
    minUsd: 1,
    maxUsd: 1000,
    enabled: false,
    hmacSecret: '',
  }
}

function parsePositiveNumber(raw: string, fallback: number): number {
  const value = Number.parseFloat(raw)
  return Number.isFinite(value) ? value : fallback
}

export function TransferConfigTab() {
  const { t } = useTranslation()
  const { currency } = useSystemConfig()
  const isCNY = currency?.quotaDisplayType === 'CNY'
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<TransferConfigDraft | null>(null)

  const configQuery = useQuery({
    queryKey: ['admin', 'client-config', 'transfers'],
    queryFn: fetchAdminTransferConfig,
  })

  useEffect(() => {
    if (configQuery.data && !draft) {
      setDraft(toDraft(configQuery.data))
    }
  }, [configQuery.data, draft])

  const saveMutation = useMutation({
    mutationFn: saveAdminTransferConfig,
    onSuccess: (saved) => {
      setDraft(toDraft(saved))
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'transfers'],
      })
      void queryClient.invalidateQueries({
        queryKey: ['wallet', 'product-transfer-targets'],
      })
      toast.success(t('Quota transfer configuration saved'))
    },
    onError: (err) => handleServerError(err),
  })

  if (configQuery.isLoading || !draft) {
    return <LoadingState />
  }

  const updateTarget = (index: number, patch: Partial<TransferTargetDraft>) => {
    const next = [...draft.targets]
    next[index] = { ...next[index], ...patch }
    setDraft({ ...draft, targets: next })
  }

  const handleSave = () => {
    saveMutation.mutate({
      targets: draft.targets.map((target) => {
        const trimmedSecret = target.hmacSecret.trim()
        return {
          id: target.id.trim(),
          name: target.name.trim(),
          nameZh: target.nameZh.trim(),
          endpointUrl: target.endpointUrl.trim(),
          ...(trimmedSecret ? { hmacSecret: trimmedSecret } : {}),
          creditsPerUsd: target.creditsPerUsd,
          unitLabel: target.unitLabel.trim(),
          unitLabelZh: target.unitLabelZh.trim(),
          minUsd: target.minUsd,
          maxUsd: target.maxUsd,
          enabled: target.enabled,
        }
      }),
    })
  }

  return (
    <div className='space-y-6'>
      <Card>
        <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
          <div>
            <CardTitle>{t('Quota transfer targets')}</CardTitle>
            <CardDescription>
              {t(
                'Configure downstream MouliMouli products that can receive one-way HMAC-signed credit transfers from the main wallet.'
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
                targets: [...draft.targets, createEmptyTarget(isCNY)],
              })
            }
          >
            <Plus className='mr-1.5 size-4' aria-hidden='true' />
            {t('Add target')}
          </Button>
        </CardHeader>
        <CardContent className='space-y-4'>
          {draft.targets.map((target, idx) => {
            const idPrefix = `transfer-target-${idx}`
            return (
              <div
                key={target.key}
                className='border-border space-y-4 rounded-xl border p-4'
              >
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <div className='flex items-center gap-2'>
                    <span className='text-sm font-medium'>
                      {target.name || target.id || t('New transfer target')}
                    </span>
                    <Badge variant={target.hasSecret ? 'default' : 'outline'}>
                      {target.hasSecret
                        ? t('Secret configured')
                        : t('Secret not set')}
                    </Badge>
                  </div>
                  <div className='flex items-center gap-3'>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={target.enabled}
                        onCheckedChange={(checked) =>
                          updateTarget(idx, { enabled: checked })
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
                          targets: draft.targets.filter((_, i) => i !== idx),
                        })
                      }
                    >
                      <Trash2 className='size-4' aria-hidden='true' />
                      <span className='sr-only'>{t('Remove target')}</span>
                    </Button>
                  </div>
                </div>

                <div className='grid gap-4 sm:grid-cols-3'>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-id`}>{t('Target ID')}</Label>
                    <Input
                      id={`${idPrefix}-id`}
                      value={target.id}
                      onChange={(e) =>
                        updateTarget(idx, { id: e.target.value })
                      }
                      placeholder='moulimouli-aigc'
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-name`}>{t('Name (EN)')}</Label>
                    <Input
                      id={`${idPrefix}-name`}
                      value={target.name}
                      onChange={(e) =>
                        updateTarget(idx, { name: e.target.value })
                      }
                      placeholder='MouliMouli AIGC'
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-name-zh`}>
                      {t('Name (ZH)')}
                    </Label>
                    <Input
                      id={`${idPrefix}-name-zh`}
                      value={target.nameZh}
                      onChange={(e) =>
                        updateTarget(idx, { nameZh: e.target.value })
                      }
                      placeholder='MouliMouli AIGC'
                    />
                  </div>

                  <div className='space-y-1.5 sm:col-span-3'>
                    <Label htmlFor={`${idPrefix}-endpoint`}>
                      {t('Grant endpoint URL')}
                    </Label>
                    <Input
                      id={`${idPrefix}-endpoint`}
                      value={target.endpointUrl}
                      onChange={(e) =>
                        updateTarget(idx, { endpointUrl: e.target.value })
                      }
                      placeholder='https://aigc.moulimouli.com/api/linghua/internal/credits/grant'
                    />
                  </div>

                  <div className='space-y-1.5 sm:col-span-3'>
                    <Label htmlFor={`${idPrefix}-secret`}>
                      {t('HMAC shared secret')}
                    </Label>
                    <div className='flex flex-wrap items-center gap-2'>
                      <PasswordInput
                        id={`${idPrefix}-secret`}
                        className='min-w-[220px] flex-1'
                        value={target.hmacSecret}
                        onChange={(e) =>
                          updateTarget(idx, { hmacSecret: e.target.value })
                        }
                        placeholder={t('Leave blank to keep existing secret')}
                      />
                      <Button
                        type='button'
                        variant='outline'
                        size='sm'
                        onClick={() =>
                          updateTarget(idx, { hmacSecret: generateHexSecret() })
                        }
                      >
                        <KeyRound className='mr-1.5 size-4' aria-hidden='true' />
                        {t('Generate')}
                      </Button>
                      {target.hmacSecret.trim() !== '' && (
                        <CopyButton
                          value={target.hmacSecret.trim()}
                          variant='outline'
                          size='sm'
                          aria-label={t('Copy generated secret')}
                        />
                      )}
                    </div>
                  </div>

                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-rate`}>
                      {isCNY
                        ? t('Credits per 1 CNY')
                        : t('Credits per 1 USD')}
                    </Label>
                    <Input
                      id={`${idPrefix}-rate`}
                      type='number'
                      min='0.01'
                      step='0.1'
                      value={target.creditsPerUsd}
                      onChange={(e) =>
                        updateTarget(idx, {
                          creditsPerUsd: parsePositiveNumber(e.target.value, 0),
                        })
                      }
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-unit`}>
                      {t('Unit label (EN)')}
                    </Label>
                    <Input
                      id={`${idPrefix}-unit`}
                      value={target.unitLabel}
                      onChange={(e) =>
                        updateTarget(idx, { unitLabel: e.target.value })
                      }
                      placeholder='Credits'
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-unit-zh`}>
                      {t('Unit label (ZH)')}
                    </Label>
                    <Input
                      id={`${idPrefix}-unit-zh`}
                      value={target.unitLabelZh}
                      onChange={(e) =>
                        updateTarget(idx, { unitLabelZh: e.target.value })
                      }
                      placeholder='积分'
                    />
                  </div>

                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-min`}>
                      {isCNY ? t('Min CNY') : t('Min USD')}
                    </Label>
                    <Input
                      id={`${idPrefix}-min`}
                      type='number'
                      min='0.01'
                      step='0.5'
                      value={target.minUsd}
                      onChange={(e) =>
                        updateTarget(idx, {
                          minUsd: parsePositiveNumber(e.target.value, 0),
                        })
                      }
                    />
                  </div>
                  <div className='space-y-1.5'>
                    <Label htmlFor={`${idPrefix}-max`}>
                      {isCNY ? t('Max CNY') : t('Max USD')}
                    </Label>
                    <Input
                      id={`${idPrefix}-max`}
                      type='number'
                      min='1'
                      step='1'
                      value={target.maxUsd}
                      onChange={(e) =>
                        updateTarget(idx, {
                          maxUsd: parsePositiveNumber(e.target.value, 0),
                        })
                      }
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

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
import {
  Eye,
  Plus,
  Save,
  Trash2,
  Import,
  Loader2,
  Settings2,
  Boxes,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { LoadingState } from '@/components/loading-state'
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { handleServerError } from '@/lib/handle-server-error'

import {
  fetchAdminModelConfig,
  fetchModelsPreview,
  fetchPricingCandidates,
  saveAdminModelConfig,
} from '../api'
import type {
  ClientV1ModelCatalogConfig,
  ClientV1ModelConfigEntry,
} from '../types'

const PROTOCOL_OPTIONS = [
  { value: 'openai-completions', label: 'OpenAI Chat Completions' },
  { value: 'openai-responses', label: 'OpenAI Responses' },
  { value: 'anthropic-messages', label: 'Anthropic Messages' },
  { value: 'google-generative-ai', label: 'Google Generative AI' },
]

function createEmptyModel(order: number): ClientV1ModelConfigEntry {
  return {
    id: '',
    modelId: '',
    name: '',
    api: 'openai-completions',
    enabled: true,
    reasoning: false,
    input: ['text'],
    contextWindow: 128000,
    cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
    allowedGroups: [],
    requireSubscription: false,
    sortOrder: order,
  }
}

export function ModelCatalogTab() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<ClientV1ModelCatalogConfig | null>(null)
  const [previewOpen, setPreviewOpen] = useState(false)
  const [previewJson, setPreviewJson] = useState('')

  const configQuery = useQuery({
    queryKey: ['admin', 'client-config', 'models'],
    queryFn: fetchAdminModelConfig,
  })

  useEffect(() => {
    if (configQuery.data && !draft) {
      setDraft(configQuery.data)
    }
  }, [configQuery.data, draft])

  const saveMutation = useMutation({
    mutationFn: saveAdminModelConfig,
    onSuccess: (saved) => {
      setDraft(saved)
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'models'],
      })
      toast.success(t('Desktop model catalog saved'))
    },
    onError: (err) => handleServerError(err),
  })

  const importMutation = useMutation({
    mutationFn: fetchPricingCandidates,
    onSuccess: (candidates) => {
      setDraft((prev) => {
        if (!prev) return prev
        const existing = new Set(prev.models.map((m) => m.id))
        const added = candidates
          .filter((c) => !existing.has(c.id))
          .map((c, idx) => ({
            ...c,
            sortOrder: (prev.models.length + idx + 1) * 10,
          }))
        if (added.length === 0) {
          toast.info(t('All pricing models are already in the list'))
          return prev
        }
        toast.success(t('Imported {{count}} models', { count: added.length }))
        return { ...prev, models: [...prev.models, ...added] }
      })
    },
    onError: (err) => handleServerError(err),
  })

  const previewMutation = useMutation({
    mutationFn: fetchModelsPreview,
    onSuccess: (payload) => {
      setPreviewJson(JSON.stringify(payload, null, 2))
      setPreviewOpen(true)
    },
    onError: (err) => handleServerError(err),
  })

  if (configQuery.isLoading || !draft) {
    return <LoadingState />
  }

  const updateModel = (
    index: number,
    patch: Partial<ClientV1ModelConfigEntry>
  ) => {
    setDraft((prev) => {
      if (!prev) return prev
      const next = [...prev.models]
      next[index] = { ...next[index], ...patch }
      return { ...prev, models: next }
    })
  }

  const removeModel = (index: number) => {
    setDraft((prev) => {
      if (!prev) return prev
      return { ...prev, models: prev.models.filter((_, i) => i !== index) }
    })
  }

  return (
    <div className='space-y-6'>
      <Card>
        <CardHeader>
          <CardTitle className='flex items-center gap-2 text-base'>
            <Settings2
              aria-hidden='true'
              className='text-brand-accent-ink size-4.5'
            />
            {t('Provider settings')}
          </CardTitle>
          <CardDescription>
            {t(
              'Configure how MouliMouli Desktop receives your cloud provider and relays model requests.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='grid gap-4 sm:grid-cols-2'>
          <div className='space-y-2'>
            <Label htmlFor='cm-provider-key'>{t('Provider key')}</Label>
            <Input
              id='cm-provider-key'
              value={draft.providerKey}
              onChange={(e) =>
                setDraft({ ...draft, providerKey: e.target.value })
              }
              placeholder='moulimouli-cloud'
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='cm-display-name'>{t('Display name')}</Label>
            <Input
              id='cm-display-name'
              value={draft.displayName}
              onChange={(e) =>
                setDraft({ ...draft, displayName: e.target.value })
              }
              placeholder='MouliMouli Cloud'
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='cm-base-url'>
              {t('Public base URL override (optional)')}
            </Label>
            <Input
              id='cm-base-url'
              value={draft.publicBaseUrlOverride ?? ''}
              onChange={(e) =>
                setDraft({ ...draft, publicBaseUrlOverride: e.target.value })
              }
              placeholder='https://api.example.com'
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='cm-fallback-model'>{t('Fallback model')}</Label>
            <Input
              id='cm-fallback-model'
              value={draft.fallbackModel}
              onChange={(e) =>
                setDraft({ ...draft, fallbackModel: e.target.value })
              }
              placeholder='deepseek-chat'
            />
          </div>
          <div className='bg-muted/40 flex items-center justify-between gap-4 rounded-xl border p-3 sm:col-span-2'>
            <div>
              <p className='text-sm font-medium'>
                {t('Auto-sync live pricing models')}
              </p>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Include enabled New API pricing models automatically unless overridden or disabled below.'
                )}
              </p>
            </div>
            <Switch
              checked={draft.syncPricingEnabled}
              onCheckedChange={(checked) =>
                setDraft({ ...draft, syncPricingEnabled: checked })
              }
              aria-label={t('Auto-sync live pricing models')}
            />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
          <div>
            <CardTitle className='flex items-center gap-2 text-base'>
              <Boxes
                aria-hidden='true'
                className='text-brand-accent-ink size-4.5'
              />
              {t('Curated models')}
            </CardTitle>
            <CardDescription>
              {t(
                'Override protocols, context windows, group visibility, or disable specific models.'
              )}
            </CardDescription>
          </div>
          <div className='flex flex-wrap gap-2'>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='h-10 rounded-xl px-3'
              aria-busy={importMutation.isPending}
              disabled={importMutation.isPending}
              onClick={() => importMutation.mutate()}
            >
              {importMutation.isPending ? (
                <Loader2
                  aria-hidden='true'
                  className='motion-safe:animate-spin'
                />
              ) : (
                <Import aria-hidden='true' />
              )}
              {t('Import from pricing')}
            </Button>
            <Button
              type='button'
              variant='outline'
              size='sm'
              className='text-brand-accent-ink hover:text-brand-accent-ink h-10 rounded-xl px-3'
              onClick={() =>
                setDraft({
                  ...draft,
                  models: [
                    ...draft.models,
                    createEmptyModel(
                      Math.max(0, ...draft.models.map((m) => m.sortOrder)) + 10
                    ),
                  ],
                })
              }
            >
              <Plus className='size-4' aria-hidden='true' />
              {t('Add model')}
            </Button>
          </div>
        </CardHeader>
        <CardContent className='space-y-3'>
          {draft.models.length === 0 ? (
            <p className='bg-muted/30 text-muted-foreground rounded-xl border border-dashed px-4 py-7 text-center text-sm leading-relaxed'>
              {t(
                'No curated overrides yet. Models are automatically synced from New API pricing when enabled.'
              )}
            </p>
          ) : (
            draft.models.map((model, idx) => (
              <div
                key={`model-${model.sortOrder}`}
                className='border-border focus-within:border-brand-accent/40 grid gap-3 rounded-xl border p-4 motion-safe:transition-colors sm:grid-cols-6'
              >
                <div className='space-y-1 sm:col-span-2'>
                  <Label>{t('Model ID')}</Label>
                  <Input
                    value={model.id}
                    onChange={(e) =>
                      updateModel(idx, {
                        id: e.target.value,
                        modelId: e.target.value,
                      })
                    }
                    placeholder='gpt-4o-mini'
                  />
                </div>
                <div className='space-y-1 sm:col-span-2'>
                  <Label>{t('Display name')}</Label>
                  <Input
                    value={model.name}
                    onChange={(e) => updateModel(idx, { name: e.target.value })}
                    placeholder='GPT-4o Mini'
                  />
                </div>
                <div className='space-y-1 sm:col-span-2'>
                  <Label>{t('Protocol')}</Label>
                  <Select
                    value={model.api}
                    onValueChange={(value) => {
                      if (value) updateModel(idx, { api: value })
                    }}
                  >
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {PROTOCOL_OPTIONS.map((opt) => (
                        <SelectItem key={opt.value} value={opt.value}>
                          {opt.label}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className='space-y-1 sm:col-span-2'>
                  <Label>{t('Context window')}</Label>
                  <Input
                    type='number'
                    value={model.contextWindow}
                    onChange={(e) =>
                      updateModel(idx, {
                        contextWindow: Number(e.target.value) || 128000,
                      })
                    }
                  />
                </div>
                <div className='space-y-1 sm:col-span-2'>
                  <Label>{t('Max tokens')}</Label>
                  <Input
                    type='number'
                    value={model.maxTokens ?? ''}
                    onChange={(e) =>
                      updateModel(idx, {
                        maxTokens: e.target.value
                          ? Number(e.target.value)
                          : undefined,
                      })
                    }
                    placeholder='8192'
                  />
                </div>
                <div className='space-y-1 sm:col-span-2'>
                  <Label>{t('Allowed groups (comma-separated)')}</Label>
                  <Input
                    value={(model.allowedGroups ?? []).join(', ')}
                    onChange={(e) =>
                      updateModel(idx, {
                        allowedGroups: e.target.value
                          .split(',')
                          .map((s) => s.trim())
                          .filter(Boolean),
                      })
                    }
                    placeholder='default, vip'
                  />
                </div>

                <div className='flex flex-wrap items-center justify-between gap-3 sm:col-span-6'>
                  <div className='flex flex-wrap items-center gap-4'>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={model.enabled}
                        onCheckedChange={(checked) =>
                          updateModel(idx, { enabled: checked })
                        }
                      />
                      <span>{t('Enabled')}</span>
                    </label>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={model.reasoning}
                        onCheckedChange={(checked) =>
                          updateModel(idx, { reasoning: checked })
                        }
                      />
                      <span>{t('Reasoning')}</span>
                    </label>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={model.input.includes('image')}
                        onCheckedChange={(checked) =>
                          updateModel(idx, {
                            input: checked ? ['text', 'image'] : ['text'],
                          })
                        }
                      />
                      <span>{t('Vision')}</span>
                    </label>
                    <label className='flex items-center gap-2 text-xs'>
                      <Switch
                        checked={Boolean(model.requireSubscription)}
                        onCheckedChange={(checked) =>
                          updateModel(idx, { requireSubscription: checked })
                        }
                      />
                      <span>{t('Subscription only')}</span>
                    </label>
                  </div>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon'
                    className='text-destructive hover:text-destructive hover:bg-destructive/10 max-sm:size-10'
                    onClick={() => removeModel(idx)}
                  >
                    <Trash2 className='size-4' aria-hidden='true' />
                    <span className='sr-only'>{t('Remove model')}</span>
                  </Button>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>

      <div className='flex flex-wrap items-center justify-end gap-2'>
        <Button
          type='button'
          variant='outline'
          className='h-10 rounded-xl px-3'
          aria-busy={previewMutation.isPending}
          disabled={previewMutation.isPending}
          onClick={() => previewMutation.mutate()}
        >
          {previewMutation.isPending ? (
            <Loader2 aria-hidden='true' className='motion-safe:animate-spin' />
          ) : (
            <Eye className='size-4' aria-hidden='true' />
          )}
          {t('Preview JSON')}
        </Button>
        <Button
          type='button'
          variant='brand'
          size='lg'
          aria-busy={saveMutation.isPending}
          disabled={saveMutation.isPending}
          onClick={() => saveMutation.mutate(draft)}
        >
          {saveMutation.isPending ? (
            <Loader2 aria-hidden='true' className='motion-safe:animate-spin' />
          ) : (
            <Save className='size-4' aria-hidden='true' />
          )}
          {saveMutation.isPending ? t('Saving...') : t('Save changes')}
        </Button>
      </div>

      <Dialog
        open={previewOpen}
        onOpenChange={setPreviewOpen}
        title={t('models.json preview')}
        description={t('Output delivered to /api/v1/providers/models.json')}
        contentClassName='max-w-2xl'
        footer={
          <CopyButton
            value={previewJson}
            variant='outline'
            size='default'
            tooltip={t('Copy JSON')}
            successTooltip={t('Copied')}
          >
            {t('Copy JSON')}
          </CopyButton>
        }
      >
        <pre className='bg-muted max-h-96 overflow-auto rounded-lg p-4 text-xs'>
          {previewJson}
        </pre>
      </Dialog>
    </div>
  )
}

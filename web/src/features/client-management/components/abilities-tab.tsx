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
import { Plus, Trash2, Upload } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { LoadingState } from '@/components/loading-state'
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { handleServerError } from '@/lib/handle-server-error'

import {
  deleteAdminAbility,
  fetchAdminAbilities,
  upsertAdminAbility,
} from '../api'
import type { ClientV1AbilityItem, ClientV1UpsertAbilityPayload } from '../types'

const EMPTY_FORM: ClientV1UpsertAbilityPayload = {
  slug: '',
  type: 'skill',
  name: '',
  description: '',
  version: '1.0.0',
  author: 'MouliMouli',
  category: '',
  license: 'Apache-2.0',
  tags: [],
  published: 1,
}

export function AbilitiesTab() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [dialogOpen, setDialogOpen] = useState(false)
  const [form, setForm] = useState<ClientV1UpsertAbilityPayload>(EMPTY_FORM)
  const [fileName, setFileName] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<ClientV1AbilityItem | null>(
    null
  )

  const abilitiesQuery = useQuery({
    queryKey: ['admin', 'client-config', 'abilities'],
    queryFn: fetchAdminAbilities,
  })

  const upsertMutation = useMutation({
    mutationFn: upsertAdminAbility,
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'abilities'],
      })
      setDialogOpen(false)
      setForm(EMPTY_FORM)
      setFileName('')
      toast.success(t('Ability saved'))
    },
    onError: (err) => handleServerError(err),
  })

  const deleteMutation = useMutation({
    mutationFn: (item: ClientV1AbilityItem) =>
      deleteAdminAbility(item.type, item.slug),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'abilities'],
      })
      setDeleteTarget(null)
      toast.success(t('Ability deleted'))
    },
    onError: (err) => handleServerError(err),
  })

  const handleFileChange = (file?: File) => {
    if (!file) return
    setFileName(file.name)
    const reader = new FileReader()
    reader.addEventListener('load', () => {
      const result = typeof reader.result === 'string' ? reader.result : ''
      const base64 = result.includes(',') ? result.split(',')[1] : result
      setForm((prev) => ({ ...prev, archive_base64: base64 }))
    })
    reader.readAsDataURL(file)
  }

  const items = abilitiesQuery.data ?? []

  const renderContent = () => {
    if (abilitiesQuery.isLoading) {
      return <LoadingState />
    }
    if (items.length === 0) {
      return (
        <EmptyState
          title={t('No abilities published yet')}
          description={t(
            'Create a skill, MCP server, plugin, or bundle to make it installable from Desktop.'
          )}
        />
      )
    }
    return (
      <div className='space-y-3'>
        {items.map((item) => (
          <div
            key={`${item.type}:${item.slug}`}
            className='border-border flex flex-wrap items-center justify-between gap-3 rounded-xl border p-4'
          >
            <div className='min-w-0 flex-1 space-y-1'>
              <div className='flex flex-wrap items-center gap-2'>
                <span className='font-medium'>{item.name}</span>
                <Badge variant='secondary'>{item.type}</Badge>
                <Badge variant='outline'>v{item.version}</Badge>
                {item.published === false && (
                  <Badge variant='outline'>{t('Draft')}</Badge>
                )}
              </div>
              <p className='text-muted-foreground text-xs'>
                {item.slug}
                {item.description ? ` — ${item.description}` : ''}
              </p>
            </div>
            <div className='flex items-center gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                onClick={() => {
                  setForm({
                    slug: item.slug,
                    type: item.type,
                    name: item.name,
                    description: item.description,
                    version: item.version,
                    author: item.author,
                    category: item.category,
                    license: item.license,
                    tags: item.tags,
                    published: item.published === false ? 0 : 1,
                  })
                  setFileName('')
                  setDialogOpen(true)
                }}
              >
                {t('Edit')}
              </Button>
              <Button
                type='button'
                variant='ghost'
                size='sm'
                onClick={() => setDeleteTarget(item)}
              >
                <Trash2 className='size-4' aria-hidden='true' />
                <span className='sr-only'>{t('Delete')}</span>
              </Button>
            </div>
          </div>
        ))}
      </div>
    )
  }

  return (
    <Card>
      <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
        <div>
          <CardTitle>{t('Hosted ability marketplace')}</CardTitle>
          <CardDescription>
            {t(
              'Publish skills, MCP servers, plugins, and bundles delivered to MouliMouli Desktop.'
            )}
          </CardDescription>
        </div>
        <Button
          type='button'
          size='sm'
          onClick={() => {
            setForm(EMPTY_FORM)
            setFileName('')
            setDialogOpen(true)
          }}
        >
          <Plus className='mr-1.5 size-4' aria-hidden='true' />
          {t('Add ability')}
        </Button>
      </CardHeader>
      <CardContent>{renderContent()}</CardContent>

      <Dialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        title={t('Publish ability')}
        contentClassName='max-w-lg'
        footer={
          <Button
            type='button'
            disabled={upsertMutation.isPending}
            onClick={() => upsertMutation.mutate(form)}
          >
            {upsertMutation.isPending ? t('Saving...') : t('Save')}
          </Button>
        }
      >
        <div className='grid gap-3'>
          <div className='grid grid-cols-2 gap-3'>
            <div className='space-y-1'>
              <Label>{t('Type')}</Label>
              <Select
                value={form.type}
                onValueChange={(value) => {
                  if (value) {
                    setForm({
                      ...form,
                      type: value as ClientV1UpsertAbilityPayload['type'],
                    })
                  }
                }}
              >
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='skill'>skill</SelectItem>
                  <SelectItem value='mcp'>mcp</SelectItem>
                  <SelectItem value='plugin'>plugin</SelectItem>
                  <SelectItem value='bundle'>bundle</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className='space-y-1'>
              <Label>{t('Version')}</Label>
              <Input
                value={form.version}
                onChange={(e) => setForm({ ...form, version: e.target.value })}
              />
            </div>
          </div>
          <div className='space-y-1'>
            <Label>{t('Slug')}</Label>
            <Input
              value={form.slug}
              onChange={(e) => setForm({ ...form, slug: e.target.value })}
              placeholder='my-skill'
            />
          </div>
          <div className='space-y-1'>
            <Label>{t('Display name')}</Label>
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
            />
          </div>
          <div className='space-y-1'>
            <Label>{t('Description')}</Label>
            <Textarea
              value={form.description}
              onChange={(e) =>
                setForm({ ...form, description: e.target.value })
              }
              rows={3}
            />
          </div>
          <div className='space-y-1'>
            <Label>{t('Archive (.zip)')}</Label>
            <label className='border-border hover:bg-muted/50 flex cursor-pointer items-center gap-2 rounded-lg border border-dashed px-3 py-2 text-xs'>
              <Upload className='size-4' aria-hidden='true' />
              <span>{fileName || t('Choose archive file (optional)')}</span>
              <input
                type='file'
                accept='.zip,.astraviapkg'
                className='sr-only'
                onChange={(e) => handleFileChange(e.target.files?.[0])}
              />
            </label>
          </div>
          <label className='flex items-center gap-2 text-sm'>
            <Switch
              checked={form.published !== 0}
              onCheckedChange={(checked) =>
                setForm({ ...form, published: checked ? 1 : 0 })
              }
            />
            <span>{t('Published')}</span>
          </label>
        </div>
      </Dialog>

      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null)
        }}
        title={t('Delete ability')}
        desc={t('This will permanently remove {{name}} from the marketplace.', {
          name: deleteTarget?.name ?? '',
        })}
        destructive
        isLoading={deleteMutation.isPending}
        handleConfirm={() => {
          if (deleteTarget) deleteMutation.mutate(deleteTarget)
        }}
      />
    </Card>
  )
}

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
import { Megaphone, XCircle } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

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
import { Textarea } from '@/components/ui/textarea'
import { handleServerError } from '@/lib/handle-server-error'

import {
  closeAdminAnnouncement,
  createAdminAnnouncement,
  fetchAdminAnnouncements,
} from '../api'

export function AnnouncementsTab() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [title, setTitle] = useState('')
  const [content, setContent] = useState('')
  const [level, setLevel] = useState<'info' | 'warning' | 'critical'>('info')

  const listQuery = useQuery({
    queryKey: ['admin', 'client-config', 'announcements'],
    queryFn: fetchAdminAnnouncements,
  })

  const createMutation = useMutation({
    mutationFn: createAdminAnnouncement,
    onSuccess: () => {
      setTitle('')
      setContent('')
      setLevel('info')
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'announcements'],
      })
      toast.success(t('Announcement broadcast to desktop clients'))
    },
    onError: (err) => handleServerError(err),
  })

  const closeMutation = useMutation({
    mutationFn: closeAdminAnnouncement,
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'announcements'],
      })
      toast.success(t('Announcement closed'))
    },
    onError: (err) => handleServerError(err),
  })

  const items = listQuery.data ?? []

  const renderList = () => {
    if (listQuery.isLoading) {
      return <LoadingState />
    }
    if (items.length === 0) {
      return (
        <EmptyState
          title={t('No announcements')}
          description={t('Create one above to notify connected desktop apps.')}
        />
      )
    }
    return (
      <div className='space-y-3'>
        {items.map((item) => (
          <div
            key={item.id}
            className='border-border flex flex-wrap items-start justify-between gap-3 rounded-xl border p-4'
          >
            <div className='min-w-0 flex-1 space-y-1'>
              <div className='flex items-center gap-2'>
                <span className='font-medium'>{item.title}</span>
                <Badge variant={item.active ? 'default' : 'outline'}>
                  {item.active ? t('Active') : t('Closed')}
                </Badge>
                <Badge variant='secondary'>{item.level}</Badge>
              </div>
              {item.content && (
                <p className='text-muted-foreground text-sm'>{item.content}</p>
              )}
            </div>
            {item.active && (
              <Button
                type='button'
                variant='outline'
                size='sm'
                disabled={closeMutation.isPending}
                onClick={() => closeMutation.mutate(item.id)}
              >
                <XCircle className='mr-1.5 size-3.5' aria-hidden='true' />
                {t('Close')}
              </Button>
            )}
          </div>
        ))}
      </div>
    )
  }

  return (
    <div className='space-y-6'>
      <Card>
        <CardHeader>
          <CardTitle>{t('Broadcast announcement')}</CardTitle>
          <CardDescription>
            {t('Published announcements are pushed in real time via SSE.')}
          </CardDescription>
        </CardHeader>
        <CardContent className='space-y-3'>
          <div className='grid gap-3 sm:grid-cols-3'>
            <div className='space-y-1 sm:col-span-2'>
              <Label htmlFor='ann-title'>{t('Title')}</Label>
              <Input
                id='ann-title'
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder={t('Scheduled maintenance notice')}
              />
            </div>
            <div className='space-y-1'>
              <Label>{t('Severity')}</Label>
              <Select
                value={level}
                onValueChange={(value) => {
                  if (value) setLevel(value as 'info' | 'warning' | 'critical')
                }}
              >
                <SelectTrigger className='w-full'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='info'>{t('Info')}</SelectItem>
                  <SelectItem value='warning'>{t('Warning')}</SelectItem>
                  <SelectItem value='critical'>{t('Critical')}</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
          <div className='space-y-1'>
            <Label htmlFor='ann-content'>{t('Content')}</Label>
            <Textarea
              id='ann-content'
              rows={3}
              value={content}
              onChange={(e) => setContent(e.target.value)}
            />
          </div>
          <div className='flex justify-end'>
            <Button
              type='button'
              disabled={!title.trim() || createMutation.isPending}
              onClick={() => createMutation.mutate({ title, content, level })}
            >
              <Megaphone className='mr-1.5 size-4' aria-hidden='true' />
              {createMutation.isPending ? t('Publishing...') : t('Publish')}
            </Button>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('Announcements')}</CardTitle>
        </CardHeader>
        <CardContent>{renderList()}</CardContent>
      </Card>
    </div>
  )
}

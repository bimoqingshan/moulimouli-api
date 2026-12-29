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
import { Zap, ExternalLink, Gauge } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  getLatencyColorClass,
  openExternalSpeedTest,
} from '@/features/dashboard/lib/api-info'
import type { ApiInfoItem, PingStatus } from '@/features/dashboard/types'
import { toIntlLocale } from '@/i18n/languages'
import { getBgColorClass } from '@/lib/colors'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

interface ApiInfoItemProps {
  item: ApiInfoItem
  status: PingStatus
  onTest: (url: string) => void
}

export function ApiInfoItemComponent(props: ApiInfoItemProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const item = props.item
  const status = props.status

  return (
    <div className='hover:bg-muted/30 focus-within:bg-muted/30 flex flex-wrap items-center justify-between gap-3 px-4 py-4 motion-safe:transition-colors sm:px-5'>
      <div className='flex min-w-0 flex-[1_1_15rem] items-center gap-2 sm:gap-3'>
        <span
          className={cn(
            'ring-muted inline-block size-2 shrink-0 rounded-full ring-4',
            getBgColorClass(item.color)
          )}
        />

        <div className='flex min-w-0 flex-1 flex-col gap-1'>
          <div className='flex flex-wrap items-baseline gap-x-2 gap-y-0.5 wrap-anywhere'>
            <span className='font-mono text-sm font-semibold'>
              {item.route}
            </span>
            <span className='text-muted-foreground text-xs'>
              {item.description}
            </span>
          </div>
          <span className='text-muted-foreground font-mono text-xs wrap-anywhere'>
            {item.url}
          </span>
        </div>
      </div>

      <div className='ml-auto flex max-w-full flex-wrap items-center justify-end gap-2'>
        <div className='flex items-center' role='status'>
          {status.testing && (
            <StatusBadge
              label={t('Testing...')}
              variant='warning'
              className='motion-safe:animate-pulse'
              copyable={false}
            />
          )}
          {status.latency !== null && !status.testing && (
            <StatusBadge
              variant='success'
              label={`${formatNumber(status.latency, locale)}${t('ms')}`}
              className={cn(
                'font-mono font-medium',
                getLatencyColorClass(status.latency)
              )}
              copyable={false}
            />
          )}
          {status.error && (
            <StatusBadge label={t('N/A')} variant='neutral' copyable={false} />
          )}
        </div>

        <div className='bg-muted/60 text-muted-foreground [&_button:hover]:bg-card [&_a:hover]:bg-card flex items-center gap-0.5 rounded-xl p-0.5'>
          <Button
            variant='ghost'
            size='icon-lg'
            onClick={() => props.onTest(item.url)}
            disabled={status.testing}
            aria-label={t('Test Latency')}
            title={t('Test Latency')}
          >
            <Zap
              className={cn(
                'size-4',
                status.testing && 'motion-safe:animate-pulse'
              )}
            />
          </Button>

          <Button
            variant='ghost'
            size='icon-lg'
            onClick={() => openExternalSpeedTest(item.url)}
            aria-label={t('External Speed Test')}
            title={t('External Speed Test')}
          >
            <Gauge className='size-4' />
          </Button>

          <CopyButton
            value={item.url}
            variant='ghost'
            size='icon'
            className='size-9'
            iconClassName='size-4'
            tooltip={t('Copy URL')}
            aria-label={t('Copy URL')}
          />

          <Button
            variant='ghost'
            size='icon-lg'
            aria-label={t('Open in New Tab')}
            title={t('Open in New Tab')}
            render={<a href={item.url} target='_blank' rel='noreferrer' />}
          >
            <ExternalLink className='size-4' />
          </Button>
        </div>
      </div>
    </div>
  )
}

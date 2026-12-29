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
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button, buttonVariants } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { Campaign } from '../lib/promotion'

function campaignKey(c: Campaign) {
  return JSON.stringify([c.start, c.title, c.target])
}
export function CampaignCards(props: {
  items: Campaign[]
  onClose: () => void
}) {
  return (
    <>
      {props.items.map((c) => (
        <article
          key={campaignKey(c)}
          className='bg-card min-w-0 shrink-0 overflow-hidden rounded-xl border'
        >
          {c.cover && (
            <img
              src={c.cover}
              alt=''
              referrerPolicy='no-referrer'
              loading='lazy'
              className='bg-muted max-h-52 w-full object-contain'
            />
          )}
          <div className='space-y-2 p-4 wrap-anywhere'>
            <h3 className='text-base font-semibold tracking-tight'>
              {c.title}
            </h3>
            <p className='text-muted-foreground text-sm leading-6 whitespace-pre-wrap'>
              {c.body}
            </p>
            <a
              className={cn(
                buttonVariants(),
                'gateway-action mt-2 h-auto min-h-10 max-w-full gap-2 px-4 py-2 text-center whitespace-normal'
              )}
              onClick={props.onClose}
              href={c.target}
            >
              <span className='min-w-0 wrap-anywhere'>{c.action}</span>{' '}
              <ArrowRight aria-hidden />
            </a>
          </div>
        </article>
      ))}
    </>
  )
}
export function CampaignDialog(props: {
  items: Campaign[]
  onClose: () => void
}) {
  const { t } = useTranslation()
  return (
    <Dialog
      open
      title={t('Announcements')}
      contentClassName='gateway-public rounded-2xl sm:max-w-lg'
      titleClassName='text-xl font-semibold tracking-tight'
      bodyClassName='space-y-3'
      footerClassName='bg-card sm:py-3'
      onOpenChange={(value) => {
        if (!value) props.onClose()
      }}
      footer={
        <Button variant='outline' className='h-10 px-4' onClick={props.onClose}>
          {t('Got it')}
        </Button>
      }
    >
      <CampaignCards {...props} />
    </Dialog>
  )
}

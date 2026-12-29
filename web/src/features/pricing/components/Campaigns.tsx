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

import broadcastArtwork from '@/assets/scenes/megaphone.webp'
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
          className='group/campaign bg-card border-border/80 min-w-0 shrink-0 overflow-hidden rounded-2xl border'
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
          <div className='space-y-2 p-4 wrap-anywhere sm:p-5'>
            <h3 className='text-base font-semibold tracking-tight'>
              {c.title}
            </h3>
            <p className='text-muted-foreground text-sm leading-6 whitespace-pre-wrap'>
              {c.body}
            </p>
            <a
              className={cn(
                buttonVariants({ variant: 'brand' }),
                'mt-2 h-auto min-h-10 max-w-full gap-2 px-4 py-2 text-center whitespace-normal'
              )}
              onClick={props.onClose}
              href={c.target}
            >
              <span className='min-w-0 wrap-anywhere'>{c.action}</span>{' '}
              <ArrowRight
                aria-hidden
                className='motion-safe:transition-transform motion-safe:group-hover/campaign:translate-x-0.5'
              />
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
      title={
        <span className='flex items-center gap-3 pe-8'>
          <img
            src={broadcastArtwork}
            alt=''
            width={44}
            height={44}
            className='size-11'
          />
          {t('Announcements')}
        </span>
      }
      contentClassName='gateway-public rounded-3xl sm:max-w-lg'
      titleClassName='text-xl font-semibold tracking-tight'
      bodyClassName='space-y-3'
      footerClassName='bg-card sm:py-3'
      onOpenChange={(value) => {
        if (!value) props.onClose()
      }}
      footer={
        <Button
          variant='brand'
          size='lg'
          className='px-6'
          onClick={props.onClose}
        >
          {t('Got it')}
        </Button>
      }
    >
      <CampaignCards {...props} />
    </Dialog>
  )
}

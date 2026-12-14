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
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'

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
          className='from-primary/15 to-card mb-3 overflow-hidden rounded-xl border bg-linear-to-br'
        >
          {c.cover && (
            <img
              src={c.cover}
              alt=''
              referrerPolicy='no-referrer'
              className='max-h-48 w-full object-cover'
            />
          )}
          <div className='space-y-2 p-4 wrap-anywhere'>
            <h3 className='text-lg font-bold'>{c.title}</h3>
            <p className='text-sm whitespace-pre-wrap'>{c.body}</p>
            <Button
              className='h-auto whitespace-normal'
              onClick={props.onClose}
              render={<a href={c.target} />}
            >
              {c.action}
            </Button>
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
      onOpenChange={(value) => {
        if (!value) props.onClose()
      }}
      footer={
        <Button variant='outline' onClick={props.onClose}>
          {t('Got it')}
        </Button>
      }
    >
      <CampaignCards {...props} />
    </Dialog>
  )
}

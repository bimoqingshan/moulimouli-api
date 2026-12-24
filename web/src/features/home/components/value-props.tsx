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
import { Link } from '@tanstack/react-router'
import { ArrowRight, Check, FileText, GitCompare, Receipt } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

export function ValueProps() {
  const { t } = useTranslation()

  return (
    <section className='px-4 py-16 sm:px-6 md:py-24 lg:px-8'>
      <div className='mx-auto max-w-[1320px]'>
        <div className='mb-10 space-y-2.5'>
          <h2 className='display-heading text-3xl font-semibold tracking-tight sm:text-4xl'>
            {t('Focus on your product.')}
          </h2>
          <p className='text-muted-foreground max-w-2xl text-sm leading-relaxed sm:text-base'>
            {t(
              'Route comparison, usage billing, and protocol setup stay organized in one place.'
            )}
          </p>
        </div>

        <div className='grid grid-cols-1 gap-4 md:grid-cols-3'>
          {/* Card 1 */}
          <div className='border-border/80 bg-card flex flex-col rounded-[22px] border p-6'>
            <div className='border-border/70 bg-[var(--brand-accent)]/12 text-[var(--brand-accent-ink)] mb-5 flex size-10 items-center justify-center rounded-xl border'>
              <GitCompare className='size-4' aria-hidden='true' />
            </div>
            <h3 className='text-foreground text-base font-semibold'>
              {t('Transparent route pricing')}
            </h3>
            <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
              {t(
                'Compare group multipliers, availability, and unified pricing side by side before calling any model.'
              )}
            </p>
            <div className='bg-muted/50 border-border/50 mt-5 space-y-2 rounded-xl border p-3.5 font-mono text-xs'>
              <div className='flex items-center justify-between gap-2'>
                <span className='text-muted-foreground'>default</span>
                <span className='bg-[var(--brand-accent)]/25 h-1.5 flex-1 rounded-full' />
                <span className='text-foreground tabular-nums'>1.0×</span>
              </div>
              <div className='flex items-center justify-between gap-2'>
                <span className='text-muted-foreground'>vip</span>
                <span className='bg-emerald-400/35 h-1.5 w-16 rounded-full' />
                <span className='text-foreground tabular-nums'>0.8×</span>
              </div>
            </div>
            <Button
              variant='outline'
              size='sm'
              className='mt-5 w-fit rounded-full px-4'
              render={<Link to='/pricing' />}
            >
              {t('View Pricing')}
              <ArrowRight className='ml-1 size-3.5' aria-hidden='true' />
            </Button>
          </div>

          {/* Card 2 */}
          <div className='border-border/80 bg-card flex flex-col rounded-[22px] border p-6'>
            <div className='border-border/70 bg-[var(--brand-accent)]/12 text-[var(--brand-accent-ink)] mb-5 flex size-10 items-center justify-center rounded-xl border'>
              <Receipt className='size-4' aria-hidden='true' />
            </div>
            <h3 className='text-foreground text-base font-semibold'>
              {t('Traceable usage logs')}
            </h3>
            <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
              {t(
                'Pay for actual tokens and media usage with detailed request logs and quota records.'
              )}
            </p>
            <div className='bg-muted/50 border-border/50 mt-5 flex items-baseline gap-2 rounded-xl border p-3.5'>
              <span className='text-foreground font-mono text-2xl font-semibold tracking-tight tabular-nums'>
                0.0001
              </span>
              <span className='text-muted-foreground text-xs'>
                {t('Billing precision')}
              </span>
            </div>
            <Button
              variant='outline'
              size='sm'
              className='mt-5 w-fit rounded-full px-4'
              render={<Link to='/usage-logs' />}
            >
              {t('Usage Logs')}
              <ArrowRight className='ml-1 size-3.5' aria-hidden='true' />
            </Button>
          </div>

          {/* Card 3 */}
          <div className='border-border/80 bg-card flex flex-col rounded-[22px] border p-6'>
            <div className='border-border/70 bg-[var(--brand-accent)]/12 text-[var(--brand-accent-ink)] mb-5 flex size-10 items-center justify-center rounded-xl border'>
              <FileText className='size-4' aria-hidden='true' />
            </div>
            <h3 className='text-foreground text-base font-semibold'>
              {t('First call in 5 minutes')}
            </h3>
            <p className='text-muted-foreground mt-2 text-sm leading-relaxed'>
              {t(
                'Copy-ready cURL examples and unified OpenAI-compatible docs for text, image, video, audio, and music.'
              )}
            </p>
            <ul className='bg-muted/50 border-border/50 mt-5 space-y-1.5 rounded-xl border p-3.5 text-xs'>
              <li className='text-foreground flex items-center gap-2'>
                <Check
                  className='size-3.5 text-emerald-400'
                  aria-hidden='true'
                />
                <span>{t('Create API Key')}</span>
              </li>
              <li className='text-muted-foreground flex items-center gap-2'>
                <Check
                  className='size-3.5 text-emerald-400'
                  aria-hidden='true'
                />
                <span>{t('Copy Base URL & Model')}</span>
              </li>
            </ul>
            <Button
              variant='outline'
              size='sm'
              className='mt-5 w-fit rounded-full px-4'
              render={<Link to='/docs' />}
            >
              {t('API Reference')}
              <ArrowRight className='ml-1 size-3.5' aria-hidden='true' />
            </Button>
          </div>
        </div>
      </div>
    </section>
  )
}

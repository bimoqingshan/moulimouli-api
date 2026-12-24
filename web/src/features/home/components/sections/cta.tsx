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
import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AnimateInView } from '@/components/animate-in-view'
import { MouliLogoMark } from '@/components/brand'
import { Button } from '@/components/ui/button'
import { useAuthModalStore } from '@/stores/auth-modal-store'

interface CTAProps {
  className?: string
  isAuthenticated?: boolean
}

export function CTA(props: CTAProps) {
  const { t } = useTranslation()

  if (props.isAuthenticated) {
    return null
  }

  return (
    <section className='relative z-10 px-4 py-20 sm:px-6 md:py-28 lg:px-8'>
      <AnimateInView
        className='relative mx-auto max-w-[1320px] overflow-hidden rounded-[28px] border border-[#e8a87c]/25 bg-[radial-gradient(ellipse_75%_85%_at_82%_18%,rgba(232,168,124,0.34),transparent_62%),linear-gradient(135deg,#1a120d_0%,#3a2114_55%,#140e0a_100%)] p-10 text-left text-white shadow-2xl sm:p-16'
        animation='scale-in'
      >
        <div
          aria-hidden='true'
          className='pointer-events-none absolute right-8 -bottom-10 hidden opacity-15 md:block'
        >
          <MouliLogoMark className='size-64 text-white' animated={false} />
        </div>
        <div className='relative max-w-2xl'>
          <h2 className='display-heading text-3xl leading-tight font-semibold tracking-tight text-white md:text-5xl'>
            {t('Ready to simplify')}
            <br />
            {t('your AI integration?')}
          </h2>
          <p className='mt-5 font-mono text-base text-white/80 sm:text-lg'>
            model = &ldquo;
            <span
              aria-hidden='true'
              className='terminal-demo-blink ml-0.5 inline-block h-4 w-2.5 align-middle bg-[#e8a87c]'
            />
            &rdquo;
          </p>
          <div className='mt-9 flex flex-wrap items-center gap-3'>
            <Button
              type='button'
              size='lg'
              className='group h-11 rounded-full bg-white px-6 text-[#09090b] hover:bg-white/90'
              onClick={() => useAuthModalStore.getState().openAuthModal('sign-up')}
            >
              {t('Get Started')}
              <ArrowRight className='ml-1 size-4 transition-transform duration-200 group-hover:translate-x-0.5' />
            </Button>
            <Button
              size='lg'
              variant='outline'
              className='h-11 rounded-full border-white/25 bg-white/12 px-6 text-white hover:bg-white/20 hover:text-white'
              render={<Link to='/pricing' />}
            >
              {t('View Pricing')}
            </Button>
          </div>
        </div>
      </AnimateInView>
    </section>
  )
}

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

import { MouliLogoMark } from '@/components/brand'
import { Button, buttonVariants } from '@/components/ui/button'
import { useStatus } from '@/hooks/use-status'
import {
  getModuleAccessFromStatus,
  isApiKeyLinkEnabled,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'
import { useAuthModalStore } from '@/stores/auth-modal-store'

interface CTAProps {
  className?: string
  isAuthenticated?: boolean
}

export function CTA(props: CTAProps) {
  const { t } = useTranslation()

  const { status } = useStatus()
  const allowSignUp =
    !status?.self_use_mode_enabled && status?.register_enabled !== false
  const keys = isApiKeyLinkEnabled(status)
  if (props.isAuthenticated) return null
  return (
    <section className='mx-auto max-w-[1280px] px-5 pb-16 sm:px-8 lg:pb-20'>
      <div className='relative isolate flex flex-col items-start justify-between gap-7 overflow-hidden rounded-2xl border bg-[#1a1b1e] p-7 text-white sm:p-11 lg:flex-row lg:items-center lg:p-14'>
        <div
          aria-hidden='true'
          className='pointer-events-none absolute -inset-y-8 right-[16%] -z-10 opacity-[.055]'
        >
          <MouliLogoMark
            className='size-72 -rotate-12 text-white'
            animated={false}
          />
        </div>
        <h2 className='display-heading max-w-lg text-3xl leading-tight text-balance sm:text-[2.65rem]'>
          {t('Make your first API call.')}
        </h2>
        <div className='flex flex-wrap gap-3'>
          <Button
            size='lg'
            className='gateway-action h-12 rounded-xl px-6 font-semibold'
            onClick={() =>
              useAuthModalStore
                .getState()
                .openAuthModal(
                  allowSignUp ? 'sign-up' : 'sign-in',
                  keys ? '/keys' : undefined
                )
            }
          >
            {allowSignUp ? t('Get Started') : t('Sign in')}
            <ArrowRight aria-hidden='true' />
          </Button>
          {getModuleAccessFromStatus(status, 'pricing').enabled && (
            <Link
              to='/pricing'
              className={cn(
                buttonVariants({ size: 'lg', variant: 'outline' }),
                'h-12 rounded-xl border-white/25 bg-white/5 px-6 text-white hover:bg-white/15 hover:text-white dark:bg-white/5 dark:hover:bg-white/15'
              )}
            >
              {t('View Pricing')}
            </Link>
          )}
        </div>
      </div>
    </section>
  )
}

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
import { X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { MouliBrandLogo } from '@/components/brand'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'

type AuthLayoutProps = {
  children: React.ReactNode
}

export function AuthLayout({ children }: AuthLayoutProps) {
  const { t } = useTranslation()
  const { systemName, logo, loading } = useSystemConfig()

  return (
    <div className='orbis-dot-grid relative grid min-h-svh max-w-none'>
      <div
        aria-hidden='true'
        className='pointer-events-none fixed inset-0 bg-black/[0.04] backdrop-blur-sm dark:bg-black/55'
      />
      <Link
        to='/'
        className='absolute top-5 left-5 z-10 flex items-center gap-2.5 transition-opacity hover:opacity-80 sm:top-8 sm:left-8'
      >
        <div className='relative flex size-8 items-center justify-center'>
          {loading ? (
            <Skeleton className='absolute inset-0 rounded-lg' />
          ) : (
            <MouliBrandLogo
              src={logo}
              alt={systemName || t('Logo')}
              className='size-full rounded-lg object-contain'
            />
          )}
        </div>
        {loading ? (
          <Skeleton className='h-5 w-24' />
        ) : (
          <span className='text-foreground text-lg font-semibold tracking-tight'>
            {systemName}
          </span>
        )}
      </Link>
      <div className='relative z-10 container flex items-center justify-center px-4 py-20'>
        <div className='border-border/80 bg-card/95 relative mx-auto flex w-full max-w-[440px] flex-col justify-center overflow-hidden rounded-[22px] border px-6 py-7 shadow-[0_24px_80px_-16px_rgba(0,0,0,0.4)] ring-1 ring-black/5 backdrop-blur-2xl sm:p-8 dark:bg-[#111114]/95 dark:shadow-[0_28px_90px_-12px_rgba(0,0,0,0.85)] dark:ring-white/10'>
          <div
            aria-hidden='true'
            className='pointer-events-none absolute inset-x-0 top-0 h-24 bg-[radial-gradient(ellipse_70%_100%_at_50%_0%,var(--brand-accent-wash),transparent_72%)]'
          />
          <Button
            variant='ghost'
            size='icon-sm'
            aria-label={t('Close')}
            className='text-muted-foreground hover:text-foreground absolute top-3.5 right-3.5 z-10 rounded-full'
            render={<Link to='/' />}
          >
            <X className='size-4' />
          </Button>
          <div className='relative w-full'>{children}</div>
        </div>
      </div>
    </div>
  )
}

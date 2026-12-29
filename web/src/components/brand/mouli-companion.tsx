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
import {
  ArrowUpRight,
  BookOpen,
  Cpu,
  House,
  KeyRound,
  MessageSquareText,
  Tags,
  Wallet,
  X,
} from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTitle,
  PopoverTrigger,
} from '@/components/ui/popover'
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
import { useStatus } from '@/hooks/use-status'
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { MouliOrb, type MouliOrbState } from './mouli-orb'

export function MouliCompanion({
  inline = false,
  children,
}: {
  inline?: boolean
  children?: ReactNode
}) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const isAuthenticated = useAuthStore((s) => !!s.auth.user)
  const [open, setOpen] = useState(false)
  const [hovered, setHovered] = useState(false)
  const [celebrating, setCelebrating] = useState(false)
  const canPlayground = isSidebarModuleEnabled('chat', 'playground', status)
  const pricing = getModuleAccessFromStatus(status, 'pricing')
  const canKeys = isSidebarModuleEnabled('console', 'token', status)
  const canWallet = isSidebarModuleEnabled('personal', 'topup', status)

  const links = [
    {
      to: '/',
      label: t('Go to home'),
      icon: House,
      show: inline,
    },
    {
      to: '/playground',
      label: t('Playground'),
      icon: MessageSquareText,
      show: canPlayground,
      requiresAuth: true,
    },
    {
      to: '/pricing',
      label: t('Model Square'),
      icon: Tags,
      show: pricing.enabled,
      requiresAuth: pricing.requireAuth,
    },
    {
      to: '/docs',
      label: t('Docs'),
      icon: BookOpen,
      show: true,
    },
    {
      to: '/products',
      label: t('Products'),
      icon: Cpu,
      show: true,
    },
    {
      to: '/keys',
      label: t('API Keys'),
      icon: KeyRound,
      show: isAuthenticated && canKeys,
    },
    {
      to: '/wallet',
      label: t('Wallet'),
      icon: Wallet,
      show: isAuthenticated && canWallet,
    },
  ].filter((item) => item.show)

  useEffect(() => {
    if (!celebrating) return
    const timer = window.setTimeout(() => setCelebrating(false), 1200)
    return () => window.clearTimeout(timer)
  }, [celebrating])

  let orbState: MouliOrbState = 'idle'
  if (celebrating) orbState = 'done'
  else if (hovered || open) orbState = 'work'

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        setCelebrating(next)
      }}
    >
      <PopoverTrigger
        aria-label={t('Quick Toolbox')}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
        onFocus={() => setHovered(true)}
        onBlur={() => setHovered(false)}
        className={cn(
          'mouli-companion focus-visible:ring-ring inline-flex shrink-0 items-center justify-center rounded-full focus-visible:ring-2 focus-visible:outline-none aria-expanded:ring-2 aria-expanded:ring-[var(--brand-accent)]/50 motion-safe:transition-[box-shadow,translate] motion-safe:duration-200 motion-safe:hover:-translate-y-0.5 print:hidden',
          inline
            ? 'size-9'
            : 'border-border/80 bg-card/90 fixed right-5 bottom-5 z-40 size-13 border shadow-lg backdrop-blur-xl hover:shadow-xl'
        )}
      >
        {children ?? <MouliOrb size={inline ? 36 : 44} state={orbState} />}
      </PopoverTrigger>
      <PopoverContent
        side={inline ? 'bottom' : 'top'}
        align={inline ? 'start' : 'end'}
        sideOffset={12}
        collisionPadding={12}
        className='max-h-[var(--available-height)] w-64 max-w-[calc(100vw-1.5rem)] gap-1 overflow-y-auto overscroll-contain rounded-3xl p-2 shadow-xl motion-reduce:animate-none'
      >
        <div className='border-border/70 flex items-center justify-between gap-2 border-b px-2 pb-2'>
          <PopoverTitle className='flex items-center gap-2 text-sm font-semibold'>
            <MouliOrb size={26} state={orbState} />
            {t('Quick Toolbox')}
          </PopoverTitle>
          <Button
            type='button'
            variant='ghost'
            size='icon'
            className='rounded-full'
            aria-label={t('Close')}
            onClick={() => setOpen(false)}
          >
            <X aria-hidden />
          </Button>
        </div>
        <nav className='flex flex-col gap-0.5' aria-label={t('Quick Toolbox')}>
          {links.map((item) => (
            <Link
              key={item.to}
              to={item.to as '/'}
              preload={item.requiresAuth ? false : undefined}
              onClick={(event) => {
                if (item.requiresAuth) promptForSignIn(event)
                setOpen(false)
              }}
              className='group/tool text-muted-foreground hover:bg-secondary hover:text-foreground flex min-h-11 items-center gap-3 rounded-2xl px-3 text-sm font-medium aria-[current=page]:bg-[var(--brand-accent-wash)] aria-[current=page]:text-[var(--brand-accent-ink)] motion-safe:transition-colors'
            >
              <item.icon className='size-4 shrink-0' aria-hidden />
              <span className='min-w-0 flex-1 wrap-anywhere'>{item.label}</span>
              <ArrowUpRight
                className='size-4 opacity-0 group-hover/tool:opacity-100 group-focus-visible/tool:opacity-100 motion-safe:transition-opacity'
                aria-hidden
              />
            </Link>
          ))}
        </nav>
      </PopoverContent>
    </Popover>
  )
}

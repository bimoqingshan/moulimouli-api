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
  BookOpen,
  Cpu,
  KeyRound,
  MessageSquareText,
  Tags,
  Wallet,
  X,
} from 'lucide-react'
import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useStatus } from '@/hooks/use-status'
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { MouliOrb, type MouliOrbState } from './mouli-orb'

export function MouliCompanion() {
  const { t } = useTranslation()
  const { status } = useStatus()
  const isAuthenticated = useAuthStore((s) => !!s.auth.user)
  const [open, setOpen] = useState(false)
  const [hovered, setHovered] = useState(false)
  const [celebrating, setCelebrating] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)
  const celebrateTimerRef = useRef<number | null>(null)
  const panelId = useId()

  const canPlayground = isSidebarModuleEnabled('chat', 'playground', status)
  const canPricing = getModuleAccessFromStatus(status, 'pricing').enabled
  const canKeys = isSidebarModuleEnabled('console', 'token', status)
  const canWallet = isSidebarModuleEnabled('personal', 'topup', status)

  const links = [
    {
      to: '/playground',
      label: t('Playground'),
      icon: MessageSquareText,
      show: canPlayground,
    },
    {
      to: '/pricing',
      label: t('Model Square'),
      icon: Tags,
      show: canPricing,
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
    return () => {
      if (celebrateTimerRef.current !== null) {
        window.clearTimeout(celebrateTimerRef.current)
      }
    }
  }, [])

  useEffect(() => {
    if (!open) return

    const handlePointerDown = (event: MouseEvent) => {
      if (
        containerRef.current &&
        !containerRef.current.contains(event.target as Node)
      ) {
        setOpen(false)
      }
    }

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false)
      }
    }

    document.addEventListener('mousedown', handlePointerDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handlePointerDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [open])

  const handleToggle = () => {
    setOpen((prev) => {
      const next = !prev
      if (next) {
        setCelebrating(true)
        if (celebrateTimerRef.current !== null) {
          window.clearTimeout(celebrateTimerRef.current)
        }
        celebrateTimerRef.current = window.setTimeout(() => {
          setCelebrating(false)
        }, 1200)
      }
      return next
    })
  }

  let orbState: MouliOrbState = 'idle'
  if (celebrating) orbState = 'done'
  else if (hovered || open) orbState = 'work'

  return (
    <div
      ref={containerRef}
      className='fixed right-5 bottom-5 z-40 flex flex-col items-end gap-3 print:hidden'
    >
      {open && (
        <div
          id={panelId}
          role='dialog'
          aria-label={t('Quick Toolbox')}
          className='border-border/80 bg-popover/95 w-60 rounded-2xl border p-2 shadow-2xl backdrop-blur-xl'
        >
          <div className='border-border/60 mb-1 flex items-center justify-between border-b px-2.5 pt-1 pb-2'>
            <div className='flex items-center gap-2'>
              <MouliOrb size={22} state={orbState} />
              <span className='text-foreground text-xs font-semibold tracking-tight'>
                {t('Quick Toolbox')}
              </span>
            </div>
            <button
              type='button'
              aria-label={t('Close')}
              onClick={() => setOpen(false)}
              className='text-muted-foreground hover:bg-muted hover:text-foreground inline-flex size-6 items-center justify-center rounded-full transition-colors'
            >
              <X className='size-3.5' aria-hidden='true' />
            </button>
          </div>
          <nav className='flex flex-col gap-0.5' aria-label={t('Quick Toolbox')}>
            {links.map((item) => (
              <Link
                key={item.to}
                to={item.to as '/'}
                onClick={() => setOpen(false)}
                className='text-muted-foreground hover:bg-secondary hover:text-foreground flex items-center gap-2.5 rounded-xl px-2.5 py-2 text-sm transition-colors'
              >
                <item.icon className='size-4 shrink-0' aria-hidden='true' />
                <span className='truncate'>{item.label}</span>
              </Link>
            ))}
          </nav>
        </div>
      )}

      <button
        type='button'
        aria-label={t('Quick Toolbox')}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={handleToggle}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
        onFocus={() => setHovered(true)}
        onBlur={() => setHovered(false)}
        className={cn(
          'border-border/80 bg-card/85 focus-visible:ring-ring inline-flex size-13 items-center justify-center rounded-full border shadow-lg backdrop-blur-xl transition-all duration-200 hover:-translate-y-0.5 hover:shadow-xl focus-visible:ring-2 focus-visible:outline-none',
          open && 'ring-2 ring-[var(--brand-accent)]/50'
        )}
      >
        <MouliOrb size={44} state={orbState} />
      </button>
    </div>
  )
}

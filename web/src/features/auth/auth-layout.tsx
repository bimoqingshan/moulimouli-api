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
import { useNavigate } from '@tanstack/react-router'
import { type ReactNode, useRef } from 'react'

import loginArtwork from '@/assets/scenes/login.webp'
import { MouliBrandLogo } from '@/components/brand'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { useSystemConfig } from '@/hooks/use-system-config'

type AuthLayoutProps = {
  title: string
  children: ReactNode
  open?: boolean
  onDismiss?: () => void
}

export function AuthLayout({
  title,
  children,
  open = true,
  onDismiss,
}: AuthLayoutProps) {
  const navigate = useNavigate()
  const heading = useRef<HTMLHeadingElement>(null)
  const { systemName, logo, logoLoaded, loading } = useSystemConfig()

  return (
    <>
      {!onDismiss && (
        <div
          aria-hidden='true'
          className='gateway-public orbis-dot-grid bg-background min-h-svh'
        />
      )}
      <Dialog
        open={open}
        onOpenChange={(nextOpen) => {
          if (nextOpen) return
          if (onDismiss) onDismiss()
          else void navigate({ to: '/', replace: true })
        }}
      >
        <DialogContent
          initialFocus={heading}
          overlayClassName={
            onDismiss
              ? 'bg-black/35 dark:bg-black/60 supports-backdrop-filter:backdrop-blur-sm'
              : 'bg-black/[0.035] dark:bg-black/15 supports-backdrop-filter:backdrop-blur-none'
          }
          className='gateway-public bg-card text-foreground [&>[data-slot=dialog-close]]:bg-card/95 grid-rows-[minmax(0,1fr)] gap-0 overflow-hidden rounded-[1.65rem] p-0 shadow-[0_28px_90px_-30px_rgb(0_0_0/0.3)] data-nested-dialog-open:blur-xs data-nested-dialog-open:brightness-60 sm:max-w-[27rem] md:max-w-[min(51rem,calc(100%-3rem))] md:grid-cols-[42%_minmax(0,1fr)] md:rounded-[2rem] dark:shadow-[0_28px_90px_-24px_rgb(0_0_0/0.7)] [&>[data-slot=dialog-close]]:rounded-full'
        >
          <div
            aria-hidden='true'
            className='relative m-2.5 mr-0 hidden overflow-hidden rounded-[1.45rem] bg-[#ffa45e] md:block'
          >
            <img
              src={loginArtwork}
              alt=''
              width={1024}
              height={1536}
              className='motion-safe:animate-in motion-safe:fade-in motion-safe:zoom-in-105 absolute inset-0 size-full object-cover motion-safe:duration-500'
            />
            <div className='absolute inset-x-6 top-6 flex items-center gap-2 text-lg font-bold tracking-tight text-[#321a0c]'>
              <MouliBrandLogo
                src={logo}
                alt=''
                loading={loading}
                logoLoaded={logoLoaded}
                className='size-8 rounded-lg object-contain text-[#321a0c]'
              />
              <span className='truncate'>{systemName}</span>
            </div>
          </div>
          <div className='flex min-h-0 min-w-0 flex-col overflow-y-auto overscroll-contain px-5 py-8 sm:px-9 md:max-h-[min(41rem,var(--dialog-available-height))] md:min-h-[min(30rem,var(--dialog-available-height))] md:px-11 md:py-9 [@media(max-height:30rem)]:py-4'>
            <div className='my-auto min-w-0 shrink-0 space-y-6 wrap-anywhere [@media(max-height:30rem)]:space-y-3'>
              <DialogHeader className='flex-row items-center gap-3 pr-7 text-left'>
                <img
                  src={loginArtwork}
                  alt=''
                  width={56}
                  height={56}
                  className='size-14 shrink-0 rounded-2xl object-cover md:hidden'
                />
                <div className='min-w-0'>
                  <DialogDescription className='truncate text-xs font-medium md:sr-only'>
                    {systemName}
                  </DialogDescription>
                  <DialogTitle
                    ref={heading}
                    tabIndex={-1}
                    className='display-heading text-2xl text-balance wrap-anywhere outline-none md:text-[2rem] md:leading-tight [@media(max-height:30rem)]:text-2xl'
                  >
                    {title}
                  </DialogTitle>
                </div>
              </DialogHeader>
              {children}
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

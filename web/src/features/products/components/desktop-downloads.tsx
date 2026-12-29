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
import {
  AndroidIcon,
  AppleIcon,
  ComputerTerminal01Icon,
  WindowsNewIcon,
} from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Download, ExternalLink } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'

import type { PublicDesktopProductConfig } from '../api'

interface DownloadOption {
  icon: typeof AppleIcon
  label: string
  arch: string
  url?: string
  hint?: string
}

function PlatformDownloads(props: { platforms: DownloadOption[] }) {
  const { t } = useTranslation()

  return (
    <Card className='flex-1 gap-0 rounded-2xl px-4 py-0 sm:px-6'>
      <ul className='flex flex-1 flex-col divide-y'>
        {props.platforms.map((platform) => (
          <li
            key={platform.label}
            className='flex flex-1 flex-col justify-center gap-2 py-4'
          >
            <div className='flex items-center justify-between gap-3 max-[22rem]:flex-col max-[22rem]:items-start max-[22rem]:gap-2'>
              <div className='flex min-w-0 flex-1 items-center gap-3'>
                <HugeiconsIcon
                  icon={platform.icon}
                  size={24}
                  className='shrink-0'
                  aria-hidden='true'
                />
                <div className='min-w-0 wrap-anywhere'>
                  <h4 className='text-[15px] font-semibold'>
                    {platform.label}
                  </h4>
                  <p className='text-muted-foreground mt-0.5 text-xs'>
                    {platform.arch}
                  </p>
                </div>
              </div>
              {platform.url ? (
                <Button
                  className='h-auto min-h-11 max-w-[48%] rounded-xl px-3 py-2 wrap-anywhere whitespace-normal max-[22rem]:w-full max-[22rem]:max-w-none'
                  aria-label={`${t('Download')} ${platform.label}`}
                  render={
                    <a
                      href={platform.url}
                      target='_blank'
                      rel='noopener noreferrer'
                    />
                  }
                >
                  <Download data-icon='inline-start' aria-hidden='true' />
                  {t('Download')}
                </Button>
              ) : (
                <Badge
                  variant='secondary'
                  className='text-muted-foreground h-auto max-w-[48%] rounded-full px-2.5 py-1 text-center text-xs whitespace-normal max-[22rem]:ml-9 max-[22rem]:max-w-full'
                >
                  {t('Coming Soon')}
                </Badge>
              )}
            </div>
            {platform.hint && (
              <p className='text-muted-foreground text-sm leading-6 text-balance sm:pl-9'>
                {platform.hint}
              </p>
            )}
          </li>
        ))}
      </ul>
    </Card>
  )
}

export function DesktopDownloads(props: {
  desktop?: PublicDesktopProductConfig
}) {
  const { t } = useTranslation()
  const desktop = props.desktop
  const downloads = desktop?.downloads
  const computers = [
    {
      icon: AppleIcon,
      label: t('macOS (Apple Silicon)'),
      arch: 'arm64 / .dmg',
      url: downloads?.macArm64,
    },
    {
      icon: AppleIcon,
      label: t('macOS (Intel)'),
      arch: 'x64 / .dmg',
      url: downloads?.macX64,
    },
    {
      icon: WindowsNewIcon,
      label: t('Windows'),
      arch: 'x64 / .exe',
      url: downloads?.winX64,
    },
    {
      icon: ComputerTerminal01Icon,
      label: t('Linux'),
      arch: 'x64 / AppImage',
      url: downloads?.linuxAppImage,
    },
  ]
  const mobile = [
    {
      icon: AndroidIcon,
      label: t('Android'),
      arch: 'arm64 / .apk',
      hint: t(
        'Sign in with one tap for direct cloud AI chat, multimodal & image generation, or connect to your desktop remotely.'
      ),
      url: downloads?.androidApk,
    },
    {
      icon: AppleIcon,
      label: t('iOS'),
      arch: t('Unsigned / .ipa'),
      hint: t(
        'Direct cloud AI chat & remote desktop control. Not on the App Store yet — sideload with Sideloadly or AltStore.'
      ),
      url: downloads?.iosIpa,
    },
  ]

  return (
    <section
      aria-labelledby='downloads'
      className='mt-12 border-t pt-9 lg:mt-16 lg:pt-12'
    >
      <div className='flex flex-wrap items-center gap-3'>
        <h2 id='downloads' className='display-heading text-2xl sm:text-3xl'>
          {t('Downloads')}
        </h2>
        {desktop?.latestVersion && (
          <Badge
            variant='outline'
            className='text-muted-foreground h-auto max-w-full rounded-full px-2.5 py-1 text-xs wrap-anywhere whitespace-normal'
          >
            v{desktop.latestVersion}
          </Badge>
        )}
        {desktop?.releaseNotesUrl && (
          <Button
            variant='ghost'
            className='ml-auto h-10'
            render={
              <a
                href={desktop.releaseNotesUrl}
                target='_blank'
                rel='noopener noreferrer'
              />
            }
          >
            {t('Release notes')}
            <ExternalLink data-icon='inline-end' aria-hidden='true' />
          </Button>
        )}
      </div>
      <div className='mt-6 grid gap-7 lg:grid-cols-2 lg:gap-6'>
        <div className='flex flex-col gap-3'>
          <h3 className='text-base font-semibold'>{t('Desktop')}</h3>
          <PlatformDownloads platforms={computers} />
        </div>
        <div className='flex flex-col gap-3'>
          <h3 className='text-base font-semibold'>{t('Mobile Apps')}</h3>
          <PlatformDownloads platforms={mobile} />
        </div>
      </div>
    </section>
  )
}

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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import type { AuthModalMode } from '@/stores/auth-modal-store'

interface AuthModeTabsProps {
  mode: AuthModalMode
  onModeChange: (mode: AuthModalMode) => void
  children: ReactNode
}

export function AuthModeTabs({
  mode,
  onModeChange,
  children,
}: AuthModeTabsProps) {
  const { t } = useTranslation()

  return (
    <Tabs
      value={mode}
      className='gap-5 [@media(max-height:30rem)]:gap-3'
      onValueChange={(value) => {
        if (value === 'sign-in' || value === 'sign-up') onModeChange(value)
      }}
    >
      <TabsList
        aria-label={t('Sign in')}
        className='w-full rounded-2xl border-0 group-data-horizontal/tabs:h-11'
      >
        <TabsTrigger value='sign-in' className='rounded-xl px-1'>
          {t('Sign in')}
        </TabsTrigger>
        <TabsTrigger value='sign-up' className='rounded-xl px-1'>
          {t('Sign up')}
        </TabsTrigger>
      </TabsList>
      <TabsContent
        key={mode}
        value={mode}
        className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1 min-w-0 motion-safe:duration-200'
      >
        {children}
      </TabsContent>
    </Tabs>
  )
}

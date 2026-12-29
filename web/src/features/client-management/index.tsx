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
  Monitor,
  Package,
  KeyRound,
  ArrowRightLeft,
  Blocks,
  Megaphone,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Main } from '@/components/layout'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { AbilitiesTab } from './components/abilities-tab'
import { AnnouncementsTab } from './components/announcements-tab'
import { ModelCatalogTab } from './components/model-catalog-tab'
import { OidcConfigTab } from './components/oidc-config-tab'
import { ProductsConfigTab } from './components/products-config-tab'
import { TransferConfigTab } from './components/transfer-config-tab'

export function ClientManagement() {
  const { t } = useTranslation()

  return (
    <Main className='min-w-0'>
      <div className='min-h-0 min-w-0 flex-1 overflow-auto px-4 py-5 sm:px-7 sm:py-6'>
        <div className='@container/client mx-auto w-full max-w-7xl space-y-6'>
          <div>
            <h1 className='console-page-title text-2xl font-semibold tracking-tight sm:text-[1.75rem]'>
              {t('Client Management')}
              <span className='gateway-stop' aria-hidden='true' />
            </h1>
            <p className='text-muted-foreground mt-1 text-sm'>
              {t(
                'Manage desktop model delivery, product pages, hosted abilities, and live announcements.'
              )}
            </p>
          </div>

          <Tabs defaultValue='models' className='min-w-0 gap-5'>
            <TabsList
              aria-label={t('Client Management')}
              className='[&_[role=tab][data-active]]:bg-card [&_[role=tab][data-active]]:text-brand-accent-ink grid w-full grid-cols-2 items-stretch gap-1 rounded-2xl p-1.5 group-data-horizontal/tabs:h-auto @lg/client:grid-cols-3 @5xl/client:grid-cols-6 [&_[role=tab]]:h-auto [&_[role=tab]]:min-h-10 [&_[role=tab]]:min-w-0 [&_[role=tab]]:rounded-xl [&_[role=tab]]:px-3 [&_[role=tab]]:py-1.5 [&_[role=tab]]:wrap-anywhere [&_[role=tab]]:whitespace-normal'
            >
              <TabsTrigger value='models'>
                <Monitor aria-hidden='true' />
                {t('Desktop Models')}
              </TabsTrigger>
              <TabsTrigger value='products'>
                <Package aria-hidden='true' />
                {t('Products & Downloads')}
              </TabsTrigger>
              <TabsTrigger value='oidc'>
                <KeyRound aria-hidden='true' />
                {t('OIDC SSO')}
              </TabsTrigger>
              <TabsTrigger value='transfers'>
                <ArrowRightLeft aria-hidden='true' />
                {t('Quota Transfer')}
              </TabsTrigger>
              <TabsTrigger value='abilities'>
                <Blocks aria-hidden='true' />
                {t('Ability Market')}
              </TabsTrigger>
              <TabsTrigger value='announcements'>
                <Megaphone aria-hidden='true' />
                {t('Announcements')}
              </TabsTrigger>
            </TabsList>

            <TabsContent value='models'>
              <ModelCatalogTab />
            </TabsContent>
            <TabsContent value='products'>
              <ProductsConfigTab />
            </TabsContent>
            <TabsContent value='oidc'>
              <OidcConfigTab />
            </TabsContent>
            <TabsContent value='transfers'>
              <TransferConfigTab />
            </TabsContent>
            <TabsContent value='abilities'>
              <AbilitiesTab />
            </TabsContent>
            <TabsContent value='announcements'>
              <AnnouncementsTab />
            </TabsContent>
          </Tabs>
        </div>
      </div>
    </Main>
  )
}

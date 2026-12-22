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
    <Main className='space-y-6'>
      <div>
        <h1 className='text-2xl font-semibold tracking-tight'>
          {t('Client Management')}
        </h1>
        <p className='text-muted-foreground mt-1 text-sm'>
          {t(
            'Manage desktop model delivery, product pages, hosted abilities, and live announcements.'
          )}
        </p>
      </div>

      <Tabs defaultValue='models' className='space-y-4'>
        <TabsList className='flex flex-wrap'>
          <TabsTrigger value='models'>{t('Desktop Models')}</TabsTrigger>
          <TabsTrigger value='products'>{t('Products & Downloads')}</TabsTrigger>
          <TabsTrigger value='oidc'>{t('OIDC SSO')}</TabsTrigger>
          <TabsTrigger value='transfers'>{t('Quota Transfer')}</TabsTrigger>
          <TabsTrigger value='abilities'>{t('Ability Market')}</TabsTrigger>
          <TabsTrigger value='announcements'>{t('Announcements')}</TabsTrigger>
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
    </Main>
  )
}

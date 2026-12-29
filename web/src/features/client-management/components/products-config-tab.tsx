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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Plus,
  Save,
  Trash2,
  Download,
  Loader2,
  PanelsTopLeft,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  PUBLIC_PRODUCTS_QUERY_KEY,
  type ProductStatus,
  type PublicProductItem,
} from '@/features/products/api'
import { handleServerError } from '@/lib/handle-server-error'

import { fetchAdminProductsConfig, saveAdminProductsConfig } from '../api'
import type { ClientV1ProductsConfig } from '../types'

function createEmptyProduct(order: number): PublicProductItem {
  const id = `product-${order}`
  return {
    id,
    slug: id,
    name: '',
    nameZh: '',
    description: '',
    descriptionZh: '',
    route: '/products',
    icon: 'desktop',
    badge: '',
    status: 'coming-soon',
    enabled: true,
    sortOrder: order,
  }
}

export function ProductsConfigTab() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<ClientV1ProductsConfig | null>(null)

  const productsQuery = useQuery({
    queryKey: ['admin', 'client-config', 'products'],
    queryFn: fetchAdminProductsConfig,
  })

  useEffect(() => {
    if (productsQuery.data && !draft) {
      setDraft(productsQuery.data)
    }
  }, [productsQuery.data, draft])

  const saveMutation = useMutation({
    mutationFn: saveAdminProductsConfig,
    onSuccess: (saved) => {
      setDraft(saved)
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'client-config', 'products'],
      })
      void queryClient.invalidateQueries({
        queryKey: PUBLIC_PRODUCTS_QUERY_KEY,
      })
      toast.success(t('Products configuration saved'))
    },
    onError: (err) => handleServerError(err),
  })

  if (productsQuery.isLoading || !draft) {
    return <LoadingState />
  }

  const updateDesktop = (patch: Partial<ClientV1ProductsConfig['desktop']>) => {
    setDraft({ ...draft, desktop: { ...draft.desktop, ...patch } })
  }

  const updateDownloads = (
    patch: Partial<ClientV1ProductsConfig['desktop']['downloads']>
  ) => {
    setDraft({
      ...draft,
      desktop: {
        ...draft.desktop,
        downloads: { ...draft.desktop.downloads, ...patch },
      },
    })
  }

  const updateProduct = (index: number, patch: Partial<PublicProductItem>) => {
    const next = [...draft.products]
    next[index] = { ...next[index], ...patch }
    setDraft({ ...draft, products: next })
  }

  return (
    <div className='space-y-6'>
      <Card>
        <CardHeader>
          <CardTitle className='flex items-center gap-2 text-base'>
            <Download
              aria-hidden='true'
              className='text-brand-accent-ink size-4.5'
            />
            {t('MouliMouli Agent downloads')}
          </CardTitle>
          <CardDescription>
            {t(
              'Displayed on the public /products/desktop page. Leave a URL blank to mark that platform as Coming Soon.'
            )}
          </CardDescription>
        </CardHeader>
        <CardContent className='grid gap-4 sm:grid-cols-2'>
          <div className='space-y-1.5'>
            <Label htmlFor='prod-version'>{t('Latest version')}</Label>
            <Input
              id='prod-version'
              value={draft.desktop.latestVersion}
              onChange={(e) => updateDesktop({ latestVersion: e.target.value })}
              placeholder='0.6.53'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='prod-notes'>{t('Release notes URL')}</Label>
            <Input
              id='prod-notes'
              value={draft.desktop.releaseNotesUrl}
              onChange={(e) =>
                updateDesktop({ releaseNotesUrl: e.target.value })
              }
              placeholder='https://github.com/.../releases'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='prod-tagline'>{t('Tagline (EN)')}</Label>
            <Input
              id='prod-tagline'
              value={draft.desktop.tagline}
              onChange={(e) => updateDesktop({ tagline: e.target.value })}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='prod-tagline-zh'>{t('Tagline (ZH)')}</Label>
            <Input
              id='prod-tagline-zh'
              value={draft.desktop.taglineZh}
              onChange={(e) => updateDesktop({ taglineZh: e.target.value })}
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='dl-mac-arm'>{t('macOS Apple Silicon URL')}</Label>
            <Input
              id='dl-mac-arm'
              value={draft.desktop.downloads.macArm64}
              onChange={(e) => updateDownloads({ macArm64: e.target.value })}
              placeholder='https://.../MouliMouli-arm64.dmg'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='dl-mac-x64'>{t('macOS Intel URL')}</Label>
            <Input
              id='dl-mac-x64'
              value={draft.desktop.downloads.macX64}
              onChange={(e) => updateDownloads({ macX64: e.target.value })}
              placeholder='https://.../MouliMouli-x64.dmg'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='dl-win'>{t('Windows x64 URL')}</Label>
            <Input
              id='dl-win'
              value={draft.desktop.downloads.winX64}
              onChange={(e) => updateDownloads({ winX64: e.target.value })}
              placeholder='https://.../MouliMouli-Setup.exe'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='dl-linux'>{t('Linux AppImage URL')}</Label>
            <Input
              id='dl-linux'
              value={draft.desktop.downloads.linuxAppImage}
              onChange={(e) =>
                updateDownloads({ linuxAppImage: e.target.value })
              }
              placeholder='https://.../MouliMouli.AppImage'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='dl-android'>{t('Android APK URL')}</Label>
            <Input
              id='dl-android'
              value={draft.desktop.downloads.androidApk ?? ''}
              onChange={(e) => updateDownloads({ androidApk: e.target.value })}
              placeholder='https://.../MouliMouli-android-arm64.apk'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='dl-ios'>{t('iOS IPA URL')}</Label>
            <Input
              id='dl-ios'
              value={draft.desktop.downloads.iosIpa ?? ''}
              onChange={(e) => updateDownloads({ iosIpa: e.target.value })}
              placeholder='https://.../MouliMouli-ios.ipa'
            />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className='flex flex-row flex-wrap items-center justify-between gap-3'>
          <div>
            <CardTitle className='flex items-center gap-2 text-base'>
              <PanelsTopLeft
                aria-hidden='true'
                className='text-brand-accent-ink size-4.5'
              />
              {t('Product navigation menu')}
            </CardTitle>
            <CardDescription>
              {t(
                'Controls items shown in the top Products dropdown and the /products directory page.'
              )}
            </CardDescription>
          </div>
          <Button
            type='button'
            variant='outline'
            className='text-brand-accent-ink hover:text-brand-accent-ink h-10 rounded-xl px-3'
            size='sm'
            onClick={() =>
              setDraft({
                ...draft,
                products: [
                  ...draft.products,
                  createEmptyProduct(
                    Math.max(0, ...draft.products.map((p) => p.sortOrder)) + 10
                  ),
                ],
              })
            }
          >
            <Plus className='size-4' aria-hidden='true' />
            {t('Add product')}
          </Button>
        </CardHeader>
        <CardContent className='space-y-3'>
          {draft.products.map((product, idx) => (
            <div
              key={`product-${product.sortOrder}`}
              className='border-border focus-within:border-brand-accent/40 grid gap-3 rounded-xl border p-4 motion-safe:transition-colors sm:grid-cols-6'
            >
              <div className='space-y-1 sm:col-span-2'>
                <Label>{t('Product ID')}</Label>
                <Input
                  value={product.id}
                  onChange={(e) =>
                    updateProduct(idx, {
                      id: e.target.value,
                      slug: e.target.value,
                    })
                  }
                />
              </div>
              <div className='space-y-1 sm:col-span-2'>
                <Label>{t('Name (EN)')}</Label>
                <Input
                  value={product.name}
                  onChange={(e) => updateProduct(idx, { name: e.target.value })}
                />
              </div>
              <div className='space-y-1 sm:col-span-2'>
                <Label>{t('Name (ZH)')}</Label>
                <Input
                  value={product.nameZh}
                  onChange={(e) =>
                    updateProduct(idx, { nameZh: e.target.value })
                  }
                />
              </div>
              <div className='space-y-1 sm:col-span-3'>
                <Label>{t('Description (EN)')}</Label>
                <Input
                  value={product.description}
                  onChange={(e) =>
                    updateProduct(idx, { description: e.target.value })
                  }
                />
              </div>
              <div className='space-y-1 sm:col-span-3'>
                <Label>{t('Description (ZH)')}</Label>
                <Input
                  value={product.descriptionZh}
                  onChange={(e) =>
                    updateProduct(idx, { descriptionZh: e.target.value })
                  }
                />
              </div>
              <div className='space-y-1 sm:col-span-2'>
                <Label>{t('Route')}</Label>
                <Input
                  value={product.route}
                  onChange={(e) =>
                    updateProduct(idx, { route: e.target.value })
                  }
                  placeholder='/products/desktop'
                />
              </div>
              <div className='space-y-1 sm:col-span-2'>
                <Label>{t('External URL (optional)')}</Label>
                <Input
                  value={product.externalUrl ?? ''}
                  onChange={(e) =>
                    updateProduct(idx, { externalUrl: e.target.value })
                  }
                  placeholder='https://...'
                />
              </div>
              <div className='space-y-1 sm:col-span-2'>
                <Label>{t('Status')}</Label>
                <Select
                  value={product.status}
                  onValueChange={(value) => {
                    if (value) {
                      updateProduct(idx, { status: value as ProductStatus })
                    }
                  }}
                >
                  <SelectTrigger className='w-full'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value='available'>{t('Available')}</SelectItem>
                    <SelectItem value='beta'>{t('Beta')}</SelectItem>
                    <SelectItem value='coming-soon'>
                      {t('Coming Soon')}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className='flex items-center justify-between sm:col-span-6'>
                <label className='flex items-center gap-2 text-xs'>
                  <Switch
                    checked={product.enabled}
                    onCheckedChange={(checked) =>
                      updateProduct(idx, { enabled: checked })
                    }
                  />
                  <span>{t('Enabled')}</span>
                </label>
                <Button
                  type='button'
                  variant='ghost'
                  size='icon'
                  className='text-destructive hover:text-destructive hover:bg-destructive/10 max-sm:size-10'
                  onClick={() =>
                    setDraft({
                      ...draft,
                      products: draft.products.filter((_, i) => i !== idx),
                    })
                  }
                >
                  <Trash2 className='size-4' aria-hidden='true' />
                  <span className='sr-only'>{t('Remove product')}</span>
                </Button>
              </div>
            </div>
          ))}
        </CardContent>
      </Card>

      <div className='flex justify-end'>
        <Button
          type='button'
          variant='brand'
          size='lg'
          aria-busy={saveMutation.isPending}
          disabled={saveMutation.isPending}
          onClick={() => saveMutation.mutate(draft)}
        >
          {saveMutation.isPending ? (
            <Loader2 aria-hidden='true' className='motion-safe:animate-spin' />
          ) : (
            <Save className='size-4' aria-hidden='true' />
          )}
          {saveMutation.isPending ? t('Saving...') : t('Save changes')}
        </Button>
      </div>
    </div>
  )
}

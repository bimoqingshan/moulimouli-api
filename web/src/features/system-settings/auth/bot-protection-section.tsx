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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PasswordInput } from '@/components/password-input'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import type { AuthSettings, UpdateOptionResponse } from '../types'

type BotSettings = {
  provider: AuthSettings['BotProtectionProvider']
  siteKey: string
  captchaId: string
  hasCaptchaKey: boolean
  hasSecretKey: boolean
}
type Values = Pick<BotSettings, 'provider' | 'siteKey' | 'captchaId'> & {
  secretKey: string
  captchaKey: string
}

export function BotProtectionSection({
  defaultValues,
}: {
  defaultValues: BotSettings
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const form = useForm<Values>({
    values: {
      provider: defaultValues.provider,
      siteKey: defaultValues.siteKey,
      captchaId: defaultValues.captchaId,
      secretKey: '',
      captchaKey: '',
    },
  })
  const provider = form.watch('provider')
  const geetest = provider === 'geetest'
  const idField = geetest ? 'captchaId' : 'siteKey'
  const secretField = geetest ? 'captchaKey' : 'secretKey'
  const configured = geetest
    ? defaultValues.hasCaptchaKey
    : defaultValues.hasSecretKey
  const methods = [
    { value: 'none', label: t('Off') },
    { value: 'turnstile', label: t('Cloudflare Turnstile') },
    { value: 'geetest', label: t('GeeTest v4') },
  ]
  const update = useMutation({
    gcTime: 0,
    mutationFn: async (request: {
      provider: Values['provider']
      id?: string
      secret?: string
    }) => {
      const response = await api.put<UpdateOptionResponse>(
        '/api/option/bot_protection',
        request
      )
      return requireServerSuccess(response.data)
    },
    onSuccess: async () => {
      form.resetField('captchaKey')
      form.resetField('secretKey')
      await Promise.all([
        client.invalidateQueries({ queryKey: ['system-options'] }),
        client.invalidateQueries({ queryKey: ['status'] }),
      ])
      toast.success(t('Setting updated successfully'))
    },
    onError: (error) => handleServerError(error, t('Failed to update setting')),
    onSettled: (): void => {
      update.reset()
    },
  })
  const save = form.handleSubmit((data) => {
    if (data.provider === 'none') {
      update.mutate({ provider: 'none' })
      return
    }
    const id = data[idField].trim()
    const secret = data[secretField].trim()
    if (!id) {
      form.setError(idField, { message: t('Required') })
      return
    }
    if (!secret && (!configured || id !== defaultValues[idField])) {
      form.setError(secretField, {
        message: t(
          'Enter the matching secret when setting or changing the ID or site key.'
        ),
      })
      return
    }
    update.mutate({ provider: data.provider, id, secret })
  })
  return (
    <SettingsSection title={t('Bot Protection')}>
      <Form {...form}>
        <SettingsForm onSubmit={save} autoComplete='off'>
          <SettingsPageFormActions onSave={save} isSaving={update.isPending} />
          <FormField
            control={form.control}
            name='provider'
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('Verification method')}</FormLabel>
                <Select
                  items={methods}
                  value={field.value}
                  disabled={update.isPending}
                  onValueChange={(value) => {
                    if (value) {
                      form.clearErrors()
                      field.onChange(value)
                    }
                  }}
                >
                  <FormControl>
                    <SelectTrigger className='w-full'>
                      <SelectValue />
                    </SelectTrigger>
                  </FormControl>
                  <SelectContent alignItemWithTrigger={false}>
                    <SelectGroup>
                      {methods.map((item) => (
                        <SelectItem key={item.value} value={item.value}>
                          {item.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FormDescription>
                  {t(
                    'Switching methods keeps saved keys. No widget loads when protection is off.'
                  )}
                </FormDescription>
              </FormItem>
            )}
          />
          {provider !== 'none' && (
            <div
              key={provider}
              className='grid grid-cols-1 gap-4 sm:grid-cols-2'
            >
              <FormField
                control={form.control}
                name={idField}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>
                      {geetest
                        ? t('Verification ID (captcha_id)')
                        : t('Site Key')}
                    </FormLabel>
                    <FormControl>
                      <Input
                        {...field}
                        disabled={update.isPending}
                        maxLength={256}
                        placeholder={
                          geetest ? 'captcha_id' : t('Your Turnstile site key')
                        }
                      />
                    </FormControl>
                    {geetest && (
                      <FormDescription>
                        {t(
                          'Create a v4 application in the GeeTest console to get this ID.'
                        )}
                      </FormDescription>
                    )}
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name={secretField}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>
                      {geetest
                        ? t('Verification secret (captcha_key)')
                        : t('Secret Key')}
                    </FormLabel>
                    <FormControl>
                      <PasswordInput
                        {...field}
                        disabled={update.isPending}
                        autoComplete='new-password'
                        maxLength={512}
                        placeholder={
                          configured
                            ? t('Leave blank to keep the existing key')
                            : t('Required')
                        }
                      />
                    </FormControl>
                    {configured && (
                      <FormDescription>
                        {t(
                          'Configured. Leave blank to keep the key. Update it when changing the ID or site key.'
                        )}
                      </FormDescription>
                    )}
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
          )}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}

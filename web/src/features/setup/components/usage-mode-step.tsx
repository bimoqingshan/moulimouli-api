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
import { Building2, Home, Presentation } from 'lucide-react'
import type { ComponentType } from 'react'
import type { UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'

import type { SetupFormValues, SetupUsageMode } from '../types'

interface UsageModeStepProps {
  form: UseFormReturn<SetupFormValues>
}

const USAGE_MODE_OPTIONS: Array<{
  value: SetupUsageMode
  titleKey: string
  descriptionKey: string
  icon: ComponentType<{ className?: string }>
}> = [
  {
    value: 'external',
    titleKey: 'External operations',
    descriptionKey:
      'Serve multiple users or teams with billing and quota control.',
    icon: Building2,
  },
  {
    value: 'self',
    titleKey: 'Personal use',
    descriptionKey:
      'Best for single-tenant deployments. Pricing and billing options stay hidden.',
    icon: Home,
  },
  {
    value: 'demo',
    titleKey: 'Demo site',
    descriptionKey:
      'Showcase core capabilities with demo credentials and limited access.',
    icon: Presentation,
  },
]

export function UsageModeStep({ form }: UsageModeStepProps) {
  const { t } = useTranslation()

  return (
    <FormField
      control={form.control}
      name='usageMode'
      render={({ field }) => (
        <FormItem>
          <FormLabel>{t('How will you use the platform?')}</FormLabel>
          <FormControl>
            <RadioGroup
              value={field.value}
              onValueChange={(value) => {
                form.clearErrors('usageMode')
                field.onChange(value as SetupUsageMode)
              }}
              className='mt-2 grid gap-2 sm:gap-3'
            >
              {USAGE_MODE_OPTIONS.map(
                ({ value, titleKey, descriptionKey, icon: Icon }) => {
                  return (
                    <Label
                      key={value}
                      htmlFor={`usage-mode-${value}`}
                      className='group border-border bg-card hover:border-brand-accent/50 has-data-[checked]:border-brand-accent has-data-[checked]:bg-brand-accent-wash/40 has-data-[checked]:ring-brand-accent/15 flex cursor-pointer items-start gap-3 rounded-2xl border p-3 font-normal has-data-[checked]:ring-2 motion-safe:transition-colors sm:p-4'
                    >
                      <Icon
                        aria-hidden='true'
                        className='text-muted-foreground group-hover:text-brand-accent-ink group-focus-within:text-brand-accent-ink group-has-data-[checked]:text-brand-accent-ink mt-0.5 size-5 shrink-0 motion-safe:transition-colors'
                      />
                      <span className='flex-1'>
                        <span className='block text-base leading-snug font-semibold'>
                          {t(titleKey)}
                        </span>
                        <span className='text-muted-foreground mt-1 block text-sm leading-5'>
                          {t(descriptionKey)}
                        </span>
                      </span>
                      <RadioGroupItem
                        id={`usage-mode-${value}`}
                        value={value}
                        className='mt-1'
                      />
                    </Label>
                  )
                }
              )}
            </RadioGroup>
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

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
import { ShieldCheck, Sparkle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { MouliLogoMark } from '@/components/brand/mouli-mascot-logo'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'

import type { SystemStatus } from '../types'

interface LegalConsentProps {
  status: SystemStatus | null
  checked: boolean
  onCheckedChange: (nextValue: boolean) => void
  className?: string
}

function LegalLinks({ status }: Pick<LegalConsentProps, 'status'>) {
  const { t } = useTranslation()
  const hasUserAgreement = status?.user_agreement_enabled
  const hasPrivacyPolicy = status?.privacy_policy_enabled

  return (
    <>
      {hasUserAgreement && (
        <a
          href='/user-agreement'
          target='_blank'
          rel='noopener noreferrer'
          className='text-primary hover:underline'
        >
          {t('User Agreement')}
        </a>
      )}
      {hasUserAgreement && hasPrivacyPolicy && (
        <>
          {' '}
          <span className='whitespace-nowrap'>{t('and')}</span>{' '}
        </>
      )}
      {hasPrivacyPolicy && (
        <a
          href='/privacy-policy'
          target='_blank'
          rel='noopener noreferrer'
          className='text-primary hover:underline'
        >
          {t('Privacy Policy')}
        </a>
      )}
    </>
  )
}

interface LoginConsentDialogProps {
  status: SystemStatus | null
  open: boolean
  onCancel: () => void
  onAgree: () => void
}

export function LoginConsentDialog(props: LoginConsentDialogProps) {
  const { t } = useTranslation()
  return (
    <ConfirmDialog
      open={props.open}
      onOpenChange={(open) => {
        if (!open) props.onCancel()
      }}
      className='gateway-public bg-card text-foreground w-[calc(100%-2rem)] gap-6 rounded-3xl bg-[radial-gradient(ellipse_80%_65%_at_top,var(--brand-accent-wash),transparent)] p-6 shadow-2xl data-[size=default]:max-w-sm'
      headerClassName='gap-2 *:w-full *:text-center'
      title={
        <span className='flex flex-col items-center gap-4 text-xl font-semibold text-balance'>
          <span
            aria-hidden
            className='relative grid size-16 place-items-center'
          >
            <span className='absolute h-14 w-11 -translate-x-1.5 -rotate-12 rounded-[10px] bg-linear-to-b from-orange-300 to-orange-500 shadow-sm ring-1 ring-white/30 ring-inset' />
            <span className='relative flex h-14 w-11 rotate-[8deg] flex-col gap-1.5 rounded-[10px] bg-linear-to-b from-white to-orange-100 p-2 shadow-md ring-1 ring-white/70 ring-inset'>
              <MouliLogoMark
                animated={false}
                className='size-4 text-orange-600'
              />
              <span className='h-0.5 rounded-full bg-orange-950/25' />
              <span className='h-0.5 w-2/3 rounded-full bg-orange-950/25' />
            </span>
            <ShieldCheck
              className='absolute -right-1 -bottom-0.5 size-8 fill-orange-500 text-white drop-shadow-md'
              strokeWidth={1.7}
            />
            <Sparkle className='absolute top-2 -right-3 size-3 fill-orange-300 text-orange-300' />
            <Sparkle className='absolute bottom-3 -left-3 size-2 fill-orange-400 text-orange-400' />
          </span>
          {t('Please review and accept the following terms')}
        </span>
      }
      desc={
        <span className='[&_a]:text-brand-accent-ink [&_a]:decoration-brand-accent-ink/35 text-[0.9375rem] leading-6 text-balance [&_a]:mx-1 [&_a]:font-medium [&_a]:underline [&_a]:underline-offset-4 [&_a:hover]:decoration-current'>
          <LegalLinks status={props.status} />
        </span>
      }
      footerClassName='mx-0 mb-0 grid grid-cols-[2fr_3fr] gap-3 border-0 bg-transparent p-0 *:h-auto *:min-h-11 *:min-w-0 *:rounded-xl *:px-2 *:py-2 *:wrap-anywhere *:whitespace-normal'
      confirmClassName='gateway-action font-semibold text-balance'
      confirmText={t('Agree and continue')}
      handleConfirm={props.onAgree}
    />
  )
}

export function LegalConsent({
  status,
  checked,
  onCheckedChange,
  className,
}: LegalConsentProps) {
  const { t } = useTranslation()

  if (!status?.user_agreement_enabled && !status?.privacy_policy_enabled) {
    return null
  }

  const handleChange = (value: boolean) => {
    onCheckedChange(value === true)
  }

  return (
    <div
      className={cn(
        'border-border/60 bg-muted/40 flex items-start gap-3 rounded-md border p-3',
        className
      )}
    >
      <Checkbox
        id='legal-consent'
        checked={checked}
        onCheckedChange={handleChange}
        className='mt-0.5'
      />
      <Label
        htmlFor='legal-consent'
        className='text-muted-foreground items-start gap-1 text-left text-xs leading-5 font-normal'
      >
        <span>
          {t('I have read and agree to the')} <LegalLinks status={status} />.
        </span>
      </Label>
    </div>
  )
}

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
import { ArrowLeft, ArrowRight, CheckCircle2, Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

interface StepNavigationProps {
  currentStep: number
  totalSteps: number
  onBack: () => void
  onNext: () => void
  onSubmit: () => void
  isSubmitting?: boolean
}

export function StepNavigation({
  currentStep,
  totalSteps,
  onBack,
  onNext,
  onSubmit,
  isSubmitting = false,
}: StepNavigationProps) {
  const { t } = useTranslation()
  const isFirstStep = currentStep === 0
  const isLastStep = currentStep === totalSteps - 1

  return (
    <div className='flex w-full flex-wrap items-center gap-2'>
      {!isFirstStep && (
        <Button
          type='button'
          variant='outline'
          onClick={onBack}
          className='h-11 gap-2 rounded-xl px-4'
        >
          <ArrowLeft aria-hidden='true' />
          {t('Back')}
        </Button>
      )}
      {!isLastStep ? (
        <Button
          type='button'
          onClick={onNext}
          className='gateway-action ms-auto h-11 gap-2 rounded-xl px-5'
        >
          {t('Next')}
          <ArrowRight
            aria-hidden='true'
            className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5'
          />
        </Button>
      ) : (
        <Button
          type='button'
          onClick={onSubmit}
          disabled={isSubmitting}
          className='gateway-action ms-auto h-auto min-h-11 max-w-full gap-2 rounded-xl px-4 py-2 whitespace-normal'
        >
          {isSubmitting ? (
            <>
              <Loader2
                aria-hidden='true'
                className='motion-safe:animate-spin'
              />
              {t('Initializing…')}
            </>
          ) : (
            <>
              <CheckCircle2 aria-hidden='true' />
              {t('Initialize system')}
            </>
          )}
        </Button>
      )}
    </div>
  )
}

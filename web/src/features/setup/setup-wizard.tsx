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
import { useNavigate } from '@tanstack/react-router'
import { Check } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { MouliBrandLogo } from '@/components/brand'
import { ErrorState } from '@/components/error-state'
import { LanguageSwitcher } from '@/components/language-switcher'
import { LoadingState } from '@/components/loading-state'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { Skeleton } from '@/components/ui/skeleton'
import { useSystemConfig } from '@/hooks/use-system-config'
import { handleServerError } from '@/lib/handle-server-error'
import { accountPasswordSchema } from '@/lib/password-policy'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

import { buildSetupPayload, getSetupStatus, submitSetup } from './api'
import { AdminStep } from './components/admin-step'
import { CompleteStep } from './components/complete-step'
import { DatabaseStep } from './components/database-step'
import { StepNavigation } from './components/step-navigation'
import { UsageModeStep } from './components/usage-mode-step'
import type { SetupFormValues, SetupStatus } from './types'

const STEPS = [
  {
    titleKey: 'Database check',
    descriptionKey: 'Verify your database connection',
  },
  {
    titleKey: 'Administrator account',
    descriptionKey: 'Create credentials for the root user',
  },
  {
    titleKey: 'Usage mode',
    descriptionKey: 'Choose how the platform will operate',
  },
  {
    titleKey: 'Review & initialize',
    descriptionKey: 'Confirm settings and finish setup',
  },
]

const DEFAULT_FORM_VALUES: SetupFormValues = {
  username: '',
  password: '',
  confirmPassword: '',
  usageMode: 'external',
}

export function SetupWizard() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { systemName, logo, loading: systemConfigLoading } = useSystemConfig()

  const [currentStep, setCurrentStep] = useState(0)
  const [setupStatus, setSetupStatus] = useState<SetupStatus | undefined>()

  const form = useForm<SetupFormValues>({
    defaultValues: DEFAULT_FORM_VALUES,
    mode: 'onBlur',
  })

  const watchedValues = form.watch()

  const {
    data: statusResponse,
    isLoading,
    isError,
    refetch,
  } = useQuery({
    queryKey: ['setup-status'],
    queryFn: async () => requireServerSuccess(await getSetupStatus()),
    retry: false,
  })

  const mutation = useMutation({
    mutationKey: ['setup-submit'],
    mutationFn: submitSetup,
    onSuccess: async (response) => {
      if (response.success) {
        toast.success(t('System initialized successfully! Redirecting…'))
        await queryClient.invalidateQueries({ queryKey: ['setup-status'] })
        setTimeout(() => {
          navigate({ to: '/' })
        }, 1200)
      } else {
        handleServerError(
          response,
          t('Initialization failed, please try again.')
        )
      }
    },
    onError: (error) => {
      handleServerError(error, t('Failed to initialize system'))
    },
  })

  useEffect(() => {
    if (!statusResponse) return

    if (!statusResponse.success) {
      handleServerError(statusResponse, t('Failed to load setup status'))
      return
    }

    const status = statusResponse.data
    if (!status) return

    if (status.status) {
      navigate({ to: '/' })
      return
    }

    setSetupStatus(status)
    setCurrentStep(0)

    // Pre-fill usage mode if backend echoes it
    if (status.SelfUseModeEnabled) {
      form.setValue('usageMode', 'self', {
        shouldDirty: false,
        shouldTouch: false,
        shouldValidate: false,
      })
    } else if (status.DemoSiteEnabled) {
      form.setValue('usageMode', 'demo', {
        shouldDirty: false,
        shouldTouch: false,
        shouldValidate: false,
      })
    } else {
      form.setValue('usageMode', 'external', {
        shouldDirty: false,
        shouldTouch: false,
        shouldValidate: false,
      })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [statusResponse, navigate, form])

  useEffect(() => {
    if (!setupStatus) return

    // Reset admin fields when backend reports they are already initialized
    if (setupStatus.root_init) {
      form.setValue('username', '', {
        shouldDirty: false,
        shouldTouch: false,
        shouldValidate: false,
      })
      form.setValue('password', '', {
        shouldDirty: false,
        shouldTouch: false,
        shouldValidate: false,
      })
      form.setValue('confirmPassword', '', {
        shouldDirty: false,
        shouldTouch: false,
        shouldValidate: false,
      })
    }
  }, [setupStatus, form])

  const currentStepComponent = useMemo(() => {
    if (currentStep === 0) {
      return <DatabaseStep status={setupStatus} />
    }
    if (currentStep === 1) {
      return (
        <AdminStep
          form={form}
          rootInitialized={Boolean(setupStatus?.root_init)}
        />
      )
    }
    if (currentStep === 2) {
      return <UsageModeStep form={form} />
    }
    return <CompleteStep status={setupStatus} values={watchedValues} />
  }, [currentStep, setupStatus, form, watchedValues])

  const validateAdminStep = () => {
    if (setupStatus?.root_init) return true

    const username = form.getValues('username')?.trim()
    const password = form.getValues('password')
    const confirmPassword = form.getValues('confirmPassword')

    if (!username) {
      form.setError('username', {
        type: 'manual',
        message: t('Please enter an administrator username'),
      })
      toast.error(t('Please enter an administrator username'))
      return false
    }

    if (!accountPasswordSchema.safeParse(password).success) {
      form.setError('password', {
        type: 'manual',
        message: t('Password must contain between 8 and 128 characters.'),
      })
      toast.error(t('Password must contain between 8 and 128 characters.'))
      return false
    }

    if (password !== confirmPassword) {
      form.setError('confirmPassword', {
        type: 'manual',
        message: t('Passwords do not match'),
      })
      toast.error(t('Passwords do not match'))
      return false
    }

    return true
  }

  const validateUsageModeStep = () => {
    const usageMode = form.getValues('usageMode')
    if (!usageMode) {
      form.setError('usageMode', {
        type: 'manual',
        message: t('Select a usage mode to continue'),
      })
      toast.error(t('Select a usage mode to continue'))
      return false
    }
    return true
  }

  const handleNextStep = () => {
    if (currentStep === 1 && !validateAdminStep()) return
    if (currentStep === 2 && !validateUsageModeStep()) return

    setCurrentStep((step) => Math.min(step + 1, STEPS.length - 1))
  }

  const handlePreviousStep = () => {
    setCurrentStep((step) => Math.max(step - 1, 0))
  }

  const handleSubmit = async () => {
    const adminValid = validateAdminStep()
    const usageValid = validateUsageModeStep()
    if (!adminValid || !usageValid) return

    const payload = buildSetupPayload(
      form.getValues(),
      Boolean(setupStatus?.root_init)
    )

    mutation.mutate(payload)
  }

  return (
    <main className='gateway-public bg-background text-foreground min-h-svh px-4 py-4 sm:px-8 sm:py-10'>
      <div className='mx-auto flex w-full max-w-5xl flex-col gap-4 sm:gap-9'>
        <header className='flex items-start justify-between gap-4'>
          <div className='min-w-0'>
            <div className='flex items-center gap-3'>
              <MouliBrandLogo
                src={logo}
                alt={t('System logo')}
                className='size-8 shrink-0 sm:size-12'
              />
              {systemConfigLoading ? (
                <Skeleton className='h-8 w-40' />
              ) : (
                <h1 className='display-heading text-2xl text-balance wrap-anywhere sm:text-4xl'>
                  {t('Initialize')} {systemName}
                  <span aria-hidden='true' className='gateway-stop' />
                </h1>
              )}
            </div>
            <p className='text-muted-foreground mt-3 text-sm leading-relaxed text-pretty sm:text-base'>
              {t(
                'Follow the guided steps to prepare your workspace before the first login.'
              )}
            </p>
          </div>
          <LanguageSwitcher />
        </header>

        <Card
          data-card-hover='false'
          className='grid gap-0 rounded-3xl py-0 shadow-xs lg:grid-cols-[18rem_minmax(0,1fr)]'
        >
          <div className='bg-muted/30 border-b p-4 sm:p-7 lg:border-e lg:border-b-0'>
            <h2 className='hidden items-center gap-2.5 text-sm font-semibold sm:flex'>
              <span aria-hidden='true' className='gateway-mark shrink-0' />
              {t('System setup wizard')}
            </h2>
            <ol
              aria-label={t('System setup wizard')}
              className='grid grid-cols-4 sm:mt-5 lg:mt-8 lg:grid-cols-1'
            >
              {STEPS.map((step, index) => {
                const isActive = currentStep === index
                const isCompleted = currentStep > index
                return (
                  <li
                    key={step.titleKey}
                    aria-current={isActive ? 'step' : undefined}
                    className='relative flex min-w-0 items-start justify-center gap-3 last:pb-0 lg:justify-start lg:pb-8'
                  >
                    {index < STEPS.length - 1 && (
                      <span
                        aria-hidden='true'
                        className={cn(
                          'absolute start-[calc(50%+1rem)] top-4 h-px w-[calc(100%-2rem)] lg:start-4 lg:top-8 lg:h-[calc(100%-2rem)] lg:w-px motion-safe:transition-colors',
                          isCompleted ? 'bg-brand-accent' : 'bg-border'
                        )}
                      />
                    )}
                    <span
                      aria-hidden='true'
                      className={cn(
                        'relative grid size-8 shrink-0 place-items-center rounded-full border text-sm font-semibold tabular-nums motion-safe:transition-colors',
                        isActive &&
                          'border-foreground bg-foreground text-background ring-brand-accent/25 ring-4',
                        isCompleted &&
                          'border-brand-accent/30 bg-brand-accent-wash text-brand-accent-ink',
                        !isActive &&
                          !isCompleted &&
                          'border-border bg-card text-muted-foreground'
                      )}
                    >
                      {isCompleted ? <Check className='size-4' /> : index + 1}
                    </span>
                    <span className='max-lg:sr-only lg:pt-1.5'>
                      <span
                        className={cn(
                          'block text-sm font-semibold',
                          !isActive && 'text-muted-foreground'
                        )}
                      >
                        {t(step.titleKey)}
                      </span>
                      <span className='text-muted-foreground mt-1 block text-xs leading-5'>
                        {t(step.descriptionKey)}
                      </span>
                    </span>
                  </li>
                )
              })}
            </ol>
          </div>
          <div className='flex min-w-0 flex-col gap-4 sm:gap-6'>
            <CardHeader
              aria-live='polite'
              aria-atomic='true'
              className='gap-2 px-4 pt-4 sm:px-8 sm:pt-8'
            >
              <CardTitle
                role='heading'
                aria-level={2}
                className='display-heading text-2xl'
              >
                {t(STEPS[currentStep].titleKey)}
              </CardTitle>
              <CardDescription>
                {t(STEPS[currentStep].descriptionKey)}
              </CardDescription>
            </CardHeader>
            <CardContent className='flex-1 px-4 pb-1 sm:px-8 sm:pb-2'>
              {isLoading && (
                <LoadingState message={t('Loading setup status…')} />
              )}
              {!isLoading && isError && (
                <ErrorState
                  title={t('We could not load the setup status.')}
                  onRetry={() => refetch()}
                />
              )}
              {!isLoading && !isError && (
                <Form {...form}>
                  <form
                    key={currentStep}
                    className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-bottom-1 space-y-6 motion-safe:duration-200'
                    onSubmit={(event) => event.preventDefault()}
                  >
                    {currentStepComponent}
                  </form>
                </Form>
              )}
            </CardContent>
            {!isLoading && !isError && (
              <CardFooter className='bg-card w-full px-4 py-4 sm:px-8 sm:py-5'>
                <StepNavigation
                  currentStep={currentStep}
                  totalSteps={STEPS.length}
                  onBack={handlePreviousStep}
                  onNext={handleNextStep}
                  onSubmit={handleSubmit}
                  isSubmitting={mutation.isPending}
                />
              </CardFooter>
            )}
          </div>
        </Card>
      </div>
    </main>
  )
}

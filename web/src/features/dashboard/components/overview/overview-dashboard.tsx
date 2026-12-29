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
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  ArrowRight,
  BookOpen,
  Boxes,
  Check,
  ChevronUp,
  Copy,
  CreditCard,
  FileText,
  KeyRound,
  ListChecks,
  RadioTower,
  TerminalSquare,
  type LucideIcon,
} from 'lucide-react'
import { useId, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import consoleIllustration from '@/assets/scenes/console.webp'
import { SectionPageLayout } from '@/components/layout'
import {
  CardStaggerContainer,
  CardStaggerItem,
} from '@/components/page-transition'
import { Button, buttonVariants } from '@/components/ui/button'
import { IconBadge, type IconBadgeTone } from '@/components/ui/icon-badge'
import { Progress } from '@/components/ui/progress'
import { fetchTokenKey, getApiKeys } from '@/features/keys/api'
import type { ApiKey } from '@/features/keys/types'
import { SavingsStatement } from '@/features/wallet/components/ValuePanel'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'
import { useStatus } from '@/hooks/use-status'
import { getUserModels } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'
import { ROLE } from '@/lib/roles'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  useApiInfo,
  useDashboardContentVisibility,
} from '../../hooks/use-status-data'
import { AnnouncementsPanel } from './announcements-panel'
import { ApiInfoPanel } from './api-info-panel'
import { FAQPanel } from './faq-panel'
import { PerformanceHealthPanel } from './performance-health-panel'
import { SummaryCards } from './summary-cards'
import { UptimePanel } from './uptime-panel'

const SETUP_GUIDE_VISIBILITY_STORAGE_KEY =
  'dashboard_overview_setup_guide_expanded'

type DashboardActionPath =
  | '/keys'
  | '/wallet'
  | '/playground'
  | '/channels'
  | '/usage-logs'
  | '/pricing'

interface StartStep {
  title: string
  description: string
  to: DashboardActionPath
  icon: LucideIcon
  completed: boolean
}

interface QuickAction {
  title: string
  description: string
  to: DashboardActionPath
  icon: LucideIcon
  visible: boolean
}

interface RequestExample {
  endpoint: string
  model: string
  keyName: string
  keyId?: number
  displayKey: string
  ready: boolean
}

interface HeroSignal {
  label: string
  value: string
  icon: LucideIcon
  tone: IconBadgeTone
}

function getSavedSetupGuideExpanded(): boolean | null {
  if (typeof window === 'undefined') return null
  const saved = window.localStorage.getItem(SETUP_GUIDE_VISIBILITY_STORAGE_KEY)
  if (saved === 'expanded') return true
  if (saved === 'collapsed') return false
  return null
}

function saveSetupGuideExpanded(expanded: boolean): void {
  if (typeof window === 'undefined') return
  window.localStorage.setItem(
    SETUP_GUIDE_VISIBILITY_STORAGE_KEY,
    expanded ? 'expanded' : 'collapsed'
  )
}

function getCurrentOrigin(): string {
  if (typeof window === 'undefined') return ''
  return window.location.origin
}

function normalizeEndpoint(sourceUrl?: string): string {
  const fallback = `${getCurrentOrigin()}/v1/chat/completions`
  const trimmed = sourceUrl?.trim()
  if (!trimmed) return fallback

  const withoutTrailingSlash = trimmed.replace(/\/+$/, '')
  if (withoutTrailingSlash.endsWith('/v1/chat/completions')) {
    return withoutTrailingSlash
  }
  if (withoutTrailingSlash.endsWith('/v1')) {
    return `${withoutTrailingSlash}/chat/completions`
  }
  return `${withoutTrailingSlash}/v1/chat/completions`
}

function getPreferredKey(keys: ApiKey[]): ApiKey | null {
  return keys.find((item) => item.status === 1) ?? keys[0] ?? null
}

function formatDisplayKey(key?: string): string {
  if (!key) return 'sk-...'
  if (key.length <= 14) return key
  return `${key.slice(0, 7)}...${key.slice(-4)}`
}

function buildCurlCommand(args: {
  endpoint: string
  apiKey: string
  model: string
}): string {
  return [
    `curl ${args.endpoint} \\`,
    '  -H "Content-Type: application/json" \\',
    `  -H "Authorization: Bearer ${args.apiKey}" \\`,
    `  -d '{"model":"${args.model}","messages":[{"role":"user","content":"Say hello in one sentence."}]}'`,
  ].join('\n')
}

function StartStepItem(props: {
  step: StartStep
  index: number
  active: boolean
}) {
  const { t } = useTranslation()
  const { step, index, active } = props
  const Icon = step.completed ? Check : step.icon
  return (
    <li>
      <Link
        to={step.to}
        aria-current={active ? 'step' : undefined}
        className={cn(
          'group focus-visible:ring-ring flex h-full items-center gap-3 rounded-xl border px-3 py-3.5 outline-none focus-visible:ring-2 motion-safe:transition-colors @xl:px-4',
          active
            ? 'border-brand-accent/25 bg-brand-accent-wash hover:border-brand-accent/60'
            : 'hover:bg-muted/60 border-transparent'
        )}
      >
        <IconBadge
          tone={step.completed ? 'success' : 'neutral'}
          size='lg'
          className={cn(active && 'bg-card text-brand-accent-ink shadow-xs')}
        >
          <Icon />
        </IconBadge>
        <span className='flex min-w-0 flex-1 flex-col gap-1'>
          <span className='flex items-baseline gap-2 text-sm font-semibold wrap-anywhere'>
            <span className='text-muted-foreground font-mono text-xs tabular-nums'>
              {index + 1}.
            </span>
            {step.title}
            {step.completed && (
              <span className='sr-only'>{t('Completed')}</span>
            )}
          </span>
          <span className='text-muted-foreground text-xs leading-relaxed wrap-anywhere'>
            {step.description}
          </span>
        </span>
        <ArrowRight
          className='text-muted-foreground size-4 shrink-0 motion-safe:transition-transform motion-safe:group-hover:translate-x-0.5'
          aria-hidden
        />
      </Link>
    </li>
  )
}

function RequestPreview(props: {
  example: RequestExample
  signals: HeroSignal[]
}) {
  const { t } = useTranslation()
  const [isCopying, setIsCopying] = useState(false)
  const { copyToClipboard } = useCopyToClipboard({ notify: false })
  const previewCurl = buildCurlCommand({
    endpoint: props.example.endpoint,
    apiKey: props.example.displayKey,
    model: props.example.model,
  })
  const handleCopyRequest = async () => {
    if (!props.example.keyId || isCopying) return

    setIsCopying(true)
    try {
      const result = await fetchTokenKey(props.example.keyId)
      const key = result.success && result.data?.key ? result.data.key : ''
      if (!key) {
        handleServerError(result, t('Failed to copy to clipboard'))
        return
      }

      const realCurl = buildCurlCommand({
        endpoint: props.example.endpoint,
        apiKey: `sk-${key}`,
        model: props.example.model,
      })
      const copied = await copyToClipboard(realCurl)
      if (copied) {
        toast.success(t('Copied to clipboard'))
      } else {
        toast.error(t('Failed to copy to clipboard'))
      }
    } catch (error) {
      handleServerError(error, t('Failed to copy to clipboard'))
    } finally {
      setIsCopying(false)
    }
  }

  return (
    <div className='bg-muted/55 flex min-w-0 flex-col gap-4 rounded-2xl p-3 @xl:p-4'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <div className='flex min-w-0 flex-[1_1_10rem] items-center gap-2'>
          <IconBadge tone='neutral'>
            <TerminalSquare />
          </IconBadge>
          <div className='min-w-0'>
            <div className='text-sm font-semibold wrap-anywhere'>
              {t('First API request')}
            </div>
            <div className='text-muted-foreground text-xs wrap-anywhere'>
              {props.example.ready
                ? props.example.keyName
                : t('Create an API key to unlock the real request')}
            </div>
          </div>
        </div>
        {props.example.ready ? (
          <Button
            variant='outline'
            size='sm'
            className='h-9 gap-1.5 px-3'
            disabled={isCopying}
            onClick={handleCopyRequest}
            aria-label={t('Copy ready-to-run curl')}
          >
            <Copy data-icon='inline-start' />
            {isCopying ? t('Loading') : t('Copy')}
          </Button>
        ) : (
          <Link
            to='/keys'
            className={cn(
              buttonVariants(),
              'gateway-action h-auto min-h-10 max-w-full px-4 py-2 whitespace-normal'
            )}
          >
            {t('Create API Key')}
          </Link>
        )}
      </div>

      <pre className='bg-foreground text-background dark:bg-background dark:text-foreground min-w-0 flex-1 rounded-xl p-3 text-xs leading-5 wrap-anywhere whitespace-pre-wrap @xl:p-4'>
        <code>{previewCurl}</code>
      </pre>
      <div className='grid gap-2'>
        {props.signals.map((signal) => {
          const Icon = signal.icon

          return (
            <div
              key={signal.label}
              className='flex flex-wrap items-center justify-between gap-x-3 gap-y-1'
            >
              <span className='flex min-w-0 items-center gap-2'>
                <IconBadge tone={signal.tone} size='xs'>
                  <Icon />
                </IconBadge>
                <span className='text-xs font-medium wrap-anywhere'>
                  {signal.label}
                </span>
              </span>
              <span className='text-muted-foreground min-w-0 text-xs wrap-anywhere'>
                {signal.value}
              </span>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function QuickActionItem(props: { action: QuickAction }) {
  const Icon = props.action.icon

  return (
    <Link
      to={props.action.to}
      className={cn(
        buttonVariants({ variant: 'ghost' }),
        'group/quick h-auto min-w-0 justify-start gap-3 rounded-xl px-3 py-3 text-start whitespace-normal'
      )}
    >
      <IconBadge
        size='title'
        className='group-hover/quick:bg-brand-accent-wash group-hover/quick:text-brand-accent-ink group-focus-visible/quick:text-brand-accent-ink motion-safe:transition-colors'
      >
        <Icon />
      </IconBadge>
      <span className='flex min-w-0 flex-1 flex-col gap-0.5'>
        <span className='text-sm font-medium wrap-anywhere'>
          {props.action.title}
        </span>
        <span className='text-muted-foreground text-xs leading-relaxed font-normal wrap-anywhere'>
          {props.action.description}
        </span>
      </span>
    </Link>
  )
}

function CompactQuickAction(props: { action: QuickAction }) {
  const Icon = props.action.icon
  return (
    <Link
      to={props.action.to}
      className={cn(
        buttonVariants({ variant: 'ghost' }),
        'group/quick hover:bg-brand-accent-wash hover:text-brand-accent-ink dark:hover:bg-brand-accent-wash h-auto min-h-11 min-w-0 flex-[1_1_calc(50%-0.5rem)] justify-start gap-2 rounded-xl px-2 py-2 text-start whitespace-normal @3xl:flex-1 @3xl:px-3 @5xl:gap-3'
      )}
    >
      <IconBadge
        size='sm'
        className='bg-brand-accent-wash text-brand-accent-ink group-hover/quick:bg-card rounded-lg motion-safe:transition-colors'
      >
        <Icon />
      </IconBadge>
      <span className='min-w-0 flex-1 wrap-anywhere'>{props.action.title}</span>
      <ArrowRight
        aria-hidden
        className='text-muted-foreground/70 group-hover/quick:text-brand-accent-ink hidden size-3.5 motion-safe:transition-transform motion-safe:group-hover/quick:translate-x-0.5 @5xl:block'
      />
    </Link>
  )
}

export function OverviewDashboard() {
  const { t } = useTranslation()
  const setupGuideId = useId()
  const setupGuideToggleRef = useRef<HTMLButtonElement>(null)
  const user = useAuthStore((state) => state.auth.user)
  const { items: apiInfoItems } = useApiInfo()
  const {
    apiInfo: showApiInfoPanel,
    announcements: showAnnouncementsPanel,
    faq: showFAQPanel,
    uptimeKuma: showUptimePanel,
  } = useDashboardContentVisibility()
  const [manualSetupGuideExpanded, setManualSetupGuideExpanded] = useState<
    boolean | null
  >(() => getSavedSetupGuideExpanded())

  const requestCount = Number(user?.request_count ?? 0)
  const remainQuota = Number(user?.quota ?? 0)
  const usedQuota = Number(user?.used_quota ?? 0)
  const isAdmin = Boolean(user?.role && user.role >= ROLE.ADMIN)

  const apiKeysQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'api-keys'],
    queryFn: async () => {
      const result = requireServerSuccess(await getApiKeys({ p: 1, size: 10 }))
      return result.success ? (result.data?.items ?? []) : []
    },
    staleTime: 60 * 1000,
  })

  const modelsQuery = useQuery({
    queryKey: ['dashboard', 'overview', 'user-models'],
    queryFn: async () => {
      const result = requireServerSuccess(await getUserModels())
      return result.success ? (result.data ?? []) : []
    },
    staleTime: 5 * 60 * 1000,
  })

  const preferredKey = useMemo(
    () => getPreferredKey(apiKeysQuery.data ?? []),
    [apiKeysQuery.data]
  )

  const startSteps = useMemo<StartStep[]>(
    () => [
      {
        title: t('Create API Key'),
        description: t('Create a key for your app or service'),
        to: '/keys',
        icon: KeyRound,
        completed: Boolean(preferredKey),
      },
      {
        title: t('Add credits'),
        description: t('Keep enough balance before production traffic'),
        to: '/wallet',
        icon: CreditCard,
        completed: remainQuota > 0 || usedQuota > 0,
      },
      {
        title: t('Send a request'),
        description: t('Verify routing with Playground or your client'),
        to: '/playground',
        icon: TerminalSquare,
        completed: requestCount > 0,
      },
    ],
    [preferredKey, remainQuota, requestCount, t, usedQuota]
  )

  const { status } = useStatus()
  const quickActions: QuickAction[] = [
    {
      title: t('API Keys'),
      description: t('Create a key for your app or service'),
      to: '/keys',
      icon: KeyRound,
      visible: useIsSidebarModuleVisible('/keys'),
    },
    {
      title: t('Playground'),
      description: t('Verify routing with Playground or your client'),
      to: '/playground',
      icon: TerminalSquare,
      visible: useIsSidebarModuleVisible('/playground'),
    },
    {
      title: t('Channels'),
      description: t('Configure upstream providers and routing.'),
      to: '/channels',
      icon: RadioTower,
      visible: useIsSidebarModuleVisible('/channels') && isAdmin,
    },
    {
      title: t('Usage Logs'),
      description: t('Inspect requests, errors, and billing details'),
      to: '/usage-logs',
      icon: FileText,
      visible: useIsSidebarModuleVisible('/usage-logs'),
    },
    {
      title: t('Pricing'),
      description: t('Review model rates before scaling traffic'),
      to: '/pricing',
      icon: BookOpen,
      visible: getModuleAccessFromStatus(status, 'pricing').enabled,
    },
  ]
  const visibleQuickActions = quickActions.filter((action) => action.visible)

  let modelStatus = modelsQuery.data?.[0] ?? t('No models available')
  if (modelsQuery.isLoading) modelStatus = t('Loading')
  if (modelsQuery.isError) modelStatus = t('Failed to load')
  const heroSignals: HeroSignal[] = [
    {
      label: t('Endpoint'),
      value: apiInfoItems[0]?.route || t('Current domain'),
      icon: RadioTower,
      tone: 'neutral',
    },
    {
      label: t('Model'),
      value: modelStatus,
      icon: Boxes,
      tone: 'neutral',
    },
  ]

  const requestExample = useMemo<RequestExample>(() => {
    const endpoint = normalizeEndpoint(apiInfoItems[0]?.url)
    const model = modelsQuery.data?.[0] ?? 'gpt-4o-mini'
    const keyName = preferredKey?.name ?? t('No API key yet')
    const ready = Boolean(preferredKey?.id && model)

    return {
      endpoint,
      model,
      keyName,
      keyId: preferredKey?.id,
      displayKey: preferredKey
        ? formatDisplayKey(`sk-${preferredKey.key}`)
        : 'sk-...',
      ready,
    }
  }, [apiInfoItems, modelsQuery.data, preferredKey, t])

  const completedStepCount = startSteps.filter((step) => step.completed).length
  const setupComplete = completedStepCount === startSteps.length
  const setupStatusReady = apiKeysQuery.isFetched && Boolean(user)
  const setupGuideExpanded =
    manualSetupGuideExpanded ?? (setupStatusReady && !setupComplete)
  const firstIncompleteStep = startSteps.findIndex((step) => !step.completed)
  const setupProgress = t('Setup progress: {{completed}}/{{total}}', {
    completed: completedStepCount,
    total: startSteps.length,
  })
  const showContentPanels =
    showApiInfoPanel ||
    showAnnouncementsPanel ||
    showFAQPanel ||
    showUptimePanel
  const handleSetupGuideToggle = () => {
    const nextExpanded = !setupGuideExpanded
    setManualSetupGuideExpanded(nextExpanded)
    saveSetupGuideExpanded(nextExpanded)
    if (!nextExpanded) {
      setupGuideToggleRef.current?.focus()
    }
  }

  return (
    <SectionPageLayout>
      <SectionPageLayout.Title>{t('Overview')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {setupStatusReady && (
          <Button
            ref={setupGuideToggleRef}
            title={setupComplete ? undefined : setupProgress}
            variant='outline'
            className='h-auto min-h-10 max-w-[55vw] rounded-xl px-4 py-2 whitespace-normal'
            aria-expanded={setupGuideExpanded}
            aria-controls={setupGuideId}
            onClick={handleSetupGuideToggle}
          >
            <ListChecks aria-hidden data-icon='inline-start' />
            {t('Setup guide')}
          </Button>
        )}
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='@container flex min-w-0 flex-col gap-5 sm:gap-6'>
          <div id={setupGuideId} hidden={!setupGuideExpanded}>
            {setupGuideExpanded && (
              <div className='bg-card min-w-0 space-y-5 rounded-3xl border p-4 shadow-xs @xl:p-6'>
                <div className='flex flex-wrap items-center justify-between gap-x-5 gap-y-3'>
                  <div className='flex min-w-0 flex-[1_1_22rem] items-center gap-3 @xl:gap-5'>
                    <img
                      src={consoleIllustration}
                      width={176}
                      height={88}
                      alt=''
                      className='aspect-[4/3] h-auto w-20 shrink-0 rounded-xl object-cover @xl:aspect-2/1 @xl:w-32 @xl:rounded-2xl @5xl:w-44 dark:brightness-90'
                    />
                    <div className='min-w-0 space-y-2.5'>
                      <h2 className='text-xl font-semibold tracking-tight text-balance wrap-anywhere @xl:text-2xl'>
                        {t('Build on your API gateway in minutes')}
                      </h2>
                      <div className='flex flex-wrap items-center gap-x-3 gap-y-2'>
                        <span className='text-muted-foreground text-sm tabular-nums'>
                          {setupProgress}
                        </span>
                        <Progress
                          value={completedStepCount}
                          max={startSteps.length}
                          aria-label={t('Setup guide')}
                          getAriaValueText={() => setupProgress}
                          className='**:data-[slot=progress-indicator]:bg-brand-accent w-28 max-w-full motion-reduce:**:data-[slot=progress-indicator]:transition-none'
                        />
                      </div>
                    </div>
                  </div>
                  <Button
                    variant='ghost'
                    className='text-muted-foreground h-auto min-h-10 max-w-full rounded-xl py-2 whitespace-normal'
                    aria-expanded={setupGuideExpanded}
                    aria-controls={setupGuideId}
                    onClick={handleSetupGuideToggle}
                  >
                    <ChevronUp data-icon='inline-start' />
                    {t('Hide setup guide')}
                  </Button>
                </div>
                <div className='grid min-w-0 gap-4 @3xl:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] @5xl:gap-6'>
                  <ol className='grid min-w-0 gap-1 @3xl:auto-rows-fr'>
                    {startSteps.map((step, index) => (
                      <StartStepItem
                        key={step.to}
                        step={step}
                        index={index}
                        active={index === firstIncompleteStep}
                      />
                    ))}
                  </ol>
                  <RequestPreview
                    example={requestExample}
                    signals={heroSignals}
                  />
                </div>
                {visibleQuickActions.length > 0 && (
                  <nav
                    aria-label={t('Recommended actions')}
                    className='space-y-2 border-t pt-4'
                  >
                    <h2 className='text-base font-semibold tracking-tight'>
                      {t('Recommended actions')}
                    </h2>
                    <div className='grid gap-1 @lg:grid-cols-2 @5xl:grid-cols-[repeat(auto-fit,minmax(12rem,1fr))]'>
                      {visibleQuickActions.map((action) => (
                        <QuickActionItem key={action.to} action={action} />
                      ))}
                    </div>
                  </nav>
                )}
              </div>
            )}
          </div>
          <SummaryCards />
          {!setupGuideExpanded &&
            setupStatusReady &&
            visibleQuickActions.length > 0 && (
              <nav
                aria-label={t('Recommended actions')}
                className='bg-card flex min-w-0 flex-wrap gap-1 rounded-2xl border p-1.5 shadow-xs @3xl:gap-2 @5xl:p-2'
              >
                <span className='text-muted-foreground hidden max-w-40 self-center border-r px-4 text-sm font-medium wrap-anywhere @5xl:block'>
                  {t('Recommended actions')}
                </span>
                {visibleQuickActions.map((action) => (
                  <CompactQuickAction key={action.to} action={action} />
                ))}
              </nav>
            )}
          <SavingsStatement />
          {isAdmin && <PerformanceHealthPanel />}
          {showContentPanels && (
            <CardStaggerContainer className='grid min-w-0 grid-cols-1 gap-4 @3xl:grid-cols-2 @3xl:[&>*:last-child:nth-child(odd)]:col-span-2'>
              {showApiInfoPanel && (
                <CardStaggerItem className='min-w-0'>
                  <ApiInfoPanel />
                </CardStaggerItem>
              )}
              {showAnnouncementsPanel && (
                <CardStaggerItem className='min-w-0'>
                  <AnnouncementsPanel />
                </CardStaggerItem>
              )}
              {showFAQPanel && (
                <CardStaggerItem className='min-w-0'>
                  <FAQPanel />
                </CardStaggerItem>
              )}
              {showUptimePanel && (
                <CardStaggerItem className='min-w-0'>
                  <UptimePanel />
                </CardStaggerItem>
              )}
            </CardStaggerContainer>
          )}
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}

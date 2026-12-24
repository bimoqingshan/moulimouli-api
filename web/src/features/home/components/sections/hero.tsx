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
import { Link, useNavigate } from '@tanstack/react-router'
import {
  ArrowUp,
  BookOpen,
  KeyRound,
  Tags,
  CodeXml,
  Languages,
  ListChecks,
} from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  PromptInput,
  PromptInputFooter,
  PromptInputSubmit,
  PromptInputTextarea,
  type PromptInputMessage,
} from '@/components/ai-elements/prompt-input'
import { Suggestion } from '@/components/ai-elements/suggestion'
import { MouliDynamicLogo } from '@/components/brand'
import { ModelSelector } from '@/components/model-group-selector'
import { Button, buttonVariants } from '@/components/ui/button'
import { setPendingHomePrompt } from '@/features/playground/lib/storage/prompt-handoff'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { getModelCategory } from '@/features/pricing/lib/model-category'
import { useStatus } from '@/hooks/use-status'
import { getLobeIcon } from '@/lib/lobe-icon'
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

export function Hero() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { status } = useStatus()
  const configuredDocsLink = (status?.docs_link as string | undefined)?.trim()
  const docsUrl =
    configuredDocsLink &&
    configuredDocsLink !== 'https://docs.newapi.pro' &&
    configuredDocsLink !== 'http://docs.newapi.pro'
      ? configuredDocsLink
      : '/docs'
  const { models, vendors } = usePricingData()
  const enabled = isSidebarModuleEnabled('chat', 'playground', status)
  const promptRef = useRef<HTMLTextAreaElement>(null)
  const modelOptions = useMemo(
    () =>
      models.map((item) => ({
        label: item.model_name,
        value: item.model_name,
        vendorName: item.vendor_name,
        modality: getModelCategory(item),
      })),
    [models]
  )
  const [selectedModel, setSelectedModel] = useState('')
  const activeModel =
    selectedModel && modelOptions.some((m) => m.value === selectedModel)
      ? selectedModel
      : (modelOptions.find((m) => m.modality === 'Text')?.value ??
        modelOptions[0]?.value ??
        '')
  const examples = [
    {
      icon: CodeXml,
      label: t('Write code'),
      prompt: t(
        'Write a Python function that removes duplicates from a list while preserving order. Include a test.'
      ),
    },
    {
      icon: Languages,
      label: t('Translate'),
      prompt: t(
        'Translate this into French for a work email: Can we move our meeting to Friday?'
      ),
    },
    {
      icon: ListChecks,
      label: t('Make a plan'),
      prompt: t(
        'Plan a week of learning SQL in 30 minutes a day, with one exercise per day.'
      ),
    },
  ]
  const [text, setText] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  async function handleSubmit(message: PromptInputMessage) {
    const prompt = message.text?.trim()
    if (!enabled || submitting || !prompt) return

    setSubmitting(true)
    setError('')
    try {
      setPendingHomePrompt(prompt)
      await navigate({
        to: '/playground',
        search: activeModel ? { model: activeModel } : undefined,
      })
    } catch {
      setPendingHomePrompt('')
      setError(t('Unable to open chat'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className='home-topology relative isolate flex min-h-svh flex-col overflow-hidden px-4 pt-24 pb-10 sm:px-6 lg:px-8'>
      <div
        aria-hidden='true'
        className='orbis-dot-grid pointer-events-none absolute inset-0 -z-20 [mask-image:radial-gradient(ellipse_62%_54%_at_50%_42%,black_15%,transparent_80%)] opacity-65'
      />
      <div className='relative z-10 mx-auto flex w-full max-w-[1320px] flex-1 flex-col items-center justify-center pb-10 text-center'>
        <h1 className='display-heading text-[clamp(3rem,6vw,5.25rem)] leading-[1.06] font-semibold tracking-[-0.03em] text-balance'>
          <span className='block'>{t('Think clearly.')}</span>
        </h1>
        <p className='text-muted-foreground mt-4 max-w-xl text-[clamp(0.95rem,1.2vw,1.1rem)] leading-relaxed text-balance'>
          {t(
            'An AI workspace that structures your reasoning, not just your answers.'
          )}
        </p>
        <div className='relative mt-7 flex w-full max-w-[34rem] flex-col items-center sm:mt-9'>
          <div className='relative z-20 -mb-2.5'>
            <div
              aria-hidden='true'
              className='pointer-events-none absolute inset-x-1 bottom-0 h-5 rounded-full bg-[var(--brand-accent)]/20 blur-lg'
            />
            <MouliDynamicLogo variant='peeking' ariaLabel={t('MouliMouli')} />
          </div>
          <PromptInput
            className='relative w-full'
            groupClassName='home-prompt rounded-[18px] transition-colors has-disabled:opacity-100 motion-reduce:transition-none'
            maxFiles={0}
            onError={() => setError(t('Enter text only.'))}
            onSubmit={handleSubmit}
          >
            <PromptInputTextarea
              ref={promptRef}
              aria-label={t('Ask anything')}
              aria-describedby='home-agent-status'
              className='min-h-[46px] px-4 pt-3 pb-1.5 text-sm break-words sm:px-5 sm:text-[15px]'
              disabled={!enabled}
              placeholder={t('Break down a decision, problem, or idea…')}
              value={text}
              onChange={(event) => {
                setText(event.currentTarget.value)
                setError('')
              }}
            />
            <PromptInputFooter className='px-3 pt-0 pb-2.5 sm:px-3.5'>
              <div className='flex min-w-0 items-center gap-2'>
                {enabled && modelOptions.length > 0 && (
                  <ModelSelector
                    selectedModel={activeModel}
                    models={modelOptions}
                    onModelChange={setSelectedModel}
                    className='h-7 max-w-[13rem] px-2.5 text-xs'
                  />
                )}
                <span
                  id='home-agent-status'
                  className={cn(
                    enabled
                      ? 'sr-only'
                      : 'text-muted-foreground font-mono text-xs'
                  )}
                >
                  {enabled
                    ? t('Continue in Playground')
                    : t('Playground is disabled')}
                </span>
              </div>
              <PromptInputSubmit
                aria-label={t('Continue in Playground')}
                className='bg-primary text-primary-foreground hover:bg-primary/90 size-8 rounded-full'
                disabled={!enabled || submitting || !text.trim()}
              >
                <ArrowUp className='size-4' aria-hidden='true' />
              </PromptInputSubmit>
            </PromptInputFooter>
          </PromptInput>
          {enabled && !text && (
            <div className='relative z-10 mt-4 flex flex-wrap justify-center gap-2'>
              {examples.map((example) => (
                <Suggestion
                  key={example.label}
                  suggestion={example.prompt}
                  variant='ghost'
                  className='bg-card/75 text-muted-foreground border-border/80 hover:text-foreground rounded-full border px-3.5 text-xs hover:border-[var(--brand-accent)]/50 has-data-[icon=inline-start]:pl-3.5'
                  onClick={(prompt) => {
                    setText(prompt)
                    setError('')
                    promptRef.current?.focus()
                  }}
                >
                  <example.icon aria-hidden='true' data-icon='inline-start' />
                  {example.label}
                </Suggestion>
              ))}
            </div>
          )}
          {error && (
            <p role='alert' className='text-destructive mt-3 text-left text-sm'>
              {error}
            </p>
          )}
          <div className='relative z-10 mt-6 flex flex-wrap justify-center gap-3'>
            {isSidebarModuleEnabled('console', 'token', status) && (
              <Button
                size='lg'
                className='h-11 rounded-full px-6 has-data-[icon=inline-start]:pl-6'
                render={<Link to='/keys' />}
              >
                <KeyRound data-icon='inline-start' />
                {t('Get API Key')}
              </Button>
            )}
            {getModuleAccessFromStatus(status, 'pricing').enabled && (
              <Button
                size='lg'
                variant='outline'
                className='h-11 rounded-full px-6 has-data-[icon=inline-start]:pl-6'
                render={<Link to='/pricing' />}
              >
                <Tags aria-hidden='true' data-icon='inline-start' />
                {t('View Pricing')}
              </Button>
            )}
            <a
              className={cn(
                buttonVariants({ size: 'lg', variant: 'outline' }),
                'h-11 rounded-full px-6 has-data-[icon=inline-start]:pl-6'
              )}
              href={docsUrl}
              target={docsUrl.startsWith('/') ? undefined : '_blank'}
              rel='noopener noreferrer'
            >
              <BookOpen data-icon='inline-start' />
              {t('Quick Integration')}
            </a>
          </div>
        </div>
      </div>
      {vendors.length > 0 && (
        <div
          role='region'
          aria-label={t('Connected providers')}
          className='home-provider-marquee relative z-10 mx-auto w-full max-w-5xl overflow-hidden py-3'
        >
          <div className='home-provider-track flex w-max'>
            {[false, true].map((isDuplicate) => (
              <div
                key={String(isDuplicate)}
                aria-hidden={isDuplicate}
                className='flex shrink-0 items-center gap-3 pr-3 sm:gap-5 sm:pr-5'
              >
                {vendors.map((vendor) => (
                  <div
                    key={vendor.id}
                    className='text-muted-foreground/75 bg-card/35 border-border/50 flex shrink-0 items-center gap-2.5 rounded-full border px-4 py-2.5 text-sm font-medium'
                  >
                    <span className='flex size-5 items-center justify-center'>
                      {vendor.icon ? (
                        getLobeIcon(vendor.icon, 20)
                      ) : (
                        <span className='text-xs font-semibold'>
                          {vendor.name.slice(0, 1)}
                        </span>
                      )}
                    </span>
                    <span>{vendor.name}</span>
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>
      )}
    </section>
  )
}

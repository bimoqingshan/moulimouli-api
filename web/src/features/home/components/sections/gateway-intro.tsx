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
import { Link } from '@tanstack/react-router'
import {
  ArrowUp,
  AudioLines,
  Image as ImageIcon,
  Sparkles,
  UserRound,
  Video,
} from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { authModalLink } from '@/features/auth/lib/auth-modal-link'
import { useStatus } from '@/hooks/use-status'

interface GatewayIntroProps {
  isAuthenticated?: boolean
}

type ConversationMode = 'multimodal' | 'text' | 'image' | 'video' | 'audio'

export function GatewayIntro(props: GatewayIntroProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const [activeMode, setActiveMode] = useState<ConversationMode>('multimodal')
  const configuredDocsLink = (status?.docs_link as string | undefined)?.trim()
  const docsUrl =
    configuredDocsLink &&
    configuredDocsLink !== 'https://docs.newapi.pro' &&
    configuredDocsLink !== 'http://docs.newapi.pro'
      ? configuredDocsLink
      : '/docs'

  return (
    <section
      id='benefits'
      className='px-4 pt-16 pb-14 sm:px-6 md:px-10 md:pt-24 md:pb-20'
    >
      <div className='mx-auto max-w-6xl'>
        <header className='mx-auto mb-10 max-w-3xl text-center md:mb-14'>
          <h2 className='text-[clamp(2rem,4.4vw,3.5rem)] leading-[1.08] font-normal tracking-[-0.03em] text-balance'>
            {t('Built for human thinking.')}
            <br />
            {t('Powered by structured intelligence.')}
          </h2>
          <p className='text-muted-foreground mt-4 text-sm leading-relaxed sm:text-base'>
            {t(
              'Ask complex questions. Explore multiple perspectives. Get structured, reliable answers — instantly.'
            )}
          </p>
        </header>

        <div
          id='features'
          className='home-reasoning-panel relative overflow-hidden rounded-xl p-3.5 sm:p-6 md:p-9'
        >
          <div className='relative z-10 mb-3 flex items-center justify-center gap-2 text-xs font-medium text-[#0b0c07] sm:mb-5 sm:text-sm'>
            <span
              aria-hidden='true'
              className='size-2 rounded-full bg-[#23d92c] shadow-[0_0_8px_rgba(45,220,55,0.75)]'
            />
            {t('Live reasoning')}
          </div>

          <div className='bg-card text-card-foreground mx-auto max-w-[1024px] rounded-[18px] p-3 shadow-xl sm:p-5 md:p-7 dark:shadow-black/30'>
            <Tabs
              value={activeMode}
              onValueChange={(value) =>
                setActiveMode(value as ConversationMode)
              }
              aria-label={t('Conversation mode')}
            >
              <TabsList className='mb-5 flex h-auto w-full flex-wrap justify-center gap-1 rounded-xl p-1 sm:mb-7 sm:w-fit sm:justify-start'>
                <TabsTrigger
                  value='multimodal'
                  className='text-muted-foreground gap-1.5 rounded-lg px-2.5 sm:px-3'
                >
                  <Sparkles aria-hidden='true' className='size-4' />
                  {t('Multimodal')}
                </TabsTrigger>
                <TabsTrigger
                  value='text'
                  className='text-muted-foreground gap-1.5 rounded-lg px-2.5 sm:px-3'
                >
                  {t('Text')}
                </TabsTrigger>
                <TabsTrigger
                  value='image'
                  className='text-muted-foreground gap-1.5 rounded-lg px-2.5 sm:px-3'
                >
                  <ImageIcon aria-hidden='true' className='size-4' />
                  {t('Image')}
                </TabsTrigger>
                <TabsTrigger
                  value='video'
                  className='text-muted-foreground gap-1.5 rounded-lg px-2.5 sm:px-3'
                >
                  <Video aria-hidden='true' className='size-4' />
                  {t('Video')}
                </TabsTrigger>
                <TabsTrigger
                  value='audio'
                  className='text-muted-foreground gap-1.5 rounded-lg px-2.5 sm:px-3'
                >
                  <AudioLines aria-hidden='true' className='size-4' />
                  {t('Audio')}
                </TabsTrigger>
              </TabsList>

              <TabsContent value='multimodal' className='min-h-72 sm:min-h-80'>
                <MultimodalConversation t={t} />
              </TabsContent>
              <TabsContent value='text' className='min-h-72 sm:min-h-80'>
                <TextConversation t={t} />
              </TabsContent>
              <TabsContent value='image' className='min-h-72 sm:min-h-80'>
                <ImageConversation t={t} />
              </TabsContent>
              <TabsContent value='video' className='min-h-72 sm:min-h-80'>
                <VideoConversation t={t} />
              </TabsContent>
              <TabsContent value='audio' className='min-h-72 sm:min-h-80'>
                <AudioConversation t={t} />
              </TabsContent>
            </Tabs>

            <div className='bg-muted text-muted-foreground mt-5 flex h-11 items-center gap-3 rounded-full border px-4 sm:mt-6 sm:h-12 sm:px-5'>
              <span className='min-w-0 flex-1 truncate text-xs sm:text-sm'>
                {t('What should we build today?')}
              </span>
              <span className='bg-foreground text-background grid size-8 shrink-0 place-items-center rounded-full'>
                <ArrowUp aria-hidden='true' className='size-4' />
              </span>
            </div>
          </div>

          <footer className='relative z-10 mx-auto mt-5 flex flex-wrap items-center justify-center gap-x-5 gap-y-2 text-[11px] font-medium tracking-wide text-[#0b0c07] sm:mt-7 sm:gap-x-8 sm:text-xs'>
            <a
              href={docsUrl}
              target={docsUrl.startsWith('/') ? undefined : '_blank'}
              rel='noopener noreferrer'
            >
              {t('Docs')}
            </a>
            <Link to='/pricing'>{t('Pricing')}</Link>
            {props.isAuthenticated ? (
              <Link to='/dashboard'>{t('Go to Dashboard')}</Link>
            ) : (
              <Link {...authModalLink('sign-up')}>{t('Get Started')}</Link>
            )}
          </footer>
        </div>
      </div>
    </section>
  )
}

type Translate = (key: string) => string

function ConversationFrame({
  question,
  children,
}: {
  question: string
  children: ReactNode
}) {
  return (
    <div className='space-y-4 sm:space-y-5'>
      <UserMessage>{question}</UserMessage>
      <AssistantMessage>{children}</AssistantMessage>
    </div>
  )
}

function UserMessage({ children }: { children: ReactNode }) {
  return (
    <div className='flex justify-end'>
      <div className='flex max-w-[95%] items-start gap-2.5 sm:max-w-[82%] sm:gap-3'>
        <div className='bg-muted text-foreground rounded-[13px] px-3.5 py-2.5 text-[13px] leading-relaxed sm:px-4 sm:py-3 sm:text-sm'>
          {children}
        </div>
        <span className='bg-foreground/15 text-foreground grid size-7 shrink-0 place-items-center rounded-full sm:size-8'>
          <UserRound aria-hidden='true' className='size-4' />
        </span>
      </div>
    </div>
  )
}

function AssistantMessage({ children }: { children: ReactNode }) {
  return (
    <div className='flex items-start gap-2.5 sm:gap-3'>
      <span
        aria-hidden='true'
        className='mt-0.5 grid size-7 shrink-0 place-items-center rounded-full bg-gradient-to-br from-[#f5c40a] via-[#dcae3f] to-[#22c0cf] sm:size-8'
      >
        <Sparkles className='size-4 text-[#17140a]' />
      </span>
      <div className='bg-muted text-foreground max-w-[95%] rounded-[13px] px-3.5 py-2.5 text-[13px] leading-[1.55] sm:max-w-[82%] sm:px-4 sm:py-3 sm:text-sm'>
        {children}
      </div>
    </div>
  )
}

function TextConversation({ t }: { t: Translate }) {
  return (
    <ConversationFrame question={t('Compare these models for coding')}>
      <p className='mb-2'>
        {t('Here is a concise comparison across three dimensions:')}
      </p>
      <ul className='text-muted-foreground'>
        <li>• {t('Code generation')}</li>
        <li>• {t('Reasoning')}</li>
        <li>• {t('Response speed')}</li>
      </ul>
    </ConversationFrame>
  )
}

function ImageConversation({ t }: { t: Translate }) {
  return (
    <ConversationFrame question={t('What is in this picture?')}>
      <div className='home-demo-image mb-3 flex h-28 items-end rounded-lg p-3 sm:h-36'>
        <span className='rounded-md bg-black/50 px-2 py-1 text-xs text-white'>
          {t('Image input')}
        </span>
      </div>
      {t(
        'A street café in warm evening light, with people gathered at the outdoor tables.'
      )}
    </ConversationFrame>
  )
}

function VideoConversation({ t }: { t: Translate }) {
  return (
    <ConversationFrame question={t('Summarize this clip')}>
      <div className='home-demo-video mb-3 flex h-28 items-center justify-center rounded-lg sm:h-36'>
        <span className='flex items-center gap-2 rounded-full bg-black/55 px-3 py-1.5 text-xs text-white'>
          <Video aria-hidden='true' className='size-3.5' /> 00:18
        </span>
      </div>
      {t(
        'The clip shows a product demo, followed by a close-up of its main features.'
      )}
    </ConversationFrame>
  )
}

function AudioConversation({ t }: { t: Translate }) {
  return (
    <ConversationFrame question={t('Transcribe and summarize this recording')}>
      <div className='bg-card text-success mb-3 flex items-center gap-3 rounded-lg border px-3 py-3'>
        <AudioLines aria-hidden='true' className='size-5 shrink-0' />
        <div className='home-demo-audio-wave h-8 flex-1' aria-hidden='true' />
        <span className='text-muted-foreground text-xs'>01:42</span>
      </div>
      {t(
        'The recording covers the project timeline, open questions, and next steps.'
      )}
    </ConversationFrame>
  )
}

function MultimodalConversation({ t }: { t: Translate }) {
  return (
    <ConversationFrame
      question={t(
        'Review this launch video and voice note, then compare them with the product photo.'
      )}
    >
      <div className='mb-3 grid grid-cols-3 gap-2'>
        <div className='home-demo-image flex h-16 items-end rounded-md p-1.5 sm:h-20'>
          <ImageIcon
            aria-hidden='true'
            className='size-4 text-white drop-shadow'
          />
        </div>
        <div className='home-demo-video flex h-16 items-center justify-center rounded-md sm:h-20'>
          <Video aria-hidden='true' className='size-4 text-white drop-shadow' />
        </div>
        <div className='bg-card flex h-16 items-center justify-center rounded-md border sm:h-20'>
          <AudioLines aria-hidden='true' className='text-success size-5' />
        </div>
      </div>
      {t(
        'The video highlights the product design, while the voice note explains the launch timeline. Together, they present a consistent story.'
      )}
    </ConversationFrame>
  )
}

/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { getLobeIcon } from '@/lib/lobe-icon'

const QUICK_CONNECT_TOOLS = [
  { name: 'Claude Code', icon: 'Claude' },
  { name: 'Cursor', icon: 'Cursor' },
  { name: 'Codex CLI', icon: 'OpenAI' },
  { name: 'Cline', icon: 'Cline' },
  { name: 'Roo Code', icon: 'RooCode' },
  { name: 'Kilo Code', icon: 'KiloCode' },
  { name: 'Windsurf', icon: 'Windsurf' },
  { name: 'Trae', icon: 'Trae' },
  { name: 'Cherry Studio', icon: 'CherryStudio' },
  { name: 'LobeHub', icon: 'LobeHub' },
  { name: 'Open WebUI', icon: 'OpenWebUI' },
  { name: 'Dify', icon: 'Dify' },
  { name: 'Coze', icon: 'Coze' },
  { name: 'n8n', icon: 'N8n' },
  { name: 'LangChain', icon: 'LangChain' },
  { name: 'GitHub', icon: 'Github' },
] as const

export function QuickConnect() {
  const { t } = useTranslation()

  return (
    <section className='px-4 py-16 sm:px-6 md:py-24 lg:px-8'>
      <div className='mx-auto max-w-[1320px]'>
        <header
          id='quick-connect-heading'
          className='mx-auto mb-10 max-w-2xl text-center'
        >
          <h2 className='display-heading text-3xl font-semibold tracking-tight sm:text-4xl'>
            {t('Popular tools, ready to connect')}
          </h2>
          <p className='text-muted-foreground mt-3 text-sm leading-relaxed sm:text-base'>
            {t(
              'Connect your favorite AI tools with your API URL and key. Custom Base URL tools are ready to use.'
            )}
          </p>
        </header>

        <ul
          aria-labelledby='quick-connect-heading'
          className='grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-8'
        >
          {QUICK_CONNECT_TOOLS.map((tool) => (
            <li
              key={tool.name}
              className='bg-card border-border/80 hover:border-[var(--brand-accent)]/40 flex min-h-28 flex-col items-center justify-center gap-3 rounded-2xl border px-3 py-5 text-center transition-all duration-200 hover:-translate-y-0.5'
            >
              <span
                aria-hidden='true'
                className='bg-muted/80 border-border/50 flex size-11 items-center justify-center rounded-xl border'
              >
                {getLobeIcon(tool.icon, 24)}
              </span>
              <span className='text-muted-foreground text-xs font-medium'>
                {tool.name}
              </span>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}

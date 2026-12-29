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

import { ConnectionExamples } from './connection-examples'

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
    <section id='quick-connect' className='scroll-mt-20'>
      <div className='mx-auto grid max-w-[1280px] items-center gap-9 px-5 py-14 sm:px-8 lg:grid-cols-2 lg:gap-16 lg:py-20'>
        <div className='min-w-0'>
          <h2
            id='quick-connect-heading'
            className='display-heading text-3xl leading-tight text-balance sm:text-[2.5rem]'
          >
            {t('Popular tools, ready to connect')}
            <span className='gateway-stop' aria-hidden='true' />
          </h2>
          <p className='text-muted-foreground mt-4 max-w-md text-base leading-relaxed'>
            {t(
              'For tools that support a custom OpenAI endpoint, paste the base URL and your API key, then choose a compatible model.'
            )}
          </p>
          <ul
            aria-labelledby='quick-connect-heading'
            className='mt-7 grid grid-cols-2 gap-x-3 gap-y-4 sm:grid-cols-4'
          >
            {QUICK_CONNECT_TOOLS.map((tool) => (
              <li
                key={tool.name}
                className='text-foreground/85 flex min-w-0 items-center gap-2 text-xs font-medium wrap-anywhere sm:text-[13px]'
              >
                <span
                  aria-hidden='true'
                  className='bg-card grid size-8 shrink-0 place-items-center rounded-lg border shadow-xs'
                >
                  {getLobeIcon(tool.icon, 21)}
                </span>
                {tool.name}
              </li>
            ))}
          </ul>
        </div>
        <ConnectionExamples />
      </div>
    </section>
  )
}

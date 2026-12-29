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
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

beforeEach(() => {
  vi.resetModules()
  // The global test setup has already initialized its singleton with lng: 'en'.
  // Use a fresh real instance so detection runs as it would on a first visit.
  vi.doMock('i18next', async (importOriginal) => {
    const library = await importOriginal<typeof import('i18next')>()
    return { ...library, default: library.createInstance() }
  })
})

afterEach(() => {
  vi.doUnmock('i18next')
  vi.doUnmock('../locales/fr.json')
  localStorage.removeItem('i18nextLng')
  document.documentElement.lang = 'en'
})

it('opens the saved locale, loads additional languages only when selected and keeps the HTML language in sync', async () => {
  localStorage.setItem('i18nextLng', 'zh-TW')
  const { default: i18n, languageReady } = await import('../config')
  await languageReady
  expect(i18n.t('Unified AI gateway')).toBe('統一 AI 閘道')
  expect(document.documentElement.lang).toBe('zh-TW')
  expect(i18n.hasResourceBundle('fr', 'translation')).toBe(false)

  for (const [code, tag, title] of [
    ['zhCN', 'zh-CN', '统一 AI 网关'],
    ['en', 'en', 'Unified AI gateway'],
    ['fr', 'fr', 'Passerelle IA unifiée'],
    ['ru', 'ru', 'Единый ИИ-шлюз'],
    ['ja', 'ja', '統合 AI ゲートウェイ'],
    ['vi', 'vi', 'Cổng AI hợp nhất'],
    ['zhTW', 'zh-TW', '統一 AI 閘道'],
  ]) {
    await i18n.changeLanguage(code)
    expect(i18n.t('Unified AI gateway')).toBe(title)
    expect(document.documentElement.lang).toBe(tag)
  }
})

it('keeps the most recent choice when switching back before another language finishes loading', async () => {
  localStorage.setItem('i18nextLng', 'zhCN')
  const { default: i18n, languageReady } = await import('../config')
  await languageReady
  expect(i18n.t('Unified AI gateway')).toBe('统一 AI 网关')
  const switching = i18n.changeLanguage('ja')
  await i18n.changeLanguage('en')
  await switching
  expect(i18n.t('Unified AI gateway')).toBe('Unified AI gateway')
  expect(document.documentElement.lang).toBe('en')
  expect(localStorage.getItem('i18nextLng')).toBe('en')
})

it('opens the site in English if a requested language chunk fails and still allows another language', async () => {
  vi.doMock('../locales/fr.json', () => {
    throw new Error('Language file unavailable')
  })
  localStorage.setItem('i18nextLng', 'fr')
  const { default: i18n, languageReady } = await import('../config')
  await languageReady
  expect(i18n.t('Unified AI gateway')).toBe('Unified AI gateway')
  expect(document.documentElement.lang).toBe('en')
  await i18n.changeLanguage('zhCN')
  expect(i18n.t('Unified AI gateway')).toBe('统一 AI 网关')
})

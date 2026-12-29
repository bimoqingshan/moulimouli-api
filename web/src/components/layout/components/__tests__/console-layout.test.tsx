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
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { SidebarProvider } from '@/components/ui/sidebar'

import { NavGroup } from '../nav-group'
import { PageFooterPortal } from '../page-footer'
import { SectionPageLayout } from '../section-page-layout'
import { TopNav } from '../top-nav'

it('keeps page actions and pagination outside the scroll area with a long heading', () => {
  const title = 'Dashboard'.repeat(20)
  render(
    <SectionPageLayout stackActionsOnMobile>
      <SectionPageLayout.Title>{title}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <a href='/keys'>Manage keys</a>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <p>Scrollable content</p>
        <PageFooterPortal>
          <span>Pagination</span>
        </PageFooterPortal>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
  const titleElement = screen.getByRole('heading', { name: title, level: 1 })
  expect(titleElement).toHaveClass('wrap-anywhere')
  const content = screen.getByText('Scrollable content').parentElement
  expect(content).toHaveClass('overflow-auto', 'min-h-0')
  expect(content).not.toContainElement(titleElement)
  expect(content).not.toContainElement(
    screen.getByRole('link', { name: 'Manage keys' })
  )
  expect(content).not.toContainElement(screen.getByText('Pagination'))
})

it('names each sidebar group and keeps active destinations discoverable by keyboard', async () => {
  const user = userEvent.setup()
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const root = createRootRoute({
    component: () => (
      <SidebarProvider>
        <NavGroup
          title='Workspace'
          items={[
            { title: 'Usage', url: '/usage-logs' },
            {
              title: 'Manage',
              items: [
                { title: 'Channels', url: '/channels' },
                { title: 'Models', url: '/models' },
              ],
            },
          ]}
        />
      </SidebarProvider>
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren(
      ['/channels', '/models', '/usage-logs'].map((path) =>
        createRoute({ getParentRoute: () => root, path })
      )
    ),
    history: createMemoryHistory({ initialEntries: ['/channels'] }),
  })
  render(<RouterProvider router={router} />)
  const group = within(await screen.findByRole('group', { name: 'Workspace' }))
  const trigger = group.getByRole('button', { name: 'Manage' })
  expect(trigger).toHaveAttribute('aria-expanded', 'true')
  expect(group.getByRole('link', { name: 'Channels' })).toHaveAttribute(
    'aria-current',
    'page'
  )
  expect(group.getByRole('link', { name: 'Models' })).not.toHaveAttribute(
    'aria-current'
  )
  trigger.focus()
  await user.keyboard('{Enter}')
  expect(trigger).toHaveAttribute('aria-expanded', 'false')
  await user.keyboard('{Enter}{Tab}')
  expect(group.getByRole('link', { name: 'Channels' })).toHaveFocus()
})

it('identifies the console section in both header layouts and lets Escape return to the menu trigger', async () => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  const user = userEvent.setup()
  const root = createRootRoute({
    component: () => (
      <TopNav
        links={[
          { href: '/', title: 'Home' },
          { href: '/dashboard', title: 'Console', isActive: true },
          { href: 'https://example.org/help', title: 'Help', external: true },
        ]}
      />
    ),
  })
  const router = createRouter({
    routeTree: root.addChildren(
      ['/keys', '/dashboard'].map((path) =>
        createRoute({ getParentRoute: () => root, path })
      )
    ),
    history: createMemoryHistory({ initialEntries: ['/keys'] }),
  })
  render(<RouterProvider router={router} />)
  const nav = within(
    await screen.findByRole('navigation', { name: 'Header navigation' })
  )
  expect(nav.getByRole('link', { current: 'location' })).toHaveAccessibleName(
    'Console'
  )
  expect(nav.getByRole('link', { name: 'Home' })).not.toHaveAttribute(
    'aria-current'
  )
  expect(nav.getByRole('link', { name: 'Help' })).toHaveAttribute(
    'rel',
    'noopener noreferrer'
  )
  const trigger = screen.getByRole('button', { name: 'Header navigation' })
  trigger.focus()
  await user.keyboard('{Enter}')
  expect(
    await screen.findByRole('menuitem', { name: 'Console' })
  ).toHaveAttribute('aria-current', 'location')
  await user.keyboard('{Escape}')
  expect(trigger).toHaveFocus()
})

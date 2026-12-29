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
import { getCoreRowModel, useReactTable } from '@tanstack/react-table'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'

import { Button } from '@/components/ui/button'

import { MobileCardList } from '../../layout/mobile-card-list'
import { DataTableBulkActions } from '../../toolbar/bulk-actions'
import { DataTableView } from '../data-table-view'

function Fixture(props: { data: { name: string }[]; showDetails?: boolean }) {
  const table = useReactTable({
    data: props.data,
    columns: [{ accessorKey: 'name' }, { id: 'details', header: 'Details' }],
    state: { columnVisibility: { details: !!props.showDetails } },
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <DataTableView
      table={table}
      emptyTitle='No keys'
      pinnedColumns={[{ columnId: 'name', side: 'left' }]}
    />
  )
}

it('uses the same hover surface for empty rows, data rows and pinned cells', () => {
  const { rerender } = render(<Fixture data={[]} />)
  const hover = 'hover:[background-color:var(--table-row-hover)]'
  expect(screen.getByRole('row', { name: /No keys/ })).toHaveClass(hover)

  expect(screen.getByRole('cell', { name: /No keys/ })).toHaveAttribute(
    'colspan',
    '1'
  )
  rerender(<Fixture data={[]} showDetails />)
  expect(screen.getByRole('cell', { name: /No keys/ })).toHaveAttribute(
    'colspan',
    '2'
  )

  rerender(<Fixture data={[{ name: 'Demo' }]} />)
  expect(screen.getByRole('row', { name: 'Demo' })).toHaveClass(hover)
  expect(screen.getByRole('cell', { name: 'Demo' })).toHaveClass(
    `group-${hover}`
  )
})

function MobileFixture() {
  const table = useReactTable({
    data: [{ name: 'First' }, { name: 'Second' }],
    columns: [{ accessorKey: 'name', header: 'Name' }],
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <>
      <MobileCardList table={table} enableRowSelection />
      <DataTableBulkActions table={table} entityName='record'>
        <Button>Export</Button>
      </DataTableBulkActions>
    </>
  )
}

it('keeps mobile card selection and the keyboard-accessible bulk toolbar in sync', async () => {
  const user = userEvent.setup()
  render(<MobileFixture />)
  const first = screen.getByRole('checkbox', { name: 'Select row 1' })
  const firstCard = first.closest('[data-slot="data-table-card"]')
  const secondCard = screen
    .getByText('Second')
    .closest('[data-slot="data-table-card"]')
  expect(screen.queryByRole('toolbar')).not.toBeInTheDocument()

  await user.click(first)
  expect(firstCard).toHaveAttribute('data-state', 'selected')
  expect(secondCard).not.toHaveAttribute('data-state', 'selected')
  await user.click(screen.getByRole('checkbox', { name: 'Select all' }))
  expect(secondCard).toHaveAttribute('data-state', 'selected')
  expect(screen.getByRole('toolbar')).toHaveAccessibleName(
    'Bulk actions for 2 selected records'
  )

  screen.getByRole('button', { name: 'Clear selection' }).focus()
  await user.keyboard('{ArrowRight}')
  expect(screen.getByRole('button', { name: 'Export' })).toHaveFocus()
  await user.keyboard('{Escape}')
  expect(screen.queryByRole('toolbar')).not.toBeInTheDocument()
  expect(first).not.toBeChecked()
  expect(firstCard).not.toHaveAttribute('data-state', 'selected')
  expect(secondCard).not.toHaveAttribute('data-state', 'selected')
})

it('only takes keyboard focus while the data viewport overflows', () => {
  let resize = () => {}
  class Observer {
    constructor(callback: () => void) {
      resize = callback
    }
    observe() {}
    disconnect() {}
  }
  vi.stubGlobal('ResizeObserver', Observer)
  try {
    const { getByRole, unmount } = render(
      <Fixture data={[{ name: 'Short' }]} />
    )
    const viewport = getByRole('table').parentElement
    if (!viewport) throw new Error('Missing table viewport')
    Object.defineProperty(viewport, 'clientWidth', { value: 300 })
    Object.defineProperty(viewport, 'scrollWidth', {
      value: 500,
      configurable: true,
    })
    act(() => resize())
    expect(viewport).toHaveAttribute('tabindex', '0')
    Object.defineProperty(viewport, 'scrollWidth', { value: 300 })
    act(() => resize())
    expect(viewport).not.toHaveAttribute('tabindex')
    unmount()
  } finally {
    vi.unstubAllGlobals()
  }
})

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
import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'

import { DataTableCardGrid } from '../../layout/card-grid'
import { MobileCardList } from '../../layout/mobile-card-list'
import { DataTableView } from '../data-table-view'

function EmptyTable(props: {
  view: 'table' | 'cards' | 'mobile'
  customIcon?: boolean
}) {
  const table = useReactTable({
    data: [],
    columns: [{ accessorKey: 'name' }],
    getCoreRowModel: getCoreRowModel(),
  })
  const shared = {
    table,
    emptyTitle: 'No channels',
    emptyDescription: 'Adjust filters',
  }
  if (props.view === 'mobile') return <MobileCardList {...shared} />
  if (props.view === 'cards') return <DataTableCardGrid {...shared} />
  return (
    <DataTableView
      {...shared}
      emptyIcon={props.customIcon ? <span>Custom icon</span> : undefined}
      emptyAction={<a href='/channels'>Channels</a>}
    />
  )
}

it.each(['table', 'cards', 'mobile'] as const)(
  'shows a decorative illustration without hiding the message in empty %s view',
  (view) => {
    render(<EmptyTable view={view} />)
    expect(screen.getByAltText('')).toBeVisible()
    expect(screen.getByText('No channels')).toBeVisible()
    expect(screen.getByText('Adjust filters')).toHaveClass('wrap-anywhere')
  }
)

it('retains a custom table icon and the action while allowing the message to wrap', () => {
  render(<EmptyTable view='table' customIcon />)
  expect(screen.getByRole('cell')).toHaveClass('whitespace-normal')
  expect(
    screen.getByText('No channels').closest('[data-slot=empty]')
  ).toHaveClass('sticky', 'start-0', 'max-w-[100cqi]')
  expect(screen.getByText('Custom icon')).toBeVisible()
  expect(screen.queryByAltText('')).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Channels' })).toHaveAttribute(
    'href',
    '/channels'
  )
})

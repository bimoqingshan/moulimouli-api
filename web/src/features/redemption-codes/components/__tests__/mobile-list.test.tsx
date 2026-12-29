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

import type { Redemption } from '../../types'
import { RedemptionsMobileList } from '../redemptions-mobile-list'

function EmptyList(props: { loading: boolean }) {
  const table = useReactTable<Redemption>({
    data: [],
    columns: [{ accessorKey: 'name' }],
    getCoreRowModel: getCoreRowModel(),
  })
  return <RedemptionsMobileList table={table} isLoading={props.loading} />
}

it('only shows the illustrated creation hint once an empty redemption list has finished loading', () => {
  const { rerender } = render(<EmptyList loading />)
  expect(screen.queryByAltText('')).not.toBeInTheDocument()
  expect(
    screen.queryByText('No Redemption Codes Found')
  ).not.toBeInTheDocument()
  rerender(<EmptyList loading={false} />)
  expect(screen.getByAltText('')).toBeVisible()
  expect(screen.getByText('No Redemption Codes Found')).toBeVisible()
  expect(screen.getByText(/Create your first redemption code/)).toBeVisible()
})

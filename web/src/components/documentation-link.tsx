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
import type { ReactNode } from 'react'

/** Only the built-in API reference understands the operation search parameter. */
export function DocumentationLink(props: {
  href: string
  operation?: string
  className?: string
  children: ReactNode
}) {
  if (props.href === '/docs') {
    return (
      <Link
        to='/docs'
        search={{ operation: props.operation }}
        className={props.className}
      >
        {props.children}
      </Link>
    )
  }

  return (
    <a
      href={props.href}
      target='_blank'
      rel='noopener noreferrer'
      className={props.className}
    >
      {props.children}
    </a>
  )
}

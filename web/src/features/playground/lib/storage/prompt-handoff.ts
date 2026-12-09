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
// Keep the draft in the current tab's JS session, out of URLs and storage.
// A new page load starts with an empty handoff.
let pendingHomePrompt = ''

export function setPendingHomePrompt(prompt: string): void {
  pendingHomePrompt = prompt
}

export function getPendingHomePrompt(): string {
  return pendingHomePrompt
}

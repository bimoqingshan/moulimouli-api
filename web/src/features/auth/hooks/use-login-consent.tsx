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
import { useEffect, useState } from 'react'

import { LegalConsent, LoginConsentDialog } from '../components/legal-consent'
import type { SystemStatus } from '../types'

export function useLoginConsent(status: SystemStatus | null) {
  const [agreed, setAgreed] = useState(false)
  const [pendingLogin, setPendingLogin] = useState<(() => void) | null>(null)
  const needsConsent =
    !agreed &&
    Boolean(status?.user_agreement_enabled || status?.privacy_policy_enabled)

  useEffect(() => {
    setAgreed(false)
  }, [status?.user_agreement_enabled, status?.privacy_policy_enabled])

  function runWithConsent(login: () => void) {
    if (needsConsent) {
      setPendingLogin(() => login)
      return
    }
    login()
  }

  return {
    needsConsent,
    runWithConsent,
    field: (
      <LegalConsent
        status={status}
        checked={agreed}
        onCheckedChange={setAgreed}
        className='mt-1'
      />
    ),
    dialog: (
      <LoginConsentDialog
        status={status}
        open={pendingLogin !== null}
        onCancel={() => setPendingLogin(null)}
        onAgree={() => {
          setAgreed(true)
          setPendingLogin(null)
          pendingLogin?.()
        }}
      />
    ),
  }
}

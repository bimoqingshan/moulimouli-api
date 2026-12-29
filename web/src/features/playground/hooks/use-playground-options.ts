import { useQuery } from '@tanstack/react-query'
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
import { useRef, useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { handleServerError } from '@/lib/handle-server-error'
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

import { getUserModels } from '../api'
import { DEFAULT_GROUP } from '../constants'
import { getModelFallback, getOptionLoadErrorMessage } from '../lib'
import type { ModelOption, PlaygroundConfig } from '../types'

type UsePlaygroundOptionsParams = {
  currentModel: string
  requestedModel?: string
  setModels: (models: ModelOption[]) => void
  updateConfig: <K extends keyof PlaygroundConfig>(
    key: K,
    value: PlaygroundConfig[K]
  ) => void
}

export function usePlaygroundOptions({
  currentModel,
  setModels,
  requestedModel,
  updateConfig,
}: UsePlaygroundOptionsParams) {
  const { t } = useTranslation()
  const appliedModel = useRef<string | undefined>(undefined)

  const {
    data: modelsData,
    error: modelsError,
    isError: isModelsError,
    isLoading: isLoadingModels,
  } = useQuery({
    queryKey: ['playground-models', DEFAULT_GROUP],
    queryFn: getUserModels,
  })

  useEffect(() => {
    if (!isModelsError) return

    handleServerError(
      modelsError,
      getOptionLoadErrorMessage(
        modelsError,
        t('Failed to load playground models')
      )
    )
  }, [isModelsError, modelsError, t])

  useEffect(() => {
    if (!modelsData) return

    setModels(modelsData)
    if (
      requestedModel &&
      appliedModel.current !== requestedModel &&
      modelsData.some((m) => m.value === requestedModel)
    ) {
      appliedModel.current = requestedModel
      updateConfig('model', requestedModel)
      return
    }
    const fallback = getModelFallback(modelsData, currentModel)

    if (fallback !== null) updateConfig('model', fallback)
  }, [modelsData, currentModel, setModels, updateConfig, requestedModel])

  return {
    isLoadingModels,
  }
}

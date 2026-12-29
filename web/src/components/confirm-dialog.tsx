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
import { CircleHelp, TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { IconBadge } from '@/components/ui/icon-badge'
import { Spinner } from '@/components/ui/spinner'
import { cn } from '@/lib/utils'

type ConfirmDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: React.ReactNode
  disabled?: boolean
  desc: React.JSX.Element | string
  cancelBtnText?: string
  confirmText?: React.ReactNode
  destructive?: boolean
  handleConfirm: () => void
  isLoading?: boolean
  className?: string
  headerClassName?: string
  footerClassName?: string
  confirmClassName?: string
  children?: React.ReactNode
  finalFocus?: React.ComponentProps<typeof AlertDialogContent>['finalFocus']
}

export function ConfirmDialog(props: ConfirmDialogProps) {
  const { t } = useTranslation()
  const {
    title,
    desc,
    children,
    className,
    headerClassName,
    footerClassName,
    confirmClassName,
    confirmText,
    cancelBtnText,
    destructive,
    isLoading,
    disabled = false,
    handleConfirm,
    finalFocus,
    ...actions
  } = props
  const StatusIcon = destructive ? TriangleAlert : CircleHelp
  return (
    <AlertDialog {...actions}>
      <AlertDialogContent className={cn(className)} finalFocus={finalFocus}>
        <AlertDialogHeader className={cn('text-start', headerClassName)}>
          <AlertDialogTitle className='flex max-w-full items-center gap-2.5 text-start'>
            <IconBadge
              tone={destructive ? 'destructive' : 'neutral'}
              size='title'
              className={
                destructive
                  ? undefined
                  : 'bg-brand-accent-wash text-brand-accent-ink'
              }
            >
              <StatusIcon />
            </IconBadge>
            <span className='min-w-0 wrap-anywhere'>{title}</span>
          </AlertDialogTitle>
          <AlertDialogDescription render={<div />}>
            {desc}
          </AlertDialogDescription>
        </AlertDialogHeader>
        {children}
        <AlertDialogFooter className={footerClassName}>
          <AlertDialogCancel disabled={isLoading}>
            {cancelBtnText ?? t('Cancel')}
          </AlertDialogCancel>
          <Button
            className={confirmClassName}
            variant={destructive ? 'destructive' : 'default'}
            onClick={handleConfirm}
            disabled={disabled || isLoading}
            aria-busy={isLoading}
          >
            {isLoading && <Spinner aria-hidden />}
            {confirmText ?? t('Continue')}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

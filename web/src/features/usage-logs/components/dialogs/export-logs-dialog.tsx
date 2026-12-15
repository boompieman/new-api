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
import { Csv02Icon, InformationCircleIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { DateTimePicker } from '@/components/datetime-picker'
import { Dialog } from '@/components/dialog'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldTitle,
} from '@/components/ui/field'
import { Spinner } from '@/components/ui/spinner'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { useStatus } from '@/hooks/use-status'
import dayjs from '@/lib/dayjs'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { exportUsageLogs } from '../../api'
import {
  getExportPresetRange,
  validateExportRange,
  type ExportRangePreset,
} from '../../lib/export'
import { buildApiParams, getDefaultTimeRange } from '../../lib/utils'

interface ExportLogsDialogProps {
  isAdmin: boolean
  searchParams: Record<string, unknown>
}

const EXPORT_PRESETS: Array<{
  value: ExportRangePreset
  label: string
}> = [
  { value: 'day', label: 'Day' },
  { value: 'week', label: 'Week' },
  { value: 'month', label: 'Month' },
  { value: 'custom', label: 'Custom' },
]

export function ExportLogsDialog(props: ExportLogsDialogProps) {
  const { t } = useTranslation()
  const { status } = useStatus()
  const role = useAuthStore((state) => state.auth.user?.role ?? ROLE.GUEST)
  const rangeLabelId = useId()
  const startTimeId = useId()
  const endTimeId = useId()
  const initialRange = getDefaultTimeRange()
  const [open, setOpen] = useState(false)
  const [preset, setPreset] = useState<ExportRangePreset>('custom')
  const [startTime, setStartTime] = useState<Date | undefined>(
    initialRange.start
  )
  const [endTime, setEndTime] = useState<Date | undefined>(initialRange.end)
  const [rangeError, setRangeError] = useState<string | null>(null)
  const [exporting, setExporting] = useState(false)

  const [openedAt, setOpenedAt] = useState(Date.now)
  const maxDays = status?.log_max_range_days || 365
  const exceedsRange =
    startTime &&
    endTime &&
    Math.min(endTime.getTime(), openedAt) - startTime.getTime() >
      maxDays * 86400000
  const exportError =
    rangeError ||
    (exceedsRange
      ? t('The time range cannot exceed {{days}} days', { days: maxDays })
      : null)

  if (
    !props.isAdmin &&
    role < ROLE.ADMIN &&
    status?.log_export_enabled === false
  ) {
    return null
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (exporting && !nextOpen) return
    if (nextOpen) {
      setOpenedAt(Date.now())
      const fallbackRange = getDefaultTimeRange()
      setStartTime(
        typeof props.searchParams.startTime === 'number'
          ? new Date(props.searchParams.startTime)
          : fallbackRange.start
      )
      setEndTime(
        typeof props.searchParams.endTime === 'number'
          ? new Date(props.searchParams.endTime)
          : fallbackRange.end
      )
      setPreset('custom')
      setRangeError(null)
    }
    setOpen(nextOpen)
  }

  const handlePresetChange = (values: unknown[]) => {
    const nextPreset = values[0]
    if (
      nextPreset !== 'day' &&
      nextPreset !== 'week' &&
      nextPreset !== 'month' &&
      nextPreset !== 'custom'
    ) {
      return
    }

    setPreset(nextPreset)
    setRangeError(null)
    if (nextPreset !== 'custom') {
      const range = getExportPresetRange(nextPreset)
      setStartTime(range.start)
      setEndTime(range.end)
    }
  }

  const handleExport = async () => {
    if (exceedsRange) return
    if (!startTime || !endTime) {
      setRangeError(t('Select both start and end times.'))
      return
    }
    const validation = validateExportRange(startTime, endTime)
    if (validation === 'invalid-order') {
      setRangeError(t('Start time must be before end time.'))
      return
    }

    setRangeError(null)
    setExporting(true)

    try {
      const exportSearchParams = {
        ...props.searchParams,
        startTime: startTime.getTime(),
        endTime: endTime.getTime(),
      }
      const params = buildApiParams({
        page: 1,
        pageSize: 100,
        searchParams: exportSearchParams,
        isAdmin: props.isAdmin,
      })
      const blob = await exportUsageLogs(
        { ...params, p: undefined, page_size: undefined },
        props.isAdmin
      )
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = `usage-logs-${dayjs(startTime).format('YYYYMMDD-HHmm')}-${dayjs(endTime).format('YYYYMMDD-HHmm')}.csv`
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      URL.revokeObjectURL(url)

      toast.success(t('Usage logs exported.'))
      setOpen(false)
    } catch (error) {
      handleServerError(error, t('Failed to export logs.'))
    } finally {
      setExporting(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={handleOpenChange}
      trigger={
        <Button variant='outline' size='sm' aria-label={t('Export CSV')}>
          <HugeiconsIcon
            icon={Csv02Icon}
            strokeWidth={2}
            data-icon='inline-start'
          />
          <span className='hidden sm:inline'>{t('Export CSV')}</span>
        </Button>
      }
      title={t('Export usage logs')}
      description={t(
        'Choose a preset or custom date range. Current log filters are also applied.'
      )}
      contentClassName='sm:max-w-lg'
      showCloseButton={!exporting}
      footer={
        <>
          <Button
            type='button'
            variant='outline'
            onClick={() => setOpen(false)}
            disabled={exporting}
          >
            {t('Cancel')}
          </Button>
          <Button
            type='button'
            onClick={() => void handleExport()}
            disabled={exporting || !!exportError}
          >
            {exporting ? (
              <Spinner data-icon='inline-start' />
            ) : (
              <HugeiconsIcon
                icon={Csv02Icon}
                strokeWidth={2}
                data-icon='inline-start'
              />
            )}
            {exporting ? t('Exporting...') : t('Export CSV')}
          </Button>
        </>
      }
    >
      <FieldGroup>
        <Field>
          <FieldTitle id={rangeLabelId}>{t('Quick Range')}</FieldTitle>
          <ToggleGroup
            value={[preset]}
            onValueChange={handlePresetChange}
            variant='outline'
            spacing={2}
            aria-labelledby={rangeLabelId}
            className='grid w-full grid-cols-2 sm:grid-cols-4'
          >
            {EXPORT_PRESETS.map((option) => (
              <ToggleGroupItem key={option.value} value={option.value}>
                {t(option.label)}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </Field>

        <Field data-invalid={exportError != null}>
          <FieldLabel htmlFor={startTimeId}>{t('Start Time')}</FieldLabel>
          <DateTimePicker
            triggerId={startTimeId}
            value={startTime}
            ariaInvalid={exportError != null}
            onChange={(date) => {
              setStartTime(date)
              setPreset('custom')
              setRangeError(null)
            }}
            placeholder={t('Select start time')}
          />
        </Field>

        <Field data-invalid={exportError != null}>
          <FieldLabel htmlFor={endTimeId}>{t('End Time')}</FieldLabel>
          <DateTimePicker
            triggerId={endTimeId}
            value={endTime}
            ariaInvalid={exportError != null}
            onChange={(date) => {
              setEndTime(date)
              setPreset('custom')
              setRangeError(null)
            }}
            placeholder={t('Select end time')}
          />
          <FieldError>{exportError}</FieldError>
        </Field>

        <Alert>
          <HugeiconsIcon icon={InformationCircleIcon} strokeWidth={2} />
          <AlertDescription>
            {t('The CSV may contain sensitive log data. Store it securely.')}
          </AlertDescription>
        </Alert>

        {exporting && (
          <div
            role='status'
            className='text-muted-foreground flex items-center gap-2 text-sm'
          >
            <Spinner />
            {t('Preparing export...')}
          </div>
        )}
      </FieldGroup>
    </Dialog>
  )
}

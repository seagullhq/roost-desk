// the common frequencies of a schedule, and their cron expression
export type Frequency = {
  every: 'minutes' | 'hours' | 'day' | 'week' | 'month' | 'custom'
  minutes: string
  hours: string
  time: string // HH:MM
  weekday: string // 0: Sunday
  day: string // of the month
  cron: string // custom
}

export const defaultFrequency: Frequency = { every: 'day', minutes: '15', hours: '6', time: '03:00', weekday: '0', day: '1', cron: '0 3 * * *' }

export const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

export function toCron(f: Frequency): string {
  const [hour, minute] = f.time.split(':').map(Number)
  switch (f.every) {
    case 'minutes': return `${f.minutes === '1' ? '*' : `*/${f.minutes}`} * * * *`
    case 'hours': return `0 ${f.hours === '1' ? '*' : `*/${f.hours}`} * * *`
    case 'day': return `${minute} ${hour} * * *`
    case 'week': return `${minute} ${hour} * * ${f.weekday}`
    case 'month': return `${minute} ${hour} ${f.day} * *`
    case 'custom': return f.cron.trim()
  }
}

// an expression that is not one of the common ones stays custom
export function fromCron(cron: string): Frequency {
  const base = { ...defaultFrequency, cron }
  const minutes = cron.match(/^(\*|\*\/(5|10|15|30)) \* \* \* \*$/)
  if (minutes) return { ...base, every: 'minutes', minutes: minutes[2] ?? '1' }
  const hours = cron.match(/^0 (\*|\*\/(2|3|4|6|8|12)) \* \* \*$/)
  if (hours) return { ...base, every: 'hours', hours: hours[2] ?? '1' }
  const at = cron.match(/^([0-5]?\d) (1?\d|2[0-3]) (\*|[1-9]|[12]\d|3[01]) \* (\*|[0-6])$/)
  if (!at || (at[3] !== '*' && at[4] !== '*')) return { ...base, every: 'custom' }
  const time = `${at[2].padStart(2, '0')}:${at[1].padStart(2, '0')}`
  if (at[3] !== '*') return { ...base, every: 'month', time, day: at[3] }
  if (at[4] !== '*') return { ...base, every: 'week', time, weekday: at[4] }
  return { ...base, every: 'day', time }
}

export function describe(cron: string): string {
  const f = fromCron(cron)
  switch (f.every) {
    case 'minutes': return f.minutes === '1' ? 'Every minute' : `Every ${f.minutes} minutes`
    case 'hours': return f.hours === '1' ? 'Every hour' : `Every ${f.hours} hours`
    case 'day': return `Every day at ${f.time}`
    case 'week': return `Every ${weekdays[Number(f.weekday)]} at ${f.time}`
    case 'month': return `Day ${f.day} of every month at ${f.time}`
    case 'custom': return `Custom: ${cron}`
  }
}

// why the chosen frequency can't be saved; empty if it can
export function frequencyProblem(f: Frequency) {
  if ((f.every === 'day' || f.every === 'week' || f.every === 'month') && !f.time) return 'Enter a time.'
  if (f.every === 'custom' && f.cron.trim().split(/\s+/).length !== 5) return 'A cron expression has five fields.'
  return ''
}

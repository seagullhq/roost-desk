import { expect, it } from 'vitest'
import { fromCron, toCron } from './frequency'

it('rebuilds the same expression from a stored schedule', () => {
  for (const [cron, every] of [
    ['0 * * * *', 'hours'], ['0 */6 * * *', 'hours'], ['30 3 * * *', 'day'], ['5 23 * * 1', 'week'],
    ['0 4 15 * *', 'month'], ['*/15 * * * *', 'minutes'], ['* * * * *', 'minutes'], ['*/7 * * * *', 'custom'], ['0 4 1 * 1', 'custom'], ['0 4 * 2 *', 'custom'],
  ]) {
    expect(fromCron(cron).every).toBe(every)
    expect(toCron(fromCron(cron))).toBe(cron)
  }
})

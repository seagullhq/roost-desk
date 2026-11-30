import { useState } from 'react'
import { Monitor, Moon, Sun } from 'lucide-react'
import { readTheme, saveTheme, themes } from '@/lib/theme'
import { Button } from '@/components/ui/button'

const looks = { system: { icon: Monitor, name: 'system' }, light: { icon: Sun, name: 'light' }, dark: { icon: Moon, name: 'dark' } }

// each press goes to the next theme
export function ThemeButton() {
  const [theme, setTheme] = useState(readTheme)
  const next = themes[(themes.indexOf(theme) + 1) % themes.length]
  const Icon = looks[theme].icon
  const label = `Theme: ${looks[theme].name}. Switch to ${looks[next].name}`
  return (
    <Button aria-label={label} title={label} onClick={() => { saveTheme(next); setTheme(next) }}>
      <Icon size={17} aria-hidden="true" />
    </Button>
  )
}

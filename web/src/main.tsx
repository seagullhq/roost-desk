import { createRoot } from 'react-dom/client'
import App from '@/app/app'
import { AuthGate } from '@/app/auth-gate'
import { initTheme } from '@/lib/theme'
import './index.css'

initTheme()

createRoot(document.getElementById('root')!).render(
  <AuthGate>
    <App />
  </AuthGate>,
)

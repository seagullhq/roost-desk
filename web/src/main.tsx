import { createRoot } from 'react-dom/client'
import App from '@/app/app'
import { AuthGate } from '@/app/auth-gate'
import './index.css'

createRoot(document.getElementById('root')!).render(
  <AuthGate>
    <App />
  </AuthGate>,
)

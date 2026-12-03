import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Link, Route, Routes } from 'react-router'
import { HealthPage } from './features/health/HealthPage'
import './index.css'

const queryClient = new QueryClient()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <main className="min-h-screen bg-slate-950 px-6 py-16 text-slate-50">
          <div className="mx-auto max-w-xl">
            <Routes>
              <Route index element={<HealthPage />} />
              <Route path="*" element={<Link to="/" className="underline">Return to marketplace</Link>} />
            </Routes>
          </div>
        </main>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)

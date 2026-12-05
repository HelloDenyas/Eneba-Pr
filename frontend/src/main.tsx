import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Route, Routes } from 'react-router'
import { Layout } from './components/Layout'
import { NotFound } from './components/Status'
import { HomePage } from './features/home/HomePage'
import { StorePage } from './features/store/StorePage'
import { ProductPage } from './features/products/ProductPage'
import { AuthPage } from './features/auth/AuthPage'
import { AccountPage, ProtectedRoute } from './features/auth/ProtectedRoute'
import { AuthProvider } from './features/auth/session'
import { CartPage } from './features/cart/CartPage'
import { CartProvider } from './features/cart/state'
import { CheckoutPage } from './features/orders/CheckoutPage'
import { OrderPage, OrdersPage } from './features/orders/OrdersPage'
import { ApiError } from './lib/api'
import './index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (count, error) => count < 1 && !(error instanceof ApiError && error.status < 500),
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <CartProvider>
        <AuthProvider>
          <BrowserRouter>
            <Routes>
              <Route element={<Layout />}>
                <Route index element={<HomePage />} />
                <Route path="store" element={<StorePage />} />
                <Route path="cart" element={<CartPage />} />
                <Route path="products/:slug" element={<ProductPage />} />
                <Route path="login" element={<AuthPage key="login" mode="login" />} />
                <Route path="register" element={<AuthPage key="register" mode="register" />} />
                <Route element={<ProtectedRoute />}>
                  <Route path="account" element={<AccountPage />} />
                  <Route path="checkout" element={<CheckoutPage />} />
                  <Route path="orders" element={<OrdersPage />} />
                  <Route path="orders/:id" element={<OrderPage />} />
                </Route>
                <Route path="*" element={<NotFound />} />
              </Route>
            </Routes>
          </BrowserRouter>
        </AuthProvider>
      </CartProvider>
    </QueryClientProvider>
  </StrictMode>,
)

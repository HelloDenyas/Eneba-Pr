import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import type { QuoteItem } from '../../lib/api'
import { addOffer, applyPrices, maxCartQuantity, parseCart } from './model'
import type { CartState } from './model'

const storageKey = 'keyframe-cart'

type CartViewState = CartState & { confirmation: HTMLButtonElement | null; shouldSave: boolean }

type Cart = CartState & {
  confirmation: HTMLButtonElement | null
  add: (offerId: number, price: number, available: number, trigger: HTMLButtonElement) => void
  dismissConfirmation: () => void
  setQuantity: (offerId: number, quantity: number) => void
  remove: (offerId: number) => void
  applyDecreases: (lines: QuoteItem[]) => void
  acceptIncrease: (line: QuoteItem) => void
}

const CartContext = createContext<Cart | null>(null)

export function CartProvider({ children }: { children: ReactNode }) {
  const [cart, setCart] = useState<CartViewState>(() => {
    try { return { items: parseCart(localStorage.getItem(storageKey)), reductions: {}, confirmation: null, shouldSave: false } }
    catch { return { items: [], reductions: {}, confirmation: null, shouldSave: false } }
  })
  const saved = useRef(cart.items)
  useEffect(() => {
    if (!cart.shouldSave || saved.current === cart.items) return
    try { localStorage.setItem(storageKey, JSON.stringify(cart.items)) }
    catch { /* The cart remains usable in this tab when storage is unavailable. */ }
    saved.current = cart.items
  }, [cart.items, cart.shouldSave])

  useEffect(() => {
    function sync(event: StorageEvent) {
      try {
        if (event.storageArea !== localStorage || (event.key !== storageKey && event.key !== null)) return
        // Read the latest value in case several edits arrived before this event was delivered.
        const items = parseCart(localStorage.getItem(storageKey))
        setCart((state) => {
          const previous = new Map(state.items.map((item) => [item.offerId, item.acceptedPriceCents]))
          const reductions: CartState['reductions'] = {}
          for (const { offerId, acceptedPriceCents } of items) {
            const oldPrice = previous.get(offerId)
            const reduction = state.reductions[offerId]
            if (oldPrice !== undefined && acceptedPriceCents < oldPrice) {
              reductions[offerId] = { from: oldPrice, to: acceptedPriceCents }
            } else if (reduction?.to === acceptedPriceCents) {
              reductions[offerId] = reduction
            }
          }
          return { ...state, items, reductions, shouldSave: false }
        })
      } catch { /* Storage may be disabled in this browser. */ }
    }
    window.addEventListener('storage', sync)
    return () => window.removeEventListener('storage', sync)
  }, [])

  const applyDecreases = useCallback((lines: QuoteItem[]) => {
    setCart((state) => {
      const updated = applyPrices(state, lines, false)
      return updated === state ? state : { ...state, ...updated, shouldSave: true }
    })
  }, [])

  return <CartContext.Provider value={{
    ...cart,
    add: (offerId, price, available, trigger) => setCart((state) => {
      const items = addOffer(state.items, offerId, price, available)
      return items === state.items ? state : { ...state, items, confirmation: trigger, shouldSave: true }
    }),
    dismissConfirmation: () => setCart((state) => ({ ...state, confirmation: null })),
    setQuantity: (offerId, quantity) => {
      if (!Number.isInteger(quantity) || quantity < 1 || quantity > maxCartQuantity) return
      setCart((state) => ({ ...state, shouldSave: true, items: state.items.map((item) => item.offerId === offerId ? { ...item, quantity } : item) }))
    },
    remove: (offerId) => setCart((state) => {
      const reductions = { ...state.reductions }
      delete reductions[offerId]
      return { ...state, shouldSave: true, items: state.items.filter((item) => item.offerId !== offerId), reductions }
    }),
    applyDecreases,
    acceptIncrease: (line) => setCart((state) => {
      const updated = applyPrices(state, [line], true)
      return updated === state ? state : { ...state, ...updated, shouldSave: true }
    }),
  }}>{children}</CartContext.Provider>
}

export function useCart() {
  const cart = useContext(CartContext)
  if (!cart) throw new Error('CartProvider is required.')
  return cart
}

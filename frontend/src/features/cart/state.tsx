import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import type { QuoteItem } from '../../lib/api'
import { addOffer, applyPrices, maxCartQuantity, readStoredCart, reconcilePurchase, sameCart } from './model'
import type { CartItem, CartState, StoredCart } from './model'

const storageKey = 'keyframe-cart'

type CartViewState = CartState & StoredCart & { confirmation: HTMLButtonElement | null }

type Cart = CartState & {
  confirmation: HTMLButtonElement | null
  add: (offerId: number, price: number, available: number, trigger: HTMLButtonElement) => Promise<boolean>
  dismissConfirmation: () => void
  setQuantity: (offerId: number, quantity: number) => void
  remove: (offerId: number) => void
  applyDecreases: (lines: QuoteItem[]) => void
  acceptIncrease: (line: QuoteItem) => void
  verifyPurchase: (items: CartItem[]) => Promise<boolean>
  finishPurchase: (orderId: number, items: CartItem[]) => Promise<void>
}

const CartContext = createContext<Cart | null>(null)

function mergeStored(state: CartViewState, stored: StoredCart): CartViewState {
  const previous = new Map(state.items.map((item) => [item.offerId, item.acceptedPriceCents]))
  const reductions: CartState['reductions'] = {}
  for (const { offerId, acceptedPriceCents } of stored.items) {
    const oldPrice = previous.get(offerId)
    const reduction = state.reductions[offerId]
    if (oldPrice !== undefined && acceptedPriceCents < oldPrice) reductions[offerId] = { from: oldPrice, to: acceptedPriceCents }
    else if (reduction?.to === acceptedPriceCents) reductions[offerId] = reduction
  }
  return { ...state, ...stored, reductions }
}

export function CartProvider({ children }: { children: ReactNode }) {
  const [cart, setCart] = useState<CartViewState>(() => {
    let stored: StoredCart = { items: [], appliedOrders: [] }
    try { stored = readStoredCart(localStorage.getItem(storageKey)) } catch { /* Storage can be disabled. */ }
    return { ...stored, reductions: {}, confirmation: null }
  })
  const current = useRef(cart)
  const localOnly = useRef(false)

  const publish = useCallback((next: CartViewState) => {
    current.current = next
    setCart(next)
  }, [])

  const updateCart = useCallback(async (change: (state: CartViewState) => CartViewState, durable = false) => {
    function update() {
      if (durable && localOnly.current) throw new Error('Cart storage is unavailable.')
      let state = current.current
      try {
        if (!localOnly.current) state = mergeStored(state, readStoredCart(localStorage.getItem(storageKey)))
      } catch {
        if (durable) throw new Error('Cart storage is unavailable.')
        localOnly.current = true
      }
      const next = change(state)
      if (!localOnly.current && (durable || next.items !== state.items || next.appliedOrders !== state.appliedOrders)) {
        try {
          // The order receipt and its quantity changes must survive together.
          localStorage.setItem(storageKey, JSON.stringify({ items: next.items, appliedOrders: next.appliedOrders }))
        } catch {
          if (durable) throw new Error('Could not save your cart.')
          localOnly.current = true
        }
      }
      if (!sameCart(current.current.items, next.items) ||
          current.current.appliedOrders.join(',') !== next.appliedOrders.join(',') ||
          current.current.confirmation !== next.confirmation) publish(next)
    }

    if (durable && (!navigator.locks || localOnly.current)) throw new Error('Checkout needs writable browser storage and Web Locks.')
    if (navigator.locks) await navigator.locks.request(storageKey, update)
    else update()
  }, [publish])

  useEffect(() => {
    function sync(event: StorageEvent) {
      try {
        if (localOnly.current || event.storageArea !== localStorage || (event.key !== storageKey && event.key !== null)) return
        // Read the latest value without writing the received state back to storage.
        publish(mergeStored(current.current, readStoredCart(localStorage.getItem(storageKey))))
      } catch { /* Storage can be disabled. */ }
    }
    window.addEventListener('storage', sync)
    return () => window.removeEventListener('storage', sync)
  }, [publish])

  const applyDecreases = useCallback((lines: QuoteItem[]) => {
    void updateCart((state) => ({ ...state, ...applyPrices(state, lines, false) }))
  }, [updateCart])

  return <CartContext.Provider value={{
    ...cart,
    add: async (offerId, price, available, trigger) => {
      let added = false
      await updateCart((state) => {
        const items = addOffer(state.items, offerId, price, available)
        added = items !== state.items
        return added ? { ...state, items, confirmation: trigger } : state
      })
      return added
    },
    dismissConfirmation: () => publish({ ...current.current, confirmation: null }),
    setQuantity: (offerId, quantity) => {
      if (!Number.isInteger(quantity) || quantity < 1 || quantity > maxCartQuantity) return
      void updateCart((state) => ({ ...state, items: state.items.map((item) => item.offerId === offerId ? { ...item, quantity } : item) }))
    },
    remove: (offerId) => {
      void updateCart((state) => ({ ...state, items: state.items.filter((item) => item.offerId !== offerId) }))
    },
    applyDecreases,
    acceptIncrease: (line) => { void updateCart((state) => ({ ...state, ...applyPrices(state, [line], true) })) },
    verifyPurchase: async (items) => {
      let matches = false
      await updateCart((state) => { matches = sameCart(items, state.items); return state }, true)
      return matches
    },
    finishPurchase: async (orderId, items) => {
      await updateCart((state) => mergeStored(state, reconcilePurchase(state, orderId, items)), true)
    },
  }}>{children}</CartContext.Provider>
}

export function useCart() {
  const cart = useContext(CartContext)
  if (!cart) throw new Error('CartProvider is required.')
  return cart
}

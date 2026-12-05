import type { CartQuote, QuoteItem } from '../../lib/api'

export const maxCartLines = 50
export const maxCartQuantity = 10

export type CartItem = { offerId: number; quantity: number; acceptedPriceCents: number }
export type CartState = { items: CartItem[]; reductions: Record<number, { from: number; to: number }> }

export function parseCart(raw: string | null): CartItem[] {
  try {
    const value: unknown = JSON.parse(raw ?? '[]')
    if (!Array.isArray(value)) return []
    const items: CartItem[] = []
    const seen = new Set<number>()
    for (const entry of value.slice(0, maxCartLines)) {
      if (!entry || typeof entry !== 'object') continue
      const { offerId, quantity, acceptedPriceCents } = entry
      if (!Number.isSafeInteger(offerId) || offerId < 1 || seen.has(offerId) ||
          !Number.isInteger(quantity) || quantity < 1 || quantity > maxCartQuantity ||
          !Number.isInteger(acceptedPriceCents) || acceptedPriceCents < 1 || acceptedPriceCents > 2_147_483_647) continue
      items.push({ offerId, quantity, acceptedPriceCents })
      seen.add(offerId)
    }
    return items
  } catch {
    return []
  }
}

export function addOffer(items: CartItem[], offerId: number, price: number, available: number): CartItem[] {
  const item = items.find((entry) => entry.offerId === offerId)
  if (available < 1) return items
  if (item) {
    if (item.quantity >= Math.min(maxCartQuantity, available)) return items
    return items.map((entry) => entry === item ? { ...entry, quantity: entry.quantity + 1 } : entry)
  }
  if (items.length >= maxCartLines) return items
  return [...items, { offerId, quantity: 1, acceptedPriceCents: price }]
}

export function applyPrices(state: CartState, lines: QuoteItem[], accepting: boolean): CartState {
  const current = new Map(lines.map((line) => [line.offerId, line]))
  const reductions = { ...state.reductions }
  let changed = false
  const items = state.items.map((item) => {
    const line = current.get(item.offerId)
    if (!line?.offer || line.quantity !== item.quantity) return item
    const price = line.offer.priceCents
    if (accepting ? Boolean(line.issue) || price <= item.acceptedPriceCents : price >= item.acceptedPriceCents) return item
    changed = true
    if (accepting) delete reductions[item.offerId]
    else reductions[item.offerId] = { from: item.acceptedPriceCents, to: price }
    return { ...item, acceptedPriceCents: price }
  })
  return changed ? { items, reductions } : state
}

export function cartIsReady(items: CartItem[], quote: CartQuote): boolean {
  return items.length > 0 && quote.canCheckout && items.length === quote.items.length && items.every((item, index) => {
    const line = quote.items[index]
    return line.offerId === item.offerId && line.quantity === item.quantity &&
      !line.issue && line.offer?.priceCents === item.acceptedPriceCents
  })
}

export type StoredCart = { items: CartItem[]; appliedOrders: number[] }

export function readStoredCart(raw: string | null): StoredCart {
  try {
    const value = JSON.parse(raw ?? '[]')
    if (Array.isArray(value)) return { items: parseCart(raw), appliedOrders: [] }
    const items = parseCart(JSON.stringify(value?.items))
    const appliedOrders: number[] = Array.isArray(value?.appliedOrders)
      ? [...new Set<number>(value.appliedOrders.filter((id: number) => Number.isSafeInteger(id) && id > 0))] : []
    return { items, appliedOrders }
  } catch {
    return { items: [], appliedOrders: [] }
  }
}

export function reconcilePurchase(cart: StoredCart, orderId: number, purchased: CartItem[]): StoredCart {
  if (cart.appliedOrders.includes(orderId)) return cart
  const quantities = new Map(purchased.map(({ offerId, quantity }) => [offerId, quantity]))
  const items = cart.items.flatMap((item) => {
    const purchasedQuantity = quantities.get(item.offerId)
    if (!purchasedQuantity) return [item]
    const quantity = item.quantity - purchasedQuantity
    return quantity > 0 ? [{ ...item, quantity }] : []
  })
  return { items, appliedOrders: [...cart.appliedOrders, orderId] }
}

export function sameCart(a: CartItem[], b: CartItem[]): boolean {
  return a.length === b.length && a.every((item, index) => {
    const other = b[index]
    return item.offerId === other.offerId && item.quantity === other.quantity && item.acceptedPriceCents === other.acceptedPriceCents
  })
}

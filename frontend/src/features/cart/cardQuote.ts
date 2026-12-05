import type { CartQuote, OfferPrice } from '../../lib/api'

export function cardQuoteResult(quote: CartQuote, displayed: OfferPrice, quantity: number) {
  const line = quote.items.length === 1 ? quote.items[0] : undefined
  if (!line || line.offerId !== displayed.id || line.quantity !== quantity || !line.offer) return { kind: 'unavailable' } as const
  if (line.issue || line.offer.availableQuantity < quantity) return { kind: 'stock', available: line.offer.availableQuantity } as const
  if (line.offer.priceCents > displayed.priceCents) return { kind: 'price', price: line.offer.priceCents } as const
  return { kind: 'ready', offer: line.offer } as const
}

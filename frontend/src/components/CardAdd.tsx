import { useEffect, useRef, useState } from 'react'
import type { MouseEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import type { OfferPrice } from '../lib/api'
import { api } from '../lib/api'
import { formatPrice } from '../lib/format'
import { maxCartLines, maxCartQuantity } from '../features/cart/model'
import { useCart } from '../features/cart/state'
import { cardQuoteResult } from '../features/cart/cardQuote'

export function CardAdd({ offer, title }: { offer: OfferPrice | null; title: string }) {
  const { items, add } = useCart()
  const client = useQueryClient()
  const request = useRef<AbortController | null>(null)
  const [pending, setPending] = useState(false)
  const [feedback, setFeedback] = useState('')
  const [stock, setStock] = useState<{ offerId: number; quantity: number }>()
  const quantity = items.find((item) => item.offerId === offer?.id)?.quantity ?? 0
  const limit = quantity >= maxCartQuantity || (!quantity && items.length >= maxCartLines)
  const unavailable = !offer || (stock?.offerId === offer.id && quantity >= stock.quantity)

  useEffect(() => () => request.current?.abort(), [])

  async function addFromCard(event: MouseEvent<HTMLButtonElement>) {
    if (!offer || limit || unavailable || request.current) return
    const trigger = event.currentTarget
    const controller = new AbortController()
    request.current = controller
    setPending(true)
    setFeedback('')
    try {
      const requested = quantity + 1
      const quote = await api.cartQuote([{ offerId: offer.id, quantity: requested }], controller.signal)
      if (controller.signal.aborted) return
      const result = cardQuoteResult(quote, offer, requested)
      if (result.kind === 'ready') {
        if (!await add(offer.id, result.offer.priceCents, result.offer.availableQuantity, trigger)) {
          setFeedback('Cart or stock limit reached.')
        }
        return
      }
      if (result.kind === 'price') {
        setFeedback('Price increased to ' + formatPrice(result.price) + '. Review before adding.')
      } else {
        const available = result.kind === 'stock' ? result.available : 0
        setStock({ offerId: offer.id, quantity: available })
        setFeedback(available ? 'Only ' + available + ' available from this seller.' : 'This seller offer is unavailable.')
      }
      void client.invalidateQueries({ queryKey: ['catalog'] })
      void client.invalidateQueries({ queryKey: ['homepage'] })
    } catch {
      if (!controller.signal.aborted) setFeedback('Could not check the offer. Try again.')
    } finally {
      request.current = null
      if (!controller.signal.aborted) setPending(false)
    }
  }

  return <>
    <button className="button button-primary" type="button" aria-label={'Add to cart: ' + title}
      aria-disabled={pending || limit || unavailable} aria-busy={pending} onClick={(event) => void addFromCard(event)}>
      {pending ? 'Checking…' : unavailable ? 'Unavailable' : limit ? 'Cart limit reached' : 'Add to cart'}
    </button>
    <p className="card-offer-feedback" role="status">{feedback}</p>
  </>
}

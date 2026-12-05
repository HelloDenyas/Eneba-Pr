import assert from 'node:assert/strict'
import test from 'node:test'
import { cardQuoteResult } from '../src/features/cart/cardQuote.ts'

const displayed = { id: 8, priceCents: 1600, originalPriceCents: null }
const offer = { priceCents: 1500, availableQuantity: 3 }
const quote = (line) => ({ items: [{ offerId: 8, quantity: 2, offer, ...line }] })

test('card additions validate the original seller offer without substituting', () => {
  assert.deepEqual(cardQuoteResult(quote({ offerId: 9 }), displayed, 2), { kind: 'unavailable' })
  assert.deepEqual(cardQuoteResult(quote({ offer: null, issue: 'offer_not_found' }), displayed, 2), { kind: 'unavailable' })
  assert.deepEqual(cardQuoteResult(quote({ quantity: 1 }), displayed, 2), { kind: 'unavailable' })
})

test('card additions check the full desired quantity and require review for increases', () => {
  assert.deepEqual(cardQuoteResult(quote({ offer: { ...offer, availableQuantity: 1 } }), displayed, 2), { kind: 'stock', available: 1 })
  assert.deepEqual(cardQuoteResult(quote({ offer: { ...offer, priceCents: 1700 } }), displayed, 2), { kind: 'price', price: 1700 })
  assert.deepEqual(cardQuoteResult(quote({}), displayed, 2), { kind: 'ready', offer })
})

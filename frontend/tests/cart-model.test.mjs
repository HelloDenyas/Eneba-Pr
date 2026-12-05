import assert from 'node:assert/strict'
import test from 'node:test'
import { addOffer, applyPrices, cartIsReady, parseCart } from '../src/features/cart/model.ts'

const starting = () => ({ items: [{ offerId: 7, quantity: 2, acceptedPriceCents: 1500 }], reductions: {} })
const line = (price, issue) => ({
  offerId: 7,
  quantity: 2,
  offer: { priceCents: price, availableQuantity: issue ? 1 : 2 },
  issue,
  lineTotalCents: issue ? null : price * 2,
})
const quote = (item) => ({ items: [item], currency: 'EUR', totalCents: item.lineTotalCents ?? 0, canCheckout: !item.issue })

test('rejects invalid stored lines and keeps one selection per offer', () => {
  const valid = starting().items[0]
  assert.deepEqual(parseCart(JSON.stringify([valid, { ...valid, quantity: 3 }, { ...valid, offerId: 9, quantity: 11 },
    { ...valid, offerId: 10, acceptedPriceCents: 1.1 }, null])), [valid])
  assert.deepEqual(parseCart('{'), [])
})

test('repeated additions preserve the accepted price and distinct seller offers', () => {
  let items = addOffer([], 7, 1500, 3)
  items = addOffer(items, 7, 1800, 3)
  items = addOffer(items, 8, 1200, 1)
  assert.deepEqual(items, [...starting().items, { offerId: 8, quantity: 1, acceptedPriceCents: 1200 }])
})

test('a higher price blocks readiness until explicit acceptance', () => {
  const state = starting()
  const higher = line(1800)
  assert.equal(applyPrices(state, [higher], false), state)
  assert.equal(cartIsReady(state.items, quote(higher)), false)
  const accepted = applyPrices(state, [higher], true)
  assert.equal(accepted.items[0].acceptedPriceCents, 1800)
  assert.equal(cartIsReady(accepted.items, quote(higher)), true)
})

test('lower prices are applied automatically with a notice', () => {
  const lower = line(1200)
  const updated = applyPrices(starting(), [lower], false)
  assert.equal(updated.items[0].acceptedPriceCents, 1200)
  assert.deepEqual(updated.reductions[7], { from: 1500, to: 1200 })
  assert.equal(cartIsReady(updated.items, quote(lower)), true)
})

test('stock depletion and stale quantities block acceptance and readiness', () => {
  const state = starting()
  const depleted = line(1800, 'insufficient_stock')
  const stale = { ...line(1800), quantity: 1 }
  assert.equal(applyPrices(state, [depleted], true), state)
  assert.equal(applyPrices(state, [stale], true), state)
  assert.equal(cartIsReady(state.items, quote(depleted)), false)
  assert.equal(cartIsReady(state.items, quote(stale)), false)
})

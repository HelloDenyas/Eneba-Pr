import assert from 'node:assert/strict'
import test from 'node:test'
import { api } from '../src/lib/api.ts'
import { checkoutConflict, isIdempotencyConflict, pendingAttempt, prepareAttempt, purchaseBody, readAttempt, sharedAttemptKey } from '../src/features/orders/attempt.ts'
import { readStoredCart, reconcilePurchase, sameCart } from '../src/features/cart/model.ts'

const item = (offerId, quantity = 1, acceptedPriceCents = 400) => ({ offerId, quantity, acceptedPriceCents })
function storage() {
  const values = new Map()
  return { getItem: (key) => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: (key) => values.delete(key) }
}
const neverGenerate = () => assert.fail('an unresolved purchase must reuse its key')

const confirm = { recoveryKey: null, ready: true }
const recovery = (key) => ({ recoveryKey: key, ready: false })

test('recovery with unavailable inventory retains the original payload and key', () => {
  const shared = storage()
  const original = prepareAttempt(shared, 12, [item(7, 2), item(8)], confirm, () => 'original-id')
  assert.deepEqual(pendingAttempt(shared), original)
  // An empty cart or a cart without a valid stock/price quote cannot start a purchase,
  // but can still recover an earlier attempt with the original selections.
  for (const current of [[], [item(7, 4, 800)]]) {
    const retried = prepareAttempt(shared, 12, current, recovery(original.key), neverGenerate)
    assert.equal(purchaseBody(retried.items), purchaseBody(original.items))
    assert.equal(retried.key, original.key)
  }
  assert.throws(() => prepareAttempt(storage(), 12, [item(7)], { ...confirm, ready: false }, neverGenerate))
})

test('a stale tab copy or stale recovery click cannot resurrect a resolved attempt', () => {
  const shared = storage()
  const legacySession = storage()
  const original = prepareAttempt(shared, 12, [item(7)], confirm, () => 'resolved-id')
  legacySession.setItem('keyframe-pending-checkout', JSON.stringify(original))
  // Another tab resolves it while this tab is away from checkout.
  shared.removeItem(sharedAttemptKey)
  assert.deepEqual(readAttempt(legacySession.getItem('keyframe-pending-checkout')), original)
  assert.equal(pendingAttempt(shared), null)
  assert.throws(() => prepareAttempt(shared, 12, [item(7)], { recoveryKey: original.key, ready: true }, neverGenerate),
    /no longer pending/)
  assert.equal(pendingAttempt(shared), null)
})

test('a different account or a normal confirmation cannot submit an existing attempt', () => {
  const shared = storage()
  prepareAttempt(shared, 12, [item(7)], confirm, () => 'original-id')
  assert.throws(() => prepareAttempt(shared, 13, [], recovery('original-id'), neverGenerate), /account/)
  assert.throws(() => prepareAttempt(shared, 12, [item(8)], confirm, neverGenerate), /before retrying/)
})

test('a reused key stays blocked after reload and cannot produce a new attempt', () => {
  const shared = storage()
  const attempt = prepareAttempt(shared, 12, [item(7)], confirm, () => 'original-id')
  assert.equal(isIdempotencyConflict(409, { code: 'idempotency_key_reused' }), true)
  assert.equal(isIdempotencyConflict(500, { code: 'idempotency_key_reused' }), false)
  shared.setItem(sharedAttemptKey, JSON.stringify({ ...attempt, blocked: true }))
  assert.equal(pendingAttempt(shared).blocked, true)
  assert.throws(() => prepareAttempt(shared, 12, [], recovery(attempt.key), neverGenerate), /requires review/)
  assert.throws(() => prepareAttempt(shared, 12, [item(8)], confirm, neverGenerate), /requires review/)
  assert.equal(pendingAttempt(shared).key, attempt.key)
})

test('invalid or unwritable recovery storage stops checkout preparation', () => {
  const broken = storage()
  broken.setItem(sharedAttemptKey, '{')
  assert.throws(() => prepareAttempt(broken, 12, [item(7)], confirm, neverGenerate))
  assert.throws(() => prepareAttempt({
    getItem: () => null,
    setItem: () => { throw new Error('storage is full') },
  }, 12, [item(7)], confirm, () => 'key'), /storage is full/)
  assert.throws(() => readAttempt(JSON.stringify({ ownerId: 12, key: 'valid', items: [item(7), item(7)] })))
})

test('purchase reconciliation subtracts bought quantities from the latest cart exactly once', () => {
  const latest = readStoredCart(JSON.stringify([item(8), item(7, 4, 550), item(9)]))
  const purchased = [item(7, 2), item(9), item(10)]
  const reconciled = reconcilePurchase(latest, 23, purchased)
  assert.deepEqual(reconciled.items, [item(8), item(7, 2, 550)])
  const reopened = readStoredCart(JSON.stringify(reconciled))
  const laterEdit = { ...reopened, items: [...reopened.items, item(10)] }
  assert.equal(reconcilePurchase(laterEdit, 23, purchased), laterEdit)
  assert.equal(sameCart(reopened.items, reconciled.items), true)
  assert.equal(sameCart(latest.items, reconciled.items), false)
})

test('only definitive price and stock conflicts return a cart quote for review', () => {
  const body = { quote: { currency: 'EUR', items: [], totalCents: 0, canCheckout: false }, conflicts: [
    { offerId: 7, code: 'insufficient_stock', acceptedPriceCents: 400, currentPriceCents: 450, availableQuantity: 0 },
    { offerId: 7, code: 'price_changed', acceptedPriceCents: 400, currentPriceCents: 450, availableQuantity: 0 },
  ] }
  assert.deepEqual(checkoutConflict(409, body), body)
  assert.equal(checkoutConflict(409, { code: 'idempotency_key_reused' }), null)
  assert.equal(checkoutConflict(500, body), null)
  assert.equal(checkoutConflict(409, null), null)
})

test('checkout timeouts preserve recovery while sending the request or reading a response', async (t) => {
  const originalFetch = globalThis.fetch
  const originalTimeout = AbortSignal.timeout
  t.after(() => {
    globalThis.fetch = originalFetch
    AbortSignal.timeout = originalTimeout
  })
  AbortSignal.timeout = (milliseconds) => {
    assert.equal(milliseconds, 25_000)
    const controller = new AbortController()
    setTimeout(() => controller.abort(new DOMException('Timed out', 'TimeoutError')), 5)
    return controller.signal
  }

  for (const phase of ['request', 'error body', 'success body']) {
    const shared = storage()
    const saved = prepareAttempt(shared, 12, [item(7, 2)], confirm, () => 'original-id')
    let calls = 0
    globalThis.fetch = async (url, options) => {
      assert.equal(url, '/api/checkout')
      assert.equal(options.headers.get('Idempotency-Key'), saved.key)
      assert.equal(options.headers.get('X-Expected-Account-ID'), '12')
      assert.equal(options.body, purchaseBody(saved.items))
      if (++calls === 2) return Response.json({ id: 45 })
      const waitForAbort = () => new Promise((_, reject) => {
        options.signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')), { once: true })
      })
      if (phase === 'request') return waitForAbort()
      const ok = phase === 'success body'
      return { ok, status: ok ? 201 : 409, headers: new Headers(), json: waitForAbort }
    }

    await assert.rejects(api.checkout(purchaseBody(saved.items), saved.key, saved.ownerId), { name: 'TimeoutError' })
    assert.deepEqual(pendingAttempt(shared), saved)
    const retry = prepareAttempt(shared, 12, [], recovery(saved.key), neverGenerate)
    assert.deepEqual(await api.checkout(purchaseBody(retry.items), retry.key, retry.ownerId), { id: 45 })
  }
})

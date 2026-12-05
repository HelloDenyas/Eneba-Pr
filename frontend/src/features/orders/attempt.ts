import type { CartItem } from '../cart/model'
import type { CartQuote } from '../../lib/api'

export type PurchaseAttempt = { ownerId: number; key: string; items: CartItem[]; blocked?: boolean }
export const sharedAttemptKey = 'keyframe-checkout-recovery'

export function purchaseBody(items: CartItem[]) {
  return JSON.stringify({ items: items.map(({ offerId, quantity, acceptedPriceCents }) => ({ offerId, quantity, acceptedPriceCents })) })
}

export function readAttempt(raw: string | null): PurchaseAttempt | null {
  if (raw === null) return null
  const attempt = JSON.parse(raw) as PurchaseAttempt | null
  if (!attempt || (attempt.blocked !== undefined && typeof attempt.blocked !== 'boolean') || !Number.isSafeInteger(attempt.ownerId) || attempt.ownerId < 1 ||
      typeof attempt.key !== 'string' || !/^[A-Za-z0-9._-]{1,128}$/.test(attempt.key) ||
      !Array.isArray(attempt.items) || attempt.items.length < 1 || attempt.items.length > 50) throw new Error('Invalid saved purchase.')
  const ids = new Set<number>()
  for (const item of attempt.items) {
    if (!item || !Number.isSafeInteger(item.offerId) || item.offerId < 1 || ids.has(item.offerId) ||
        !Number.isInteger(item.quantity) || item.quantity < 1 || item.quantity > 10 ||
        !Number.isInteger(item.acceptedPriceCents) || item.acceptedPriceCents < 1 || item.acceptedPriceCents > 2_147_483_647) {
      throw new Error('Invalid saved purchase.')
    }
    ids.add(item.offerId)
  }
  return attempt
}

export function pendingAttempt(shared: Pick<Storage, 'getItem'>) {
  return readAttempt(shared.getItem(sharedAttemptKey))
}

export function prepareAttempt(shared: Pick<Storage, 'getItem' | 'setItem'>, ownerId: number, items: CartItem[],
  request: { recoveryKey: string | null; ready: boolean }, newKey: () => string): PurchaseAttempt {
  const saved = pendingAttempt(shared)
  if (saved) {
    if (saved.ownerId !== ownerId) throw new Error('Sign in with the account that started this purchase.')
    if (saved.blocked) throw new Error('This purchase requires review.')
    if (saved.key !== request.recoveryKey) throw new Error('Open the saved purchase before retrying.')
    return saved
  }
  if (request.recoveryKey !== null) throw new Error('This saved purchase is no longer pending.')
  if (!request.ready) throw new Error('Review your cart before confirming.')
  const attempt = { ownerId, key: newKey(), items, blocked: false }
  const serialized = JSON.stringify(attempt)
  readAttempt(serialized)
  shared.setItem(sharedAttemptKey, serialized)
  return attempt
}

export function isIdempotencyConflict(status: number, body: unknown): boolean {
  return status === 409 && !!body && typeof body === 'object' && 'code' in body && body.code === 'idempotency_key_reused'
}

type Conflict = {
  offerId: number
  code: 'price_changed' | 'insufficient_stock' | 'offer_not_found'
  acceptedPriceCents: number
  currentPriceCents: number | null
  availableQuantity: number
}

export function checkoutConflict(status: number, body: unknown): { quote: CartQuote; conflicts: Conflict[] } | null {
  if (status !== 409 || !body || typeof body !== 'object') return null
  const { quote, conflicts } = body as { quote?: CartQuote; conflicts?: Conflict[] }
  if (!quote || quote.currency !== 'EUR' || !Array.isArray(quote.items) || !Array.isArray(conflicts) || !conflicts.length ||
      !conflicts.every((entry) => entry && ['price_changed', 'insufficient_stock', 'offer_not_found'].includes(entry.code))) return null
  return { quote, conflicts }
}

import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { ErrorState, Loading } from '../../components/Status'
import { ApiError, api } from '../../lib/api'
import { formatPrice } from '../../lib/format'
import { useAuth } from '../auth/session'
import { cartIsReady } from '../cart/model'
import { useCart } from '../cart/state'
import { useCartQuote } from '../cart/useCartQuote'
import { OrderLine } from './OrderLine'
import { checkoutConflict, isIdempotencyConflict, pendingAttempt, prepareAttempt, purchaseBody } from './attempt'
import { notifyRecovery, saveRecovery, useRecovery } from './recovery'
import type { PurchaseAttempt } from './attempt'

export function CheckoutPage() {
  const { session } = useAuth()
  const ownerId = session.data!.id
  const { items, lines, live, quote, query } = useCartQuote()
  const { verifyPurchase, finishPurchase, applyDecreases } = useCart()
  const client = useQueryClient()
  const navigate = useNavigate()
  const pending = useRecovery()
  const [params] = useSearchParams()
  const recoveryOnly = params.get('recover') === '1'
  const [blockedKey, setBlockedKey] = useState<string>()
  const [message, setMessage] = useState('')
  const [conflict, setConflict] = useState<ReturnType<typeof checkoutConflict>>(null)
  const [paying, setPaying] = useState(false)
  const submitting = useRef(false)
  const active = useRef(true)
  useEffect(() => { active.current = true; return () => { active.current = false } }, [])
  const ready = Boolean(live && quote && cartIsReady(items, quote))
  const differentOwner = pending.attempt && ownerId !== pending.attempt.ownerId
  const blocked = pending.attempt && (pending.attempt.blocked || pending.attempt.key === blockedKey)
  const canSubmit = !differentOwner && !blocked && (pending.attempt || (!recoveryOnly && ready))
  const supported = pending.available && Boolean(navigator.locks) && Boolean(globalThis.crypto?.randomUUID)

  async function submit() {
    if (submitting.current || !supported || !canSubmit) return
    submitting.current = true
    setPaying(true)
    setMessage('')
    setConflict(null)

    try {
      await navigator.locks.request('keyframe-checkout-submit', { ifAvailable: true }, async (lock) => {
        if (!lock) {
          setMessage('A purchase is already being submitted in another tab.')
          return
        }
        let attempt: PurchaseAttempt
        try {
          const saved = pendingAttempt(localStorage)
          const recoveryKey = pending.attempt?.key ?? null
          if ((saved?.key ?? null) !== recoveryKey) {
            notifyRecovery()
            setMessage(saved ? 'Review the saved purchase before retrying.' : 'This saved purchase is no longer pending.')
            return
          }
          if (!saved && (!ready || !await verifyPurchase(items))) {
            setMessage('Your cart changed. Review the current total and confirm again.')
            if (items.length) void query.refetch()
            return
          }
          attempt = prepareAttempt(localStorage, ownerId, items, { recoveryKey, ready }, () => crypto.randomUUID())
          notifyRecovery()
        } catch {
          setMessage('Could not save your purchase safely. Check browser storage and try again.')
          return
        }

        try {
          const order = await api.checkout(purchaseBody(attempt.items), attempt.key, attempt.ownerId)
          if (!Number.isSafeInteger(order?.id) || order.id < 1) throw new Error('Invalid order response.')
          await finishPurchase(order.id, attempt.items)
          saveRecovery(null)
          for (const queryKey of [['catalog'], ['homepage'], ['cart', 'quote'], ['account', attempt.ownerId, 'orders']]) {
            void client.invalidateQueries({ queryKey })
          }
          if (active.current) void navigate('/orders/' + order.id, { replace: true })
        } catch (error) {
          const rejection = error instanceof ApiError ? checkoutConflict(error.status, error.body) : null
          if (error instanceof ApiError && isIdempotencyConflict(error.status, error.body)) {
            setBlockedKey(attempt.key)
            try { saveRecovery({ ...attempt, blocked: true }) } catch { setMessage('Could not update the saved purchase record.') }
            return
          }
          if (rejection || (error instanceof ApiError && [400, 413, 415].includes(error.status))) {
            try {
              saveRecovery(null)
            } catch {
              setMessage('Could not clear the saved purchase. Resolve browser storage before starting a new purchase.')
              return
            }
            if (rejection) {
              setConflict(rejection)
              setMessage('Prices or availability changed. No order was placed. Review your cart before confirming again.')
              applyDecreases(rejection.quote.items)
              if (items.length) void query.refetch()
            } else {
              setMessage('The purchase request was rejected. Review the cart and try again.')
            }
          } else if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
            setMessage('Your session changed. Sign in with the original account to recover this purchase.')
            void session.refetch()
          } else {
            setMessage(error instanceof DOMException && error.name === 'TimeoutError'
              ? 'Checkout timed out. Retry the saved purchase to check its outcome without placing it twice.'
              : 'The purchase outcome is uncertain. Retry the saved purchase to check its outcome without placing it twice.')
          }
        }
      })
    } catch {
      setMessage('Could not safely start checkout. Try again.')
    } finally {
      submitting.current = false
      setPaying(false)
    }
  }

  return (
    <div className="page-shell inner-page">
      <h1 className="page-title cart-heading">Checkout</h1>
      {message && <div className="notice checkout-status" role="alert">
        <p>{message}</p>
        {conflict && <ul>
          {conflict.conflicts.map((item) => {
            const offer = conflict.quote.items.find((line) => line.offerId === item.offerId)?.offer
            return <li key={item.offerId + ':' + item.code}>
              {offer ? offer.product.name + ' from ' + offer.seller.name : 'Offer #' + item.offerId}
              {item.code === 'price_changed' && item.currentPriceCents !== null
                ? ' changed from ' + formatPrice(item.acceptedPriceCents) + ' to ' + formatPrice(item.currentPriceCents) + ' each.'
                : item.code === 'offer_not_found' ? ' is no longer available.'
                  : ' has ' + item.availableQuantity + ' available.'}
            </li>
          })}
        </ul>}
        {conflict && <p>Updated total for available lines: {formatPrice(conflict.quote.totalCents)}</p>}
      </div>}
      {!supported && <p className="notice" role="alert">Checkout needs a secure browser context with writable storage to save purchase recovery information.</p>}
      {blocked && !differentOwner && <div className="notice checkout-status" role="alert">
        <p>This purchase reference was already used with different selections. Checkout is blocked while the original order is reviewed.</p>
        <Link className="button button-outline" to="/orders">Review my orders</Link>
      </div>}
      {recoveryOnly && !pending.attempt && pending.available && <div className="notice checkout-status">
        <p>No purchase is awaiting recovery.</p>
        <Link className="button button-outline" to="/cart">Return to cart</Link>
      </div>}
      {differentOwner ? <p className="notice" role="alert">A purchase is pending for another account in this browser. Sign in with that account to recover it.</p> :
        (!recoveryOnly || pending.attempt) && <div className="cart-layout">
          <div className="checkout-items">
            {pending.attempt ? <>
              <h2>Saved purchase</h2>
              {!blocked && <p>Retry sends the original selections and accepted prices, even if your cart has changed.</p>}
              <ul>
                {pending.attempt.items.map((item) => {
                  const offer = lines.get(item.offerId)?.offer
                  return <li key={item.offerId}>{offer?.product.name ?? 'Offer #' + item.offerId} · {item.quantity} × {formatPrice(item.acceptedPriceCents)}</li>
                })}
              </ul>
            </> : items.length === 0 ? <p className="notice">Your cart is empty.</p> : <>
              {query.isPending && <Loading label="Checking checkout prices and stock…" />}
              {query.isError && <ErrorState message="Could not verify prices and stock." retry={() => void query.refetch()} />}
              <ul className="cart-lines" aria-label="Purchase items">
                {items.map((item) => {
                  const line = lines.get(item.offerId)
                  return <OrderLine key={item.offerId} product={line?.offer?.product} seller={line?.offer?.seller}
                    label={'Offer #' + item.offerId} quantity={item.quantity} price={item.acceptedPriceCents} total={line?.lineTotalCents} reviewing />
                })}
              </ul>
            </>}
            <Link className="text-button" to="/cart">Back to cart</Link>
          </div>
          <section className="cart-summary">
            <h2>Order summary</h2>
            <dl><dt>{pending.attempt ? 'Original attempt total' : 'Total'}</dt>
              <dd>{pending.attempt ? formatPrice(pending.attempt.items.reduce((sum, item) => sum + item.quantity * item.acceptedPriceCents, 0))
                : ready && quote ? formatPrice(quote.totalCents) : '—'}</dd>
            </dl>
            <div className="checkout-payment">
              <strong>Payment method</strong>
              <p>Simulated payment</p>
              <p>No money is charged. No payment information is needed.</p>
            </div>
            {!pending.attempt && items.length > 0 && !ready && <p role="status">
              {query.isFetching ? 'Checking current prices and stock…' : 'Review price and stock changes in your cart before confirming.'}
            </p>}
            <button type="button" className="button button-primary checkout-confirm" disabled={paying || !supported || !canSubmit}
              onClick={() => void submit()}>{paying ? 'Submitting…' : blocked ? 'Purchase requires review' : pending.attempt ? 'Retry saved purchase' : 'Confirm purchase'}</button>
          </section>
        </div>}
    </div>
  )
}

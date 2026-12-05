import { useEffect, useId, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router'
import { ErrorState, Loading } from '../../components/Status'
import { formatPrice } from '../../lib/format'
import { recoveryPath, useRecovery } from '../orders/recovery'
import { CartIcon } from './controls'
import { cartIsReady } from './model'
import { CartLine } from './CartLine'
import { useCart } from './state'
import { useCartQuote } from './useCartQuote'

function MiniCartPanel({ id, dismiss, viewCart }: { id: string; dismiss: () => void; viewCart: () => void }) {
  const { items, lines, live, quote, query } = useCartQuote()
  const { attempt } = useRecovery()
  const ready = live && quote && cartIsReady(items, quote)
  const heading = useRef<HTMLHeadingElement>(null)
  const title = useId()

  useEffect(() => { heading.current?.focus({ preventScroll: true }) }, [])

  return (
    <section className="mini-cart-panel" id={id} aria-labelledby={title}>
      <div className="mini-cart-heading">
        <h2 id={title} ref={heading} tabIndex={-1}>Your cart</h2>
        <button className="mini-cart-close" type="button" aria-label="Close mini-cart" onClick={dismiss}>
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
            <path d="m6 6 12 12M18 6 6 18" strokeLinecap="round" />
          </svg>
        </button>
      </div>
      <div className="mini-cart-scroll">
        {items.length === 0 && <p className="mini-cart-empty">Your cart is empty.</p>}
        {items.length > 0 && <>
          {query.isPending && <Loading label="Checking prices and stock…" />}
          {query.isError && <ErrorState message="Could not check current prices and stock."
            retry={() => void query.refetch()} />}
          <ul className="cart-lines" aria-label="Cart items">
            {items.map((item) => <CartLine key={item.offerId} item={item} line={lines.get(item.offerId)} refreshing={!live} compact
              onRemoved={() => heading.current?.focus({ preventScroll: true })} />)}
          </ul>
        </>}
      </div>
      <div className="mini-cart-footer">
        <dl aria-live="polite">
          <dt>{quote && !quote.canCheckout ? 'Available items' : 'Total'}</dt>
          <dd>{items.length === 0 ? formatPrice(0) : quote ? formatPrice(quote.totalCents) : '—'}</dd>
        </dl>
        <div className="mini-cart-actions">
          <Link className="button button-primary" to="/cart" onClick={viewCart}>View cart</Link>
          {attempt ? <Link className="button button-outline" to={recoveryPath} onClick={viewCart}>Recover purchase</Link> :
            ready ? <Link className="button button-outline" to="/checkout" onClick={viewCart}>Checkout</Link> :
            <button className="button button-outline" type="button" disabled>Checkout</button>}
        </div>
      </div>
    </section>
  )
}

export function MiniCart() {
  const { items, confirmation } = useCart()
  const { key } = useLocation()
  const [openOn, setOpenOn] = useState<string>()
  const root = useRef<HTMLDivElement>(null)
  const toggle = useRef<HTMLButtonElement>(null)
  const id = useId()
  const open = openOn === key && !confirmation
  const count = items.reduce((sum, item) => sum + item.quantity, 0)

  useEffect(() => { setOpenOn(undefined) }, [key, confirmation])

  useEffect(() => {
    if (!open) return
    function outside(event: PointerEvent) {
      if (event.target instanceof Node && !root.current?.contains(event.target)) setOpenOn(undefined)
    }
    function escape(event: KeyboardEvent) {
      if (event.key !== 'Escape' || event.defaultPrevented) return
      event.preventDefault()
      setOpenOn(undefined)
      toggle.current?.focus()
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  return (
    <div className="mini-cart" ref={root} onBlur={(event) => {
      if (event.relatedTarget instanceof Node && !event.currentTarget.contains(event.relatedTarget)) setOpenOn(undefined)
    }}>
      <button className="cart-link" type="button" ref={toggle}
        aria-label={'Cart, ' + count + (count === 1 ? ' item' : ' items')}
        aria-expanded={open} aria-controls={open ? id : undefined}
        onClick={() => setOpenOn(open ? undefined : key)}>
        <CartIcon size={22} />
        <span className="cart-count" aria-hidden="true">{count}</span>
      </button>
      {open && <MiniCartPanel id={id} dismiss={() => {
        setOpenOn(undefined)
        toggle.current?.focus()
      }} viewCart={() => {
        setOpenOn(undefined)
        document.getElementById('main-content')?.focus({ preventScroll: true })
      }} />}
    </div>
  )
}

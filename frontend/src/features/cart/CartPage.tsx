import { Link } from 'react-router'
import { ErrorState, Loading } from '../../components/Status'
import { formatPrice } from '../../lib/format'
import { recoveryPath, useRecovery } from '../orders/recovery'
import { CartLine } from './CartLine'
import { cartIsReady } from './model'
import { useCartQuote } from './useCartQuote'

export function CartPage() {
  const { items, lines, live, quote, query } = useCartQuote()
  const { attempt } = useRecovery()
  const ready = live && quote && cartIsReady(items, quote)

  return (
    <div className="page-shell inner-page">
      <h1 className="page-title cart-heading">Shopping cart</h1>
      {items.length === 0 ? (
        <div className="notice notice--large">
          <p>Your cart is empty.</p>
          {attempt && <Link className="button button-primary" to={recoveryPath}>Recover purchase</Link>}
          <Link className={attempt ? 'button button-outline' : 'button button-primary'} to="/store">Browse games</Link>
        </div>
      ) : (
        <>
          {query.isPending && <Loading label="Checking prices and stock…" />}
          {query.isError && <ErrorState message="Could not check current prices and stock. Your cart is saved."
            retry={() => void query.refetch()} />}
          <div className="cart-layout">
            <ul className="cart-lines" aria-label="Cart items">
              {items.map((item) => <CartLine key={item.offerId} item={item} line={lines.get(item.offerId)} refreshing={!live} />)}
            </ul>
            <section className="cart-summary" aria-labelledby="cart-summary-heading">
              <h2 id="cart-summary-heading">Order summary</h2>
              <dl><dt>{quote && !quote.canCheckout ? 'Available items' : 'Total'}</dt>
                <dd>{quote ? formatPrice(quote.totalCents) : '—'}</dd>
              </dl>
              <p role="status">
                {query.isError ? 'A live quote is required.' :
                  !live ? 'Checking current prices and stock…' :
                    ready ? 'Cart is ready for checkout.' :
                      'Resolve stock issues and accept any price increases to make this cart ready.'}
              </p>
              <button className="button button-outline" type="button" disabled={query.isFetching}
                onClick={() => void query.refetch()}>Refresh quote</button>
              {attempt ? <Link className="button button-primary" to={recoveryPath}>Recover purchase</Link> :
                ready ? <Link className="button button-primary" to="/checkout">Checkout</Link> :
                <button className="button button-outline" type="button" disabled>Checkout</button>}
            </section>
          </div>
        </>
      )}
    </div>
  )
}

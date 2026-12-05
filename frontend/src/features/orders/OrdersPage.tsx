import { useEffect, useId, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useParams, useSearchParams } from 'react-router'
import { ErrorState, Loading } from '../../components/Status'
import { ApiError, api } from '../../lib/api'
import { formatPrice } from '../../lib/format'
import { useAuth } from '../auth/session'
import { OrderLine } from './OrderLine'

const date = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })

function useOrderSession(error: unknown) {
  const { session } = useAuth()
  const refetch = session.refetch
  useEffect(() => {
    if (error instanceof ApiError && (error.status === 401 || error.status === 403)) void refetch()
  }, [error, refetch])
}

export function OrdersPage() {
  const { session } = useAuth()
  const ownerId = session.data!.id
  const [params] = useSearchParams()
  const requested = Number(params.get('page') ?? 1)
  const page = Number.isInteger(requested) && requested >= 1 && requested <= 10000 ? requested : 1
  const query = useQuery({ queryKey: ['account', ownerId, 'orders', 'list', page],
    queryFn: ({ signal }) => api.orders(page, ownerId, signal) })
  useOrderSession(query.error)

  return (
    <div className="page-shell inner-page">
      <h1 className="page-title cart-heading">My orders</h1>
      {query.isPending ? <Loading label="Loading orders…" /> : query.isError ?
        <ErrorState message="Could not load your orders." retry={() => void query.refetch()} /> : <>
          {query.data.orders.length === 0 ? <p className="notice">{page === 1 ? 'You have no orders yet.' : 'No orders on this page.'}</p> :
            <ul className="cart-lines" aria-label="Orders">
              {query.data.orders.map((order) => <li key={order.id} className="order-list-row">
                <div>
                  <h2><Link to={'/orders/' + order.id} className="text-button">Order #{order.id}</Link></h2>
                  <time dateTime={order.createdAt}>{date.format(new Date(order.createdAt))}</time>
                </div>
                <span>Paid (simulated)</span>
                <strong>{formatPrice(order.totalCents)}</strong>
              </li>)}
            </ul>}
          {(page > 1 || query.data.hasMore) && <nav className="pagination" aria-label="Order pages">
            {page > 1 && <Link className="button button-outline" to={'/orders?page=' + (page - 1)}>Previous</Link>}
            <span>Page {page}</span>
            {query.data.hasMore && page < 10000 && <Link className="button button-outline" to={'/orders?page=' + (page + 1)}>Next</Link>}
          </nav>}
        </>}
    </div>
  )
}

function DigitalKey({ code, index }: { code: string; index: number }) {
  const [visible, setVisible] = useState(false)
  const [status, setStatus] = useState('')
  const id = useId()
  async function copy() {
    try { await navigator.clipboard.writeText(code); setStatus('Key copied.') }
    catch { setStatus('Could not copy the key. Reveal it to copy it manually.') }
  }
  return (
    <li className="order-key">
      <span id={id}>{visible ? <code>{code}</code> : 'Demo key ' + index + ' hidden'}</span>
      <div>
        <button type="button" className="button button-outline" aria-controls={id} aria-expanded={visible}
          aria-label={(visible ? 'Hide' : 'Reveal') + ' demo key ' + index} onClick={() => setVisible(!visible)}>
          {visible ? 'Hide' : 'Reveal'}
        </button>
        <button type="button" className="button button-outline" aria-label={'Copy demo key ' + index}
          onClick={() => void copy()}>Copy</button>
      </div>
      {status && <p role="status">{status}</p>}
    </li>
  )
}

export function OrderPage() {
  const { session } = useAuth()
  const ownerId = session.data!.id
  const { id = '' } = useParams()
  const query = useQuery({ queryKey: ['account', ownerId, 'orders', 'detail', id],
    queryFn: ({ signal }) => api.order(id, ownerId, signal) })
  useOrderSession(query.error)
  const missing = query.error instanceof ApiError && [400, 404].includes(query.error.status)

  return (
    <div className="page-shell inner-page">
      {query.isPending ? <Loading label="Loading order…" /> : missing ?
        <div className="notice notice--large"><h1 className="page-title">Order not found</h1>
          <Link className="button button-outline" to="/orders">My orders</Link></div> : query.isError ?
          <ErrorState message="Could not load this order." retry={() => void query.refetch()} /> : <>
            <h1 className="page-title cart-heading">Order #{query.data.id}</h1>
            <div className="cart-layout">
              <div className="checkout-items">
                <p>These digital keys are for demonstration and cannot be redeemed.</p>
                <ul className="cart-lines" aria-label="Purchased items">
                  {query.data.items.map((item) => <OrderLine key={item.id} product={item.product} seller={item.seller}
                    label={'Offer #' + item.offerId} quantity={item.quantity} price={item.priceCents} total={item.lineTotalCents}>
                    <ul aria-label={'Demo keys for ' + item.product.name}>
                      {item.keys.map((code, index) => <DigitalKey key={index} index={index + 1} code={code} />)}
                    </ul>
                  </OrderLine>)}
                </ul>
              </div>
              <section className="cart-summary">
                <h2>Order summary</h2>
                <dl><dt>Total</dt><dd>{formatPrice(query.data.totalCents)}</dd></dl>
                <p>{query.data.paymentStatus === 'simulated_paid' ? 'Paid (simulated)' : 'Payment status unavailable'}</p>
                <time dateTime={query.data.createdAt}>{date.format(new Date(query.data.createdAt))}</time>
                <Link className="button button-outline" to="/orders">My orders</Link>
              </section>
            </div>
          </>}
    </div>
  )
}

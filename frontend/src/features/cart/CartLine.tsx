import { Link } from 'react-router'
import { Artwork } from '../../components/Artwork'
import type { QuoteItem } from '../../lib/api'
import { formatPrice, platformLabel, regionLabel } from '../../lib/format'
import { maxCartQuantity } from './model'
import type { CartItem } from './model'
import { useCart } from './state'

export function CartLine({ item, line, refreshing, compact = false, onRemoved }: {
  item: CartItem; line?: QuoteItem; refreshing: boolean; compact?: boolean; onRemoved?: () => void
}) {
  const { reductions, setQuantity, remove, acceptIncrease } = useCart()
  const offer = line?.offer
  const product = offer?.product
  const label = product && offer ? product.name + ' from ' + offer.seller.name : 'offer ' + item.offerId
  const increased = Boolean(offer && offer.priceCents > item.acceptedPriceCents)
  const reduction = reductions[item.offerId]
  const maxQuantity = Math.min(maxCartQuantity, offer?.availableQuantity ?? 0)
  const Title = compact ? 'h3' : 'h2'
  const lineTotal = line?.lineTotalCents

  return (
    <li className="cart-line">
      {product && <Link className="cart-artwork" tabIndex={-1} aria-hidden="true" to={'/products/' + product.slug}>
        <Artwork key={product.coverUrl} source={product.coverUrl} title={product.name} />
      </Link>}
      <div className="cart-details">
        <Title>{product ? <Link to={'/products/' + product.slug}>{product.name}</Link> : 'Offer #' + item.offerId}</Title>
        {product && offer && <>
          <p>{platformLabel(product.platform)} · {regionLabel(product.region)}</p>
          <p>Sold by {offer.seller.name} · {offer.seller.rating.toFixed(1)} / 5</p>
        </>}
        {offer && <p className="cart-unit-price">{formatPrice(offer.priceCents)} each</p>}
        {line?.issue === 'offer_not_found' && <p className="cart-warning" role="status">This seller offer is no longer available. Remove it to continue.</p>}
        {line?.issue === 'insufficient_stock' && <p className="cart-warning" role="status">
          {offer?.availableQuantity ? 'Only ' + offer.availableQuantity + ' available. Reduce the quantity or remove this offer.' :
            'This seller is sold out. Remove the offer or check again later.'}
        </p>}
        {increased && offer && (
          <div className="cart-price-notice">
            <p className="cart-warning" role="status">Price increased from {formatPrice(item.acceptedPriceCents)} to {formatPrice(offer.priceCents)} each.</p>
            {compact && <p>Review this change on the cart page.</p>}
            {!compact && !line?.issue && <button className="button button-outline" type="button" disabled={refreshing}
              onClick={() => line && acceptIncrease(line)}>Accept new price<span className="sr-only"> for {label}</span></button>}
          </div>
        )}
        {!increased && reduction && offer?.priceCents === reduction.to &&
          <p className="cart-reduction" role="status">Lower price applied: {formatPrice(reduction.from)} to {formatPrice(reduction.to)} each.</p>}
        <div className="cart-line-actions">
          <div className="cart-quantity" role="group" aria-label={'Quantity for ' + label}>
            <button type="button" className="button button-outline" aria-label={'Decrease quantity for ' + label}
              disabled={item.quantity <= 1} onClick={() => setQuantity(item.offerId, item.quantity - 1)}>−</button>
            <span aria-live="polite">{item.quantity}</span>
            <button type="button" className="button button-outline" aria-label={'Increase quantity for ' + label}
              disabled={refreshing || !line?.offer || line.quantity !== item.quantity || Boolean(line.issue) || item.quantity >= maxQuantity}
              onClick={() => setQuantity(item.offerId, item.quantity + 1)}>+</button>
          </div>
          <button type="button" className="text-button" aria-label={'Remove ' + label} onClick={() => {
            remove(item.offerId)
            onRemoved?.()
          }}>Remove</button>
        </div>
      </div>
      <p className="cart-line-total">{lineTotal == null ? '—' : formatPrice(lineTotal)}</p>
    </li>
  )
}

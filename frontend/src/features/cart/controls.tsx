import type { SellerOffer } from '../../lib/api'
import { maxCartLines, maxCartQuantity } from './model'
import { useCart } from './state'

export function CartIcon({ size }: { size: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
      <path d="M2 3h3l2.4 11h11.8l2.4-8H6" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="9" cy="19" r="1" /><circle cx="18" cy="19" r="1" />
    </svg>
  )
}

export function AddToCart({ offer, best = false }: { offer: SellerOffer; best?: boolean }) {
  const { items, add } = useCart()
  const quantity = items.find((item) => item.offerId === offer.id)?.quantity ?? 0
  if (!offer.availableQuantity) return null
  const limit = quantity >= Math.min(offer.availableQuantity, maxCartQuantity) || (quantity === 0 && items.length >= maxCartLines)

  return (
    <div className="add-to-cart">
      <button type="button" className={'button ' + (best ? 'button-primary' : 'button-outline')}
        aria-label={limit ? undefined : best ? 'Add best offer to cart' : 'Add to cart from ' + offer.seller.name}
        aria-disabled={limit} onClick={(event) => {
          if (!limit) add(offer.id, offer.priceCents, offer.availableQuantity, event.currentTarget)
        }}>{limit ? 'Cart limit reached' : 'Add to cart'}</button>
      {best && <p className="seller-rating">Sold by {offer.seller.name}</p>}
    </div>
  )
}

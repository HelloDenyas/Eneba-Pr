import type { ReactNode } from 'react'
import { Artwork } from '../../components/Artwork'
import type { OrderItem } from '../../lib/api'
import { formatPrice, platformLabel, regionLabel } from '../../lib/format'

export function OrderLine({ product, seller, label, quantity, price, total, children, reviewing = false }: {
  product?: OrderItem['product']; seller?: OrderItem['seller']; label: string
  quantity: number; price: number; total?: number | null; children?: ReactNode; reviewing?: boolean
}) {
  return (
    <li className="cart-line">
      {product && <div className="cart-artwork"><Artwork key={product.coverUrl} source={product.coverUrl} title={product.name} /></div>}
      <div className="cart-details">
        <h2>{product?.name ?? label}</h2>
        {product && <p>{platformLabel(product.platform)} · {regionLabel(product.region)}</p>}
        {seller && <p>Sold by {seller.name} · {seller.rating.toFixed(1)} / 5</p>}
        <p>{quantity} × {formatPrice(price)} {reviewing ? 'accepted unit price' : 'unit price'}</p>
        {children}
      </div>
      <p className="cart-line-total">{total == null ? '—' : formatPrice(total)}</p>
    </li>
  )
}

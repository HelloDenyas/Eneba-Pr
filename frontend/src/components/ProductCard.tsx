import { Link } from 'react-router'
import type { OfferPrice, ProductSummary } from '../lib/api'
import { formatPrice, platformLabel, regionLabel } from '../lib/format'
import { Artwork } from './Artwork'

export function Price({ offer }: { offer: OfferPrice }) {
  return (
    <span className="price">
      <strong>{formatPrice(offer.priceCents)}</strong>
      {offer.originalPriceCents !== null && <del>{formatPrice(offer.originalPriceCents)}</del>}
    </span>
  )
}

export function ProductCard({ product }: { product: ProductSummary }) {
  const offer = product.inStock ? product.cheapestOffer : null
  const original = offer?.originalPriceCents
  const discount = offer && original && original > offer.priceCents
    ? Math.floor((original - offer.priceCents) * 100 / original)
    : null
  return (
    <article className="product-card">
      <Link to={'/products/' + encodeURIComponent(product.slug)} className="product-link">
        {discount !== null && <span className="discount-badge">{discount > 0 ? discount + '%' : '<1%'} off</span>}
        <Artwork key={product.coverUrl} source={product.coverUrl} title={product.name} />
        <div className="product-card-content">
          <h3>{product.name}</h3>
          <p className="product-meta">{platformLabel(product.platform)} <span aria-hidden="true">·</span> {regionLabel(product.region)}</p>
          <div className="product-card-price">
            {offer ? <><span className="price-label">From</span><Price offer={offer} /></> : <span className="stock-tag">Sold out</span>}
          </div>
        </div>
      </Link>
    </article>
  )
}

export function ProductGrid({ products }: { products: ProductSummary[] }) {
  return <div className="product-grid">{products.map((product) => <ProductCard key={product.id} product={product} />)}</div>
}

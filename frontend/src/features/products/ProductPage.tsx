import { useEffect, useId, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useLocation, useParams } from 'react-router'
import { Artwork } from '../../components/Artwork'
import { Price } from '../../components/ProductCard'
import { ErrorState, Loading, NotFound } from '../../components/Status'
import { ApiError, api } from '../../lib/api'
import { AddToCart } from '../cart/controls'
import { platformLabel, regionLabel } from '../../lib/format'

function Description({ text }: { text: string }) {
  const [expanded, setExpanded] = useState(false)
  const id = useId()
  const limit = 260
  if (text.length <= limit) return <p className="description">{text}</p>

  const breakAt = text.lastIndexOf(' ', limit)
  const split = breakAt > 0 ? breakAt : limit

  return (
    <div className="description">
      <p>{text.slice(0, split)}<span aria-hidden="true" hidden={expanded}>…</span><span id={id} hidden={!expanded}>{text.slice(split)}</span></p>
      <button className="text-button mt-2" type="button" aria-expanded={expanded} aria-controls={id} onClick={() => setExpanded(!expanded)}>
        {expanded ? 'Read less' : 'Read more'}
      </button>
    </div>
  )
}

export function ProductPage() {
  const { slug = '' } = useParams()
  const { hash } = useLocation()
  const query = useQuery({ queryKey: ['catalog', 'product', slug], queryFn: ({ signal }) => api.product(slug, signal) })

  useEffect(() => {
    if (hash !== '#seller-offers' || !query.data) return
    const section = document.getElementById('seller-offers')
    section?.scrollIntoView()
    section?.focus({ preventScroll: true })
  }, [hash, query.data?.id])

  if (query.error instanceof ApiError && (query.error.status === 404 || query.error.status === 400)) {
    return <NotFound product />
  }

  if (query.isPending) return <div className="page-shell inner-page"><Loading label="Loading game…" /></div>
  if (query.isError) {
    return <div className="page-shell inner-page"><ErrorState message="Could not load this game." retry={() => void query.refetch()} /></div>
  }

  const { data: product } = query
  const best = product.offers.find((offer) => offer.id === product.cheapestOffer?.id && offer.availableQuantity > 0)

  return (
    <div className="page-shell inner-page">
      <nav className="breadcrumbs" aria-label="Breadcrumb">
        <Link to="/store">Store</Link><span aria-hidden="true">/</span><span aria-current="page">{product.name}</span>
      </nav>
      <div className="detail-layout">
        <div className="detail-cover"><Artwork key={product.coverUrl} source={product.coverUrl} title={product.name} eager /></div>
        <div className="detail-copy">
          <h1 className="page-title">{product.name}</h1>
          <dl className="detail-meta">
            <div><dt>Platform</dt><dd>{platformLabel(product.platform)}</dd></div>
            <div><dt>Region</dt><dd>{regionLabel(product.region)}</dd></div>
          </dl>
          <div className="detail-price">
            {best ? <><span className="price-label">Best available price</span><Price offer={best} /><AddToCart key={best.id} offer={best} best /></>
              : <span className="stock-tag">Sold out</span>}
          </div>
          <Description key={product.slug} text={product.description} />
        </div>
      </div>
      <section id="seller-offers" className="offers-section" tabIndex={-1} aria-labelledby="seller-offers-heading">
        <h2 id="seller-offers-heading">Seller offers</h2>
        {product.offers.length ? (
          <ul className="offer-list">
            {product.offers.map((offer) => (
              <li key={offer.id} className={offer.availableQuantity > 0 ? 'offer-row' : 'offer-row offer-row--sold-out'}>
                <div>
                  <h3>{offer.seller.name}</h3>
                  <p className="seller-rating">Rating {offer.seller.rating.toFixed(1)} / 5</p>
                </div>
                <span className="offer-stock">{offer.availableQuantity > 0 ? offer.availableQuantity + ' available' : 'Sold out'}</span>
                <div className="offer-price">
                  {offer.id === best?.id && <span className="best-offer">Best available price</span>}
                  <Price offer={offer} />
                  <AddToCart offer={offer} />
                </div>
              </li>
            ))}
          </ul>
        ) : <p className="notice">There are no seller offers for this game.</p>}
      </section>
    </div>
  )
}

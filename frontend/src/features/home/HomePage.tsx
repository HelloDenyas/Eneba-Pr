import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { Link } from 'react-router'
import { Artwork } from '../../components/Artwork'
import { CarouselChevron, ProductCarousel } from '../../components/ProductCarousel'
import { ErrorState, Loading } from '../../components/Status'
import { api } from '../../lib/api'
import type { Banner, ProductSummary } from '../../lib/api'

function Featured({ banners }: { banners: Banner[] }) {
  const [selectedId, setSelectedId] = useState<number>()
  const banner = banners.find((item) => item.id === selectedId) ?? banners[0]
  if (!banner) {
    return (
      <div className="hero hero--empty">
        <div className="hero-copy">
          <h1>Find your next game</h1>
          <Link className="button button-primary" to="/store">Browse the store</Link>
        </div>
      </div>
    )
  }

  function stepBanner(offset: number) {
    setSelectedId((id) => {
      const index = Math.max(0, banners.findIndex((item) => item.id === id))
      return banners[(index + offset + banners.length) % banners.length].id
    })
  }

  return (
    <section className="hero" data-banner={banner.slug} aria-label="Featured games">
      <Artwork key={banner.id + banner.imageUrl} source={banner.imageUrl} title={banner.title} variant="banner" eager />
      <div className="hero-copy">
        <p className="hero-label">Featured game</p>
        <h1>{banner.title}</h1>
        {banner.subtitle && <p className="hero-description">{banner.subtitle}</p>}
        <Link className="button button-primary" to={'/products/' + encodeURIComponent(banner.targetProductSlug)}>View game</Link>
        {banners.length > 1 && (
          <div className="hero-selector" role="group" aria-label="Select a featured game">
            {banners.map((item) => (
              <button
                key={item.id}
                type="button"
                aria-label={item.title}
                aria-pressed={item.id === banner.id}
                onClick={() => setSelectedId(item.id)}
              />
            ))}
          </div>
        )}
      </div>
      {banners.length > 1 && (
        <div className="hero-arrows" role="group" aria-label="Featured game navigation">
          <button type="button" aria-label="Previous featured game" onClick={() => stepBanner(-1)}><CarouselChevron /></button>
          <button type="button" aria-label="Next featured game" onClick={() => stepBanner(1)}><CarouselChevron /></button>
        </div>
      )}
    </section>
  )
}

function Collection({ title, query, link, linkLabel }: {
  title: string
  query: UseQueryResult<ProductSummary[]>
  link: string
  linkLabel: string
}) {
  const emptyState = query.isPending ? <Loading label={'Loading ' + title.toLowerCase() + '…'} />
    : query.isError ? <ErrorState message={'Could not load ' + title.toLowerCase() + '.'} retry={() => void query.refetch()} />
    : <p className="notice">No {title.toLowerCase()} to show right now.</p>

  return <ProductCarousel title={title} products={query.data ?? []} link={link} linkLabel={linkLabel} emptyState={emptyState} />
}

export function HomePage() {
  const banners = useQuery({ queryKey: ['homepage', 'banners'], queryFn: ({ signal }) => api.banners(signal) })
  const bestSellers = useQuery({ queryKey: ['homepage', 'best-sellers'], queryFn: ({ signal }) => api.bestSellers(signal) })
  const deals = useQuery({ queryKey: ['homepage', 'deals'], queryFn: ({ signal }) => api.deals(signal) })

  return (
    <div className="page-shell home-page">
      {banners.isPending ? <Loading label="Loading featured games…" />
        : banners.isError ? (
          <section aria-label="Featured games">
            <h1 className="sr-only">Keyframe marketplace</h1>
            <ErrorState message="Could not load featured games." retry={() => void banners.refetch()} />
          </section>
        ) : <Featured banners={banners.data} />}
      <Collection title="Best sellers" query={bestSellers} link="/store?sort=popularity" linkLabel="View all" />
      <Collection title="Deals" query={deals} link="/store?sort=price_asc" linkLabel="Browse by price" />
    </div>
  )
}

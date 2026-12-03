import { useId, useLayoutEffect, useRef, useState } from 'react'
import type { KeyboardEvent, ReactNode } from 'react'
import { Link } from 'react-router'
import type { ProductSummary } from '../lib/api'
import { ProductCard } from './ProductCard'

type Props = {
  title: string
  products: ProductSummary[]
  link: string
  linkLabel: string
  emptyState: ReactNode
}

export function ProductCarousel({ title, products, link, linkLabel, emptyState }: Props) {
  const titleId = useId()
  const trackId = useId()
  const trackRef = useRef<HTMLUListElement>(null)
  const [edges, setEdges] = useState({ start: true, end: true })
  const hasProducts = products.length > 0

  function updateEdges(track: HTMLUListElement) {
    const start = track.scrollLeft <= 1
    const end = track.scrollLeft >= track.scrollWidth - track.clientWidth - 1
    setEdges((current) => current.start === start && current.end === end ? current : { start, end })
  }

  useLayoutEffect(() => {
    const track = trackRef.current
    if (!track) return
    updateEdges(track)
    const resize = new ResizeObserver(() => updateEdges(track))
    resize.observe(track)
    return () => resize.disconnect()
  }, [products.length])

  function scrollTo(direction: 'previous' | 'next' | 'start' | 'end') {
    const track = trackRef.current
    const first = track?.children[0]
    const second = track?.children[1]
    if (!track || !first || !second) return

    const max = track.scrollWidth - track.clientWidth
    if ((direction === 'previous' && track.scrollLeft <= 1) ||
      (direction === 'next' && track.scrollLeft >= max - 1)) return

    const step = second.getBoundingClientRect().left - first.getBoundingClientRect().left
    if (step <= 0) return
    const index = Math.round(track.scrollLeft / step)
    const left = direction === 'start' ? 0
      : direction === 'end' ? max
      : Math.max(0, Math.min(max, (index + (direction === 'next' ? 1 : -1)) * step))
    track.scrollTo({ left, behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth' })
  }

  function handleKeys(event: KeyboardEvent<HTMLUListElement>) {
    if (event.target !== event.currentTarget || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
    const direction = { ArrowLeft: 'previous', ArrowRight: 'next', Home: 'start', End: 'end' } as const
    if (!Object.hasOwn(direction, event.key)) return
    event.preventDefault()
    scrollTo(direction[event.key as keyof typeof direction])
  }

  return (
    <section className="home-section" aria-labelledby={titleId}>
      <div className="section-heading">
        <h2 id={titleId}>{title}</h2>
        <div className="carousel-actions">
          <Link className="section-link" to={link}>{linkLabel}</Link>
          {hasProducts && (
            <div className="carousel-arrows" role="group" aria-label={title + ' navigation'}>
              <button type="button" aria-label={'Previous ' + title.toLowerCase()} aria-controls={trackId}
                aria-disabled={edges.start} onClick={() => scrollTo('previous')}>
                <CarouselChevron />
              </button>
              <button type="button" aria-label={'Next ' + title.toLowerCase()} aria-controls={trackId}
                aria-disabled={edges.end} onClick={() => scrollTo('next')}>
                <CarouselChevron />
              </button>
            </div>
          )}
        </div>
      </div>
      {hasProducts ? (
        <ul ref={trackRef} id={trackId} className="product-carousel" role="list" aria-labelledby={titleId} tabIndex={0}
          onScroll={(event) => updateEdges(event.currentTarget)} onKeyDown={handleKeys}>
          {products.map((product) => <li key={product.id}><ProductCard product={product} /></li>)}
        </ul>
      ) : emptyState}
    </section>
  )
}

export function CarouselChevron() {
  return (
    <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="m9 6 6 6-6 6" />
    </svg>
  )
}

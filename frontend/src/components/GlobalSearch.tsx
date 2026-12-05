import { useEffect, useId, useRef, useState } from 'react'
import type { FormEvent, KeyboardEvent } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useLocation, useNavigate } from 'react-router'
import { Artwork } from './Artwork'
import { api } from '../lib/api'
import type { ProductSummary } from '../lib/api'
import { formatPrice, platformLabel, regionLabel } from '../lib/format'

type SearchOption =
  | { kind: 'title'; title: string }
  | { kind: 'product'; product: ProductSummary }
  | { kind: 'all'; title: string }

export function GlobalSearch() {
  const { pathname, search } = useLocation()
  const navigate = useNavigate()
  const id = useId()
  const root = useRef<HTMLDivElement>(null)
  const [value, setValue] = useState(pathname === '/store' ? new URLSearchParams(search).get('q') ?? '' : '')
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const typed = value.trim()
  const [debounced, setDebounced] = useState('')
  useEffect(() => {
    if (!open || !typed) return
    const timeout = window.setTimeout(() => setDebounced(typed), 250)
    return () => window.clearTimeout(timeout)
  }, [open, typed])

  const popular = useQuery({ queryKey: ['catalog', 'popular-searches'], queryFn: ({ signal }) => api.popularSearches(signal),
    enabled: open && !typed, staleTime: 60_000 })
  const results = useQuery({
    // Switching keys immediately lets the previous fetch abort during the debounce.
    queryKey: ['catalog', 'suggestions', open ? typed : null],
    enabled: open && Boolean(typed) && typed === debounced,
    queryFn: ({ signal }) => api.products(new URLSearchParams({ q: typed, limit: '8' }).toString(), signal),
  })
  const products = typed === debounced ? results.data?.products ?? [] : []
  const names = new Map<string, string>()
  for (const product of products) {
    if (!names.has(product.name.toLowerCase())) names.set(product.name.toLowerCase(), product.name)
  }
  const options: SearchOption[] = typed ? [
    ...[...names.values()].slice(0, 4).map((title): SearchOption => ({ kind: 'title', title })),
    ...products.map((product): SearchOption => ({ kind: 'product', product })),
    { kind: 'all', title: typed },
  ] : (popular.data ?? []).map((title): SearchOption => ({ kind: 'title', title }))
  const optionId = (index: number) => id + '-option-' + index
  const activeOption = options[active]

  useEffect(() => {
    if (!open) return
    function outside(event: PointerEvent) {
      if (event.target instanceof Node && !root.current?.contains(event.target)) {
        setOpen(false)
        setActive(-1)
      }
    }
    document.addEventListener('pointerdown', outside)
    return () => document.removeEventListener('pointerdown', outside)
  }, [open])
  useEffect(() => {
    if (open && active >= 0) document.getElementById(id + '-option-' + active)?.scrollIntoView({ block: 'nearest' })
  }, [active, id, open])

  function searchStore(query: string) {
    const params = new URLSearchParams(pathname === '/store' ? search : '')
    if (query) params.set('q', query)
    else params.delete('q')
    params.delete('page')
    setOpen(false)
    void navigate({ pathname: '/store', search: params.toString() })
  }

  function select(option: SearchOption) {
    if (option.kind === 'product') {
      setOpen(false)
      void navigate('/products/' + encodeURIComponent(option.product.slug))
    } else searchStore(option.title)
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (open && activeOption) select(activeOption)
    else searchStore(typed)
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Escape' && open) {
      event.preventDefault()
      setOpen(false)
      setActive(-1)
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      setOpen(true)
      if (pending || !options.length) return
      setActive((index) => event.key === 'ArrowDown'
        ? (index + 1) % options.length
        : index <= 0 ? options.length - 1 : index - 1)
    }
  }

  const pending = typed ? typed !== debounced || results.isPending : popular.isPending
  const failed = typed ? typed === debounced && results.isError : popular.isError
  return (
    <div ref={root} className="search-control" onBlur={(event) => {
      if (!event.currentTarget.contains(event.relatedTarget)) {
        setOpen(false)
        setActive(-1)
      }
    }}>
      <form className="site-search" role="search" onSubmit={submit}>
        <label htmlFor={id} className="sr-only">Search games</label>
        <input id={id} name="q" type="search" role="combobox" aria-autocomplete="list" aria-expanded={open}
          aria-controls={open ? id + '-results' : undefined}
          aria-activedescendant={open && activeOption ? optionId(active) : undefined}
          placeholder="Search games" value={value} maxLength={200} autoComplete="off"
          onFocus={() => setOpen(true)} onClick={() => setOpen(true)} onKeyDown={onKeyDown}
          onChange={(event) => { setValue(event.target.value); setActive(-1); setOpen(true) }} />
        <button type="submit" aria-label="Submit search"><SearchIcon /></button>
      </form>
      {open && <div className="search-dropdown">
        <p className="search-heading">{typed ? 'Search suggestions' : 'Popular searches'}</p>
        {pending && <p className="search-message" role="status">Loading suggestions…</p>}
        {failed && <div className="search-message" role="alert">
          <span>Could not load suggestions.</span>
          <button type="button" className="text-button" onClick={() => void (typed ? results.refetch() : popular.refetch())}>Try again</button>
        </div>}
        {!pending && !failed && (typed ? products.length === 0 : options.length === 0) &&
          <p className="search-message" role="status">{typed ? 'No matching games.' : 'No popular searches yet.'}</p>}
        <ul id={id + '-results'} role="listbox" aria-label={typed ? 'Matching games' : 'Popular searches'}>
          {options.map((option, index) => (
            <li key={option.kind === 'product' ? option.product.id : option.kind + option.title}
              id={optionId(index)} role="option" aria-selected={active === index}
              className={'search-option search-option--' + option.kind}
              onMouseDown={(event) => event.preventDefault()} onClick={() => select(option)}>
              {option.kind === 'title' ? <><SearchIcon />{option.title}</> :
                option.kind === 'all' ? 'View all results' : <>
                  <Artwork key={option.product.coverUrl} source={option.product.coverUrl} title={option.product.name} />
                  <span className="search-product-copy"><strong>{option.product.name}</strong>
                    <span>{platformLabel(option.product.platform)} · {regionLabel(option.product.region)}</span></span>
                  <span className="search-product-price">{option.product.cheapestOffer
                    ? formatPrice(option.product.cheapestOffer.priceCents) : 'Sold out'}</span>
                </>}
            </li>
          ))}
        </ul>
      </div>}
    </div>
  )
}

function SearchIcon() {
  return <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
    <circle cx="10.5" cy="10.5" r="6.5" /><path d="m16 16 4 4" strokeLinecap="round" />
  </svg>
}

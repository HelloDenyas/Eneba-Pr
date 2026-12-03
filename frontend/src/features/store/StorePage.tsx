import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useSearchParams } from 'react-router'
import { ProductGrid } from '../../components/ProductCard'
import { ErrorState, Loading } from '../../components/Status'
import { ApiError, api } from '../../lib/api'
import { platformLabel, regionLabel } from '../../lib/format'

type FilterKey = 'platform' | 'region'

function normalizeFilters(params: URLSearchParams) {
  for (const key of ['platform', 'region'] as const) {
    const current = params.getAll(key)
    const normalized = [...new Set(current.map((value) =>
      key === 'platform' ? value.trim().toLowerCase() : value.trim().toUpperCase(),
    ))]
    if (current.length === normalized.length && current.every((value, i) => value === normalized[i])) continue

    params.delete(key)
    for (const value of normalized) params.append(key, value)
  }
  return params
}

function readCents(text: string): number | null {
  const value = text.trim()
  if (!value) return null
  if (!/^\d+(?:[.,]\d{1,2})?$/.test(value)) throw new Error('Enter prices in EUR with up to two decimal places.')
  const [euros, decimals = ''] = value.split(/[.,]/)
  const cents = Number(euros) * 100 + Number(decimals.padEnd(2, '0'))
  if (cents > 2147483647) throw new Error('The price is too large.')
  return cents
}

function displayEuros(cents: string | null) {
  return cents && /^\d+$/.test(cents) ? (Number(cents) / 100).toFixed(2) : ''
}

function PriceFilters({ min, max, apply }: {
  min: string | null
  max: string | null
  apply: (minimum: number | null, maximum: number | null) => void
}) {
  const [error, setError] = useState('')

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    try {
      const minimum = readCents(String(values.get('minimum')))
      const maximum = readCents(String(values.get('maximum')))
      if (minimum !== null && maximum !== null && minimum > maximum) {
        throw new Error('Minimum price must be no more than maximum price.')
      }
      setError('')
      apply(minimum, maximum)
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : 'Enter a valid price range.')
    }
  }

  return (
    <form className="price-filter" onSubmit={submit}>
      <fieldset aria-describedby={error ? 'price-filter-error' : undefined}>
        <legend>Price (EUR)</legend>
        <div className="price-inputs">
          <label>Min<input name="minimum" inputMode="decimal" maxLength={14} placeholder="0.00" defaultValue={displayEuros(min)} /></label>
          <label>Max<input name="maximum" inputMode="decimal" maxLength={14} placeholder="Any" defaultValue={displayEuros(max)} /></label>
        </div>
        {error && <p id="price-filter-error" className="form-error" role="alert">{error}</p>}
        <button type="submit" className="button button-outline">Apply price</button>
      </fieldset>
    </form>
  )
}

function FilterGroup({ title, options, selected, label, toggle }: {
  title: string
  options: string[]
  selected: string[]
  label: (option: string) => string
  toggle: (option: string, checked: boolean) => void
}) {
  const values = [...new Set([...options, ...selected])]
  if (!values.length) return null
  return (
    <fieldset className="check-filter">
      <legend>{title}</legend>
      {values.map((option) => (
        <label key={option}>
          <input type="checkbox" checked={selected.includes(option)} onChange={(event) => toggle(option, event.currentTarget.checked)} />
          {label(option)}
        </label>
      ))}
    </fieldset>
  )
}

export function StorePage() {
  const [urlParams, setParams] = useSearchParams()
  const [filtersOpen, setFiltersOpen] = useState(false)
  const originalSearch = urlParams.toString()
  const params = normalizeFilters(new URLSearchParams(urlParams))
  const search = params.toString()

  useEffect(() => {
    if (search !== originalSearch && new URLSearchParams(window.location.search).toString() === originalSearch) {
      setParams(search, { replace: true })
    }
  }, [originalSearch, search, setParams])
  const term = params.get('q')?.trim()
  const filters = useQuery({ queryKey: ['catalog', 'filters'], queryFn: ({ signal }) => api.filters(signal) })
  const products = useQuery({ queryKey: ['catalog', 'products', search], queryFn: ({ signal }) => api.products(search, signal) })

  function changeFilters(change: (next: URLSearchParams) => void) {
    // Read the URL at interaction time so quick changes include the latest navigation.
    const next = normalizeFilters(new URLSearchParams(window.location.search))
    change(next)
    next.delete('page')
    setParams(next)
  }

  function toggleFilter(key: FilterKey, value: string, checked: boolean) {
    changeFilters((next) => {
      next.delete(key, value)
      if (checked) next.append(key, value)
    })
  }

  function changePage(page: number) {
    const next = normalizeFilters(new URLSearchParams(window.location.search))
    if (page === 1) next.delete('page')
    else next.set('page', String(page))
    setParams(next)
    document.getElementById('catalog-results')?.focus()
  }

  const min = params.get('min_price')
  const max = params.get('max_price')
  const platforms = params.getAll('platform')
  const regions = params.getAll('region')
  const hasFilters = platforms.length > 0 || regions.length > 0 || min !== null || max !== null

  function clearFilters() {
    changeFilters((next) => {
      for (const key of ['platform', 'region', 'min_price', 'max_price']) next.delete(key)
    })
  }

  const data = products.data
  const pages = data ? Math.max(1, Math.ceil(data.total / data.limit)) : 1

  return (
    <div className="page-shell inner-page">
      <h1 className="page-title">Game store</h1>
      <div className="store-layout">
        <aside className="filters-panel" aria-label="Catalog filters">
          <div className="filters-heading">
            <h2>Filters</h2>
            <button type="button" className="text-button mobile-filter-toggle" aria-expanded={filtersOpen} aria-controls="catalog-filter-groups" onClick={() => setFiltersOpen(!filtersOpen)}>
              {filtersOpen ? 'Hide filters' : 'Show filters'}
            </button>
            {hasFilters && <button className="text-button" type="button" onClick={clearFilters}>Clear filters</button>}
          </div>
          {filters.isPending && <p className="filter-message" role="status">Loading platforms and regions…</p>}
          {filters.isError && <p className="filter-message" role="alert">Could not load filter options. <button className="text-button" type="button" onClick={() => void filters.refetch()}>Retry</button></p>}
          <div id="catalog-filter-groups" className="filter-groups" data-open={filtersOpen}>
            <FilterGroup title="Platform" options={filters.data?.platforms ?? []} selected={platforms} label={platformLabel} toggle={(value, checked) => toggleFilter('platform', value, checked)} />
            <FilterGroup title="Region" options={filters.data?.regions ?? []} selected={regions} label={regionLabel} toggle={(value, checked) => toggleFilter('region', value, checked)} />
            <PriceFilters key={JSON.stringify([min, max])} min={min} max={max} apply={(minimum, maximum) => changeFilters((next) => {
              if (minimum === null) next.delete('min_price')
              else next.set('min_price', String(minimum))
              if (maximum === null) next.delete('max_price')
              else next.set('max_price', String(maximum))
            })} />
          </div>
        </aside>

        <section id="catalog-results" tabIndex={-1} aria-labelledby="results-heading" className="catalog-results">
          <div className="results-toolbar">
            <div>
              <h2 id="results-heading">{term ? <>Results for “{term}”</> : 'All games'}</h2>
              {data && <p role="status">{data.total} {data.total === 1 ? 'result' : 'results'}</p>}
              {term && <button className="text-button" type="button" onClick={() => changeFilters((next) => next.delete('q'))}>Clear search</button>}
            </div>
            <label className="sort-control">Sort by
              <select value={params.get('sort') ?? ''} onChange={(event) => {
                const sort = event.currentTarget.value
                changeFilters((next) => sort ? next.set('sort', sort) : next.delete('sort'))
              }}>
                <option value="">Recommended</option>
                <option value="popularity">Popularity</option>
                <option value="relevance">Relevance</option>
                <option value="price_asc">Price low to high</option>
                <option value="price_desc">Price high to low</option>
                <option value="name_asc">Name A–Z</option>
              </select>
            </label>
          </div>

          {products.isPending ? <Loading label="Loading games…" />
            : products.isError ? (
              <div>
                <ErrorState message={products.error instanceof ApiError && products.error.status === 400
                  ? 'The catalog URL contains an invalid filter or page.' : 'Could not load the catalog.'} retry={() => void products.refetch()} />
                {search && <button className="text-button mt-4" type="button" onClick={() => setParams({})}>Reset catalog URL</button>}
              </div>
            ) : data?.products.length ? <ProductGrid products={data.products} />
            : (
              <div className="notice">
                <p>{data?.total ? 'There are no games on this page.' : 'No games match your search and filters.'}</p>
                {data?.total ? <button className="button button-outline" type="button" onClick={() => changePage(1)}>Go to first page</button>
                  : search && <button className="button button-outline" type="button" onClick={() => setParams({})}>Show all games</button>}
              </div>
            )}

          {data && pages > 1 && data.page <= pages && (
            <nav className="pagination" aria-label="Catalog pages">
              <button className="button button-outline" type="button" disabled={data.page <= 1} onClick={() => changePage(data.page - 1)}>Previous</button>
              <span>Page {data.page} of {pages}</span>
              <button className="button button-outline" type="button" disabled={data.page >= pages} onClick={() => changePage(data.page + 1)}>Next</button>
            </nav>
          )}
        </section>
      </div>
    </div>
  )
}

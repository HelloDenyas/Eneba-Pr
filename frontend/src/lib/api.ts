export type OfferPrice = {
  id: number
  priceCents: number
  originalPriceCents: number | null
}

export type ProductSummary = {
  id: number
  slug: string
  name: string
  platform: string
  region: string
  coverUrl: string
  popularityRank: number | null
  cheapestOffer: OfferPrice | null
  inStock: boolean
}

export type SellerOffer = OfferPrice & {
  seller: { id: number; slug: string; name: string; rating: number }
  availableQuantity: number
}

export type ProductDetail = ProductSummary & {
  description: string
  offers: SellerOffer[]
}

export type ProductPage = { products: ProductSummary[]; page: number; limit: number; total: number }
export type ProductFilters = { platforms: string[]; regions: string[] }

export type Banner = {
  id: number
  slug: string
  title: string
  subtitle: string | null
  imageUrl: string
  targetProductSlug: string
  position: number
}

export class ApiError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message)
    this.name = 'ApiError'
  }
}

async function request<T>(path: string, signal: AbortSignal): Promise<T> {
  const response = await fetch('/api' + path, { signal, headers: { Accept: 'application/json' } })
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    throw new ApiError(response.status, typeof body?.error === 'string' ? body.error : 'The API is unavailable.')
  }
  return response.json()
}

export const api = {
  banners: (signal: AbortSignal) => request<Banner[]>('/homepage/banners', signal),
  bestSellers: (signal: AbortSignal) => request<ProductSummary[]>('/homepage/best-sellers', signal),
  deals: (signal: AbortSignal) => request<ProductSummary[]>('/homepage/deals', signal),
  products: (search: string, signal: AbortSignal) =>
    request<ProductPage>(search ? '/products?' + search : '/products', signal),
  filters: (signal: AbortSignal) => request<ProductFilters>('/products/filters', signal),
  product: (slug: string, signal: AbortSignal) =>
    request<ProductDetail>('/products/' + encodeURIComponent(slug), signal),
}

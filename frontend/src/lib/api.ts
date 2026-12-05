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

export type QuoteSelection = { offerId: number; quantity: number }
export type QuoteItem = QuoteSelection & {
  offer: {
    product: Pick<ProductSummary, 'slug' | 'name' | 'platform' | 'region' | 'coverUrl'>
    seller: SellerOffer['seller']
    priceCents: number
    availableQuantity: number
  } | null
  issue?: 'offer_not_found' | 'insufficient_stock'
  lineTotalCents: number | null
}
export type CartQuote = { items: QuoteItem[]; currency: 'EUR'; totalCents: number; canCheckout: boolean }

export type OrderSummary = {
  id: number
  createdAt: string
  currency: 'EUR'
  totalCents: number
  paymentStatus: 'simulated_paid'
}
export type OrderItem = {
  id: number
  offerId: number
  quantity: number
  priceCents: number
  lineTotalCents: number
  product: NonNullable<QuoteItem['offer']>['product']
  seller: SellerOffer['seller']
  keys: string[]
}
export type OrderDetail = OrderSummary & { items: OrderItem[] }
export type OrderPage = { orders: OrderSummary[]; page: number; limit: number; hasMore: boolean }

export type AuthUser = { id: number; email: string }
export type Credentials = { email: string; password: string }

export class ApiError extends Error {
  readonly status: number
  readonly retryAfterSeconds?: number
  readonly body?: unknown

  constructor(status: number, message: string, retryAfterSeconds?: number, body?: unknown) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.retryAfterSeconds = retryAfterSeconds
    this.body = body
  }
}

type RequestOptions = RequestInit & { emptyResponse?: boolean }

function request(path: string, options: RequestOptions & { emptyResponse: true }): Promise<void>
function request<T>(path: string, options?: RequestOptions): Promise<T>
async function request(path: string, { emptyResponse, ...options }: RequestOptions = {}): Promise<unknown> {
  const headers = new Headers(options.headers)
  headers.set('Accept', 'application/json')
  const response = await fetch('/api' + path, { ...options, headers, credentials: 'same-origin' })
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    const header = response.headers.get('Retry-After')
    const retryAfter = header && /^\d+$/.test(header) ? Number(header) : undefined
    throw new ApiError(response.status, typeof body?.error === 'string' ? body.error : 'The API is unavailable.', retryAfter, body)
  }
  if (response.status === 204 && emptyResponse) return
  return response.json()
}

function submitCredentials(path: string, credentials: Credentials) {
  return request<AuthUser>(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(credentials),
  })
}

const checkoutTimeoutMs = 25_000

export const api = {
  banners: (signal: AbortSignal) => request<Banner[]>('/homepage/banners', { signal }),
  bestSellers: (signal: AbortSignal) => request<ProductSummary[]>('/homepage/best-sellers', { signal }),
  deals: (signal: AbortSignal) => request<ProductSummary[]>('/homepage/deals', { signal }),
  products: (search: string, signal: AbortSignal) =>
    request<ProductPage>(search ? '/products?' + search : '/products', { signal }),
  popularSearches: (signal: AbortSignal) => request<string[]>('/products/popular-searches', { signal }),
  filters: (signal: AbortSignal) => request<ProductFilters>('/products/filters', { signal }),
  product: (slug: string, signal: AbortSignal) =>
    request<ProductDetail>('/products/' + encodeURIComponent(slug), { signal }),
  cartQuote: (items: QuoteSelection[], signal: AbortSignal) => request<CartQuote>('/cart/quote', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ items }), signal,
  }),
  checkout: (body: string, key: string, ownerId: number) => {
    const signal = AbortSignal.timeout(checkoutTimeoutMs)
    return request<Pick<OrderDetail, 'id'>>('/checkout', {
      method: 'POST', body, signal,
      headers: { 'Content-Type': 'application/json', 'Idempotency-Key': key, 'X-Expected-Account-ID': String(ownerId) },
    }).catch((error: unknown) => {
      // Body readers may report a generic abort or an incomplete HTTP error.
      signal.throwIfAborted()
      throw error
    })
  },
  orders: (page: number, ownerId: number, signal: AbortSignal) => request<OrderPage>('/orders?page=' + page, {
    signal, headers: { 'X-Expected-Account-ID': String(ownerId) },
  }),
  order: (id: string, ownerId: number, signal: AbortSignal) => request<OrderDetail>('/orders/' + encodeURIComponent(id), {
    signal, headers: { 'X-Expected-Account-ID': String(ownerId) },
  }),
  me: (signal: AbortSignal) => request<AuthUser>('/auth/me', { signal }),
  register: (credentials: Credentials) => submitCredentials('/auth/register', credentials),
  login: (credentials: Credentials) => submitCredentials('/auth/login', credentials),
  logout: () => request('/auth/logout', { method: 'POST', emptyResponse: true }),
}

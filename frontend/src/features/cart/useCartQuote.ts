import { useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../../lib/api'
import { useCart } from './state'

export function useCartQuote() {
  const { items, applyDecreases } = useCart()
  const selection = items.map(({ offerId, quantity }) => ({ offerId, quantity }))
  const query = useQuery({
    queryKey: ['cart', 'quote', selection],
    queryFn: ({ signal }) => api.cartQuote(selection, signal),
    enabled: selection.length > 0,
    gcTime: 0,
    networkMode: 'always',
    refetchInterval: 15_000,
    refetchOnWindowFocus: 'always',
  })
  const live = query.isSuccess && !query.isFetching && !query.isPaused
  const quote = query.isSuccess ? query.data : undefined

  useEffect(() => {
    if (live && quote) applyDecreases(quote.items)
  }, [live, quote, applyDecreases])

  const lines = new Map(quote?.items.map((line) => [line.offerId, line]))
  return { items, lines, live, quote, query }
}

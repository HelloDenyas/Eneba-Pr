import { useQuery } from '@tanstack/react-query'

async function getHealth(signal: AbortSignal) {
  const response = await fetch('/api/health', { signal })

  if (!response.ok) {
    throw new Error('The marketplace API or database is unavailable.')
  }

  const health = await response.json()
  if (health?.status !== 'ok' || health?.database !== 'up') {
    throw new Error('The marketplace API returned an unexpected response.')
  }

  return true
}

export function HealthPage() {
  const health = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => getHealth(signal),
    retry: false,
  })

  return (
    <>
      <h1 className="text-4xl font-semibold tracking-tight">Marketplace</h1>
      <p className="mt-4 text-slate-300" role="status">
        {health.isPending && 'Checking the API and database…'}
        {health.isSuccess && 'API and database are connected.'}
        {health.isError && health.error.message}
      </p>
    </>
  )
}

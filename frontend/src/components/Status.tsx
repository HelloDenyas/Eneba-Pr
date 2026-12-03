import { Link } from 'react-router'

export function Loading({ label }: { label: string }) {
  return (
    <div className="notice" role="status">
      <span className="spinner" aria-hidden="true" />
      {label}
    </div>
  )
}

export function ErrorState({ message, retry }: { message: string; retry: () => void }) {
  return (
    <div className="notice" role="alert">
      <p>{message}</p>
      <button className="button button-outline" type="button" onClick={retry}>Try again</button>
    </div>
  )
}

export function NotFound({ product = false }: { product?: boolean }) {
  return (
    <div className="page-shell py-16 sm:py-24">
      <div className="notice notice--large">
        <h1 className="text-3xl font-bold text-white">{product ? 'Game not found' : 'Page not found'}</h1>
        <p>{product ? 'This version of the game is unavailable.' : 'The address does not match a page in the store.'}</p>
        <Link className="button button-primary" to="/store">Browse the store</Link>
      </div>
    </div>
  )
}

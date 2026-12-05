import { Link, Navigate, Outlet, useLocation } from 'react-router'
import { ErrorState, Loading } from '../../components/Status'
import { recoveryPath, useRecovery } from '../orders/recovery'
import { authError } from './errors'
import { authLink } from './navigation'
import { useAuth } from './session'

export function ProtectedRoute() {
  const { session, checkingAccount } = useAuth()
  const { pathname, search, hash } = useLocation()

  if (session.isError) {
    return (
      <div className="page-shell auth-page">
        <ErrorState message={authError(session.error, 'Could not verify your session. Try again.')}
          retry={() => { void session.refetch() }} />
      </div>
    )
  }
  if (session.isPending || checkingAccount) return <div className="page-shell auth-page"><Loading label="Checking your session…" /></div>
  if (!session.data) return <Navigate to={authLink('/login', pathname + search + hash)} replace />
  return <Outlet />
}

export function AccountPage() {
  const { session } = useAuth()
  const { attempt } = useRecovery()

  return (
    <section className="page-shell auth-page" aria-labelledby="account-heading">
      <div className="auth-panel">
        <h1 id="account-heading">Your account</h1>
        <dl className="account-details">
          <dt>Email address</dt>
          <dd>{session.data?.email}</dd>
        </dl>
        <div className="mt-4 flex flex-wrap gap-2">
          <Link className="button button-outline" to="/orders">My orders</Link>
          {attempt && <Link className="button button-primary" to={recoveryPath}>Recover purchase</Link>}
        </div>
      </div>
    </section>
  )
}

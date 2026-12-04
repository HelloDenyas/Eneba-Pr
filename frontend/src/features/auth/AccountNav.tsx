import { useState } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router'
import { authError } from './errors'
import { authLink } from './navigation'
import { useAuth } from './session'

export function AccountNav() {
  const { session, busy, signOut } = useAuth()
  const { pathname, search, hash } = useLocation()
  const navigate = useNavigate()
  const [logoutError, setLogoutError] = useState('')
  const returnTo = /^\/(login|register)\/*$/i.test(pathname)
    ? new URLSearchParams(search).get('returnTo')
    : pathname + search + hash

  async function logout() {
    setLogoutError('')
    try {
      await signOut()
      if (pathname === '/account') void navigate('/', { replace: true })
    } catch (error) {
      setLogoutError(authError(error, 'Could not sign out. Try again.'))
    }
  }

  return (
    <>
      <nav className="account-nav" aria-label="Account navigation">
        {session.data ? (
          <>
            <NavLink to="/account" className="account-link">Account</NavLink>
            <button type="button" className="button button-outline" disabled={busy} onClick={() => { void logout() }}>
              {busy ? 'Signing out…' : 'Sign out'}
            </button>
          </>
        ) : session.isError ? (
          <button type="button" className="button button-outline" disabled={session.isFetching || busy}
            onClick={() => { void session.refetch() }}>
            {session.isFetching ? 'Checking session…' : 'Retry session'}
          </button>
        ) : session.isPending ? (
          <span className="account-status" role="status">Checking session…</span>
        ) : (
          <>
            <Link to={authLink('/login', returnTo)} className="account-link">Sign in</Link>
            <Link to={authLink('/register', returnTo)} className="button button-primary">Register</Link>
          </>
        )}
      </nav>
      {session.isError && !session.data && <p className="header-auth-error" role="alert">Could not verify your session.</p>}
      {logoutError && session.data && <p className="header-auth-error" role="alert">{logoutError}</p>}
    </>
  )
}

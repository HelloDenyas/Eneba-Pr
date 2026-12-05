import { useEffect } from 'react'
import type { FormEvent } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router'
import { CartConfirmation } from '../features/cart/CartConfirmation'
import { MiniCart } from '../features/cart/MiniCart'
import { AccountNav } from '../features/auth/AccountNav'

function Brand() {
  return <Link className="brand" to="/" aria-label="Keyframe home"><span className="brand-mark" aria-hidden="true"><i /></span>keyframe<span className="brand-dot" aria-hidden="true">.</span></Link>
}

export function Layout() {
  const { pathname, search } = useLocation()
  const navigate = useNavigate()
  const currentQuery = pathname === '/store' ? new URLSearchParams(search).get('q') ?? '' : ''

  useEffect(() => {
    window.scrollTo(0, 0)
  }, [pathname])

  function submitSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const field = event.currentTarget.elements.namedItem('q')
    if (!(field instanceof HTMLInputElement)) return
    const query = field.value.trim()
    field.value = query
    const params = new URLSearchParams(pathname === '/store' ? window.location.search : '')
    if (query) params.set('q', query)
    else params.delete('q')
    params.delete('page')
    navigate({ pathname: '/store', search: params.toString() })
  }

  return (
    <div className="site">
      <a className="skip-link" href="#main-content">Skip to content</a>
      <header className="site-header">
        <div className="page-shell header-content">
          <Brand />
          <form className="site-search" role="search" onSubmit={submitSearch}>
            <label htmlFor="global-search" className="sr-only">Search games</label>
            <input id="global-search" key={currentQuery} name="q" type="search" placeholder="Search games" defaultValue={currentQuery} maxLength={200} />
            <button type="submit" aria-label="Submit search">
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
                <circle cx="10.5" cy="10.5" r="6.5" /><path d="m16 16 4 4" strokeLinecap="round" />
              </svg>
            </button>
          </form>
          <nav className="site-nav" aria-label="Main navigation">
            <NavLink to="/" end>Home</NavLink>
            <NavLink to="/store">Store</NavLink>
          </nav>
          <AccountNav />
          <MiniCart />
        </div>
      </header>
      <main id="main-content" tabIndex={-1} className="site-main">
        <p className="page-shell py-2 text-sm text-white">Simulated marketplace. Prices, stock and seller listings are for demonstration only.</p>
        <Outlet />
      </main>
      <footer className="site-footer">
        <div className="page-shell footer-content">
          <Brand />
          <nav aria-label="Footer navigation">
            <Link to="/">Home</Link>
            <Link to="/store">Browse games</Link>
          </nav>
          <div>
            <a className="underline underline-offset-4" href="https://www.igdb.com/">Game data and artwork via IGDB</a>
          </div>
        </div>
      </footer>
      <CartConfirmation />
    </div>
  )
}

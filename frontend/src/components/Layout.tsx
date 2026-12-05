import { useEffect } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router'
import { CartConfirmation } from '../features/cart/CartConfirmation'
import { MiniCart } from '../features/cart/MiniCart'
import { GlobalSearch } from './GlobalSearch'
import { AccountNav } from '../features/auth/AccountNav'

function Brand() {
  return <Link className="brand" to="/" aria-label="Keyframe home"><span className="brand-mark" aria-hidden="true"><i /></span>keyframe<span className="brand-dot" aria-hidden="true">.</span></Link>
}

export function Layout() {
  const { pathname, hash, key } = useLocation()

  useEffect(() => {
    if (!hash) window.scrollTo(0, 0)
  }, [pathname, hash])

  return (
    <div className="site">
      <a className="skip-link" href="#main-content">Skip to content</a>
      <header className="site-header">
        <div className="page-shell header-content">
          <Brand />
          <GlobalSearch key={key} />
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

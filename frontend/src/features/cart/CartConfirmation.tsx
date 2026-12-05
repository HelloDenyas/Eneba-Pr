import { useId, useLayoutEffect, useRef } from 'react'
import type { KeyboardEvent } from 'react'
import { useNavigate } from 'react-router'
import { CartIcon } from './controls'
import { useCart } from './state'

export function CartConfirmation() {
  const { confirmation, dismissConfirmation, items } = useCart()
  const navigate = useNavigate()
  const dialog = useRef<HTMLDialogElement>(null)
  const closeButton = useRef<HTMLButtonElement>(null)
  const continueButton = useRef<HTMLButtonElement>(null)
  const viewButton = useRef<HTMLButtonElement>(null)
  const viewCart = useRef(false)
  const title = useId()
  const description = useId()
  const count = items.reduce((sum, item) => sum + item.quantity, 0)

  useLayoutEffect(() => {
    const element = dialog.current
    if (!element || !confirmation) return
    element.showModal()
    continueButton.current?.focus({ preventScroll: true })
    return () => {
      element.close()
      const target = !viewCart.current && confirmation.isConnected
        ? confirmation : document.getElementById('main-content')
      target?.focus({ preventScroll: true })
      viewCart.current = false
    }
  }, [confirmation])

  function trapFocus(event: KeyboardEvent<HTMLDialogElement>) {
    if (event.key !== 'Tab') return
    const first = closeButton.current
    const last = viewButton.current
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault()
      last?.focus()
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault()
      first?.focus()
    }
  }

  return (
    <dialog ref={dialog} className="cart-confirmation" aria-labelledby={title} aria-describedby={description}
      onKeyDown={trapFocus} onCancel={(event) => {
        event.preventDefault()
        dismissConfirmation()
      }}>
      <button ref={closeButton} className="cart-confirmation-close" type="button" aria-label="Close confirmation"
        onClick={dismissConfirmation}>
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
          <path d="m6 6 12 12M18 6 6 18" strokeLinecap="round" />
        </svg>
      </button>
      <div className="cart-confirmation-icon" aria-hidden="true">
        <CartIcon size={64} />
        <svg className="cart-confirmation-check" width="30" height="30" viewBox="0 0 24 24" fill="none">
          <path d="m6 12 4 4 8-8" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </div>
      <h2 id={title}>Added to cart</h2>
      <p id={description}>{count} {count === 1 ? 'item' : 'items'} in your cart</p>
      <div className="cart-confirmation-actions">
        <button ref={continueButton} className="button button-primary" type="button" onClick={dismissConfirmation}>Continue shopping</button>
        <button ref={viewButton} className="button button-outline" type="button" onClick={() => {
          viewCart.current = true
          dismissConfirmation()
          void navigate('/cart')
        }}>View cart</button>
      </div>
    </dialog>
  )
}

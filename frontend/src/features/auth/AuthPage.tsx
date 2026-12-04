import { useState } from 'react'
import type { FormEvent } from 'react'
import { Link, Navigate, useLocation } from 'react-router'
import { authError } from './errors'
import { authLink, safeReturnPath } from './navigation'
import { useAuth } from './session'

type Mode = 'login' | 'register'
type Fields = Partial<Record<'email' | 'password' | 'confirmation', string>>

function validEmail(value: string) {
  if (value.length > 254 || !/^[\x21-\x7e]+$/.test(value)) return false
  const [local, domain, extra] = value.split('@')
  if (!local || !domain || extra !== undefined || local.length > 64) return false
  if (!/^[a-z0-9!#$%&'*+/=?^_\x60{|}~-]+(?:\.[a-z0-9!#$%&'*+/=?^_\x60{|}~-]+)*$/.test(local)) return false
  const labels = domain.split('.')
  return labels.length >= 2 && labels.every((label) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label))
}

function PasswordField({ name, label, autoComplete, error, hint }: {
  name: 'password' | 'confirmation'
  label: string
  autoComplete: 'current-password' | 'new-password'
  error?: string
  hint?: string
}) {
  const [visible, setVisible] = useState(false)
  const id = 'auth-' + name
  const description = [hint && id + '-hint', error && id + '-error'].filter(Boolean).join(' ')

  return (
    <div className="auth-field">
      <label htmlFor={id}>{label}</label>
      <div className="password-control">
        <input id={id} name={name} type={visible ? 'text' : 'password'} autoComplete={autoComplete}
          required spellCheck={false} aria-invalid={Boolean(error)} aria-describedby={description || undefined} />
        <button className="button button-outline" type="button" aria-controls={id}
          aria-label={(visible ? 'Hide ' : 'Show ') + label.toLowerCase()}
          onClick={() => setVisible((previous) => !previous)}>{visible ? 'Hide' : 'Show'}</button>
      </div>
      {hint && <p className="auth-hint" id={id + '-hint'}>{hint}</p>}
      {error && <p className="auth-error" id={id + '-error'}>{error}</p>}
    </div>
  )
}

export function AuthPage({ mode }: { mode: Mode }) {
  const { busy, session, signIn } = useAuth()
  const { search } = useLocation()
  const [fields, setFields] = useState<Fields>({})
  const [submitError, setSubmitError] = useState('')
  const registering = mode === 'register'
  const heading = registering ? 'Create an account' : 'Sign in'
  const destination = safeReturnPath(new URLSearchParams(search).get('returnTo'))

  if (session.data) return <Navigate to={destination} replace />

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return

    const form = event.currentTarget
    const values = new FormData(form)
    const rawEmail = String(values.get('email') ?? '').replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '')
    const email = rawEmail.toLowerCase()
    const password = String(values.get('password') ?? '')
    const nextFields: Fields = {}

    if (!/^[\x21-\x7e]+$/.test(rawEmail) || !validEmail(email)) nextFields.email = 'Enter a valid email address.'
    if ([...password].length < 12) nextFields.password = 'Use at least 12 characters.'
    else if (new TextEncoder().encode(password).length > 128) nextFields.password = 'Your password is too long.'
    if (registering && password !== values.get('confirmation')) nextFields.confirmation = 'Passwords must match.'

    setFields(nextFields)
    setSubmitError('')
    const firstInvalid = Object.keys(nextFields)[0]
    if (firstInvalid) {
      const field = form.elements.namedItem(firstInvalid)
      if (field instanceof HTMLElement) field.focus()
      return
    }

    try {
      await signIn(mode, { email, password })
    } catch (error) {
      setSubmitError(authError(error, registering ? 'Could not create your account. Try again.' : 'Could not sign in. Try again.'))
    }
  }

  return (
    <section className="page-shell auth-page" aria-labelledby="auth-heading">
      <div className="auth-panel">
        <h1 id="auth-heading">{heading}</h1>
        <form className="auth-form" onSubmit={submit} noValidate aria-busy={busy}>
          <div className="auth-field">
            <label htmlFor="auth-email">Email address</label>
            <input id="auth-email" name="email" type="email" autoComplete="email" autoCapitalize="none"
              required spellCheck={false} aria-invalid={Boolean(fields.email)}
              aria-describedby={fields.email ? 'auth-email-error' : undefined} />
            {fields.email && <p className="auth-error" id="auth-email-error">{fields.email}</p>}
          </div>
          <PasswordField name="password" label="Password" error={fields.password}
            autoComplete={registering ? 'new-password' : 'current-password'}
            hint={registering ? 'Use at least 12 characters.' : undefined} />
          {registering && <PasswordField name="confirmation" label="Confirm password"
            autoComplete="new-password" error={fields.confirmation} />}
          {submitError && <p className="auth-error" role="alert">{submitError}</p>}
          <button type="submit" className="button button-primary auth-submit" disabled={busy}>
            {busy ? (registering ? 'Creating account…' : 'Signing in…') : heading}
          </button>
        </form>
        <p className="auth-switch">
          {registering ? 'Already have an account? ' : 'New to Keyframe? '}
          <Link to={authLink(registering ? '/login' : '/register', destination)}>
            {registering ? 'Sign in' : 'Create an account'}
          </Link>
        </p>
      </div>
    </section>
  )
}

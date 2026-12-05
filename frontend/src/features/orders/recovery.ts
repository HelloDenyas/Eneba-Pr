import { useSyncExternalStore } from 'react'
import { readAttempt, sharedAttemptKey } from './attempt'
import type { PurchaseAttempt } from './attempt'

export const recoveryPath = '/checkout?recover=1'
const changed = 'keyframe-purchase-recovery'
const unavailable = Symbol('unavailable')

function currentRecord() {
  try { return localStorage.getItem(sharedAttemptKey) }
  catch { return unavailable }
}

function subscribe(update: () => void) {
  function receive(event: StorageEvent) {
    if (event.key === sharedAttemptKey || event.key === null) update()
  }
  window.addEventListener('storage', receive)
  window.addEventListener(changed, update)
  return () => {
    window.removeEventListener('storage', receive)
    window.removeEventListener(changed, update)
  }
}

export function notifyRecovery() {
  window.dispatchEvent(new Event(changed))
}

export function saveRecovery(attempt: PurchaseAttempt | null) {
  if (attempt) localStorage.setItem(sharedAttemptKey, JSON.stringify(attempt))
  else localStorage.removeItem(sharedAttemptKey)
  notifyRecovery()
}

export function useRecovery() {
  const raw = useSyncExternalStore(subscribe, currentRecord)
  try {
    if (raw !== unavailable) return { attempt: readAttempt(raw), available: true }
  } catch { /* Invalid records block new purchases. */ }
  return { attempt: null, available: false }
}

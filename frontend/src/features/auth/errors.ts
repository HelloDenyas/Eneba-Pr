import { ApiError } from '../../lib/api'

export function authError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    switch (error.status) {
      case 401: return 'The email or password is incorrect.'
      case 409: return 'An account already uses this email.'
      case 429: {
        const seconds = error.retryAfterSeconds
        if (!seconds) return 'Too many attempts. Try again shortly.'
        const wait = seconds >= 60
          ? Math.ceil(seconds / 60) + ' min'
          : seconds + (seconds === 1 ? ' second' : ' seconds')
        return 'Too many attempts. Try again in ' + wait + '.'
      }
      case 403: return 'The request was blocked. Open Keyframe at its configured address and try again.'
      case 400:
      case 413: return 'Check the information you entered and try again.'
    }
  }
  if (error instanceof TypeError) return 'Could not reach Keyframe. Check your connection and try again.'
  return fallback
}

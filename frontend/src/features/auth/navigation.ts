export function safeReturnPath(value: string | null): string {
  if (!value?.startsWith('/') || value.startsWith('//') || /[\\\u0000-\u0020\u007f]/.test(value)) return '/'
  try {
    const url = new URL(value, window.location.origin)
    const pathname = decodeURIComponent(url.pathname)
    if (url.origin !== window.location.origin || pathname.startsWith('//') ||
      /[\\\u0000-\u001f\u007f]/.test(pathname) || /^\/(login|register)\/*$/i.test(pathname)) return '/'
    return url.pathname + url.search + url.hash
  } catch {
    return '/'
  }
}

export function authLink(page: '/login' | '/register', returnTo: string | null): string {
  const destination = safeReturnPath(returnTo)
  return destination === '/' ? page : page + '?' + new URLSearchParams({ returnTo: destination })
}

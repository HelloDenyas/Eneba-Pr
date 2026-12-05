import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { UseQueryResult } from '@tanstack/react-query'
import { createContext, useContext, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { ApiError, api } from '../../lib/api'
import type { AuthUser, Credentials } from '../../lib/api'

const sessionKey = ['auth', 'session'] as const
const sessionNotice = 'session-changed'
// Private data queries should use this prefix and include the account ID in their key.
const accountKey = ['account'] as const

type AuthContextValue = {
  session: UseQueryResult<AuthUser | null>
  busy: boolean
  checkingAccount: boolean
  signIn: (mode: 'login' | 'register', credentials: Credentials) => Promise<void>
  signOut: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const client = useQueryClient()
  const operation = useRef<(() => Promise<AuthUser | null>) | null>(null)
  const locked = useRef(false)
  const refreshAfterMutation = useRef(false)
  const channel = useRef<BroadcastChannel | null>(null)
  const [checkingRemote, setCheckingRemote] = useState(false)
  const remoteCheck = useRef(0)
  const previousAccount = useRef<number | null | undefined>(undefined)

  const mutation = useMutation({
    networkMode: 'always',
    retry: false,
    onMutate: () => client.cancelQueries({ queryKey: sessionKey, exact: true }),
    mutationFn: () => {
      const submit = operation.current
      operation.current = null
      if (!submit) throw new Error('No authentication operation is pending.')
      return submit()
    },
    onSuccess: async (user) => {
      // Cancel again in case a session check was started while the request was in flight.
      await client.cancelQueries({ queryKey: sessionKey, exact: true })
      if (!refreshAfterMutation.current) {
        updateAccount(user)
        client.setQueryData(sessionKey, user)
      }
      channel.current?.postMessage(sessionNotice)
    },
    onError: (error) => {
      if (!(error instanceof ApiError) || error.status >= 500) {
        // An interrupted response may have changed the cookie. Recheck once the mutation settles.
        void client.invalidateQueries({ queryKey: sessionKey, exact: true, refetchType: 'none' })
      }
    },
  })

  const session = useQuery({
    queryKey: sessionKey,
    enabled: !mutation.isPending,
    networkMode: 'always',
    refetchOnReconnect: true,
    refetchOnWindowFocus: 'always',
    staleTime: 30_000,
    queryFn: async ({ signal }) => {
      let user: AuthUser | null
      try {
        user = await api.me(signal)
      } catch (error) {
        if (!(error instanceof ApiError) || error.status !== 401) throw error
        user = null
      }
      signal.throwIfAborted()
      updateAccount(user)
      return user
    },
  })
  const { refetch } = session

  function updateAccount(user: AuthUser | null) {
    const account = user?.id ?? null
    if (previousAccount.current !== undefined && previousAccount.current !== account) {
      client.removeQueries({ queryKey: accountKey })
    }
    previousAccount.current = account
  }

  useEffect(() => {
    if (typeof BroadcastChannel === 'undefined') return
    const tabChannel = new BroadcastChannel('keyframe-auth')
    channel.current = tabChannel

    async function receive(event: MessageEvent<unknown>) {
      if (event.data !== sessionNotice) return
      const check = ++remoteCheck.current
      setCheckingRemote(true)
      client.removeQueries({ queryKey: accountKey })
      // An in-flight check may have used the cookie from before this change.
      await client.cancelQueries({ queryKey: sessionKey, exact: true })
      if (channel.current !== tabChannel) return
      if (locked.current) {
        refreshAfterMutation.current = true
        return
      }
      await refetch()
      if (remoteCheck.current === check) setCheckingRemote(false)
    }

    tabChannel.addEventListener('message', receive)
    return () => {
      channel.current = null
      tabChannel.removeEventListener('message', receive)
      tabChannel.close()
    }
  }, [client, refetch])

  async function changeSession(submit: () => Promise<AuthUser | null>) {
    if (locked.current) throw new Error('Another authentication request is in progress.')
    locked.current = true
    // Keep credentials out of TanStack Query mutation variables and browser storage.
    operation.current = submit
    try {
      await mutation.mutateAsync()
    } finally {
      operation.current = null
      locked.current = false
      mutation.reset()
      if (refreshAfterMutation.current) {
        refreshAfterMutation.current = false
        const check = remoteCheck.current
        await refetch()
        if (remoteCheck.current === check) setCheckingRemote(false)
      }
    }
  }

  return (
    <AuthContext.Provider value={{
      session,
      busy: mutation.isPending,
      checkingAccount: mutation.isPending || checkingRemote,
      signIn: (mode, credentials) => changeSession(() => api[mode](credentials)),
      signOut: () => changeSession(async () => { await api.logout(); return null }),
    }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const auth = useContext(AuthContext)
  if (!auth) throw new Error('AuthProvider is required.')
  return auth
}

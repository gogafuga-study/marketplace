import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError, TOKEN_KEY, type User, type Product } from './api'

type Session = {
  user?: User
  loading: boolean
  error: Error | null
  expired: boolean
  signIn: (email: string, password: string) => Promise<void>
  signOut: () => void
  retry: () => void
}
const SessionContext = createContext<Session>(null!)
export function SessionProvider({ children }: { children: ReactNode }) {
  const client = useQueryClient()
  const [token, setToken] = useState(() => sessionStorage.getItem(TOKEN_KEY))
  const [expired, setExpired] = useState(false)
  const me = useQuery({
    queryKey: ['me', token],
    queryFn: api.me,
    enabled: !!token,
    retry: false,
    staleTime: 60000,
  })
  function signOut() {
    sessionStorage.removeItem(TOKEN_KEY)
    setToken(null)
    client.clear()
  }
  useEffect(() => {
    const onExpired = () => {
      signOut()
      setExpired(true)
    }
    window.addEventListener('session-expired', onExpired)
    return () => window.removeEventListener('session-expired', onExpired)
  }, [client])
  const value: Session = {
    user: token ? me.data : undefined,
    loading: !!token && me.isPending,
    error:
      token &&
      me.error &&
      !(me.error instanceof ApiError && me.error.status === 401)
        ? me.error
        : null,
    expired,
    signOut,
    retry: () => {
      void me.refetch()
    },
    signIn: async (email, password) => {
      const { access_token } = await api.login(email, password)
      sessionStorage.setItem(TOKEN_KEY, access_token)
      try {
        const user = await api.me()
        client.clear()
        client.setQueryData(['me', access_token], user)
        setToken(access_token)
        setExpired(false)
      } catch (error) {
        sessionStorage.removeItem(TOKEN_KEY)
        throw error
      }
    },
  }
  return (
    <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
  )
}
export const useSession = () => useContext(SessionContext)
export const useCategories = () =>
  useQuery({
    queryKey: ['categories'],
    queryFn: ({ signal }) => api.categories(signal),
    staleTime: 300000,
  })

export function useFavoriteIDs() {
  const { user } = useSession()
  return useQuery({
    queryKey: ['favorite-ids', user?.id],
    enabled: !!user,
    queryFn: async ({ signal }) => {
      const ids = new Set<number>()
      for (let offset = 0; ; offset += 100) {
        const items: Product[] = await api.favorites(offset, 100, signal)
        items.forEach((item) => ids.add(item.id))
        if (items.length < 100) break
      }
      return ids
    },
  })
}

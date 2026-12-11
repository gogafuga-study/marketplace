export interface Category {
  id: number
  name: string
}
export interface User {
  id: number
  email: string
  username: string
}
export interface Product {
  id: number
  seller_id: number
  category_id: number
  title: string
  description: string
  price: number
  created_at: string
  updated_at: string
}
export interface ProductImage {
  id: number
  product_id: number
  content_type: string
  size_bytes: number
  created_at: string
  url?: string
}
export interface CatalogResult {
  items: Product[]
  corrected_search?: string
}
export interface ProductInput {
  title: string
  description: string
  category_id: number
  price: number
}
export const TOKEN_KEY = 'daniilberries.access-token'
export const REFRESH_TOKEN_KEY = 'daniilberries.refresh-token'
export interface TokenPair {
  access_token: string
  refresh_token: string
}
let sessionVersion = 0
let refreshing: { token: string; promise: Promise<void> } | undefined
export function saveTokens(pair: TokenPair) {
  sessionVersion++
  sessionStorage.setItem(TOKEN_KEY, pair.access_token)
  sessionStorage.setItem(REFRESH_TOKEN_KEY, pair.refresh_token)
}
export function clearTokens() {
  sessionVersion++
  sessionStorage.removeItem(TOKEN_KEY)
  sessionStorage.removeItem(REFRESH_TOKEN_KEY)
}
function expireSession(version: number) {
  if (version !== sessionVersion) return
  clearTokens()
  window.dispatchEvent(new Event('session-expired'))
}
async function refreshSession() {
  const refresh = sessionStorage.getItem(REFRESH_TOKEN_KEY)
  if (!refresh) {
    expireSession(sessionVersion)
    throw new ApiError('Сессия истекла. Войдите снова.', 401)
  }
  if (refreshing?.token === refresh) return refreshing.promise
  const version = sessionVersion
  const promise = (async () => {
    let pair: TokenPair
    try {
      pair = await request<TokenPair>('/auth/refresh', {
        method: 'POST',
        body: JSON.stringify({ refresh_token: refresh }),
      })
    } catch (error) {
      if (error instanceof ApiError && error.status === 401)
        expireSession(version)
      throw error
    }
    if (!pair.access_token || !pair.refresh_token)
      throw new ApiError('Сервер вернул неполные данные сессии.', 502)
    if (version !== sessionVersion) {
      void api.logout(pair.refresh_token).catch(() => {})
      throw new ApiError('Сессия изменилась. Повторите запрос.', 401)
    }
    // Rotation keeps the same session identity; login/logout change its version.
    sessionStorage.setItem(TOKEN_KEY, pair.access_token)
    sessionStorage.setItem(REFRESH_TOKEN_KEY, pair.refresh_token)
  })()
  refreshing = { token: refresh, promise }
  try {
    await promise
  } finally {
    if (refreshing?.promise === promise) refreshing = undefined
  }
}

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message)
  }
}

export async function request<T>(
  path: string,
  options: RequestInit = {},
  retried = false,
): Promise<T> {
  const headers = new Headers(options.headers)
  const isAuth = [
    '/auth/login',
    '/auth/register',
    '/auth/refresh',
    '/auth/logout',
  ].includes(path)
  const version = sessionVersion
  const token = isAuth ? null : sessionStorage.getItem(TOKEN_KEY)
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (options.body && !(options.body instanceof FormData))
    headers.set('Content-Type', 'application/json')
  let response: Response
  try {
    response = await fetch(`/api${path}`, {
      ...options,
      headers,
      signal: options.signal
        ? AbortSignal.any([options.signal, AbortSignal.timeout(25000)])
        : AbortSignal.timeout(25000),
    })
  } catch (error) {
    if (options.signal?.aborted) throw error
    throw new ApiError(
      'Не удалось связаться с сервером. Проверьте подключение и попробуйте ещё раз.',
      0,
    )
  }
  if (response.status === 204) return undefined as T
  const raw = await response.text()
  let data: unknown
  try {
    data = raw ? JSON.parse(raw) : null
  } catch {
    data = null
  }
  if (!response.ok) {
    const message =
      typeof data === 'string'
        ? data
        : data &&
            typeof data === 'object' &&
            'error' in data &&
            typeof data.error === 'string'
          ? data.error
          : response.status >= 500
            ? 'Сервер временно недоступен. Попробуйте ещё раз.'
            : 'Не удалось выполнить запрос.'
    if (response.status === 401 && token && !isAuth) {
      if (version !== sessionVersion) throw new ApiError(message, 401)
      if (!retried) {
        if (sessionStorage.getItem(TOKEN_KEY) === token) await refreshSession()
        options.signal?.throwIfAborted()
        if (version !== sessionVersion) throw new ApiError(message, 401)
        return request<T>(path, options, true)
      }
      expireSession(version)
    }
    throw new ApiError(message, response.status)
  }
  return data as T
}

export const api = {
  categories: (signal?: AbortSignal) =>
    request<Category[]>('/categories', { signal }),
  catalog: (params: URLSearchParams, signal?: AbortSignal) =>
    request<CatalogResult>(`/products?${params}`, { signal }),
  product: (id: number, signal?: AbortSignal) =>
    request<Product>(`/products/${id}`, { signal }),
  images: (id: number, signal?: AbortSignal) =>
    request<ProductImage[]>(`/products/${id}/images`, { signal }),
  me: () => request<User>('/auth/me'),
  login: (email: string, password: string) =>
    request<TokenPair>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),
  logout: (refreshToken: string) =>
    request<void>('/auth/logout', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: refreshToken }),
    }),
  register: (email: string, username: string, password: string) =>
    request<User>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, username, password }),
    }),
  mine: (offset: number, signal?: AbortSignal) =>
    request<Product[]>(`/products/mine?limit=20&offset=${offset}`, { signal }),
  favorites: (offset: number, limit = 20, signal?: AbortSignal) =>
    request<Product[]>(`/favorites?limit=${limit}&offset=${offset}`, {
      signal,
    }),
  favorite: (id: number, add: boolean) =>
    request<void>(`/products/${id}/favorite`, {
      method: add ? 'POST' : 'DELETE',
    }),
  saveProduct: (input: ProductInput, id?: number) =>
    request<Product>(id ? `/products/${id}` : '/products', {
      method: id ? 'PUT' : 'POST',
      body: JSON.stringify(input),
    }),
  deleteProduct: (id: number) =>
    request<void>(`/products/${id}`, { method: 'DELETE' }),
  uploadImage: (id: number, image: File) => {
    const body = new FormData()
    body.append('image', image)
    return request<ProductImage>(`/products/${id}/images`, {
      method: 'POST',
      body,
    })
  },
  deleteImage: (id: number, imageID: number) =>
    request<void>(`/products/${id}/images/${imageID}`, { method: 'DELETE' }),
}

export const money = (value: number) =>
  `${new Intl.NumberFormat('ru-RU').format(value)} ₽`
export const errorMessage = (error: unknown) =>
  error instanceof Error
    ? error.message
    : 'Что-то пошло не так. Попробуйте ещё раз.'
export const productID = (value?: string) =>
  value &&
  /^\d+$/.test(value) &&
  Number.isSafeInteger(Number(value)) &&
  Number(value) > 0
    ? Number(value)
    : 0

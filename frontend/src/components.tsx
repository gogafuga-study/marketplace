import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from 'react'
import {
  Link,
  Navigate,
  useLocation,
  useNavigate,
  useSearchParams,
} from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertCircle,
  Box,
  ChevronLeft,
  ChevronRight,
  Grid2X2,
  Heart,
  ImageOff,
  LoaderCircle,
  LogOut,
  Plus,
  Search,
  UserRound,
  X,
} from 'lucide-react'
import { api, errorMessage, money, type Product } from './api'
import { useCategories, useFavoriteIDs, useSession } from './state'

export function Loading({ label = 'Загружаем…' }: { label?: string }) {
  return (
    <div className="loading" role="status">
      <LoaderCircle className="spin" size={24} />
      <span>{label}</span>
    </div>
  )
}
export function ErrorPanel({
  error,
  retry,
}: {
  error: unknown
  retry?: () => void
}) {
  return (
    <div className="error-panel" role="alert">
      <AlertCircle size={23} />
      <div>
        <strong>Не получилось загрузить данные</strong>
        <p>{errorMessage(error)}</p>
        {retry && (
          <button className="text-button" onClick={retry}>
            Попробовать ещё раз
          </button>
        )}
      </div>
    </div>
  )
}
export function Empty({
  title,
  children,
  icon = <Box size={38} />,
}: {
  title: string
  children?: ReactNode
  icon?: ReactNode
}) {
  return (
    <div className="empty">
      <div className="empty-icon">{icon}</div>
      <h2>{title}</h2>
      <div className="empty-copy">{children}</div>
    </div>
  )
}
export function Protected({ children }: { children: ReactNode }) {
  const { user, loading, error, retry } = useSession()
  const location = useLocation()
  if (loading) return <Loading label="Проверяем вход…" />
  if (error) return <ErrorPanel error={error} retry={retry} />
  if (!user)
    return (
      <Navigate
        to={`/login?next=${encodeURIComponent(location.pathname + location.search)}`}
        replace
      />
    )
  return children
}

export function Header() {
  const { user, loading, signOut } = useSession()
  const { data: categories } = useCategories()
  const location = useLocation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const loginNext = ['/login', '/register'].includes(location.pathname)
    ? params.get('next') || '/'
    : location.pathname + location.search
  const [search, setSearch] = useState(params.get('q') || '')
  useEffect(() => {
    setSearch(
      location.pathname === '/'
        ? params.get('original_q') || params.get('q') || ''
        : '',
    )
  }, [location.pathname, location.search])
  function submit(event: FormEvent) {
    event.preventDefault()
    const next = new URLSearchParams(
      location.pathname === '/' ? location.search : '',
    )
    next.delete('offset')
    next.delete('original_q')
    if (search.trim()) next.set('q', search.trim())
    else next.delete('q')
    navigate(`/?${next}`)
  }
  return (
    <header
      className={
        ['/login', '/register'].includes(location.pathname)
          ? 'header auth-header'
          : 'header'
      }
    >
      <div className="header-main shell">
        <Link to="/" className="brand" aria-label="DANIILberries — главная">
          DANIIL<span>berries</span>
        </Link>
        <Link to="/" className="button primary catalog-button">
          <Grid2X2 size={20} />
          Каталог
        </Link>
        <form className="search" role="search" onSubmit={submit}>
          <input
            aria-label="Поиск товаров"
            placeholder="Поиск товаров"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          {search && (
            <button
              type="button"
              className="clear-search"
              aria-label="Очистить поиск"
              onClick={() => setSearch('')}
            >
              <X size={17} />
            </button>
          )}
          <button
            type="submit"
            className="search-submit"
            aria-label="Найти товары"
          >
            <Search size={23} />
          </button>
        </form>
        <nav className="account-nav" aria-label="Личный кабинет">
          <Link
            aria-label="Избранное"
            className={
              location.pathname === '/favorites'
                ? 'nav-item active'
                : 'nav-item'
            }
            to="/favorites"
          >
            <Heart size={23} />
            <span>Избранное</span>
          </Link>
          <Link
            aria-label="Мои товары"
            className={
              location.pathname === '/my-products'
                ? 'nav-item active'
                : 'nav-item'
            }
            to="/my-products"
          >
            <Box size={23} />
            <span>Мои товары</span>
          </Link>
          {user ? (
            <div className="user-menu">
              <Link
                to="/my-products"
                className="nav-item"
                aria-label={user.username}
              >
                <UserRound size={23} />
                <span>{user.username}</span>
              </Link>
              <button
                className="logout"
                title="Выйти"
                aria-label="Выйти из аккаунта"
                onClick={() => {
                  signOut()
                  navigate('/')
                }}
              >
                <LogOut size={17} />
              </button>
            </div>
          ) : (
            <Link
              aria-label="Войти"
              className="nav-item"
              to={`/login?next=${encodeURIComponent(loginNext)}`}
            >
              <UserRound size={23} />
              <span>{loading ? 'Вход…' : 'Войти'}</span>
            </Link>
          )}
        </nav>
      </div>
      <div className="header-sub shell">
        <nav className="category-nav" aria-label="Категории товаров">
          {categories?.map((category) => (
            <Link
              className={
                location.pathname === '/' &&
                params.get('category_id') === String(category.id)
                  ? 'active'
                  : ''
              }
              key={category.id}
              to={`/?category_id=${category.id}`}
            >
              {category.name}
            </Link>
          ))}
        </nav>
        <Link to="/products/new" className="button primary publish">
          <Plus size={19} />
          Разместить товар
        </Link>
      </div>
    </header>
  )
}

export function FavoriteButton({
  id,
  large = false,
}: {
  id: number
  large?: boolean
}) {
  const { user } = useSession()
  const favorites = useFavoriteIDs()
  const navigate = useNavigate()
  const location = useLocation()
  const client = useQueryClient()
  const selected = favorites.data?.has(id) || false
  const mutation = useMutation({
    mutationFn: () => api.favorite(id, !selected),
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: ['favorite-ids'] }),
        client.invalidateQueries({ queryKey: ['favorites'] }),
      ])
    },
  })
  const label = selected ? 'Убрать из избранного' : 'В избранное'
  if (user && favorites.isError) {
    return (
      <div className={large ? 'favorite-wrap large' : 'favorite-wrap'}>
        <button
          className="favorite-retry"
          onClick={() => {
            void favorites.refetch()
          }}
          aria-label="Повторить загрузку избранного"
          title="Не удалось загрузить избранное"
        >
          Повторить
        </button>
      </div>
    )
  }
  return (
    <div className={large ? 'favorite-wrap large' : 'favorite-wrap'}>
      <button
        className={`${large ? 'button favorite-large' : 'favorite-button'} ${selected ? 'selected' : ''}`}
        aria-label={label}
        aria-pressed={selected}
        title={
          favorites.isError
            ? 'Не удалось получить избранное. Откройте страницу избранного и повторите загрузку.'
            : label
        }
        disabled={
          mutation.isPending ||
          (!!user && (favorites.isPending || favorites.isError))
        }
        onClick={() => {
          if (!user)
            navigate(
              `/login?next=${encodeURIComponent(location.pathname + location.search)}`,
            )
          else mutation.mutate()
        }}
      >
        {mutation.isPending ? (
          <LoaderCircle size={20} className="spin" />
        ) : (
          <Heart
            size={large ? 20 : 21}
            fill={selected ? 'currentColor' : 'none'}
          />
        )}
        {large && <span>{label}</span>}
      </button>
      {mutation.isError && (
        <span className="favorite-error" role="alert">
          {errorMessage(mutation.error)}
        </span>
      )}
    </div>
  )
}

export function useImages(id: number) {
  return useQuery({
    queryKey: ['images', id],
    queryFn: ({ signal }) => api.images(id, signal),
    enabled: id > 0,
    staleTime: 10 * 60000,
  })
}
export function ProductCard({
  product,
  editable = false,
}: {
  product: Product
  editable?: boolean
}) {
  const images = useImages(product.id)
  const { data: categories } = useCategories()
  const [failedURL, setFailedURL] = useState('')
  const image = images.data?.find((item) => item.url)?.url
  return (
    <article className="product-card">
      <div className="card-media">
        <Link
          className="product-photo"
          to={`/products/${product.id}`}
          aria-label={product.title}
        >
          {image && failedURL !== image ? (
            <img
              src={image}
              alt={product.title}
              loading="lazy"
              onError={() => setFailedURL(image)}
            />
          ) : (
            <span className="photo-placeholder">
              <ImageOff size={35} strokeWidth={1.3} />
              <span>
                {images.isPending
                  ? 'Загружаем фото'
                  : images.isError || failedURL
                    ? 'Фото недоступно'
                    : 'Нет фото'}
              </span>
            </span>
          )}
        </Link>
        <FavoriteButton id={product.id} />
      </div>
      <div className="card-copy">
        <Link to={`/products/${product.id}`} className="card-link">
          <strong className="price">{money(product.price)}</strong>
          <h2>{product.title}</h2>
        </Link>
        <span className="card-category">
          {categories?.find((category) => category.id === product.category_id)
            ?.name || 'Товар'}
        </span>
        {editable && (
          <Link className="card-edit" to={`/products/${product.id}/edit`}>
            Редактировать
          </Link>
        )}
      </div>
    </article>
  )
}
export function ProductGrid({
  products,
  editable = false,
}: {
  products: Product[]
  editable?: boolean
}) {
  return (
    <div className="product-grid">
      {products.map((product) => (
        <ProductCard key={product.id} product={product} editable={editable} />
      ))}
    </div>
  )
}
export function Pagination({
  offset,
  limit,
  count,
  onChange,
  busy = false,
}: {
  offset: number
  limit: number
  count: number
  onChange: (offset: number) => void
  busy?: boolean
}) {
  if (offset === 0 && count < limit) return null
  return (
    <nav className="pagination" aria-label="Страницы каталога">
      <button
        className="button page-control"
        disabled={offset === 0 || busy}
        onClick={() => onChange(Math.max(0, offset - limit))}
        aria-label="Предыдущая страница"
      >
        <ChevronLeft size={20} />
      </button>
      <span className="current-page" aria-current="page">
        {Math.floor(offset / limit) + 1}
      </span>
      <button
        className="button page-control"
        disabled={count < limit || busy}
        onClick={() => onChange(offset + limit)}
        aria-label="Следующая страница"
      >
        <ChevronRight size={20} />
      </button>
    </nav>
  )
}
export function ConfirmDialog({
  title,
  children,
  pending,
  error,
  onClose,
  onConfirm,
  confirmLabel = 'Удалить',
  pendingLabel = 'Удаляем…',
}: {
  title: string
  children: ReactNode
  pending?: boolean
  error?: unknown
  onClose: () => void
  onConfirm: () => void
  confirmLabel?: string
  pendingLabel?: string
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    ref.current?.showModal()
  }, [])
  return (
    <dialog
      ref={ref}
      className="confirm-dialog"
      onCancel={(event) => {
        event.preventDefault()
        if (!pending) onClose()
      }}
      aria-labelledby="confirm-title"
    >
      <h2 id="confirm-title">{title}</h2>
      <div className="muted">{children}</div>
      {!!error && (
        <p className="form-error" role="alert">
          {errorMessage(error)}
        </p>
      )}
      <div className="dialog-actions">
        <button
          className="button"
          disabled={pending}
          onClick={onClose}
          autoFocus
        >
          Отмена
        </button>
        <button
          className="button danger"
          disabled={pending}
          onClick={onConfirm}
        >
          {pending ? pendingLabel : confirmLabel}
        </button>
      </div>
    </dialog>
  )
}

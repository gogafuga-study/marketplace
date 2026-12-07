import { useState, type FormEvent } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Box, Eye, EyeOff, Heart, Plus } from 'lucide-react'
import { api, errorMessage } from '../api'
import { useSession } from '../state'
import {
  Empty,
  ErrorPanel,
  Loading,
  Pagination,
  ProductGrid,
} from '../components'

export function AuthPage({ register = false }: { register?: boolean }) {
  const { user, loading, expired, signIn } = useSession()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const candidate = params.get('next') || '/'
  const next =
    candidate.startsWith('/') &&
    !candidate.startsWith('//') &&
    !candidate.includes('\\') &&
    !/^\/(login|register)(\?|$)/.test(candidate)
      ? candidate
      : '/'
  const [email, setEmail] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [visible, setVisible] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [created, setCreated] = useState(false)
  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    if (
      register &&
      !created &&
      (Array.from(password.trim()).length < 8 ||
        new TextEncoder().encode(password.trim()).length > 72)
    ) {
      setError('Пароль: минимум 8 символов и максимум 72 байта.')
      return
    }
    setBusy(true)
    try {
      if (register && !created) {
        await api.register(email, username, password)
        setCreated(true)
      }
      await signIn(email, password)
      navigate(next, { replace: true })
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setBusy(false)
    }
  }
  if (loading) return <Loading />
  if (user) return <Navigate to={next} replace />
  return (
    <div className="auth-layout">
      <section className="auth-card">
        <Link className="auth-brand" to="/">
          DANIILberries
        </Link>
        <h1>{register ? 'Регистрация' : 'Вход'}</h1>
        {expired && !register && (
          <p className="notice">Сессия завершилась. Войдите ещё раз.</p>
        )}
        {created && (
          <p className="notice">
            Аккаунт создан. Если вход не удался, попробуйте войти ещё раз.
          </p>
        )}
        <form onSubmit={submit}>
          {register && (
            <label className="field">
              Имя пользователя
              <input
                autoComplete="username"
                minLength={2}
                maxLength={50}
                required
                value={username}
                disabled={busy || created}
                onChange={(event) => setUsername(event.target.value)}
                placeholder="Как к вам обращаться"
              />
            </label>
          )}
          <label className="field">
            Электронная почта
            <input
              type="email"
              autoComplete="email"
              required
              value={email}
              disabled={busy}
              onChange={(event) => setEmail(event.target.value)}
              placeholder="you@example.com"
            />
          </label>
          <label className="field">
            Пароль
            <span className="password-field">
              <input
                type={visible ? 'text' : 'password'}
                autoComplete={register ? 'new-password' : 'current-password'}
                required
                value={password}
                disabled={busy}
                onChange={(event) => setPassword(event.target.value)}
                placeholder={register ? 'Не менее 8 символов' : 'Ваш пароль'}
              />
              <button
                type="button"
                aria-label={visible ? 'Скрыть пароль' : 'Показать пароль'}
                onClick={() => setVisible(!visible)}
              >
                {visible ? <EyeOff size={20} /> : <Eye size={20} />}
              </button>
            </span>
            {register && (
              <span className="field-help">
                Без пробелов внутри. Не менее 8 символов.
              </span>
            )}
          </label>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          <button className="button primary full" disabled={busy}>
            {busy
              ? 'Подождите…'
              : register && !created
                ? 'Зарегистрироваться'
                : 'Войти'}
          </button>
        </form>
        <p className="auth-switch">
          {register ? 'Уже есть аккаунт?' : 'Ещё нет аккаунта?'}{' '}
          <Link
            to={`${register ? '/login' : '/register'}?next=${encodeURIComponent(next)}`}
          >
            {register ? 'Войти' : 'Зарегистрироваться'}
          </Link>
        </p>
      </section>
    </div>
  )
}

export function CollectionPage({ mine = false }: { mine?: boolean }) {
  const { user } = useSession()
  const [params, setParams] = useSearchParams()
  const offsetParam = params.get('offset') || '0'
  const offset = Number(offsetParam)
  const valid =
    /^\d+$/.test(offsetParam) &&
    Number.isSafeInteger(offset) &&
    offset <= 2147483647
  const products = useQuery({
    queryKey: [mine ? 'mine' : 'favorites', user?.id, offsetParam],
    queryFn: ({ signal }) =>
      valid
        ? mine
          ? api.mine(offset, signal)
          : api.favorites(offset, 20, signal)
        : Promise.reject(
            new Error(
              'Некорректный номер страницы. Вернитесь на первую страницу.',
            ),
          ),
  })
  return (
    <>
      <div className="page-heading">
        <div>
          <h1>{mine ? 'Мои товары' : 'Избранное'}</h1>
        </div>
        {mine && (
          <Link className="button primary" to="/products/new">
            <Plus size={19} />
            Разместить товар
          </Link>
        )}
      </div>
      {products.isPending ? (
        <Loading />
      ) : products.isError ? (
        <ErrorPanel
          error={products.error}
          retry={() => {
            void products.refetch()
          }}
        />
      ) : products.data.length ? (
        <ProductGrid products={products.data} editable={mine} />
      ) : (
        <Empty
          title={
            offset > 0
              ? 'На этой странице товаров нет'
              : mine
                ? 'У вас пока нет товаров'
                : 'В избранном пока нет товаров'
          }
          icon={mine ? <Box size={38} /> : <Heart size={38} />}
        >
          <p>
            {offset > 0
              ? 'Вернитесь на предыдущую страницу.'
              : mine
                ? 'Добавьте описание и фотографии — и товар появится в каталоге.'
                : 'Нажимайте на сердечко у понравившихся товаров, чтобы не потерять их.'}
          </p>
          {offset > 0 ? (
            <button className="button primary" onClick={() => setParams({})}>
              На первую страницу
            </button>
          ) : (
            <Link className="button primary" to={mine ? '/products/new' : '/'}>
              {mine ? 'Разместить товар' : 'Перейти в каталог'}
            </Link>
          )}
        </Empty>
      )}
      {products.data && valid && (
        <Pagination
          offset={offset}
          limit={20}
          count={products.data.length}
          busy={products.isFetching}
          onChange={(value) => {
            setParams({ offset: String(value) })
            window.scrollTo({ top: 0, behavior: 'smooth' })
          }}
        />
      )}
    </>
  )
}

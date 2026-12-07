import { useEffect, useState } from 'react'
import { Link, Route, Routes, useLocation } from 'react-router-dom'
import { X } from 'lucide-react'
import { Empty, Header, Protected } from './components'
import Catalog from './pages/Catalog'
import ProductPage from './pages/Product'
import EditorPage from './pages/Editor'
import { AuthPage, CollectionPage } from './pages/Account'

export default function App() {
  const location = useLocation()
  const [message, setMessage] = useState('')
  useEffect(() => {
    window.scrollTo({ top: 0 })
    setMessage(
      typeof location.state?.message === 'string' ? location.state.message : '',
    )
    const timer = window.setTimeout(() => setMessage(''), 5000)
    const path = location.pathname
    document.title = `${path === '/' ? 'Каталог товаров' : path === '/favorites' ? 'Избранное' : path === '/my-products' ? 'Мои товары' : path === '/login' ? 'Вход' : path === '/register' ? 'Регистрация' : path.endsWith('/edit') ? 'Редактирование товара' : path === '/products/new' ? 'Разместить товар' : 'Товар'} — DANIILberries`
    return () => window.clearTimeout(timer)
  }, [location.pathname, location.state])
  return (
    <>
      <a className="skip-link" href="#main">
        Перейти к содержимому
      </a>
      <Header />
      <main id="main" className="shell main" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<Catalog />} />
          <Route
            path="/products/new"
            element={
              <Protected>
                <EditorPage />
              </Protected>
            }
          />
          <Route
            path="/products/:id/edit"
            element={
              <Protected>
                <EditorPage />
              </Protected>
            }
          />
          <Route path="/products/:id" element={<ProductPage />} />
          <Route path="/login" element={<AuthPage key="login" />} />
          <Route
            path="/register"
            element={<AuthPage key="register" register />}
          />
          <Route
            path="/my-products"
            element={
              <Protected>
                <CollectionPage key="mine" mine />
              </Protected>
            }
          />
          <Route
            path="/favorites"
            element={
              <Protected>
                <CollectionPage key="favorites" />
              </Protected>
            }
          />
          <Route
            path="*"
            element={
              <Empty title="Такой страницы нет">
                <Link className="button primary" to="/">
                  Вернуться в каталог
                </Link>
              </Empty>
            }
          />
        </Routes>
      </main>
      <footer className="footer shell">
        <Link to="/" className="footer-brand">
          DANIILberries
        </Link>
        <span>© {new Date().getFullYear()}</span>
      </footer>
      {message && (
        <div className="toast" role="status">
          {message}
          <button
            aria-label="Закрыть уведомление"
            onClick={() => setMessage('')}
          >
            <X size={17} />
          </button>
        </div>
      )}
    </>
  )
}

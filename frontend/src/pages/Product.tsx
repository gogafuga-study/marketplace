import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronRight, ImageOff, Pencil, Trash2, UserRound } from 'lucide-react'
import { api, ApiError, money, productID } from '../api'
import { useCategories, useSession } from '../state'
import {
  ConfirmDialog,
  Empty,
  ErrorPanel,
  FavoriteButton,
  Loading,
  useImages,
} from '../components'

export default function ProductPage() {
  const { id } = useParams()
  const numberID = productID(id)
  const { user } = useSession()
  const categories = useCategories()
  const navigate = useNavigate()
  const client = useQueryClient()
  const [active, setActive] = useState(0)
  const [failedURL, setFailedURL] = useState('')
  const [confirm, setConfirm] = useState(false)
  const product = useQuery({
    queryKey: ['product', numberID],
    queryFn: ({ signal }) => api.product(numberID, signal),
    enabled: numberID > 0,
  })
  const images = useImages(numberID)
  const deletion = useMutation({
    mutationFn: () => api.deleteProduct(numberID),
    onSuccess: async () => {
      await Promise.all(
        ['catalog', 'mine', 'favorites', 'favorite-ids'].map((key) =>
          client.invalidateQueries({ queryKey: [key] }),
        ),
      )
      client.removeQueries({ queryKey: ['product', numberID] })
      client.removeQueries({ queryKey: ['images', numberID] })
      navigate('/my-products', {
        replace: true,
        state: { message: 'Товар удалён' },
      })
    },
  })
  if (
    !numberID ||
    (product.error instanceof ApiError && product.error.status === 404)
  )
    return (
      <Empty title="Товар не найден">
        <p>Возможно, его уже удалили.</p>
        <Link className="button primary" to="/">
          В каталог
        </Link>
      </Empty>
    )
  if (product.isPending) return <Loading label="Загружаем товар…" />
  if (product.isError)
    return (
      <ErrorPanel
        error={product.error}
        retry={() => {
          void product.refetch()
        }}
      />
    )
  const item = product.data
  const category = categories.data?.find(
    (category) => category.id === item.category_id,
  )
  const photos = images.data?.filter((image) => image.url) || []
  const photo = photos[Math.min(active, Math.max(0, photos.length - 1))]?.url
  const owner = user?.id === item.seller_id
  return (
    <>
      <nav className="breadcrumbs" aria-label="Навигация">
        <Link to="/">Каталог</Link>
        <ChevronRight size={14} />
        {category && (
          <>
            <Link to={`/?category_id=${category.id}`}>{category.name}</Link>
            <ChevronRight size={14} />
          </>
        )}
        <span>{item.title}</span>
      </nav>
      <div className="product-detail">
        <section className="gallery" aria-label="Фотографии товара">
          <div className="gallery-main">
            {photo && failedURL !== photo ? (
              <img
                src={photo}
                alt={item.title}
                onError={() => setFailedURL(photo)}
              />
            ) : (
              <div className="photo-placeholder">
                <ImageOff size={62} strokeWidth={1} />
                <p>
                  {images.isPending
                    ? 'Загружаем фотографии…'
                    : failedURL || images.isError
                      ? 'Не удалось загрузить фото'
                      : 'Продавец пока не добавил фотографии'}
                </p>
                {(failedURL || images.isError) && (
                  <button
                    className="text-button"
                    onClick={() => {
                      setFailedURL('')
                      void images.refetch()
                    }}
                  >
                    Повторить загрузку
                  </button>
                )}
              </div>
            )}
          </div>
          {photos.length > 1 && (
            <div className="gallery-thumbs">
              {photos.map((image, index) => (
                <button
                  key={image.id}
                  className={index === active ? 'selected' : ''}
                  aria-label={`Фото ${index + 1}`}
                  aria-pressed={index === active}
                  onClick={() => {
                    setActive(index)
                    setFailedURL('')
                  }}
                >
                  <img src={image.url} alt="" />
                </button>
              ))}
            </div>
          )}
        </section>
        <section className="product-info">
          <span className="category-tag">{category?.name || 'Товар'}</span>
          <h1>{item.title}</h1>
          <p className="detail-date">
            Размещён{' '}
            {new Intl.DateTimeFormat('ru-RU', {
              day: 'numeric',
              month: 'long',
              year: 'numeric',
            }).format(new Date(item.created_at))}
          </p>
          <div className="purchase-panel">
            <strong className="detail-price">{money(item.price)}</strong>
            <FavoriteButton id={item.id} large />
            <div className="seller">
              <span className="seller-avatar">
                <UserRound size={23} />
              </span>
              <div>
                <span className="muted">Продавец</span>
                <strong>
                  {owner
                    ? `${user.username} — это вы`
                    : `Пользователь №${item.seller_id}`}
                </strong>
              </div>
            </div>
          </div>
          {owner && (
            <div className="owner-actions">
              <Link className="button" to={`/products/${item.id}/edit`}>
                <Pencil size={17} />
                Редактировать
              </Link>
              <button
                className="button subtle-danger"
                onClick={() => {
                  deletion.reset()
                  setConfirm(true)
                }}
              >
                <Trash2 size={17} />
                Удалить
              </button>
            </div>
          )}
        </section>
        <section className="description panel">
          <h2>Описание</h2>
          <p>{item.description}</p>
        </section>
      </div>
      {confirm && (
        <ConfirmDialog
          title="Удалить товар?"
          pending={deletion.isPending}
          error={deletion.error}
          onClose={() => setConfirm(false)}
          onConfirm={() => deletion.mutate()}
        >
          <p>
            «{item.title}» и его фотографии будут удалены. Восстановить их не
            получится.
          </p>
        </ConfirmDialog>
      )}
    </>
  )
}

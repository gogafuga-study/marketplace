import { useEffect, useRef, useState, type FormEvent } from 'react'
import {
  Link,
  useBlocker,
  useLocation,
  useNavigate,
  useParams,
} from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, ImagePlus, LoaderCircle, Trash2, X } from 'lucide-react'
import { api, ApiError, errorMessage, productID, type Product } from '../api'
import { useCategories, useSession } from '../state'
import {
  ConfirmDialog,
  Empty,
  ErrorPanel,
  Loading,
  useImages,
} from '../components'

export default function EditorPage() {
  const { id } = useParams()
  const numberID = productID(id)
  const { user } = useSession()
  const product = useQuery({
    queryKey: ['product', numberID],
    queryFn: ({ signal }) => api.product(numberID, signal),
    enabled: !!id && numberID > 0,
  })
  if (
    id &&
    (!numberID ||
      (product.error instanceof ApiError && product.error.status === 404))
  )
    return (
      <Empty title="Товар не найден">
        <Link className="button primary" to="/my-products">
          Мои товары
        </Link>
      </Empty>
    )
  if (id && product.isPending) return <Loading />
  if (id && product.isError)
    return (
      <ErrorPanel
        error={product.error}
        retry={() => {
          void product.refetch()
        }}
      />
    )
  if (id && product.data?.seller_id !== user?.id)
    return (
      <Empty title="Это товар другого продавца">
        <p>Редактировать можно только свои товары.</p>
        <Link className="button primary" to="/my-products">
          Мои товары
        </Link>
      </Empty>
    )
  return (
    <EditorForm key={id || 'new'} product={id ? product.data : undefined} />
  )
}

function FilePreview({
  file,
  remove,
  disabled,
}: {
  file: File
  remove: () => void
  disabled: boolean
}) {
  const [url, setURL] = useState('')
  useEffect(() => {
    const url = URL.createObjectURL(file)
    setURL(url)
    return () => URL.revokeObjectURL(url)
  }, [file])
  return (
    <div className="upload-thumb">
      <img src={url || undefined} alt={file.name} />
      <span title={file.name}>{file.name}</span>
      <button
        type="button"
        disabled={disabled}
        onClick={remove}
        aria-label={`Убрать файл ${file.name}`}
      >
        <X size={16} />
      </button>
    </div>
  )
}

function EditorForm({ product }: { product?: Product }) {
  const location = useLocation()
  const categories = useCategories()
  const navigate = useNavigate()
  const client = useQueryClient()
  const [savedID, setSavedID] = useState(product?.id || 0)
  const [title, setTitle] = useState(product?.title || '')
  const [description, setDescription] = useState(product?.description || '')
  const [price, setPrice] = useState(product ? String(product.price) : '')
  const [category, setCategory] = useState(
    product ? String(product.category_id) : '',
  )
  const [files, setFiles] = useState<File[]>(() =>
    Array.isArray(location.state?.pendingFiles)
      ? location.state.pendingFiles.filter(
          (file: unknown) => file instanceof File,
        )
      : [],
  )
  const [busy, setBusy] = useState(false)
  const [progress, setProgress] = useState('')
  const [error, setError] = useState<string>(location.state?.uploadError || '')
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [confirmImage, setConfirmImage] = useState<number | null>(null)
  const [imageError, setImageError] = useState('')
  const [notice, setNotice] = useState(
    location.state?.uploadError
      ? 'Товар сохранён. Повторите загрузку оставшихся фотографий.'
      : '',
  )
  const [deleting, setDeleting] = useState<number | null>(null)
  const [dirty, setDirty] = useState(files.length > 0)
  const formRef = useRef<HTMLFormElement>(null)
  const errorRef = useRef<HTMLParagraphElement>(null)
  const allowedPath = useRef('')
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      (dirty || busy) &&
      currentLocation.pathname !== nextLocation.pathname &&
      nextLocation.pathname !== allowedPath.current,
  )
  useEffect(() => {
    if (error) errorRef.current?.focus()
  }, [error])
  function invalid(field: string, message: string) {
    setFieldErrors({ [field]: message })
    formRef.current?.querySelector<HTMLElement>(`[name="${field}"]`)?.focus()
  }
  const inputRef = useRef<HTMLInputElement>(null)
  const images = useImages(savedID)
  useEffect(() => {
    if (location.state?.pendingFiles || location.state?.uploadError) {
      navigate(location.pathname + location.search, {
        replace: true,
        state: null,
      })
    }
  }, [])
  useEffect(() => {
    if (!dirty && !busy) return
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault()
    }
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [dirty, busy])
  function addFiles(selected: FileList | null) {
    if (!selected) return
    setError('')
    const incoming = Array.from(selected)
    if (
      incoming.some(
        (file) =>
          !['image/jpeg', 'image/png'].includes(file.type) ||
          file.size <= 0 ||
          file.size > 5 * 1024 * 1024,
      )
    ) {
      setError('Подойдут непустые JPEG и PNG размером не больше 5 МиБ каждый.')
      return
    }
    setFiles((previous) => [
      ...previous,
      ...incoming.filter(
        (file) =>
          !previous.some(
            (other) =>
              other.name === file.name &&
              other.size === file.size &&
              other.lastModified === file.lastModified,
          ),
      ),
    ])
    setDirty(true)
  }
  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (
      Array.from(title.trim()).length < 2 ||
      Array.from(title.trim()).length > 150
    ) {
      invalid('title', 'Название должно содержать от 2 до 150 символов.')
      return
    }
    if (!description.trim() || Array.from(description.trim()).length > 5000) {
      invalid('description', 'Описание должно содержать от 1 до 5000 символов.')
      return
    }
    if (
      !/^\d+$/.test(price) ||
      !Number.isSafeInteger(Number(price)) ||
      Number(price) <= 0
    ) {
      invalid('price', 'Укажите положительную цену в целых рублях.')
      return
    }
    if (!Number(category)) {
      invalid('category', 'Выберите категорию.')
      return
    }
    setBusy(true)
    setProgress('Сохраняем товар…')
    try {
      const saved = await api.saveProduct(
        {
          title: title.trim(),
          description: description.trim(),
          price: Number(price),
          category_id: Number(category),
        },
        savedID || undefined,
      )
      setSavedID(saved.id)
      client.setQueryData(['product', saved.id], saved)
      await Promise.all(
        ['catalog', 'mine', 'favorites'].map((key) =>
          client.invalidateQueries({ queryKey: [key] }),
        ),
      )
      const failed: string[] = []
      const failedFiles: File[] = []
      for (let index = 0; index < files.length; index++) {
        const file = files[index]
        setProgress(`Загружаем фото ${index + 1} из ${files.length}…`)
        try {
          await api.uploadImage(saved.id, file)
          setFiles((previous) => previous.filter((item) => item !== file))
        } catch (error) {
          failed.push(`${file.name}: ${errorMessage(error)}`)
          failedFiles.push(file)
          if (error instanceof ApiError && error.status === 401) {
            failedFiles.push(...files.slice(index + 1))
            break
          }
        }
      }
      await client.invalidateQueries({ queryKey: ['images', saved.id] })
      if (failed.length) {
        setNotice(
          'Товар сохранён. Некоторые фотографии не загрузились; повторное сохранение обновит этот же товар.',
        )
        setError(failed.join('\n'))
        allowedPath.current = `/products/${saved.id}/edit`
        navigate(allowedPath.current, {
          replace: true,
          state: { pendingFiles: failedFiles, uploadError: failed.join('\n') },
        })
        return
      }
      setDirty(false)
      allowedPath.current = `/products/${saved.id}`
      navigate(allowedPath.current, {
        replace: true,
        state: {
          message: product ? 'Изменения сохранены' : 'Товар опубликован',
        },
      })
    } catch (error) {
      setError(errorMessage(error))
    } finally {
      setBusy(false)
      setProgress('')
    }
  }
  async function deleteImage(imageID: number) {
    setDeleting(imageID)
    setImageError('')
    try {
      await api.deleteImage(savedID, imageID)
      await client.invalidateQueries({ queryKey: ['images', savedID] })
      setConfirmImage(null)
    } catch (error) {
      setImageError(errorMessage(error))
    } finally {
      setDeleting(null)
    }
  }
  return (
    <div className="editor-wrap">
      <Link
        className="back-link"
        to={savedID ? `/products/${savedID}` : '/my-products'}
      >
        <ChevronLeft size={17} />
        {savedID ? 'К товару' : 'Мои товары'}
      </Link>
      <div className="page-heading">
        <div>
          <h1>
            {product || savedID ? 'Редактирование товара' : 'Разместить товар'}
          </h1>
        </div>
      </div>
      <form
        className="editor-layout"
        ref={formRef}
        onSubmit={submit}
        onChange={(event) => {
          setDirty(true)
          const target = event.target
          const name =
            target instanceof HTMLInputElement ||
            target instanceof HTMLTextAreaElement ||
            target instanceof HTMLSelectElement
              ? target.name
              : ''
          if (name)
            setFieldErrors((previous) => {
              const next = { ...previous }
              delete next[name]
              return next
            })
        }}
      >
        {(notice || error) && (
          <div className="editor-feedback">
            {notice && (
              <p className="notice" role="status">
                {notice}
              </p>
            )}
            {error && (
              <p
                className="form-error"
                role="alert"
                tabIndex={-1}
                ref={errorRef}
              >
                {error}
              </p>
            )}
          </div>
        )}
        <section className="panel editor-fields">
          <h2>Основная информация</h2>
          <label className="field">
            Название
            <input
              required
              name="title"
              aria-invalid={!!fieldErrors.title}
              aria-describedby={fieldErrors.title ? 'error-title' : undefined}
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              disabled={busy}
              placeholder="Например, беспроводные наушники"
            />
            {fieldErrors.title && (
              <span className="field-error" id="error-title">
                {fieldErrors.title}
              </span>
            )}
            <span className="field-help">От 2 до 150 символов</span>
          </label>
          <div className="form-columns">
            <label className="field">
              Категория
              <select
                required
                name="category"
                aria-invalid={!!fieldErrors.category}
                aria-describedby={
                  fieldErrors.category ? 'error-category' : undefined
                }
                value={category}
                onChange={(event) => setCategory(event.target.value)}
                disabled={busy || categories.isPending}
              >
                <option value="" disabled>
                  Выберите категорию
                </option>
                {categories.data?.map((item) => (
                  <option value={item.id} key={item.id}>
                    {item.name}
                  </option>
                ))}
              </select>
              {fieldErrors.category && (
                <span className="field-error" id="error-category">
                  {fieldErrors.category}
                </span>
              )}
            </label>
            <label className="field">
              Цена, ₽
              <input
                type="number"
                min="1"
                step="1"
                required
                name="price"
                aria-invalid={!!fieldErrors.price}
                aria-describedby={fieldErrors.price ? 'error-price' : undefined}
                value={price}
                onChange={(event) => setPrice(event.target.value)}
                disabled={busy}
                placeholder="0"
              />
              {fieldErrors.price && (
                <span className="field-error" id="error-price">
                  {fieldErrors.price}
                </span>
              )}
            </label>
          </div>
          {categories.isError && (
            <ErrorPanel
              error={categories.error}
              retry={() => {
                void categories.refetch()
              }}
            />
          )}
          <label className="field">
            Описание
            <textarea
              rows={8}
              required
              name="description"
              aria-invalid={!!fieldErrors.description}
              aria-describedby={
                fieldErrors.description ? 'error-description' : undefined
              }
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              disabled={busy}
              placeholder="Состояние, особенности, комплектация — всё, что важно знать о товаре"
            />
            {fieldErrors.description && (
              <span className="field-error" id="error-description">
                {fieldErrors.description}
              </span>
            )}
            <span className="field-help">
              От 1 до 5000 символов · сейчас {Array.from(description).length}
            </span>
          </label>
        </section>
        <aside className="editor-side">
          <section className="panel">
            <h2>Фотографии</h2>
            <p className="muted">JPEG или PNG, до 5 МиБ каждая.</p>
            {savedID > 0 && images.isPending && (
              <Loading label="Загружаем фото…" />
            )}
            {savedID > 0 && images.isError && (
              <ErrorPanel
                error={images.error}
                retry={() => {
                  void images.refetch()
                }}
              />
            )}
            {!!images.data?.length && (
              <div className="upload-grid">
                {images.data.map((image) => (
                  <div className="upload-thumb" key={image.id}>
                    <img src={image.url} alt="Фотография товара" />
                    <span>Загружено</span>
                    <button
                      type="button"
                      disabled={busy || deleting !== null}
                      onClick={() => {
                        setImageError('')
                        setConfirmImage(image.id)
                      }}
                      aria-label={`Удалить фото ${image.id}`}
                    >
                      {deleting === image.id ? (
                        <LoaderCircle size={16} className="spin" />
                      ) : (
                        <Trash2 size={16} />
                      )}
                    </button>
                  </div>
                ))}
              </div>
            )}
            {files.length > 0 && (
              <div className="upload-grid">
                {files.map((file, index) => (
                  <FilePreview
                    key={`${file.name}-${file.lastModified}-${index}`}
                    file={file}
                    disabled={busy}
                    remove={() =>
                      setFiles((previous) =>
                        previous.filter((_, i) => i !== index),
                      )
                    }
                  />
                ))}
              </div>
            )}
            <input
              ref={inputRef}
              className="sr-only"
              tabIndex={-1}
              type="file"
              accept="image/jpeg,image/png"
              multiple
              aria-label="Выбрать фотографии"
              disabled={busy || deleting !== null}
              onChange={(event) => {
                addFiles(event.target.files)
                event.target.value = ''
              }}
            />
            <button
              type="button"
              className="upload-drop"
              disabled={busy || deleting !== null}
              onClick={() => inputRef.current?.click()}
            >
              <ImagePlus size={27} strokeWidth={1.5} />
              <strong>Добавить фотографии</strong>
              <span>Можно выбрать несколько</span>
            </button>
            <p className="field-help">
              Новые фотографии загрузятся при сохранении. Удаление загруженной
              фотографии применяется сразу.
            </p>
          </section>
          <section className="panel save-panel">
            <button
              type="submit"
              className="button primary full"
              disabled={busy || deleting !== null || !categories.data?.length}
            >
              {busy ? (
                <>
                  <LoaderCircle size={19} className="spin" />
                  {progress}
                </>
              ) : savedID ? (
                'Сохранить изменения'
              ) : (
                'Опубликовать товар'
              )}
            </button>
            <Link
              className="text-button cancel-link"
              to={savedID ? `/products/${savedID}` : '/my-products'}
            >
              Отмена
            </Link>
          </section>
        </aside>
      </form>
      {confirmImage !== null && (
        <ConfirmDialog
          title="Удалить фотографию?"
          pending={deleting !== null}
          error={imageError}
          onClose={() => setConfirmImage(null)}
          onConfirm={() => {
            void deleteImage(confirmImage)
          }}
        >
          <p>
            Фотография будет удалена сразу. Отмена изменений товара её не
            восстановит.
          </p>
        </ConfirmDialog>
      )}
      {blocker.state === 'blocked' && (
        <ConfirmDialog
          title={busy ? 'Идёт сохранение' : 'Выйти без сохранения?'}
          confirmLabel="Выйти"
          pendingLabel="Сохраняем…"
          pending={busy}
          onClose={() => blocker.reset()}
          onConfirm={() => blocker.proceed()}
        >
          <p>
            {busy
              ? 'Дождитесь завершения загрузки.'
              : 'Несохранённые изменения и выбранные файлы будут потеряны.'}
          </p>
        </ConfirmDialog>
      )}
    </div>
  )
}

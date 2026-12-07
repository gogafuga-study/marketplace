import { useEffect, useState, type FormEvent } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { SearchX, SlidersHorizontal, X } from 'lucide-react'
import { api, ApiError } from '../api'
import { useCategories } from '../state'
import {
  Empty,
  ErrorPanel,
  Loading,
  Pagination,
  ProductGrid,
} from '../components'

export default function Catalog() {
  const [params, setParams] = useSearchParams()
  const categories = useCategories()
  const [desktop, setDesktop] = useState(
    () => window.matchMedia('(min-width: 761px)').matches,
  )
  useEffect(() => {
    const media = window.matchMedia('(min-width: 761px)')
    const update = () => setDesktop(media.matches)
    media.addEventListener('change', update)
    return () => media.removeEventListener('change', update)
  }, [])
  const [category, setCategory] = useState(params.get('category_id') || '0')
  const [min, setMin] = useState(params.get('min_price') || '')
  const [max, setMax] = useState(params.get('max_price') || '')
  const [formError, setFormError] = useState('')
  useEffect(() => {
    setCategory(params.get('category_id') || '0')
    setMin(params.get('min_price') || '')
    setMax(params.get('max_price') || '')
    setFormError('')
  }, [params.toString()])
  const queryParams = new URLSearchParams()
  for (const key of [
    'q',
    'category_id',
    'min_price',
    'max_price',
    'sort',
    'limit',
    'offset',
  ]) {
    if (params.has(key)) queryParams.set(key, params.get(key)!)
  }
  const offset = Number(params.get('offset') || 0)
  const limit = Number(params.get('limit') || 20)
  const validPagination =
    /^\d+$/.test(params.get('offset') || '0') &&
    /^\d+$/.test(params.get('limit') || '20') &&
    Number.isSafeInteger(offset) &&
    offset <= 2147483647 &&
    limit >= 1 &&
    limit <= 100
  const products = useQuery({
    queryKey: ['catalog', queryParams.toString()],
    queryFn: ({ signal }) =>
      validPagination
        ? api.catalog(queryParams, signal)
        : Promise.reject(
            new ApiError(
              'Некорректные параметры страницы. Сбросьте фильтры.',
              400,
            ),
          ),
  })
  // The next page must use the correction, not the original misspelling.
  useEffect(() => {
    const correction = products.data?.corrected_search
    if (correction && correction !== params.get('q')) {
      const next = new URLSearchParams(params)
      next.set('original_q', params.get('q') || '')
      next.set('q', correction)
      setParams(next, { replace: true })
    }
  }, [products.data, params, setParams])
  function apply(event: FormEvent) {
    event.preventDefault()
    if (
      (min && (!/^\d+$/.test(min) || !Number.isSafeInteger(Number(min)))) ||
      (max && (!/^\d+$/.test(max) || !Number.isSafeInteger(Number(max))))
    ) {
      setFormError('Укажите цену целым неотрицательным числом.')
      return
    }
    if (Number(max) > 0 && Number(min) > Number(max)) {
      setFormError('Цена «до» должна быть не меньше цены «от».')
      return
    }
    const next = new URLSearchParams(params)
    next.delete('offset')
    if (category !== '0') next.set('category_id', category)
    else next.delete('category_id')
    if (Number(min) > 0) next.set('min_price', min)
    else next.delete('min_price')
    if (Number(max) > 0) next.set('max_price', max)
    else next.delete('max_price')
    setFormError('')
    setParams(next)
  }
  const original = params.get('original_q')
  const search = params.get('q')
  const activeCategory = categories.data?.find(
    (item) => String(item.id) === params.get('category_id'),
  )
  return (
    <>
      <div className="page-heading">
        <div>
          <h1>{search ? 'Результаты поиска' : 'Каталог товаров'}</h1>
        </div>
      </div>
      <div className="catalog-layout">
        <aside className="filters">
          <details className="filter-panel" open={desktop || undefined}>
            <summary>
              <SlidersHorizontal size={19} />
              Фильтры
            </summary>
            <form onSubmit={apply}>
              <fieldset>
                <legend>Категория</legend>
                <label className="radio">
                  <input
                    type="radio"
                    name="category"
                    checked={category === '0'}
                    onChange={() => setCategory('0')}
                  />
                  <span>Все категории</span>
                </label>
                {categories.data?.map((item) => (
                  <label className="radio" key={item.id}>
                    <input
                      type="radio"
                      name="category"
                      checked={category === String(item.id)}
                      onChange={() => setCategory(String(item.id))}
                    />
                    <span>{item.name}</span>
                  </label>
                ))}
                {categories.isError && (
                  <p className="small-error">
                    Не удалось загрузить категории.{' '}
                    <button
                      type="button"
                      className="text-button"
                      onClick={() => {
                        void categories.refetch()
                      }}
                    >
                      Повторить
                    </button>
                  </p>
                )}
              </fieldset>
              <fieldset className="price-filter">
                <legend>Цена, ₽</legend>
                <div className="price-inputs">
                  <label>
                    <span className="sr-only">Цена от</span>
                    <input
                      type="number"
                      min="0"
                      step="1"
                      placeholder="От"
                      value={min}
                      onChange={(event) => setMin(event.target.value)}
                    />
                  </label>
                  <label>
                    <span className="sr-only">Цена до</span>
                    <input
                      type="number"
                      min="0"
                      step="1"
                      placeholder="До"
                      value={max}
                      onChange={(event) => setMax(event.target.value)}
                    />
                  </label>
                </div>
              </fieldset>
              {formError && (
                <p className="form-error" role="alert">
                  {formError}
                </p>
              )}
              <button type="submit" className="button primary full">
                Применить
              </button>
              <button
                type="button"
                className="text-button reset-filters"
                onClick={() => setParams({})}
              >
                Сбросить всё
              </button>
            </form>
          </details>
        </aside>
        <section
          className="catalog-results"
          aria-label="Товары"
          aria-busy={products.isFetching}
        >
          <div className="catalog-toolbar">
            <h2>{activeCategory?.name || 'Все товары'}</h2>
            <div className="sort-controls">
              <label className="sort-label">
                <span className="sr-only">Сортировка</span>
                <select
                  value={params.get('sort') || 'newest'}
                  onChange={(event) => {
                    const next = new URLSearchParams(params)
                    next.set('sort', event.target.value)
                    next.delete('offset')
                    setParams(next)
                  }}
                >
                  <option value="newest">Сначала новые</option>
                  <option value="price_asc">Сначала дешевле</option>
                  <option value="price_desc">Сначала дороже</option>
                </select>
              </label>
            </div>
          </div>
          {(search ||
            activeCategory ||
            params.get('min_price') ||
            params.get('max_price')) && (
            <div className="filter-chips">
              {search && <span>Поиск: {original || search}</span>}
              {activeCategory && <span>{activeCategory.name}</span>}
              {Number(params.get('min_price')) > 0 && (
                <span>От {params.get('min_price')} ₽</span>
              )}
              {Number(params.get('max_price')) > 0 && (
                <span>До {params.get('max_price')} ₽</span>
              )}
              <button
                onClick={() => setParams({})}
                aria-label="Сбросить поиск и фильтры"
              >
                <X size={15} />
                Сбросить
              </button>
            </div>
          )}
          {original && search && original !== search && (
            <div className="correction" role="status">
              Показаны результаты по запросу <strong>«{search}»</strong>
              <span>Вместо «{original}»</span>
            </div>
          )}
          {products.isPending ? (
            <Loading label="Ищем товары…" />
          ) : products.isError ? (
            <>
              <ErrorPanel
                error={products.error}
                retry={() => {
                  void products.refetch()
                }}
              />
              <button className="text-button" onClick={() => setParams({})}>
                Сбросить поиск и фильтры
              </button>
            </>
          ) : products.data.items.length ? (
            <ProductGrid products={products.data.items} />
          ) : (
            <Empty title="Ничего не нашлось" icon={<SearchX size={38} />}>
              <p>Попробуйте другое название или измените фильтры.</p>
              <button className="button primary" onClick={() => setParams({})}>
                Посмотреть все товары
              </button>
            </Empty>
          )}
          {products.data && validPagination && (
            <Pagination
              offset={offset}
              limit={limit}
              count={products.data.items.length}
              busy={products.isFetching}
              onChange={(value) => {
                const next = new URLSearchParams(params)
                next.set('offset', String(value))
                setParams(next)
                window.scrollTo({ top: 0, behavior: 'smooth' })
              }}
            />
          )}
        </section>
      </div>
    </>
  )
}

import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import App from '../components/App.jsx';
import CatalogPage from './CatalogPage.jsx';
import { CartProvider } from '../state/CartContext.jsx';

function renderCatalog() {
  return render(<CartProvider><CatalogPage /></CartProvider>);
}

const product = {
  id: 'product-1',
  name: 'Cuaderno de dibujo',
  description: 'Papel de alto gramaje para bocetos.',
  priceCents: 1250,
  active: true,
};

function jsonResponse(body, status = 200) {
  return { ok: status >= 200 && status < 300, status, json: async () => body };
}

describe('catálogo conectado a la API', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    window.history.pushState({}, '', '/');
  });

  it('muestra los productos activos y sus datos e importes recibidos de la API', async () => {
    fetch.mockResolvedValue(jsonResponse([product, { ...product, id: 'inactive', active: false }]));

    renderCatalog();

    expect(await screen.findByRole('heading', { name: 'Cuaderno de dibujo' })).toBeTruthy();
    expect(screen.getByText(product.description)).toBeTruthy();
    expect(screen.getByText(/12[,.]50/)).toBeTruthy();
    expect(screen.queryByText('inactive')).toBeNull();
    expect(fetch).toHaveBeenCalledWith('/api/v1/products?page=1&pageSize=200', expect.objectContaining({ credentials: 'include' }));
  });

  it('reúne respuestas consecutivas cuando el catálogo supera el tamaño máximo de página', async () => {
    const firstPage = Array.from({ length: 200 }, (_, index) => ({
      ...product,
      id: `product-${index}`,
      name: `Producto ${index}`,
    }));
    fetch.mockResolvedValueOnce(jsonResponse(firstPage)).mockResolvedValueOnce(jsonResponse([{ ...product, id: 'product-200' }]));

    renderCatalog();

    expect(await screen.findByRole('heading', { name: product.name })).toBeTruthy();
    expect(screen.getAllByRole('article')).toHaveLength(201);
    expect(fetch).toHaveBeenNthCalledWith(2, '/api/v1/products?page=2&pageSize=200', expect.any(Object));
  });

  it('muestra carga mientras espera la respuesta', async () => {
    let resolveFetch;
    fetch.mockReturnValue(new Promise((resolve) => { resolveFetch = resolve; }));
    renderCatalog();

    expect(screen.getByRole('status').textContent).toContain('Cargando catálogo');
    resolveFetch(jsonResponse([]));
    expect(await screen.findByText(/todavía no hay productos disponibles/i)).toBeTruthy();
  });

  it('muestra un estado vacío cuando la API no devuelve productos', async () => {
    fetch.mockResolvedValue(jsonResponse([]));
    renderCatalog();

    expect(await screen.findByText(/todavía no hay productos disponibles/i)).toBeTruthy();
  });

  it('muestra un error genérico y permite reintentar la solicitud', async () => {
    fetch.mockRejectedValueOnce(new Error('detalle interno')).mockResolvedValueOnce(jsonResponse([product]));
    renderCatalog();

    expect(await screen.findByRole('alert')).toBeTruthy();
    expect(screen.queryByText('detalle interno')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Volver a intentar' }));

    expect(await screen.findByRole('heading', { name: product.name })).toBeTruthy();
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it('oculta los detalles devueltos junto a un error HTTP', async () => {
    fetch.mockResolvedValue(jsonResponse({ error: { message: 'detalle interno del servidor' } }, 503));
    renderCatalog();

    expect(await screen.findByRole('alert')).toBeTruthy();
    expect(screen.queryByText('detalle interno del servidor')).toBeNull();
  });

  it('trata una respuesta inesperada como error recuperable', async () => {
    fetch.mockResolvedValue(jsonResponse({ products: [product] }));
    renderCatalog();

    await waitFor(() => expect(screen.getByRole('alert')).toBeTruthy());
    expect(screen.queryByRole('heading', { name: product.name })).toBeNull();
  });

  it('abre el catálogo desde la ruta y marca la sección actual en la navegación', async () => {
    window.history.pushState({}, '', '/catalogo');
    fetch.mockResolvedValue(jsonResponse([]));
    render(<App />);

    const mainNavigation = screen.getByRole('navigation', { name: 'Navegación principal' });
    expect(within(mainNavigation).getByRole('link', { name: 'Inicio' }).getAttribute('href')).toBe('/');
    expect(mainNavigation.querySelector('[aria-current="page"]').textContent).toBe('Catálogo');
    expect(await screen.findByText(/todavía no hay productos disponibles/i)).toBeTruthy();
  });
});

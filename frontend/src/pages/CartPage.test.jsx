import { fireEvent, render, screen, within } from '@testing-library/react';
import App from '../components/App.jsx';
import { CART_STORAGE_KEY, CartProvider, useCart } from '../state/CartContext.jsx';

const notebook = {
  id: 'notebook-1',
  name: 'Cuaderno',
  description: 'Cuaderno de tapa verde.',
  priceCents: 199,
  active: true,
};
const pencil = {
  id: 'pencil-1',
  name: 'Lápiz',
  description: 'Lápiz de grafito.',
  priceCents: 50,
  active: true,
};

function jsonResponse(body) {
  return { ok: true, status: 200, json: async () => body };
}

function setRoute(path) {
  window.history.pushState({}, '', path);
}

function provideLocalStorage() {
  const data = new Map();
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key) => data.has(key) ? data.get(key) : null,
      setItem: (key, value) => data.set(key, String(value)),
      removeItem: (key) => data.delete(key),
      clear: () => data.clear(),
    },
  });
}

function ItemHarness() {
  const { items, unitCount, totalCents, addProduct } = useCart();
  return (
    <>
      <button type="button" onClick={() => addProduct({ ...notebook, active: false })}>Agregar inactivo</button>
      <span data-testid="units">{unitCount}</span>
      <span data-testid="total">{totalCents}</span>
      <span data-testid="lines">{items.length}</span>
    </>
  );
}

describe('carrito local', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
    provideLocalStorage();
    try { window.localStorage.clear(); } catch { /* almacenamiento bloqueado en esta prueba */ }
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    try { window.localStorage.clear(); } catch { /* almacenamiento bloqueado en esta prueba */ }
    setRoute('/');
  });

  it('agrega productos desde el catálogo, suma repetidos y actualiza el indicador del encabezado', async () => {
    fetch.mockResolvedValue(jsonResponse([notebook, pencil]));
    setRoute('/catalogo');
    render(<App />);

    const addNotebook = await screen.findByRole('button', { name: 'Agregar Cuaderno al carrito' });
    fireEvent.click(addNotebook);
    fireEvent.click(addNotebook);
    fireEvent.click(screen.getByRole('button', { name: 'Agregar Lápiz al carrito' }));

    const nav = screen.getByRole('navigation', { name: 'Navegación principal' });
    expect(within(nav).getByRole('link', { name: /Carrito/ }).textContent).toContain('3');
    expect(screen.getByText('Cuaderno se agregó al carrito.')).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toHaveLength(2);
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))[0].quantity).toBe(2);
  });

  it('incrementa, disminuye y calcula subtotales y total con centavos enteros', async () => {
    fetch.mockResolvedValue(jsonResponse([notebook, pencil]));
    setRoute('/catalogo');
    const catalog = render(<App />);
    fireEvent.click(await screen.findByRole('button', { name: 'Agregar Cuaderno al carrito' }));
    fireEvent.click(screen.getByRole('button', { name: 'Agregar Cuaderno al carrito' }));
    fireEvent.click(screen.getByRole('button', { name: 'Agregar Lápiz al carrito' }));
    fireEvent.click(screen.getByRole('button', { name: 'Agregar Lápiz al carrito' }));
    catalog.unmount();

    setRoute('/carrito');
    render(<App />);
    const notebookRow = await screen.findByRole('heading', { name: 'Cuaderno' }).then((heading) => heading.closest('article'));
    const pencilRow = screen.getByRole('heading', { name: 'Lápiz' }).closest('article');

    expect(within(notebookRow).getByText(/3[,.]98/)).toBeTruthy();
    expect(within(pencilRow).getByText(/1[,.]00/)).toBeTruthy();
    const summary = screen.getByRole('complementary');
    expect(within(summary).getByText('4')).toBeTruthy();
    expect(within(summary).getByText(/4[,.]98/)).toBeTruthy();
    expect(screen.getByRole('link', { name: /Continuar con el pedido/ }).getAttribute('href')).toBe('/checkout');

    fireEvent.click(within(notebookRow).getByRole('button', { name: 'Aumentar Cuaderno' }));
    fireEvent.click(within(pencilRow).getByRole('button', { name: 'Disminuir Lápiz' }));
    expect(within(pencilRow).getByRole('button', { name: 'Disminuir Lápiz' }).disabled).toBe(true);
    expect(within(notebookRow).getByText(/5[,.]97/)).toBeTruthy();
    expect(screen.getByText(/6[,.]47/)).toBeTruthy();
  });

  it('permite quitar una línea y muestra el estado vacío con acceso al catálogo', async () => {
    window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify([{
      productId: notebook.id,
      name: notebook.name,
      description: notebook.description,
      priceCents: notebook.priceCents,
      quantity: 1,
    }]));
    fetch.mockResolvedValue(jsonResponse([notebook]));
    setRoute('/carrito');
    render(<App />);

    fireEvent.click(await screen.findByRole('button', { name: 'Quitar' }));
    expect(screen.getByRole('heading', { name: 'Tu carrito está vacío' })).toBeTruthy();
    expect(screen.getByRole('link', { name: /Volver al catálogo/ }).getAttribute('href')).toBe('/catalogo');
  });

  it('recupera el carrito y actualiza el snapshot si el precio y nombre cambiaron', async () => {
    window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify([{
      productId: notebook.id,
      name: 'Nombre anterior',
      description: 'Descripción anterior.',
      priceCents: 100,
      quantity: 2,
    }]));
    fetch.mockResolvedValue(jsonResponse([{ ...notebook, name: 'Cuaderno nuevo', priceCents: 225 }]));
    setRoute('/carrito');
    render(<App />);

    const row = await screen.findByRole('heading', { name: 'Cuaderno nuevo' }).then((heading) => heading.closest('article'));
    expect(within(row).getByText(/2[,.]25/)).toBeTruthy();
    expect(within(screen.getByRole('complementary')).getByText(/4[,.]50/)).toBeTruthy();
    expect(screen.queryByText('Nombre anterior')).toBeNull();
  });

  it('conserva un producto que dejó de estar activo, lo marca y permite quitarlo', async () => {
    window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify([{
      productId: notebook.id,
      name: notebook.name,
      description: notebook.description,
      priceCents: notebook.priceCents,
      quantity: 1,
    }]));
    fetch.mockResolvedValue(jsonResponse([]));
    setRoute('/carrito');
    render(<App />);

    expect(await screen.findByText(/Este producto ya no está disponible/)).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Cuaderno' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Quitar' }));
    expect(screen.getByRole('heading', { name: 'Tu carrito está vacío' })).toBeTruthy();
  });

  it('muestra el último conflicto de stock en el carrito y lo limpia al cambiar la cantidad', async () => {
    window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify([{
      productId: notebook.id,
      name: notebook.name,
      description: notebook.description,
      priceCents: notebook.priceCents,
      quantity: 2,
      stockWarning: { requested: 2, available: 1 },
    }]));
    fetch.mockResolvedValue(jsonResponse([notebook]));
    setRoute('/carrito');
    render(<App />);

    expect(await screen.findByText(/En el último intento solicitaste 2; el inventario reportó 1 disponibles/)).toBeTruthy();
    const row = screen.getByRole('heading', { name: 'Cuaderno' }).closest('article');
    fireEvent.click(within(row).getByRole('button', { name: 'Disminuir Cuaderno' }));
    expect(screen.queryByText(/En el último intento solicitaste/)).toBeNull();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))[0].stockWarning).toBeUndefined();
  });

  it('ignora JSON corrupto y cantidades inválidas al restaurar', async () => {
    window.localStorage.setItem(CART_STORAGE_KEY, '[{"productId":"bad","name":"Roto","description":"","priceCents":10,"quantity":0}]');
    fetch.mockResolvedValue(jsonResponse([]));
    setRoute('/carrito');
    render(<App />);

    expect(await screen.findByRole('heading', { name: 'Tu carrito está vacío' })).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toEqual([]);
  });

  it('maneja JSON malformado y localStorage no disponible sin bloquear la aplicación', () => {
    window.localStorage.setItem(CART_STORAGE_KEY, '{malformado');
    const firstRender = render(<CartProvider><ItemHarness /></CartProvider>);
    expect(screen.getByTestId('units').textContent).toBe('0');
    firstRender.unmount();

    Object.defineProperty(window, 'localStorage', {
      configurable: true,
      get() { throw new Error('blocked'); },
    });
    setRoute('/');

    expect(() => render(<CartProvider><ItemHarness /></CartProvider>)).not.toThrow();
    fireEvent.click(screen.getByRole('button', { name: 'Agregar inactivo' }));
    expect(screen.getByTestId('units').textContent).toBe('0');
    expect(screen.getByTestId('lines').textContent).toBe('0');
  });
});

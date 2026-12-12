import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import App from '../components/App.jsx';

const product = { id: 'p-1', name: 'Cuaderno', description: 'Rayado', priceCents: 250, active: true };
function response(body, status = 200) { return { ok: status >= 200 && status < 300, status, json: async () => body }; }
function error(code, status, message = 'detalle sensible') { return response({ error: { code, message, details: [] } }, status); }
function setRoute(path = '/admin/login') { window.history.pushState({}, '', path); }
function setup() { return render(<App />); }
function authenticatedFetch(products = [product]) {
  setRoute('/admin/productos');
  fetch.mockImplementation(async (url) => {
    if (url.endsWith('/admin/auth/session')) return response({ adminId: 'admin-1', csrfToken: 'csrf-session', expiresAt: '2026-12-10T12:00:00Z' });
    if (url.includes('/admin/products?')) return response(products);
    if (url.includes('/admin/inventory/')) return response({ productId: 'p-1', stock: 7 });
    return response(product);
  });
}

describe('administración de productos e inventario', () => {
  beforeEach(() => { vi.stubGlobal('fetch', vi.fn()); setRoute(); });
  afterEach(() => { vi.unstubAllGlobals(); setRoute('/'); });

  it('muestra el acceso administrativo y envía credenciales con cookie incluida', async () => {
    fetch.mockResolvedValue(response({ admin: { id: 'a1', username: 'operador', active: true }, csrfToken: 'csrf-1' }));
    setup();
    expect(screen.getByLabelText('Usuario')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Usuario'), { target: { value: ' operador ' } });
    fireEvent.change(screen.getByLabelText('Contraseña'), { target: { value: 'clave privada' } });
    fireEvent.click(screen.getByRole('button', { name: 'Iniciar sesión' }));
    expect(await screen.findByRole('heading', { name: 'Administración' })).toBeTruthy();
    const [url, options] = fetch.mock.calls[0];
    expect(url).toBe('/api/v1/admin/auth/login');
    expect(options.credentials).toBe('include');
    expect(JSON.parse(options.body)).toEqual({ username: 'operador', password: 'clave privada' });
  });

  it('muestra un mensaje neutral ante credenciales incorrectas', async () => {
    fetch.mockResolvedValue(error('invalid_credentials', 401));
    setup();
    fireEvent.change(screen.getByLabelText('Usuario'), { target: { value: 'operador' } });
    fireEvent.change(screen.getByLabelText('Contraseña'), { target: { value: 'incorrecta' } });
    fireEvent.click(screen.getByRole('button', { name: 'Iniciar sesión' }));
    expect((await screen.findByRole('alert')).textContent).toContain('Usuario o contraseña incorrectos.');
    expect(screen.queryByText('detalle sensible')).toBeNull();
  });

  it('protege rutas administrativas comprobando la sesión del backend', async () => {
    fetch.mockResolvedValue(error('unauthorized', 401));
    setRoute('/admin/productos'); setup();
    expect(await screen.findByLabelText('Contraseña')).toBeTruthy();
    expect(fetch).toHaveBeenCalledWith('/api/v1/admin/auth/session', expect.objectContaining({ credentials: 'include' }));
    expect(screen.queryByRole('heading', { name: 'Administración' })).toBeNull();
  });

  it('muestra el login nuevamente cuando expira la sesión durante una consulta', async () => {
    fetch.mockImplementation(async (url) => url.endsWith('/admin/auth/session')
      ? response({ adminId: 'a1', csrfToken: 'csrf', expiresAt: '2026-12-10T12:00:00Z' })
      : error('unauthorized', 401));
    setRoute('/admin/productos'); setup();
    expect(await screen.findByLabelText('Contraseña')).toBeTruthy();
    expect(screen.getByRole('status').textContent).toMatch(/sesión expiró/i);
  });

  it('cierra la sesión con el endpoint y el token CSRF', async () => {
    authenticatedFetch(); setup();
    expect(await screen.findByRole('heading', { name: 'Administración' })).toBeTruthy();
    fetch.mockResolvedValueOnce(response(null, 204));
    fireEvent.click(screen.getByRole('button', { name: 'Cerrar sesión' }));
    expect(await screen.findByLabelText('Contraseña')).toBeTruthy();
    const logoutCall = fetch.mock.calls.find(([url]) => url.endsWith('/admin/auth/logout'));
    expect(logoutCall[1].method).toBe('POST');
    expect(logoutCall[1].headers['X-CSRF-Token']).toBe('csrf-session');
  });

  it('lista productos activos e inactivos y presenta carga, vacío y error', async () => {
    authenticatedFetch([product, { ...product, id: 'p-2', name: 'Archivador', active: false }]);
    setup();
    expect(await screen.findByText('Archivador')).toBeTruthy();
    expect(screen.getByText('Inactivo')).toBeTruthy();
    expect(fetch).toHaveBeenCalledWith('/api/v1/admin/products?page=1&pageSize=200', expect.any(Object));

    cleanup(); fetch.mockReset(); authenticatedFetch([]); setup();
    expect(await screen.findByText('Todavía no hay productos registrados.')).toBeTruthy();

    cleanup(); fetch.mockReset();
    fetch.mockImplementation(async (url) => url.endsWith('/admin/auth/session') ? response({ adminId: 'a1', csrfToken: 'csrf' }) : error('internal_error', 500));
    setup();
    expect((await screen.findByRole('alert')).textContent).toMatch(/No pudimos cargar los productos/);
  });

  it('presenta estado de carga mientras consulta el listado administrativo', async () => {
    let resolveProducts;
    fetch.mockImplementation((url) => url.endsWith('/admin/auth/session')
      ? Promise.resolve(response({ adminId: 'a1', csrfToken: 'csrf' }))
      : new Promise((resolve) => { resolveProducts = resolve; }));
    setRoute('/admin/productos'); setup();
    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('Cargando productos…'));
    resolveProducts(response([product]));
    expect(await screen.findByText('Cuaderno')).toBeTruthy();
  });

  it('crea productos con precio y stock inicial según el contrato', async () => {
    authenticatedFetch([]); setup();
    await screen.findByText('Todavía no hay productos registrados.');
    fireEvent.click(screen.getByRole('button', { name: 'Crear producto' }));
    fireEvent.change(screen.getByLabelText('Nombre'), { target: { value: ' Regla ' } });
    fireEvent.change(screen.getByLabelText('Descripción'), { target: { value: '30 cm' } });
    fireEvent.change(screen.getByLabelText('Precio (centavos)'), { target: { value: '125' } });
    fireEvent.change(screen.getByLabelText('Existencias iniciales'), { target: { value: '9' } });
    fetch.mockResolvedValueOnce(response({ ...product, id: 'p-new', name: 'Regla', description: '30 cm', priceCents: 125 }, 201));
    fireEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText('Regla')).toBeTruthy();
    const call = fetch.mock.calls.find(([url, options]) => url.endsWith('/admin/products') && options.method === 'POST');
    expect(call).toBeTruthy();
    expect(JSON.parse(call[1].body)).toEqual({ name: 'Regla', description: '30 cm', priceCents: 125, initialStock: 9 });
    expect(call[1].headers['X-CSRF-Token']).toBe('csrf-session');
  });

  it('impide creación con precio o existencias inválidas y muestra errores backend', async () => {
    authenticatedFetch([]); setup();
    await screen.findByText('Todavía no hay productos registrados.');
    fireEvent.click(screen.getByRole('button', { name: 'Crear producto' }));
    fireEvent.change(screen.getByLabelText('Nombre'), { target: { value: 'Regla' } });
    fireEvent.change(screen.getByLabelText('Precio (centavos)'), { target: { value: '-5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/precio en centavos/i);
    expect(fetch).toHaveBeenCalledTimes(2);

    fireEvent.change(screen.getByLabelText('Precio (centavos)'), { target: { value: '50' } });
    fireEvent.change(screen.getByLabelText('Existencias iniciales'), { target: { value: '-1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(screen.getByRole('alert').textContent).toMatch(/existencias iniciales válidos/i);
    fireEvent.change(screen.getByLabelText('Existencias iniciales'), { target: { value: '1' } });
    fetch.mockResolvedValueOnce(error('validation_error', 400));
    fireEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect((await screen.findByRole('status')).textContent).toContain('Revisa los datos ingresados.');
  });

  it('maneja rechazo CSRF sin mostrar información del backend', async () => {
    authenticatedFetch([]); setup();
    await screen.findByText('Todavía no hay productos registrados.');
    fireEvent.click(screen.getByRole('button', { name: 'Crear producto' }));
    fireEvent.change(screen.getByLabelText('Nombre'), { target: { value: 'Regla' } });
    fireEvent.change(screen.getByLabelText('Precio (centavos)'), { target: { value: '25' } });
    fetch.mockResolvedValueOnce(error('csrf_invalid', 403));
    fireEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    expect((await screen.findByRole('status')).textContent).toMatch(/sesión de seguridad cambió/i);
    expect(screen.queryByText('detalle sensible')).toBeNull();
  });

  it('edita campos permitidos y solicita confirmación para activar/desactivar', async () => {
    authenticatedFetch(); setup();
    const row = (await screen.findByText('Cuaderno')).closest('tr');
    fireEvent.click(within(row).getByRole('button', { name: 'Editar' }));
    fireEvent.change(screen.getByLabelText('Precio (centavos)'), { target: { value: '300' } });
    fetch.mockResolvedValueOnce(response({ ...product, priceCents: 300 }));
    fireEvent.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(screen.getByText(/3[,.]00/)).toBeTruthy());
    const editCall = fetch.mock.calls.find(([url, opts]) => url.endsWith('/admin/products/p-1') && opts.method === 'PATCH');
    expect(JSON.parse(editCall[1].body)).toEqual({ name: 'Cuaderno', description: 'Rayado', priceCents: 300 });
    expect(editCall[1].headers['X-CSRF-Token']).toBe('csrf-session');

    vi.stubGlobal('confirm', vi.fn(() => false));
    fireEvent.click(within(row).getByRole('button', { name: 'Desactivar' }));
    expect(confirm).toHaveBeenCalled();
    expect(fetch.mock.calls.filter(([, opts]) => opts?.method === 'PATCH')).toHaveLength(1);
    confirm.mockReturnValue(true);
    fetch.mockResolvedValueOnce(response({ ...product, active: false }));
    fireEvent.click(within(row).getByRole('button', { name: 'Desactivar' }));
    await waitFor(() => expect(within(row).getByText('Inactivo')).toBeTruthy());
  });

  it('consulta existencias y aplica únicamente deltas enteros', async () => {
    authenticatedFetch(); setup();
    await screen.findByText('Cuaderno');
    fireEvent.click(screen.getByRole('button', { name: 'Inventario' }));
    const inventory = screen.getByRole('region', { name: 'Inventario de Cuaderno' });
    await waitFor(() => expect(inventory.textContent).toContain('Existencias: 7'));
    const input = screen.getByLabelText('Ajuste (unidades)');
    fireEvent.change(input, { target: { value: '1.5' } });
    fireEvent.click(screen.getByRole('button', { name: 'Aplicar ajuste' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/entero distinto de cero/i);
    expect(fetch.mock.calls.some(([url]) => url.includes('/admin/inventory/') && url.includes('PATCH'))).toBe(false);

    fireEvent.change(input, { target: { value: '-8' } });
    fireEvent.click(screen.getByRole('button', { name: 'Aplicar ajuste' }));
    expect(screen.getByRole('alert').textContent).toMatch(/no puede dejar existencias negativas/i);
    expect(fetch.mock.calls.some(([url, options]) => url.includes('/admin/inventory/') && options?.method === 'PATCH')).toBe(false);

    fireEvent.change(input, { target: { value: '-2' } });
    fetch.mockResolvedValueOnce(response({ productId: 'p-1', stock: 5 }));
    fireEvent.click(screen.getByRole('button', { name: 'Aplicar ajuste' }));
    await waitFor(() => expect(inventory.textContent).toContain('Existencias: 5'));
    const call = fetch.mock.calls.find(([url, options]) => url.endsWith('/admin/inventory/p-1') && options.method === 'PATCH');
    expect(JSON.parse(call[1].body)).toEqual({ delta: -2 });
    expect(call[1].headers['X-CSRF-Token']).toBe('csrf-session');
  });

  it('muestra errores de consulta y ajuste de inventario sin filtrar detalles', async () => {
    setRoute('/admin/productos');
    fetch.mockImplementation(async (url, options) => {
      if (url.endsWith('/admin/auth/session')) return response({ adminId: 'a1', csrfToken: 'csrf' });
      if (url.includes('/admin/products?')) return response([product]);
      if (url.endsWith('/admin/inventory/p-1') && options.method === 'GET') return error('internal_error', 500);
      return error('insufficient_stock', 409);
    });
    setup(); await screen.findByText('Cuaderno');
    fireEvent.click(screen.getByRole('button', { name: 'Inventario' }));
    expect((await screen.findByRole('alert')).textContent).toMatch(/No se pudieron consultar las existencias/);
    const input = screen.getByLabelText('Ajuste (unidades)');
    fireEvent.change(input, { target: { value: '-4' } });
    fireEvent.click(screen.getByRole('button', { name: 'Aplicar ajuste' }));
    expect((await screen.findByRole('status')).textContent).toMatch(/No se pudo ajustar el inventario/);
    expect(screen.queryByText('detalle sensible')).toBeNull();
  });
});

import { act, fireEvent, render, screen, within } from '@testing-library/react';
import App from '../components/App.jsx';
import { CART_STORAGE_KEY } from '../state/CartContext.jsx';

const cartItems = [
  { productId: 'pen-1', name: 'Bolígrafo', description: 'Tinta azul.', priceCents: 125, quantity: 2 },
  { productId: 'book-1', name: 'Cuaderno', description: 'Hojas rayadas.', priceCents: 350, quantity: 1 },
];
const createdOrder = {
  id: 'order-123',
  status: 'pending',
  totalCents: 600,
  customer: { name: 'Ana Pérez', phone: '0991234567' },
  delivery: { method: 'pickup' },
  items: [],
  createdAt: '2026-12-10T12:00:00Z',
};

function jsonResponse(body, status = 200) {
  return { ok: status >= 200 && status < 300, status, json: async () => body };
}

function errorResponse(code, status, message = 'detalle privado', data) {
  return jsonResponse({ error: { code, message, details: [], ...(data ? { data } : {}) } }, status);
}

function setCheckout(cart = cartItems) {
  window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify(cart));
  window.history.pushState({}, '', '/checkout');
}

function fillCustomer({ name = ' Ana Pérez ', phone = ' 0991234567 ', email = '' } = {}) {
  fireEvent.change(screen.getByLabelText(/Nombre completo/), { target: { value: name } });
  fireEvent.change(screen.getByLabelText(/Teléfono/), { target: { value: phone } });
  fireEvent.change(screen.getByLabelText(/Correo electrónico/), { target: { value: email } });
}

describe('creación pública de pedidos', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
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
    window.localStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    window.history.pushState({}, '', '/');
    window.localStorage.clear();
  });

  it('no permite acceder al formulario ni enviar con el carrito vacío', () => {
    fetch.mockResolvedValue(jsonResponse(createdOrder, 201));
    window.history.pushState({}, '', '/checkout');
    render(<App />);

    expect(screen.getByRole('heading', { name: 'Tu carrito está vacío' })).toBeTruthy();
    expect(screen.queryByLabelText(/Nombre completo/)).toBeNull();
    expect(fetch).not.toHaveBeenCalled();
  });

  it('muestra los campos obligatorios y valida nombre, teléfono y correo', () => {
    setCheckout();
    render(<App />);

    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));
    expect(screen.getByText('Ingresa el nombre del cliente.')).toBeTruthy();
    expect(screen.getByText('Ingresa un teléfono de contacto.')).toBeTruthy();
    expect(fetch).not.toHaveBeenCalled();

    fillCustomer({ name: 'Ana', phone: '099', email: 'correo-inválido' });
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));
    expect(screen.getByText(/correo electrónico válido/)).toBeTruthy();
    expect(fetch).not.toHaveBeenCalled();
  });

  it('muestra el resumen estimado del carrito antes de confirmar', () => {
    setCheckout();
    render(<App />);

    const summary = screen.getByRole('complementary', { name: 'Resumen del pedido' });
    const penLine = within(summary).getByText('Bolígrafo').closest('li');
    const bookLine = within(summary).getByText('Cuaderno').closest('li');
    expect(within(penLine).getByText(/\$2,50/)).toBeTruthy();
    expect(bookLine.querySelector('strong').textContent).toMatch(/\$3,50/);
    expect(within(summary).getByText(/\$6,00/)).toBeTruthy();
    expect(within(summary).getByText(/precio y la disponibilidad finales/)).toBeTruthy();
  });

  it('envía solo cliente, productos/cantidades y pickup; confirma y luego vacía el carrito', async () => {
    fetch.mockResolvedValue(jsonResponse(createdOrder, 201));
    setCheckout();
    render(<App />);
    fillCustomer({ email: ' ana@example.com ' });
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));

    expect(await screen.findByRole('heading', { name: 'Pedido registrado correctamente' })).toBeTruthy();
    expect(screen.getByText('order-123')).toBeTruthy();
    expect(screen.getByText('pending')).toBeTruthy();
    expect(screen.getByText(/\$6,00/)).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toEqual([]);
    expect(fetch).toHaveBeenCalledTimes(1);
    const [url, options] = fetch.mock.calls[0];
    expect(url).toBe('/api/v1/orders');
    expect(options.method).toBe('POST');
    expect(options.headers['Content-Type']).toBe('application/json');
    expect(JSON.parse(options.body)).toEqual({
      items: [
        { productId: 'pen-1', quantity: 2 },
        { productId: 'book-1', quantity: 1 },
      ],
      customer: { name: 'Ana Pérez', phone: '0991234567', email: 'ana@example.com' },
      delivery: { method: 'pickup' },
    });
  });

  it('omite correo vacío y conserva el carrito en errores HTTP', async () => {
    fetch.mockResolvedValue(errorResponse('internal_error', 500));
    setCheckout();
    render(<App />);
    fillCustomer({ email: '   ' });
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));

    expect(await screen.findByRole('alert')).toBeTruthy();
    expect(screen.queryByText('detalle privado')).toBeNull();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toHaveLength(2);
    expect(JSON.parse(fetch.mock.calls[0][1].body).customer).toEqual({ name: 'Ana Pérez', phone: '0991234567' });
  });

  it('muestra errores de validación y conexión sin vaciar el carrito', async () => {
    fetch.mockResolvedValueOnce(errorResponse('validation_error', 400))
      .mockRejectedValueOnce(new TypeError('socket detail'));
    setCheckout([cartItems[0]]);
    render(<App />);
    fillCustomer();
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));

    expect(await screen.findByText(/Revisa los datos del cliente/)).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toHaveLength(1);

    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));
    expect(await screen.findByText(/No pudimos conectar con la tienda/)).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toHaveLength(1);
  });

  it('actualiza referencias tras un conflicto sin reenviar automáticamente', async () => {
    const refreshed = { id: 'pen-1', name: 'Bolígrafo actualizado', description: 'Nueva tinta azul.', priceCents: 175, active: true };
    fetch.mockResolvedValueOnce(errorResponse('price_changed', 409, 'detalle privado', {
      productId: 'pen-1', productName: 'Bolígrafo', previousPriceCents: 125, currentPriceCents: 175,
    }))
      .mockResolvedValueOnce(jsonResponse([refreshed]))
      .mockResolvedValueOnce(jsonResponse(createdOrder, 201));
    setCheckout([cartItems[0]]);
    render(<App />);
    fillCustomer();
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));

    expect(await screen.findByText(/El precio de Bolígrafo cambió/)).toBeTruthy();
    expect(await screen.findByText('Bolígrafo actualizado')).toBeTruthy();
    expect(fetch).toHaveBeenCalledTimes(2);
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))[0].priceCents).toBe(175);

    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));
    expect(await screen.findByRole('heading', { name: 'Pedido registrado correctamente' })).toBeTruthy();
    expect(fetch).toHaveBeenCalledTimes(3);
  });

  it('muestra conflicto de producto inexistente y conserva los artículos para corregirlos', async () => {
    fetch.mockResolvedValueOnce(errorResponse('not_found', 404, 'detalle privado', { productId: 'pen-1' })).mockResolvedValueOnce(jsonResponse([]));
    setCheckout([cartItems[0]]);
    render(<App />);
    fillCustomer();
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));

    expect(await screen.findByText(/No encontramos Bolígrafo en el catálogo/)).toBeTruthy();
    expect(screen.getByText(/Quita del carrito los productos que ya no están disponibles/)).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY))).toHaveLength(1);
  });

  it('informa stock solicitado y disponible del backend, conserva el carrito y no reenvía', async () => {
    const activeProduct = { id: 'pen-1', name: 'Bolígrafo vigente', description: 'Tinta azul.', priceCents: 125, active: true };
    fetch.mockResolvedValueOnce(errorResponse('insufficient_stock', 409, 'detalle privado', {
      productId: 'pen-1', productName: 'Bolígrafo', requested: 2, available: 1,
    })).mockResolvedValueOnce(jsonResponse([activeProduct]));
    setCheckout([cartItems[0]]);
    render(<App />);
    fillCustomer();
    fireEvent.click(screen.getByRole('button', { name: 'Confirmar pedido' }));

    expect(await screen.findByText(/No hay suficientes unidades disponibles de Bolígrafo/)).toBeTruthy();
    expect(screen.getByText(/Solicitaste 2 y el inventario reportó 1 disponibles/)).toBeTruthy();
    expect(screen.queryByText('detalle privado')).toBeNull();
    expect(fetch).toHaveBeenCalledTimes(2);
    const saved = JSON.parse(window.localStorage.getItem(CART_STORAGE_KEY));
    expect(saved[0].quantity).toBe(2);
    expect(saved[0].stockWarning).toEqual({ requested: 2, available: 1 });
  });

  it('evita solicitudes simultáneas mientras una creación está pendiente', async () => {
    let resolveRequest;
    fetch.mockReturnValue(new Promise((resolve) => { resolveRequest = resolve; }));
    setCheckout([cartItems[0]]);
    render(<App />);
    fillCustomer();
    const form = screen.getByLabelText(/Nombre completo/).closest('form');

    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('button', { name: 'Registrando pedido…' }).disabled).toBe(true);

    await act(async () => resolveRequest(jsonResponse(createdOrder, 201)));
    expect(await screen.findByText('order-123')).toBeTruthy();
  });
});

import { useRef, useState } from 'react';
import { createOrder } from '../api/orders.js';
import { listProducts } from '../api/products.js';
import { ApiError } from '../api/client.js';
import { useCart } from '../state/CartContext.jsx';

const currency = new Intl.NumberFormat('es-EC', { style: 'currency', currency: 'USD' });
const initialCustomer = { name: '', phone: '', email: '' };

function formatMoney(cents) {
  return currency.format(cents / 100);
}

function validateCustomer(customer) {
  const errors = {};
  if (!customer.name.trim()) errors.name = 'Ingresa el nombre del cliente.';
  if (!customer.phone.trim()) errors.phone = 'Ingresa un teléfono de contacto.';
  if (customer.email.trim() && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(customer.email.trim())) {
    errors.email = 'Ingresa un correo electrónico válido o deja el campo vacío.';
  }
  return errors;
}

function orderErrorMessage(error, items) {
  if (error instanceof ApiError && error.code === 'validation_error') {
    return 'Revisa los datos del cliente y los productos del pedido.';
  }
  const affectedItem = items.find((item) => item.productId === error?.data?.productId);
  const productName = error?.data?.productName || affectedItem?.name;
  if (error instanceof ApiError && error.code === 'insufficient_stock') {
    const { requested, available } = error.data ?? {};
    if (productName && Number.isSafeInteger(requested) && requested > 0 && Number.isSafeInteger(available) && available >= 0) {
      return `No hay suficientes unidades disponibles de ${productName}. Solicitaste ${requested} y el inventario reportó ${available} disponibles. Actualiza la cantidad en tu carrito para continuar.`;
    }
    return 'No hay suficientes unidades disponibles para completar el pedido. Vuelve al carrito y ajusta las cantidades.';
  }
  if (error instanceof ApiError && error.code === 'product_unavailable') {
    return productName
      ? `${productName} ya no está disponible. Retíralo del carrito para continuar.`
      : 'Uno de los productos ya no está disponible. Revísalo en tu carrito.';
  }
  if (error instanceof ApiError && error.code === 'not_found') {
    return productName
      ? `No encontramos ${productName} en el catálogo. Retíralo del carrito para continuar.`
      : 'Uno de los productos ya no está disponible. Revísalo en tu carrito.';
  }
  if (error instanceof ApiError && error.code === 'price_changed') {
    return productName
      ? `El precio de ${productName} cambió. Actualizamos el resumen con la referencia vigente; revísalo y confirma nuevamente cuando estés listo.`
      : 'Cambió el precio de un producto. Actualizamos el resumen; revísalo y confirma nuevamente cuando estés listo.';
  }
  if (error instanceof ApiError && error.code === 'business_conflict') {
    return 'No pudimos confirmar el pedido por un conflicto de disponibilidad. Revisa los productos y las cantidades en tu carrito.';
  }
  if (error instanceof ApiError && error.code === 'conflict') {
    return 'No pudimos confirmar el pedido porque cambió su estado. Revisa tu carrito e inténtalo nuevamente.';
  }
  if (error instanceof TypeError) {
    return 'No pudimos conectar con la tienda. Revisa tu conexión e inténtalo de nuevo.';
  }
  return 'No pudimos registrar el pedido en este momento. Conservamos tu carrito para que puedas intentarlo de nuevo.';
}

export default function CheckoutPage() {
  const { items, availability, totalCents, clear, refreshProducts, setStockWarning } = useCart();
  const [customer, setCustomer] = useState(initialCustomer);
  const [fieldErrors, setFieldErrors] = useState({});
  const [formError, setFormError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [createdOrder, setCreatedOrder] = useState(null);
  const submissionLock = useRef(false);

  function updateField(event) {
    const { name, value } = event.target;
    setCustomer((current) => ({ ...current, [name]: value }));
    setFieldErrors((current) => ({ ...current, [name]: undefined }));
  }

  async function handleSubmit(event) {
    event.preventDefault();
    if (submissionLock.current || createdOrder) return;
    setFormError('');

    if (items.length === 0) {
      setFormError('Agrega al menos un producto antes de continuar.');
      return;
    }
    const errors = validateCustomer(customer);
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) return;

    submissionLock.current = true;
    setSubmitting(true);
    let succeeded = false;
    try {
      const order = await createOrder({
        items: items.map(({ productId, quantity }) => ({ productId, quantity })),
        customer: {
          name: customer.name.trim(),
          phone: customer.phone.trim(),
          email: customer.email.trim(),
        },
      });
      // El pedido ya existe; solo ahora se elimina el carrito local.
      clear();
      succeeded = true;
      setCreatedOrder(order);
    } catch (error) {
      setFormError(orderErrorMessage(error, items));
      if (error instanceof ApiError && error.code === 'insufficient_stock' &&
        Number.isSafeInteger(error.data?.requested) && error.data.requested > 0 &&
        Number.isSafeInteger(error.data?.available) && error.data.available >= 0) {
        setStockWarning({
          productId: error.data.productId,
          requested: error.data.requested,
          available: error.data.available,
        });
      }
      if (error instanceof ApiError && ['not_found', 'product_unavailable', 'price_changed', 'insufficient_stock'].includes(error.code)) {
        try {
          const products = await listProducts();
          refreshProducts(products);
        } catch {
          setFormError('Cambió el precio o la disponibilidad, pero no pudimos actualizar el catálogo ahora. Conservamos tu carrito; vuelve a intentarlo o revísalo más tarde.');
        }
      }
    } finally {
      setSubmitting(false);
      if (!succeeded) submissionLock.current = false;
    }
  }

  if (createdOrder) {
    return (
      <section className="checkout-page" aria-labelledby="checkout-title">
        <div className="container">
          <div className="order-confirmation" role="status">
            <span className="catalog-state__symbol" aria-hidden="true">✓</span>
            <p className="eyebrow"><span className="eyebrow__dot" /> surtiSur</p>
            <h1 id="checkout-title">Pedido registrado correctamente</h1>
            <p>Tu pedido quedó registrado para retiro en el local.</p>
            <dl>
              <div><dt>Número de pedido</dt><dd>{createdOrder.id}</dd></div>
              {createdOrder.status && <div><dt>Estado</dt><dd>{createdOrder.status}</dd></div>}
              {Number.isSafeInteger(createdOrder.totalCents) && <div><dt>Total confirmado</dt><dd>{formatMoney(createdOrder.totalCents)}</dd></div>}
            </dl>
            <a className="button-primary" href="/catalogo">Volver al catálogo <span aria-hidden="true">↗</span></a>
          </div>
        </div>
      </section>
    );
  }

  const hasUnavailableProducts = items.some((item) => availability[item.productId] === 'unavailable');

  return (
    <section className="checkout-page" aria-labelledby="checkout-title">
      <div className="container">
        <nav className="catalog-breadcrumb" aria-label="Ruta de navegación">
          <a href="/">Inicio</a><span aria-hidden="true">/</span><a href="/carrito">Carrito</a><span aria-hidden="true">/</span><span aria-current="page">Datos del pedido</span>
        </nav>
        <header className="cart-heading">
          <p className="eyebrow"><span className="eyebrow__dot" /> surtiSur</p>
          <h1 id="checkout-title">Datos para tu pedido</h1>
          <p>Completa tus datos para registrar el pedido y retirarlo en el local.</p>
        </header>

        {items.length === 0 ? (
          <div className="cart-empty" role="status">
            <h2>Tu carrito está vacío</h2>
            <p>Agrega productos antes de confirmar un pedido.</p>
            <a className="button-primary" href="/catalogo">Volver al catálogo <span aria-hidden="true">↗</span></a>
          </div>
        ) : (
          <div className="checkout-layout">
            <form className="checkout-form" onSubmit={handleSubmit} noValidate>
              <h2>Contacto del cliente</h2>
              <div className="checkout-field">
                <label htmlFor="customer-name">Nombre completo <span aria-hidden="true">*</span></label>
                <input id="customer-name" name="name" autoComplete="name" value={customer.name} onChange={updateField} aria-invalid={Boolean(fieldErrors.name)} aria-describedby={fieldErrors.name ? 'customer-name-error' : undefined} required />
                {fieldErrors.name && <p className="checkout-field__error" id="customer-name-error">{fieldErrors.name}</p>}
              </div>
              <div className="checkout-field">
                <label htmlFor="customer-phone">Teléfono <span aria-hidden="true">*</span></label>
                <input id="customer-phone" name="phone" type="tel" autoComplete="tel" value={customer.phone} onChange={updateField} aria-invalid={Boolean(fieldErrors.phone)} aria-describedby={fieldErrors.phone ? 'customer-phone-error' : undefined} required />
                {fieldErrors.phone && <p className="checkout-field__error" id="customer-phone-error">{fieldErrors.phone}</p>}
              </div>
              <div className="checkout-field">
                <label htmlFor="customer-email">Correo electrónico <span>(opcional)</span></label>
                <input id="customer-email" name="email" type="email" autoComplete="email" value={customer.email} onChange={updateField} aria-invalid={Boolean(fieldErrors.email)} aria-describedby={fieldErrors.email ? 'customer-email-error' : undefined} />
                {fieldErrors.email && <p className="checkout-field__error" id="customer-email-error">{fieldErrors.email}</p>}
              </div>
              <p className="checkout-pickup"><strong>Modalidad:</strong> retiro en el local</p>
              {formError && <p className="checkout-error" role="alert">{formError}</p>}
              {hasUnavailableProducts && <p className="checkout-error" role="alert">Quita del carrito los productos que ya no están disponibles antes de continuar.</p>}
              <button className="checkout-submit" type="submit" disabled={submitting || hasUnavailableProducts}>
                {submitting ? 'Registrando pedido…' : 'Confirmar pedido'}
              </button>
              <a className="checkout-back" href="/carrito">Volver al carrito</a>
            </form>

            <aside className="checkout-summary" aria-labelledby="checkout-summary-title">
              <h2 id="checkout-summary-title">Resumen del pedido</h2>
              <ul>
                {items.map((item) => (
                  <li key={item.productId}>
                    <span>{item.name}<small>{formatMoney(item.priceCents)} × {item.quantity}</small></span>
                    <strong>{formatMoney(item.priceCents * item.quantity)}</strong>
                  </li>
                ))}
              </ul>
              <p className="checkout-summary__total"><span>Total estimado</span><strong>{formatMoney(totalCents)}</strong></p>
              <small>El precio y la disponibilidad finales serán confirmados por el sistema al registrar el pedido.</small>
            </aside>
          </div>
        )}
      </div>
    </section>
  );
}

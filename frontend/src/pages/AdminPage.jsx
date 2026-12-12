import { useCallback, useEffect, useRef, useState } from 'react';
import { ApiError } from '../api/client.js';
import { adjustInventory, cancelAdminOrder, clearAdminCSRFToken, completeAdminOrder, createProduct, currentSession, getAdminOrder, getAdminSale, getInventory, listAdminOrders, listAdminProducts, listAdminSales, login, logout, setProductActive, updateProduct } from '../api/admin.js';

const safeError = (error, fallback = 'No pudimos completar la operación. Revisa los datos e inténtalo de nuevo.') => {
  if (error instanceof TypeError) return 'No pudimos conectar con la tienda. Revisa tu conexión.';
  if (error instanceof ApiError) {
    if (error.code === 'validation_error') return 'Revisa los datos ingresados.';
    if (error.code === 'csrf_invalid') return 'La sesión de seguridad cambió. Vuelve a iniciar sesión.';
    if (error.code === 'not_found') return 'El producto ya no está disponible. Actualiza la lista.';
  }
  return fallback;
};

function safeOrderError(error, kind = 'pedido') {
  if (error instanceof TypeError) return 'No pudimos conectar con la tienda. Conservamos la información en pantalla; inténtalo de nuevo.';
  if (error instanceof ApiError) {
    if (error.status === 404) return kind === 'venta' ? 'No encontramos esa venta.' : 'No encontramos ese pedido.';
    if (error.status === 409 || error.code === 'conflict') return 'El estado cambió y no se pudo completar la operación. Actualiza la información e inténtalo de nuevo.';
    if (error.code === 'validation_error') return 'La solicitud no es válida. Actualiza la información e inténtalo de nuevo.';
  }
  return kind === 'ventas' ? 'No pudimos consultar las ventas. Inténtalo de nuevo.' : `No pudimos consultar el ${kind}. Inténtalo de nuevo.`;
}

export default function AdminPage() {
  const isLoginRoute = window.location.pathname.replace(/\/+$/, '') === '/admin/login';
  const [admin, setAdmin] = useState(null);
  const [checking, setChecking] = useState(!isLoginRoute);
  const [loginRequired, setLoginRequired] = useState(isLoginRoute);
  const [notice, setNotice] = useState('');

  useEffect(() => {
    let active = true;
    const expired = () => {
      clearAdminCSRFToken();
      if (!active) return;
      setAdmin(null);
      setLoginRequired(true);
      setNotice('Tu sesión expiró. Inicia sesión nuevamente.');
      window.history.replaceState({}, '', '/admin/login');
    };
    window.addEventListener('admin:unauthorized', expired);
    if (!isLoginRoute) {
      currentSession().then((session) => {
        if (active) { setAdmin({ id: session.adminId }); setChecking(false); }
      }).catch(() => {
        if (active) { setChecking(false); setLoginRequired(true); window.history.replaceState({}, '', '/admin/login'); }
      });
    }
    return () => { active = false; window.removeEventListener('admin:unauthorized', expired); };
  }, [isLoginRoute]);

  const onLogin = async (username, password) => {
    const result = await login(username, password);
    setAdmin(result);
    setLoginRequired(false);
    setNotice('');
    window.history.replaceState({}, '', '/admin/productos');
  };

  const onLogout = async () => {
    try { await logout(); }
    catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) {
        setNotice(safeError(error, 'No pudimos cerrar la sesión. Inténtalo otra vez.'));
        return;
      }
    }
    setAdmin(null);
    setLoginRequired(true);
    setNotice('Sesión cerrada.');
    window.history.replaceState({}, '', '/admin/login');
  };

  if (checking) return <main className="container py-5"><p role="status">Verificando sesión administrativa…</p></main>;
  if (!admin || loginRequired) return <AdminLogin onLogin={onLogin} notice={notice} />;
  return <AdminWorkspace admin={admin} notice={notice} setNotice={setNotice} onLogout={onLogout} />;
}

function AdminLogin({ onLogin, notice }) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  async function submit(event) {
    event.preventDefault(); setError(''); setBusy(true);
    try { await onLogin(username.trim(), password); }
    catch (reason) {
      setError(reason instanceof ApiError && reason.status === 401
        ? 'Usuario o contraseña incorrectos.' : safeError(reason, 'No pudimos iniciar sesión. Inténtalo de nuevo.'));
    } finally { setBusy(false); setPassword(''); }
  }
  return <main className="container admin-login py-5" id="contenido-principal">
    <section className="card shadow-sm mx-auto" style={{ maxWidth: 460 }}>
      <div className="card-body p-4 p-md-5">
        <p className="text-uppercase small text-success fw-semibold">surtiSur · Administración</p>
        <h1 className="h3 mb-4">Iniciar sesión</h1>
        {notice && <div className="alert alert-info" role="status">{notice}</div>}
        {error && <div className="alert alert-danger" role="alert">{error}</div>}
        <form onSubmit={submit}>
          <div className="mb-3"><label className="form-label" htmlFor="admin-username">Usuario</label><input className="form-control" id="admin-username" autoComplete="username" required value={username} onChange={(event) => setUsername(event.target.value)} /></div>
          <div className="mb-4"><label className="form-label" htmlFor="admin-password">Contraseña</label><input className="form-control" id="admin-password" type="password" autoComplete="current-password" required value={password} onChange={(event) => setPassword(event.target.value)} /></div>
          <button className="btn btn-success w-100" type="submit" disabled={busy}>{busy ? 'Ingresando…' : 'Iniciar sesión'}</button>
        </form>
      </div>
    </section>
  </main>;
}

function AdminWorkspace({ admin, notice, setNotice, onLogout }) {
  const [section, setSection] = useState('products');
  const [creatingProduct, setCreatingProduct] = useState(false);
  const [products, setProducts] = useState([]);
  const [status, setStatus] = useState('loading');
  const [attempt, setAttempt] = useState(0);
  const [stocks, setStocks] = useState({});
  const loadProducts = useCallback(async () => {
    setStatus('loading');
    try { setProducts(await listAdminProducts()); setStatus('success'); }
    catch (error) { if (error instanceof ApiError && error.status === 401) return; setStatus('error'); }
  }, []);
  useEffect(() => { loadProducts(); }, [loadProducts, attempt]);

  useEffect(() => {
    if (section !== 'inventory' || products.length === 0) return;
    let active = true;
    Promise.all(products.map(async (product) => {
      try { return [product.id, await getInventory(product.id)]; }
      catch (error) { return [product.id, { error: safeError(error) }]; }
    })).then((entries) => { if (active) setStocks(Object.fromEntries(entries)); });
    return () => { active = false; };
  }, [section, products]);

  const saveProduct = async (product, values) => {
    try {
      const saved = product ? await updateProduct(product.id, values) : await createProduct(values);
      setProducts((current) => product ? current.map((item) => item.id === saved.id ? saved : item) : [saved, ...current]);
      setNotice(product ? 'Producto actualizado.' : 'Producto creado con inventario inicial.');
      return true;
    } catch (error) { setNotice(safeError(error)); return false; }
  };

  const changeActive = async (product) => {
    const action = product.active ? 'desactivar' : 'activar';
    if (!window.confirm(`¿Deseas ${action} «${product.name}»?`)) return;
    try {
      const saved = await setProductActive(product.id, !product.active);
      setProducts((current) => current.map((item) => item.id === saved.id ? saved : item));
      setNotice(`Producto ${saved.active ? 'activado' : 'desactivado'}.`);
    } catch (error) { setNotice(safeError(error)); }
  };

  const changeStock = async (productId, delta) => {
    try {
      const result = await adjustInventory(productId, delta);
      setStocks((current) => ({ ...current, [productId]: result }));
      setNotice('Existencias actualizadas.');
      return true;
    } catch (error) { setNotice(safeError(error, 'No se pudo ajustar el inventario. Comprueba que haya existencias suficientes.')); return false; }
  };

  return <main className="admin-shell" id="contenido-principal">
    <header className="admin-header"><div className="container d-flex flex-wrap justify-content-between align-items-center gap-3 py-3">
      <div><a className="text-decoration-none text-success fw-bold" href="/">surtiSur</a><h1 className="h4 mb-0 mt-1">Administración</h1></div>
      <div className="d-flex align-items-center gap-3"><span className="text-secondary">{admin.username || 'Administrador'}</span><button className="btn btn-outline-secondary btn-sm" onClick={onLogout}>Cerrar sesión</button></div>
    </div></header>
    <div className="container py-4">
      <nav className="nav nav-pills mb-4" aria-label="Secciones administrativas">
        <button className={`nav-link ${section === 'products' ? 'active' : ''}`} aria-current={section === 'products' ? 'page' : undefined} onClick={() => setSection('products')}>Productos</button>
        <button className={`nav-link ${section === 'inventory' ? 'active' : ''}`} aria-current={section === 'inventory' ? 'page' : undefined} onClick={() => setSection('inventory')}>Inventario</button>
        <button className={`nav-link ${section === 'orders' ? 'active' : ''}`} aria-current={section === 'orders' ? 'page' : undefined} onClick={() => setSection('orders')}>Pedidos</button>
        <button className={`nav-link ${section === 'sales' ? 'active' : ''}`} aria-current={section === 'sales' ? 'page' : undefined} onClick={() => setSection('sales')}>Ventas</button>
      </nav>
      {notice && <div className="alert alert-info" role="status">{notice}</div>}
      {section === 'products' ? <>
        <div className="d-flex flex-wrap justify-content-between align-items-center gap-2 mb-3"><div><h2 className="h3">Productos</h2><p className="text-secondary mb-0">Gestiona el catálogo y su disponibilidad.</p></div><button className="btn btn-success" onClick={() => setCreatingProduct((current) => !current)}>{creatingProduct ? 'Cerrar formulario' : 'Crear producto'}</button></div>
        {creatingProduct && <ProductForm onCancel={() => setCreatingProduct(false)} onSave={async (values) => { if (await saveProduct(null, values)) setCreatingProduct(false); }} />}
        {status === 'loading' && <p role="status">Cargando productos…</p>}
        {status === 'error' && <div className="alert alert-danger" role="alert">No pudimos cargar los productos. <button className="btn btn-link p-0" onClick={() => setAttempt((x) => x + 1)}>Volver a intentar</button></div>}
        {status === 'success' && products.length === 0 && <p role="status">Todavía no hay productos registrados.</p>}
        {status === 'success' && products.length > 0 && <div className="table-responsive"><table className="table align-middle"><thead><tr><th>Producto</th><th>Precio</th><th>Estado</th><th>Acciones</th></tr></thead><tbody>{products.map((product) => <ProductRow key={product.id} product={product} onSave={saveProduct} onToggle={changeActive} />)}</tbody></table></div>}
      </> : section === 'inventory' ? <>
        <h2 className="h3">Inventario</h2><p className="text-secondary">Los ajustes se envían como delta; un valor negativo retira existencias y el backend impide que el stock quede bajo cero.</p>
        {status === 'loading' && <p role="status">Cargando productos…</p>}
        {status === 'error' && <div className="alert alert-danger" role="alert">No pudimos cargar los productos. <button className="btn btn-link p-0" onClick={() => setAttempt((x) => x + 1)}>Volver a intentar</button></div>}
        {status === 'success' && products.length === 0 && <p role="status">No hay productos para consultar.</p>}
        {products.map((product) => <InventoryRow key={product.id} product={product} value={stocks[product.id]} onAdjust={changeStock} />)}
      </> : section === 'orders' ? <OrdersSection setNotice={setNotice} /> : <SalesSection />}
    </div>
  </main>;
}

function OrdersSection({ setNotice }) {
  const [orders, setOrders] = useState([]);
  const [status, setStatus] = useState('loading');
  const [refresh, setRefresh] = useState(0);
  const [selectedID, setSelectedID] = useState('');
  const [detail, setDetail] = useState(null);
  const [detailStatus, setDetailStatus] = useState('');
  const [detailError, setDetailError] = useState('');
  const [busyOrder, setBusyOrder] = useState('');
  const [operationError, setOperationError] = useState('');
  const requestID = useRef(0);
  const operationLock = useRef(false);

  useEffect(() => {
    let active = true;
    setStatus(orders.length ? 'refreshing' : 'loading');
    listAdminOrders().then((result) => {
      if (!active) return;
      setOrders(result);
      setStatus('success');
    }).catch((error) => {
      if (!active || (error instanceof ApiError && error.status === 401)) return;
      setStatus('error');
    });
    return () => { active = false; };
  }, [refresh]);

  async function openOrder(id) {
    const currentRequest = ++requestID.current;
    setSelectedID(id);
    setDetail(null);
    setDetailError('');
    setDetailStatus('loading');
    try {
      const result = await getAdminOrder(id);
      if (currentRequest === requestID.current) { setDetail(result); setDetailStatus('success'); }
    } catch (error) {
      if (currentRequest === requestID.current && !(error instanceof ApiError && error.status === 401)) {
        setDetailStatus('error'); setDetailError(safeOrderError(error));
      }
    }
  }

  async function transition(order, action) {
    if (operationLock.current || order.status !== 'pending') return;
    const completing = action === 'complete';
    const prompt = completing
      ? '¿Completar este pedido? Se registrará una venta a partir de sus precios históricos.'
      : '¿Cancelar este pedido pendiente? Se restaurará el inventario una sola vez.';
    if (!window.confirm(prompt)) return;
    operationLock.current = true;
    setBusyOrder(order.id);
    setOperationError('');
    try {
      const updated = completing ? await completeAdminOrder(order.id) : await cancelAdminOrder(order.id);
      setOrders((current) => current.map((item) => item.id === updated.id ? updated : item));
      setDetail((current) => current?.id === updated.id ? updated : current);
      const success = completing ? 'Pedido completado y venta registrada.' : 'Pedido cancelado; inventario restaurado.';
      setNotice(success);
      if (completing) setTimeout(() => setNotice(''), 3500);
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) setOperationError(safeOrderError(error));
    } finally {
      operationLock.current = false;
      setBusyOrder('');
    }
  }

  return <section aria-labelledby="admin-orders-title">
    <div className="d-flex flex-wrap justify-content-between align-items-center gap-2 mb-3">
      <div><h2 className="h3" id="admin-orders-title">Pedidos</h2><p className="text-secondary mb-0">Consulta pedidos y gestiona los que siguen pendientes.</p></div>
      <button className="btn btn-outline-success" onClick={() => setRefresh((value) => value + 1)} disabled={status === 'loading' || status === 'refreshing'}>{status === 'refreshing' ? 'Actualizando…' : 'Actualizar pedidos'}</button>
    </div>
    {status === 'loading' && <p role="status">Cargando pedidos…</p>}
    {status === 'refreshing' && <p role="status">Actualizando pedidos…</p>}
    {status === 'error' && <div className="alert alert-danger" role="alert">No pudimos consultar los pedidos. Inténtalo de nuevo.</div>}
    {operationError && <div className="alert alert-danger" role="alert">{operationError}</div>}
    {status === 'success' && orders.length === 0 && <p className="alert alert-light" role="status">Todavía no hay pedidos registrados.</p>}
    {orders.length > 0 && <div className="table-responsive mb-4"><table className="table align-middle"><thead><tr><th>Pedido</th><th>Cliente</th><th>Fecha</th><th>Estado</th><th>Total</th><th>Entrega</th><th></th></tr></thead><tbody>
      {orders.map((order) => <tr key={order.id}>
        <td className="font-monospace small text-break">{order.id}</td>
        <td>{order.customer.name}<div className="small text-secondary">{order.customer.phone}{order.customer.email ? ` · ${order.customer.email}` : ''}</div></td>
        <td><time dateTime={order.createdAt}>{formatDate(order.createdAt)}</time></td>
        <td><OrderStatus status={order.status} /></td>
        <td>{formatMoney(order.totalCents)}</td>
        <td>{order.delivery.method === 'pickup' ? 'Retiro en local' : order.delivery.method}</td>
        <td><button className="btn btn-sm btn-outline-success" aria-label={`Ver detalle del pedido ${order.id}`} onClick={() => openOrder(order.id)}>Ver detalle</button></td>
      </tr>)}
    </tbody></table></div>}
    {selectedID && <div className="card card-body order-detail" aria-label="Detalle del pedido">
      <div className="d-flex flex-wrap justify-content-between align-items-start gap-2"><div><p className="text-uppercase small text-success fw-semibold mb-1">Detalle del pedido</p><h3 className="h5 font-monospace text-break">{detail?.id ?? selectedID}</h3></div><button className="btn btn-sm btn-outline-secondary" onClick={() => { setSelectedID(''); setDetail(null); }}>Cerrar detalle</button></div>
      {detailStatus === 'loading' && <p role="status">Cargando detalle…</p>}
      {detailError && <div className="alert alert-danger" role="alert">{detailError} <button className="btn btn-link p-0" onClick={() => openOrder(selectedID)}>Volver a intentar</button></div>}
      {detail && <>
        <div className="row g-3 my-1"><div className="col-md-6"><strong>Cliente:</strong> {detail.customer.name}<br /><strong>Teléfono:</strong> {detail.customer.phone}{detail.customer.email && <><br /><strong>Correo:</strong> {detail.customer.email}</>}</div><div className="col-md-6"><strong>Creado:</strong> <time dateTime={detail.createdAt}>{formatDate(detail.createdAt)}</time><br /><strong>Estado:</strong> <OrderStatus status={detail.status} /><br /><strong>Modalidad:</strong> {detail.delivery.method === 'pickup' ? 'Retiro en local' : detail.delivery.method}</div></div>
        <div className="table-responsive"><table className="table table-sm align-middle"><thead><tr><th>Producto del pedido</th><th>Cantidad</th><th>Precio unitario</th><th>Subtotal</th></tr></thead><tbody>{detail.items.map((item) => <tr key={item.productId}><td>{item.description}</td><td>{item.quantity}</td><td>{formatMoney(item.unitPriceCents)}</td><td>{formatMoney(item.lineTotalCents)}</td></tr>)}</tbody><tfoot><tr><th colSpan="3" className="text-end">Total del pedido</th><th>{formatMoney(detail.totalCents)}</th></tr></tfoot></table></div>
        {detail.status === 'pending' && <div className="d-flex flex-wrap gap-2"><button className="btn btn-success" disabled={busyOrder === detail.id} onClick={() => transition(detail, 'complete')}>{busyOrder === detail.id ? 'Procesando…' : 'Completar pedido'}</button><button className="btn btn-outline-danger" disabled={busyOrder === detail.id} onClick={() => transition(detail, 'cancel')}>{busyOrder === detail.id ? 'Procesando…' : 'Cancelar pedido'}</button></div>}
        {detail.status !== 'pending' && <p className="text-secondary mb-0">Este pedido ya no admite cambios de estado.</p>}
      </>}
    </div>}
  </section>;
}

function SalesSection() {
  const [sales, setSales] = useState([]);
  const [status, setStatus] = useState('loading');
  const [refresh, setRefresh] = useState(0);
  const [selectedID, setSelectedID] = useState('');
  const [detail, setDetail] = useState(null);
  const [detailStatus, setDetailStatus] = useState('');
  const [detailError, setDetailError] = useState('');
  const detailRequest = useRef(0);

  useEffect(() => {
    let active = true;
    setStatus(sales.length ? 'refreshing' : 'loading');
    listAdminSales().then((result) => { if (active) { setSales(result); setStatus('success'); } }).catch((error) => {
      if (active && !(error instanceof ApiError && error.status === 401)) setStatus('error');
    });
    return () => { active = false; };
  }, [refresh]);

  async function openSale(id) {
    const current = ++detailRequest.current;
    setSelectedID(id); setDetail(null); setDetailStatus('loading'); setDetailError('');
    try {
      const result = await getAdminSale(id);
      if (current === detailRequest.current) { setDetail(result); setDetailStatus('success'); }
    } catch (error) {
      if (current === detailRequest.current && !(error instanceof ApiError && error.status === 401)) { setDetailStatus('error'); setDetailError(safeOrderError(error, 'venta')); }
    }
  }

  return <section aria-labelledby="admin-sales-title">
    <div className="d-flex flex-wrap justify-content-between align-items-center gap-2 mb-3"><div><h2 className="h3" id="admin-sales-title">Ventas</h2><p className="text-secondary mb-0">Ventas persistidas al completar pedidos.</p></div><button className="btn btn-outline-success" onClick={() => setRefresh((value) => value + 1)} disabled={status === 'loading' || status === 'refreshing'}>{status === 'refreshing' ? 'Actualizando…' : 'Actualizar ventas'}</button></div>
    {status === 'loading' && <p role="status">Cargando ventas…</p>}
    {status === 'refreshing' && <p role="status">Actualizando ventas…</p>}
    {status === 'error' && <div className="alert alert-danger" role="alert">No pudimos consultar las ventas. Inténtalo de nuevo.</div>}
    {status === 'success' && sales.length === 0 && <p className="alert alert-light" role="status">Todavía no hay ventas registradas.</p>}
    {sales.length > 0 && <div className="table-responsive mb-4"><table className="table align-middle"><thead><tr><th>Venta</th><th>Pedido relacionado</th><th>Fecha de registro</th><th>Total</th><th></th></tr></thead><tbody>{sales.map((sale) => <tr key={sale.id}><td className="font-monospace small text-break">{sale.id}</td><td className="font-monospace small text-break">{sale.orderId}</td><td><time dateTime={sale.soldAt}>{formatDate(sale.soldAt)}</time></td><td>{formatMoney(sale.totalCents)}</td><td><button className="btn btn-sm btn-outline-success" aria-label={`Ver detalle de la venta ${sale.id}`} onClick={() => openSale(sale.id)}>Ver detalle</button></td></tr>)}</tbody></table></div>}
    {selectedID && <div className="card card-body order-detail" aria-label="Detalle de la venta"><div className="d-flex justify-content-between align-items-start gap-2"><div><p className="text-uppercase small text-success fw-semibold mb-1">Detalle de la venta</p><h3 className="h5 font-monospace text-break">{detail?.id ?? selectedID}</h3></div><button className="btn btn-sm btn-outline-secondary" onClick={() => { setSelectedID(''); setDetail(null); }}>Cerrar detalle</button></div>
      {detailStatus === 'loading' && <p role="status">Cargando detalle de venta…</p>}
      {detailError && <div className="alert alert-danger" role="alert">{detailError} <button className="btn btn-link p-0" onClick={() => openSale(selectedID)}>Volver a intentar</button></div>}
      {detail && <><p><strong>Pedido:</strong> <span className="font-monospace">{detail.orderId}</span> · <strong>Registrada:</strong> <time dateTime={detail.soldAt}>{formatDate(detail.soldAt)}</time></p><div className="table-responsive"><table className="table table-sm align-middle"><thead><tr><th>Producto vendido</th><th>Cantidad</th><th>Precio unitario</th><th>Subtotal</th></tr></thead><tbody>{detail.items.map((item) => <tr key={item.productId}><td>{item.description}</td><td>{item.quantity}</td><td>{formatMoney(item.unitPriceCents)}</td><td>{formatMoney(item.lineTotalCents)}</td></tr>)}</tbody><tfoot><tr><th colSpan="3" className="text-end">Total</th><th>{formatMoney(detail.totalCents)}</th></tr></tfoot></table></div></>}
    </div>}
  </section>;
}

function OrderStatus({ status }) {
  const labels = { pending: 'Pendiente', completed: 'Completado', cancelled: 'Cancelado' };
  const styles = { pending: 'text-bg-warning', completed: 'text-bg-success', cancelled: 'text-bg-secondary' };
  return <span className={`badge ${styles[status] ?? 'text-bg-secondary'}`}>{labels[status] ?? status}</span>;
}

function ProductRow({ product, onSave, onToggle }) {
  const [editing, setEditing] = useState(false);
  return <>
    <tr><td><strong>{product.name}</strong><div className="small text-secondary">{product.description}</div></td><td>{formatMoney(product.priceCents)}</td><td><span className={`badge ${product.active ? 'text-bg-success' : 'text-bg-secondary'}`}>{product.active ? 'Activo' : 'Inactivo'}</span></td><td className="text-nowrap"><button className="btn btn-sm btn-outline-success me-2" onClick={() => setEditing((value) => !value)}>{editing ? 'Cerrar edición' : 'Editar'}</button><button className="btn btn-sm btn-outline-secondary" onClick={() => onToggle(product)}>{product.active ? 'Desactivar' : 'Activar'}</button></td></tr>
    {editing && <tr><td colSpan="4"><ProductForm product={product} onCancel={() => setEditing(false)} onSave={async (values) => { if (await onSave(product, values)) setEditing(false); }} /></td></tr>}
  </>;
}

function ProductForm({ product, onSave, onCancel }) {
  const [name, setName] = useState(product?.name ?? '');
  const [description, setDescription] = useState(product?.description ?? '');
  const [price, setPrice] = useState(product ? String(product.priceCents) : '');
  const [stock, setStock] = useState('0');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  async function submit(event) {
    event.preventDefault();
    const cents = Number(price); const initialStock = Number(stock);
    if (!name.trim() || !Number.isSafeInteger(cents) || cents < 0 || (!product && (!Number.isSafeInteger(initialStock) || initialStock < 0))) { setError('Ingresa nombre, precio en centavos y existencias iniciales válidos.'); return; }
    setError(''); setBusy(true);
    const values = { name: name.trim(), description: description.trim(), priceCents: cents };
    if (!product) values.initialStock = initialStock;
    try { await onSave(values); } finally { setBusy(false); }
  }
  return <form className="card card-body mb-3" noValidate onSubmit={submit}>
    <h3 className="h5">{product ? 'Editar producto' : 'Nuevo producto'}</h3>
    {error && <p role="alert" className="text-danger">{error}</p>}
    <div className="row g-3"><div className="col-md-6"><label className="form-label" htmlFor={`product-name-${product?.id ?? 'new'}`}>Nombre</label><input id={`product-name-${product?.id ?? 'new'}`} className="form-control" required value={name} onChange={(event) => setName(event.target.value)} /></div>
      <div className="col-md-6"><label className="form-label" htmlFor={`product-description-${product?.id ?? 'new'}`}>Descripción</label><input id={`product-description-${product?.id ?? 'new'}`} className="form-control" value={description} onChange={(event) => setDescription(event.target.value)} /></div>
      <div className="col-md-6"><label className="form-label" htmlFor={`product-price-${product?.id ?? 'new'}`}>Precio (centavos)</label><input id={`product-price-${product?.id ?? 'new'}`} type="number" min="0" step="1" className="form-control" required value={price} onChange={(event) => setPrice(event.target.value)} /></div>
      {!product && <div className="col-md-6"><label className="form-label" htmlFor="product-stock-new">Existencias iniciales</label><input id="product-stock-new" type="number" min="0" step="1" className="form-control" required value={stock} onChange={(event) => setStock(event.target.value)} /></div>}</div>
    <div className="d-flex gap-2 mt-3"><button className="btn btn-success" disabled={busy}>{busy ? 'Guardando…' : 'Guardar'}</button><button className="btn btn-outline-secondary" type="button" onClick={onCancel}>Cancelar</button></div>
  </form>;
}

function InventoryRow({ product, value, onAdjust }) {
  const [delta, setDelta] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(event) {
    event.preventDefault(); const amount = Number(delta);
    if (!Number.isSafeInteger(amount) || amount === 0) { setError('Ingresa un ajuste entero distinto de cero.'); return; }
    if (Number.isSafeInteger(value?.stock) && (!Number.isSafeInteger(value.stock + amount) || value.stock + amount < 0)) { setError('El ajuste no puede dejar existencias negativas.'); return; }
    setError(''); setBusy(true);
    try { if (await onAdjust(product.id, amount)) setDelta(''); }
    finally { setBusy(false); }
  }
  return <section className="card card-body mb-3" aria-label={`Inventario de ${product.name}`}>
    <div className="d-flex flex-wrap justify-content-between align-items-center gap-2"><div><h3 className="h5 mb-1">{product.name}</h3><span className="text-secondary">{product.active ? 'Activo' : 'Inactivo'}</span></div><p className="mb-0"><strong>Existencias: </strong>{value?.stock ?? (value?.error ? 'No disponibles' : 'Consultando…')}</p></div>
    {value?.error && <p className="text-danger mt-2 mb-0" role="alert">No se pudieron consultar las existencias.</p>}
    <form className="row g-2 align-items-end mt-2" onSubmit={submit}><div className="col-sm-5"><label className="form-label" htmlFor={`inventory-delta-${product.id}`}>Ajuste (unidades)</label><input id={`inventory-delta-${product.id}`} type="number" step="1" className="form-control" value={delta} onChange={(event) => setDelta(event.target.value)} placeholder="Ej.: 5 o -2" /></div><div className="col-sm-auto"><button className="btn btn-outline-success" disabled={busy}>{busy ? 'Actualizando…' : 'Aplicar ajuste'}</button></div></form>
    {error && <p className="text-danger mt-2 mb-0" role="alert">{error}</p>}
  </section>;
}

function formatMoney(cents) { return new Intl.NumberFormat('es-EC', { style: 'currency', currency: 'USD' }).format(cents / 100); }
function formatDate(value) { const date = new Date(value); return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat('es-EC', { dateStyle: 'medium', timeStyle: 'short' }).format(date); }

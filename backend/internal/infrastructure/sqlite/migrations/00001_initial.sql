-- +goose Up
CREATE TABLE products (
    id TEXT PRIMARY KEY CHECK(length(id)=36 AND substr(id,9,1)='-' AND substr(id,14,1)='-' AND substr(id,19,1)='-' AND substr(id,24,1)='-' AND substr(id,15,1)='4' AND substr(id,20,1) IN ('8','9','a','b') AND length(replace(id,'-',''))=32 AND replace(id,'-','') NOT GLOB '*[^0-9a-f]*'),
    name TEXT NOT NULL CHECK(length(trim(name)) > 0),
    description TEXT NOT NULL DEFAULT '',
    price_cents INTEGER NOT NULL CHECK(price_cents >= 0),
    active INTEGER NOT NULL CHECK(active IN (0,1))
);
CREATE INDEX products_name_id ON products(name,id);

CREATE TABLE inventory (
    product_id TEXT PRIMARY KEY REFERENCES products(id) ON DELETE RESTRICT,
    stock INTEGER NOT NULL CHECK(stock >= 0)
);

CREATE TABLE orders (
    id TEXT PRIMARY KEY CHECK(length(id)=36 AND substr(id,9,1)='-' AND substr(id,14,1)='-' AND substr(id,19,1)='-' AND substr(id,24,1)='-' AND substr(id,15,1)='4' AND substr(id,20,1) IN ('8','9','a','b') AND length(replace(id,'-',''))=32 AND replace(id,'-','') NOT GLOB '*[^0-9a-f]*'),
    customer_name TEXT NOT NULL CHECK(length(trim(customer_name)) > 0),
    customer_phone TEXT NOT NULL CHECK(length(trim(customer_phone)) > 0),
    customer_email TEXT NOT NULL DEFAULT '',
    delivery_method TEXT NOT NULL CHECK(delivery_method = 'pickup'),
    status TEXT NOT NULL CHECK(status IN ('pending','completed','cancelled')),
    total_cents INTEGER NOT NULL CHECK(total_cents >= 0),
    created_at TEXT NOT NULL,
    completed_at TEXT,
    cancelled_at TEXT,
    CHECK((status='pending' AND completed_at IS NULL AND cancelled_at IS NULL) OR
          (status='completed' AND completed_at IS NOT NULL AND cancelled_at IS NULL) OR
          (status='cancelled' AND completed_at IS NULL AND cancelled_at IS NOT NULL))
);
CREATE INDEX orders_created_at ON orders(created_at,id);

CREATE TABLE order_items (
    order_id TEXT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    description TEXT NOT NULL CHECK(length(trim(description)) > 0),
    quantity INTEGER NOT NULL CHECK(quantity > 0),
    unit_price_cents INTEGER NOT NULL CHECK(unit_price_cents >= 0),
    line_total_cents INTEGER NOT NULL CHECK(line_total_cents >= 0),
    PRIMARY KEY(order_id, product_id),
    CHECK(line_total_cents = quantity * unit_price_cents)
);
CREATE INDEX order_items_product_id ON order_items(product_id);

CREATE TABLE sales (
    id TEXT PRIMARY KEY CHECK(length(id)=36 AND substr(id,9,1)='-' AND substr(id,14,1)='-' AND substr(id,19,1)='-' AND substr(id,24,1)='-' AND substr(id,15,1)='4' AND substr(id,20,1) IN ('8','9','a','b') AND length(replace(id,'-',''))=32 AND replace(id,'-','') NOT GLOB '*[^0-9a-f]*'),
    order_id TEXT NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT,
    total_cents INTEGER NOT NULL CHECK(total_cents >= 0),
    sold_at TEXT NOT NULL
);
CREATE INDEX sales_sold_at ON sales(sold_at,id);
-- +goose StatementBegin
CREATE TRIGGER orders_allowed_transition
BEFORE UPDATE OF status ON orders
WHEN OLD.status <> 'pending' OR NEW.status NOT IN ('completed','cancelled')
BEGIN
    SELECT RAISE(ABORT, 'invalid order status transition');
END;
CREATE TRIGGER sales_require_completed_order
BEFORE INSERT ON sales
WHEN EXISTS (SELECT 1 FROM orders WHERE id=NEW.order_id)
 AND (SELECT status FROM orders WHERE id=NEW.order_id) IS NOT 'completed'
BEGIN
    SELECT RAISE(ABORT, 'sale requires a completed order');
END;
-- +goose StatementEnd

CREATE TABLE sale_items (
    sale_id TEXT NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
    product_id TEXT NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    description TEXT NOT NULL CHECK(length(trim(description)) > 0),
    quantity INTEGER NOT NULL CHECK(quantity > 0),
    unit_price_cents INTEGER NOT NULL CHECK(unit_price_cents >= 0),
    line_total_cents INTEGER NOT NULL CHECK(line_total_cents >= 0),
    PRIMARY KEY(sale_id, product_id),
    CHECK(line_total_cents = quantity * unit_price_cents)
);
CREATE INDEX sale_items_product_id ON sale_items(product_id);

CREATE TABLE admins (
    id TEXT PRIMARY KEY CHECK(length(id)=36 AND substr(id,9,1)='-' AND substr(id,14,1)='-' AND substr(id,19,1)='-' AND substr(id,24,1)='-' AND substr(id,15,1)='4' AND substr(id,20,1) IN ('8','9','a','b') AND length(replace(id,'-',''))=32 AND replace(id,'-','') NOT GLOB '*[^0-9a-f]*'),
    username TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK(length(trim(username)) > 0),
    password_hash TEXT NOT NULL CHECK(length(password_hash) > 0),
    active INTEGER NOT NULL CHECK(active IN (0,1))
);
CREATE UNIQUE INDEX admins_single_initial ON admins ((1));

CREATE TABLE sessions (
    id TEXT PRIMARY KEY CHECK(length(id)=36 AND substr(id,9,1)='-' AND substr(id,14,1)='-' AND substr(id,19,1)='-' AND substr(id,24,1)='-' AND substr(id,15,1)='4' AND substr(id,20,1) IN ('8','9','a','b') AND length(replace(id,'-',''))=32 AND replace(id,'-','') NOT GLOB '*[^0-9a-f]*'),
    id_hash TEXT NOT NULL UNIQUE CHECK(length(id_hash) > 0),
    admin_id TEXT NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
    csrf_token TEXT NOT NULL CHECK(length(csrf_token) > 0),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);
CREATE INDEX sessions_expires_at ON sessions(expires_at);
CREATE INDEX sessions_admin_id ON sessions(admin_id);

-- +goose Down
DROP TRIGGER sales_require_completed_order;
DROP TRIGGER orders_allowed_transition;
DROP TABLE sessions;
DROP TABLE admins;
DROP TABLE sale_items;
DROP TABLE sales;
DROP TABLE order_items;
DROP TABLE orders;
DROP TABLE inventory;
DROP TABLE products;

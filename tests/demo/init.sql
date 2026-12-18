\i /scripts/001_create_users.sql
\i /scripts/002_create_products.sql
\i /scripts/003_create_carts.sql
\i /scripts/004_create_orders.sql
\i /scripts/005_create_payments.sql
\i /scripts/006_seed_categories.sql
\i /scripts/007_user_soft_delete.sql

INSERT INTO users (business_id, email, password_hash, role, is_confirmed)
SELECT code, email, 'pbkdf2_sha256$600000$1GrL5T0F9gVEDAHkQ3NaVA$22dIBsFilsDeHHNavC9lgf8kfPAcnNPBfGR+Nr8/YF0', role, true
FROM (VALUES
    ('USR-ABC123', 'client@demo.test', 'customer'),
    ('USR-ABC124', 'lea@demo.test', 'customer'),
    ('USR-ABC125', 'admin@demo.test', 'admin')
) AS demo(code, email, role);

INSERT INTO categories (name) VALUES ('Papeterie');

INSERT INTO products (business_id, category_id, name, price_ht_cents, vat_rate_basis_points, stock)
SELECT code, c.id, p.name, ht, vat, stock
FROM categories c CROSS JOIN (VALUES
    ('PDT-7D2K8N', 'Carnet quadrillé', 500, 2000, 20),
    ('PDT-JE4H3D', 'Livre de poche', 1000, 550, 10)
) AS p(code, name, ht, vat, stock)
WHERE c.name = 'Papeterie';

INSERT INTO carts (business_id, user_id)
SELECT 'BSK-1KH8E7', id FROM users WHERE email = 'client@demo.test';

INSERT INTO cart_items (business_id, cart_id, product_id, quantity)
SELECT 'ITM-' || right(p.business_id, 6), c.id, p.id, CASE WHEN p.price_ht_cents = 500 THEN 2 ELSE 1 END
FROM carts c CROSS JOIN products p WHERE c.business_id = 'BSK-1KH8E7';

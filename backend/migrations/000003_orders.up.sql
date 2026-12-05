BEGIN;

CREATE TABLE orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id),
    idempotency_key text COLLATE "C" NOT NULL CHECK (idempotency_key ~ '^[A-Za-z0-9._-]{1,128}$'),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    total_cents bigint NOT NULL CHECK (total_cents > 0),
    currency text NOT NULL DEFAULT 'EUR' CHECK (currency = 'EUR'),
    payment_status text NOT NULL DEFAULT 'simulated_paid' CHECK (payment_status = 'simulated_paid'),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, idempotency_key)
);

CREATE INDEX orders_user_history_idx ON orders (user_id, created_at DESC, id DESC);

CREATE TABLE order_items (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id bigint NOT NULL REFERENCES orders (id),
    offer_id bigint NOT NULL REFERENCES offers (id),
    quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 10),
    price_cents integer NOT NULL CHECK (price_cents > 0),
    product_snapshot jsonb NOT NULL CHECK (jsonb_typeof(product_snapshot) = 'object'),
    seller_snapshot jsonb NOT NULL CHECK (jsonb_typeof(seller_snapshot) = 'object'),
    UNIQUE (order_id, offer_id),
    UNIQUE (id, offer_id)
);

CREATE INDEX order_items_offer_idx ON order_items (offer_id);

ALTER TABLE digital_keys
    ADD COLUMN order_item_id bigint,
    ADD CONSTRAINT digital_keys_order_item_offer_fk FOREIGN KEY (order_item_id, offer_id)
        REFERENCES order_items (id, offer_id),
    ADD CONSTRAINT digital_keys_order_item_allocated_check CHECK (order_item_id IS NULL OR allocated_at IS NOT NULL);

CREATE INDEX digital_keys_order_item_idx ON digital_keys (order_item_id) WHERE order_item_id IS NOT NULL;

COMMIT;

BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name text NOT NULL CHECK (name <> '' AND name = btrim(name)),
    description text NOT NULL,
    cover_url text NOT NULL,
    platform text NOT NULL CHECK (platform ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    region text NOT NULL CHECK (region ~ '^[A-Z][A-Z0-9]{1,9}$'),
    popularity_rank integer CHECK (popularity_rank > 0)
);

CREATE UNIQUE INDEX products_variant_uidx ON products (lower(name), platform, region);
CREATE UNIQUE INDEX products_popularity_rank_uidx ON products (popularity_rank)
    WHERE popularity_rank IS NOT NULL;
CREATE INDEX products_name_trgm_idx ON products USING gin (name gin_trgm_ops);

CREATE TABLE sellers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    name text NOT NULL CHECK (name <> '' AND name = btrim(name)),
    rating numeric(2,1) NOT NULL CHECK (rating BETWEEN 0 AND 5)
);

CREATE TABLE offers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products (id),
    seller_id bigint NOT NULL REFERENCES sellers (id),
    price_cents integer NOT NULL CHECK (price_cents > 0),
    original_price_cents integer CHECK (original_price_cents > price_cents),
    UNIQUE (product_id, seller_id)
);

CREATE INDEX offers_product_price_idx ON offers (product_id, price_cents, id);
CREATE INDEX offers_seller_idx ON offers (seller_id);

CREATE TABLE digital_keys (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    offer_id bigint NOT NULL REFERENCES offers (id),
    code text NOT NULL UNIQUE CHECK (code <> '' AND code = btrim(code)),
    allocated_at timestamptz
);

CREATE INDEX digital_keys_offer_idx ON digital_keys (offer_id);
CREATE INDEX digital_keys_unallocated_offer_idx ON digital_keys (offer_id)
    WHERE allocated_at IS NULL;

CREATE TABLE banners (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    title text NOT NULL CHECK (title <> '' AND title = btrim(title)),
    subtitle text,
    image_url text NOT NULL,
    target_product_id bigint NOT NULL REFERENCES products (id),
    position integer NOT NULL UNIQUE CHECK (position > 0),
    starts_at timestamptz,
    ends_at timestamptz,
    CHECK (ends_at > starts_at)
);

CREATE INDEX banners_target_product_idx ON banners (target_product_id);

COMMIT;

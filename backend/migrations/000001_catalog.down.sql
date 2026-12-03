BEGIN;

DROP TABLE banners;
DROP TABLE digital_keys;
DROP TABLE offers;
DROP TABLE sellers;
DROP TABLE products;

-- Keep pg_trgm installed because other database objects may share it.

COMMIT;

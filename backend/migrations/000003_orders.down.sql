BEGIN;

DROP INDEX digital_keys_order_item_idx;
ALTER TABLE digital_keys
    DROP CONSTRAINT digital_keys_order_item_allocated_check,
    DROP CONSTRAINT digital_keys_order_item_offer_fk,
    DROP COLUMN order_item_id;
DROP TABLE order_items;
DROP TABLE orders;

COMMIT;

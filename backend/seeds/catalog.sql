-- Development fixtures only. Apply after migrating the catalog.
BEGIN;

CREATE TEMP TABLE seed_catalog_products ON COMMIT DROP AS
SELECT *
FROM (VALUES
    ('astral-cartographers-steam-global', 'Astral Cartographers', 'steam', 'GLOBAL', 2499, 1, false),
    ('astral-cartographers-steam-eu', 'Astral Cartographers', 'steam', 'EU', 2199, 2, false),
    ('astral-cartographers-xbox-na', 'Astral Cartographers', 'xbox', 'NA', 3299, 3, false),
    ('neon-harbor-steam-global', 'Neon Harbor', 'steam', 'GLOBAL', 1899, 4, false),
    ('neon-harbor-playstation-eu', 'Neon Harbor', 'playstation', 'EU', 3499, 5, false),
    ('neon-harbor-playstation-uk', 'Neon Harbor', 'playstation', 'UK', 3399, 6, false),
    ('mosslight-valley-switch-global', 'Mosslight Valley', 'nintendo-switch', 'GLOBAL', 1599, 7, false),
    ('mosslight-valley-switch-na', 'Mosslight Valley', 'nintendo-switch', 'NA', 1699, 8, true),
    ('mosslight-valley-gog-global', 'Mosslight Valley', 'gog', 'GLOBAL', 1299, 9, false),
    ('iron-meridian-steam-global', 'Iron Meridian', 'steam', 'GLOBAL', 4499, 10, false),
    ('iron-meridian-xbox-eu', 'Iron Meridian', 'xbox', 'EU', 3999, 11, false),
    ('iron-meridian-xbox-latam', 'Iron Meridian', 'xbox', 'LATAM', 2899, 12, false),
    ('clockwork-orchard-steam-global', 'Clockwork Orchard', 'steam', 'GLOBAL', 799, 13, false),
    ('clockwork-orchard-gog-eu', 'Clockwork Orchard', 'gog', 'EU', 699, 14, false),
    ('clockwork-orchard-switch-eu', 'Clockwork Orchard', 'nintendo-switch', 'EU', 1099, 15, false),
    ('cloudline-express-epic-global', 'Cloudline Express', 'epic-games', 'GLOBAL', 2099, 16, false),
    ('cloudline-express-steam-na', 'Cloudline Express', 'steam', 'NA', 2299, 17, false),
    ('cloudline-express-xbox-uk', 'Cloudline Express', 'xbox', 'UK', 2699, 18, true),
    ('tidal-archive-gog-global', 'Tidal Archive', 'gog', 'GLOBAL', 599, 19, false),
    ('tidal-archive-steam-eu', 'Tidal Archive', 'steam', 'EU', 549, 20, false),
    ('paper-comets-switch-eu', 'Paper Comets', 'nintendo-switch', 'EU', 899, 21, false),
    ('paper-comets-steam-latam', 'Paper Comets', 'steam', 'LATAM', 399, NULL, false),
    ('obsidian-relay-playstation-global', 'Obsidian Relay', 'playstation', 'GLOBAL', 6499, NULL, false),
    ('obsidian-relay-xbox-na', 'Obsidian Relay', 'xbox', 'NA', 5999, NULL, false),
    ('obsidian-relay-epic-eu', 'Obsidian Relay', 'epic-games', 'EU', 4999, NULL, true),
    ('lantern-syndicate-steam-global', 'Lantern Syndicate', 'steam', 'GLOBAL', 2799, NULL, false),
    ('lantern-syndicate-gog-uk', 'Lantern Syndicate', 'gog', 'UK', 2599, NULL, false),
    ('lantern-syndicate-playstation-eu', 'Lantern Syndicate', 'playstation', 'EU', 3199, NULL, false),
    ('saltwind-drift-steam-na', 'Saltwind Drift', 'steam', 'NA', 1399, NULL, false),
    ('saltwind-drift-xbox-latam', 'Saltwind Drift', 'xbox', 'LATAM', 1199, NULL, false),
    ('quiet-frequency-gog-global', 'Quiet Frequency', 'gog', 'GLOBAL', 299, NULL, false),
    ('quiet-frequency-switch-uk', 'Quiet Frequency', 'nintendo-switch', 'UK', 649, NULL, false),
    ('quiet-frequency-steam-global', 'Quiet Frequency', 'steam', 'GLOBAL', 449, NULL, false),
    ('amethyst-horizon-playstation-na', 'Amethyst Horizon', 'playstation', 'NA', 5499, NULL, false),
    ('amethyst-horizon-epic-global', 'Amethyst Horizon', 'epic-games', 'GLOBAL', 4599, NULL, false),
    ('amethyst-horizon-steam-eu', 'Amethyst Horizon', 'steam', 'EU', 4799, NULL, false),
    ('saffron-moon-switch-global', 'Saffron Moon', 'nintendo-switch', 'GLOBAL', 1899, NULL, false),
    ('saffron-moon-gog-eu', 'Saffron Moon', 'gog', 'EU', 1499, NULL, true),
    ('winter-signal-steam-global', 'Winter Signal', 'steam', 'GLOBAL', 999, NULL, false),
    ('winter-signal-epic-uk', 'Winter Signal', 'epic-games', 'UK', 1099, NULL, false)
) AS fixture (slug, name, platform, region, base_price_cents, popularity_rank, sold_out);

CREATE TEMP TABLE seed_catalog_sellers ON COMMIT DROP AS
SELECT *
FROM (VALUES
    (0, 'blue-orbit-keys', 'Blue Orbit Keys', 4.9),
    (1, 'copper-kite-games', 'Copper Kite Games', 4.5),
    (2, 'ember-arcade', 'Ember Arcade', 3.8),
    (3, 'northstar-vault', 'Northstar Vault', 5.0),
    (4, 'pixel-ferry', 'Pixel Ferry', 4.2),
    (5, 'velvet-joystick', 'Velvet Joystick', 3.5)
) AS fixture (slot, slug, name, rating);

WITH games (name, cover_slug, description) AS (VALUES
    ('Astral Cartographers', 'astral-cartographers', 'Chart unmarked systems, scan collapsed stars, and sell your survey routes to fund a longer expedition.'),
    ('Neon Harbor', 'neon-harbor', 'Smuggle cargo through a rain-soaked port, duck patrols in flooded alleys, and decide which dockside crews to trust.'),
    ('Mosslight Valley', 'mosslight-valley', 'Restore a woodland village by growing luminous plants, repairing old footbridges, and trading with its nocturnal neighbors.'),
    ('Iron Meridian', 'iron-meridian', 'Command a railborne armored crew through mountain passes where every supply stop changes the next tactical encounter.'),
    ('Clockwork Orchard', 'clockwork-orchard', 'Build small machines that pollinate, prune, and harvest an overgrown orchard in a series of compact engineering puzzles.'),
    ('Cloudline Express', 'cloudline-express', 'Pilot a mail airship between sky islands, balancing cargo weight and fuel as storms reshape your routes.'),
    ('Tidal Archive', 'tidal-archive', 'Dive through a drowned library at low tide and piece together the history of the city from records you bring to the surface.'),
    ('Paper Comets', 'paper-comets', 'Fold paper spacecraft with different flight traits and race them through bright obstacle courses in a tabletop solar system.'),
    ('Obsidian Relay', 'obsidian-relay', 'Carry an emergency signal across a volcanic colony, linking damaged repeaters while the terrain cools and cracks around you.'),
    ('Lantern Syndicate', 'lantern-syndicate', 'Plan heists by candlelight and direct a crew through shifting guard patrols in a city that locks its gates at dusk.'),
    ('Saltwind Drift', 'saltwind-drift', 'Race sail-powered rovers across salt flats, using crosswinds and drifting shortcuts to beat rival drivers.'),
    ('Quiet Frequency', 'quiet-frequency', 'Tune a shortwave radio to distant stations and follow their overlapping broadcasts to solve an isolated town mystery.'),
    ('Amethyst Horizon', 'amethyst-horizon', 'Lead an expedition along a crystalline frontier, where mapping caves and negotiating safe passage matter as much as combat.'),
    ('Saffron Moon', 'saffron-moon', 'Cook dishes from seasonal ingredients for travelers visiting a lunar market, then use their stories to unlock new recipes.'),
    ('Winter Signal', 'winter-signal', 'Repair relay towers during a long polar night and use weather reports to plan each trip from your research cabin.')
)
INSERT INTO products (slug, name, platform, region, popularity_rank, description, cover_url)
SELECT
    variant.slug, variant.name, variant.platform, variant.region, variant.popularity_rank,
    game.description, '/images/catalog/covers/' || game.cover_slug || '.webp'
FROM seed_catalog_products AS variant
JOIN games AS game ON game.name = variant.name
ON CONFLICT (slug) DO NOTHING;

-- Fill the new fixture rank on databases seeded before Paper Comets was ranked.
UPDATE products AS product
SET popularity_rank = fixture.popularity_rank
FROM seed_catalog_products AS fixture
WHERE fixture.slug = 'paper-comets-switch-eu'
  AND product.slug = fixture.slug
  AND product.popularity_rank IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM products AS ranked WHERE ranked.popularity_rank = fixture.popularity_rank
  );

INSERT INTO sellers (slug, name, rating)
SELECT slug, name, rating
FROM seed_catalog_sellers
ON CONFLICT (slug) DO NOTHING;

CREATE TEMP TABLE seed_catalog_offers ON COMMIT DROP AS
WITH numbered_products AS (
    SELECT *, (row_number() OVER (ORDER BY slug))::integer AS seed_order
    FROM seed_catalog_products
)
SELECT
    product.id AS product_id,
    seller.id AS seller_id,
    fixture.slug AS product_slug,
    seller.slug AS seller_slug,
    fixture.base_price_cents + offer.slot * (125 + fixture.seed_order % 5 * 40) AS price_cents,
    CASE WHEN (fixture.seed_order + offer.slot) % 3 = 0 THEN 500 END AS discount_cents,
    CASE
        WHEN fixture.sold_out OR (fixture.seed_order % 4 = 0 AND offer.slot = 0) THEN 0
        ELSE 1 + (fixture.seed_order + offer.slot) % 4
    END AS available_keys,
    CASE WHEN fixture.seed_order % 8 = 0 AND offer.slot = 0 THEN 0 ELSE 1 END AS allocated_keys
FROM numbered_products AS fixture
CROSS JOIN generate_series(0, 2) AS offer(slot)
JOIN seed_catalog_sellers AS seller_fixture ON seller_fixture.slot = (fixture.seed_order - 1 + offer.slot) % 6
JOIN products AS product ON product.slug = fixture.slug
JOIN sellers AS seller ON seller.slug = seller_fixture.slug;

INSERT INTO offers (product_id, seller_id, price_cents, original_price_cents)
SELECT product_id, seller_id, price_cents, price_cents + discount_cents
FROM seed_catalog_offers
ON CONFLICT (product_id, seller_id) DO NOTHING;

-- DEV-FAKE codes are intentionally incompatible with real redemption keys.
INSERT INTO digital_keys (offer_id, code, allocated_at)
SELECT
    offer.id,
    concat('DEV-FAKE-', fixture.product_slug, '-', fixture.seller_slug, '-', item.ordinal),
    CASE WHEN item.ordinal <= fixture.allocated_keys THEN TIMESTAMPTZ '2026-01-01 00:00:00+00' END
FROM seed_catalog_offers AS fixture
JOIN offers AS offer USING (product_id, seller_id)
CROSS JOIN LATERAL generate_series(1, fixture.allocated_keys + fixture.available_keys) AS item(ordinal)
ON CONFLICT (code) DO NOTHING;

INSERT INTO banners (slug, title, subtitle, image_url, target_product_id, position)
SELECT
    fixture.slug, fixture.title, fixture.subtitle,
    '/images/catalog/banners/' || fixture.slug || '.webp', product.id, fixture.position
FROM (VALUES
    ('chart-the-stars', 'Chart the stars', 'Explore uncharted systems in Astral Cartographers.', 'astral-cartographers-steam-global', 1),
    ('neon-nights', 'Neon nights', 'Find your way through the after-hours streets of Neon Harbor.', 'neon-harbor-playstation-eu', 2),
    ('find-your-quiet', 'Find your quiet', 'Tune into the mysteries of Quiet Frequency.', 'quiet-frequency-gog-global', 3)
) AS fixture (slug, title, subtitle, product_slug, position)
JOIN products AS product ON product.slug = fixture.product_slug
ON CONFLICT (slug) DO NOTHING;

COMMIT;

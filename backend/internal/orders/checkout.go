package orders

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/cart"
	"github.com/jackc/pgx/v5"
)

var (
	errKeyReused  = errors.New("idempotency key reused")
	errAllocation = errors.New("key allocation count did not match purchase")
)

type itemConflict struct {
	OfferID            int64  `json:"offerId"`
	Code               string `json:"code"`
	AcceptedPriceCents int32  `json:"acceptedPriceCents"`
	CurrentPriceCents  *int32 `json:"currentPriceCents"`
	AvailableQuantity  int64  `json:"availableQuantity"`
}

type checkoutConflict struct {
	Message   string         `json:"error"`
	Conflicts []itemConflict `json:"conflicts"`
	Quote     cart.Quote     `json:"quote"`
}

func (*checkoutConflict) Error() string { return "checkout conflict" }

func (s store) purchase(ctx context.Context, userID int64, key string, items []purchaseItem) (id int64, replay bool, err error) {
	// The handler normalizes these integer-only items by offer ID before hashing.
	encoded, err := json.Marshal(items)
	if err != nil {
		return 0, false, err
	}
	hash := sha256.Sum256(encoded)
	selections := make([]cart.Selection, 0, len(items))
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		selections = append(selections, cart.Selection{OfferID: item.OfferID, Quantity: item.Quantity})
		ids = append(ids, item.OfferID)
	}

	// Each statement sees newly committed stock after a wait for another checkout.
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Serialize one user's idempotency key before touching any offers. Hash collisions
		// only serialize unrelated requests. The unique constraint still enforces identity.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1::bigint::text || ':' || $2::text, 0))", userID, key); err != nil {
			return err
		}
		var previous []byte
		err := tx.QueryRow(ctx, "SELECT id, request_hash FROM orders WHERE user_id = $1 AND idempotency_key = $2", userID, key).Scan(&id, &previous)
		switch {
		case err == nil:
			if !bytes.Equal(previous, hash[:]) {
				return errKeyReused
			}
			replay = true
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}

		lockedOffers, err := idRows(ctx, tx, `
SELECT id FROM offers WHERE id = ANY($1::bigint[]) ORDER BY id FOR NO KEY UPDATE
`, ids)
		if err != nil {
			return err
		}
		live, err := cart.LookupOffers(ctx, tx, lockedOffers)
		if err != nil {
			return err
		}
		quoted := cart.MakeQuote(selections, live)
		if conflict := checkCart(items, quoted); conflict != nil {
			return conflict
		}

		// This also waits for inventory writers outside checkout, such as a seed update.
		// Never skip locked keys, since a writer might roll back and leave them available.
		keysByOffer := make(map[int64][]int64, len(items))
		stockChanged := false
		for _, item := range items {
			keys, err := idRows(ctx, tx, `
SELECT id FROM digital_keys
WHERE offer_id = $1 AND allocated_at IS NULL
ORDER BY id LIMIT $2 FOR UPDATE
`, item.OfferID, item.Quantity)
			if err != nil {
				return err
			}
			keysByOffer[item.OfferID] = keys
			if len(keys) < item.Quantity {
				current := live[item.OfferID]
				current.AvailableQuantity = int64(len(keys))
				live[item.OfferID] = current
				stockChanged = true
			}
		}
		if stockChanged {
			return checkCart(items, cart.MakeQuote(selections, live))
		}

		if err := tx.QueryRow(ctx, `
INSERT INTO orders (user_id, idempotency_key, request_hash, total_cents)
VALUES ($1, $2, $3, $4) RETURNING id
`, userID, key, hash[:], quoted.TotalCents).Scan(&id); err != nil {
			return err
		}
		for _, item := range items {
			current := live[item.OfferID]
			var itemID int64
			if err := tx.QueryRow(ctx, `
INSERT INTO order_items (order_id, offer_id, quantity, price_cents, product_snapshot, seller_snapshot)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id
`, id, item.OfferID, item.Quantity, current.PriceCents, current.Product, current.Seller).Scan(&itemID); err != nil {
				return err
			}
			updated, err := tx.Exec(ctx, `
UPDATE digital_keys SET order_item_id = $1, allocated_at = now()
WHERE offer_id = $2 AND id = ANY($3::bigint[]) AND allocated_at IS NULL AND order_item_id IS NULL
`, itemID, item.OfferID, keysByOffer[item.OfferID])
			if err != nil {
				return err
			}
			if updated.RowsAffected() != int64(item.Quantity) {
				return errAllocation
			}
		}
		return nil
	})
	return id, replay, err
}

func idRows(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]int64, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func checkCart(items []purchaseItem, quote cart.Quote) *checkoutConflict {
	var conflicts []itemConflict
	for i, line := range quote.Items {
		entry := itemConflict{OfferID: line.OfferID, Code: line.Issue, AcceptedPriceCents: items[i].AcceptedPriceCents}
		if line.Offer != nil {
			entry.CurrentPriceCents = &line.Offer.PriceCents
			entry.AvailableQuantity = line.Offer.AvailableQuantity
			if line.Offer.PriceCents != entry.AcceptedPriceCents {
				priceChange := entry
				priceChange.Code = "price_changed"
				conflicts = append(conflicts, priceChange)
			}
		}
		if entry.Code != "" {
			conflicts = append(conflicts, entry)
		}
	}
	if len(conflicts) == 0 {
		return nil
	}
	return &checkoutConflict{Message: "cart price or availability changed", Conflicts: conflicts, Quote: quote}
}

package orders

import (
	"context"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/cart"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type store struct{ pool *pgxpool.Pool }

type orderSummary struct {
	ID            int64     `json:"id"`
	CreatedAt     time.Time `json:"createdAt"`
	Currency      string    `json:"currency"`
	TotalCents    int64     `json:"totalCents"`
	PaymentStatus string    `json:"paymentStatus"`
}

type orderItem struct {
	ID             int64        `json:"id"`
	OfferID        int64        `json:"offerId"`
	Quantity       int          `json:"quantity"`
	PriceCents     int32        `json:"priceCents"`
	LineTotalCents int64        `json:"lineTotalCents"`
	Product        cart.Product `json:"product"`
	Seller         cart.Seller  `json:"seller"`
	Keys           []string     `json:"keys"`
}

type orderDetail struct {
	orderSummary
	Items []orderItem `json:"items"`
}

type orderPage struct {
	Orders  []orderSummary `json:"orders"`
	Page    int            `json:"page"`
	Limit   int            `json:"limit"`
	HasMore bool           `json:"hasMore"`
}

func (s store) list(ctx context.Context, userID int64, page, limit int) (orderPage, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, created_at, currency, total_cents, payment_status
FROM orders WHERE user_id = $1 ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3
`, userID, limit+1, (page-1)*limit)
	if err != nil {
		return orderPage{}, err
	}
	orders, err := pgx.AppendRows([]orderSummary{}, rows, func(row pgx.CollectableRow) (orderSummary, error) {
		var item orderSummary
		err := row.Scan(&item.ID, &item.CreatedAt, &item.Currency, &item.TotalCents, &item.PaymentStatus)
		return item, err
	})
	if err != nil {
		return orderPage{}, err
	}
	result := orderPage{Orders: orders, Page: page, Limit: limit, HasMore: len(orders) > limit}
	if result.HasMore {
		result.Orders = result.Orders[:limit]
	}
	return result, nil
}

func (s store) detail(ctx context.Context, userID, orderID int64) (orderDetail, error) {
	var result orderDetail
	// Verify ownership before querying any keys. The item query also scopes to the owner.
	if err := s.pool.QueryRow(ctx, `
SELECT id, created_at, currency, total_cents, payment_status FROM orders WHERE user_id = $1 AND id = $2
`, userID, orderID).Scan(&result.ID, &result.CreatedAt, &result.Currency, &result.TotalCents, &result.PaymentStatus); err != nil {
		return orderDetail{}, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT i.id, i.offer_id, i.quantity, i.price_cents, i.product_snapshot, i.seller_snapshot,
       ARRAY(SELECT k.code FROM digital_keys AS k WHERE k.order_item_id = i.id ORDER BY k.id)
FROM order_items AS i JOIN orders AS o ON o.id = i.order_id
WHERE o.user_id = $1 AND o.id = $2 ORDER BY i.id
`, userID, orderID)
	if err != nil {
		return orderDetail{}, err
	}
	result.Items, err = pgx.AppendRows([]orderItem{}, rows, func(row pgx.CollectableRow) (orderItem, error) {
		var item orderItem
		err := row.Scan(&item.ID, &item.OfferID, &item.Quantity, &item.PriceCents, &item.Product, &item.Seller, &item.Keys)
		item.LineTotalCents = int64(item.Quantity) * int64(item.PriceCents)
		return item, err
	})
	return result, err
}

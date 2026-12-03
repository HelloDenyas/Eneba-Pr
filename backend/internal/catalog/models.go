package catalog

type offerPrice struct {
	ID                 int64  `json:"id"`
	PriceCents         int32  `json:"priceCents"`
	OriginalPriceCents *int32 `json:"originalPriceCents"`
}

// ProductSummary is the shared catalog representation for product collections.
type ProductSummary struct {
	ID             int64       `json:"id"`
	Slug           string      `json:"slug"`
	Name           string      `json:"name"`
	Platform       string      `json:"platform"`
	Region         string      `json:"region"`
	CoverURL       string      `json:"coverUrl"`
	PopularityRank *int32      `json:"popularityRank"`
	CheapestOffer  *offerPrice `json:"cheapestOffer"`
	InStock        bool        `json:"inStock"`
}

type productPage struct {
	Products []ProductSummary `json:"products"`
	Page     int32            `json:"page"`
	Limit    int32            `json:"limit"`
	Total    int64            `json:"total"`
}

type seller struct {
	ID     int64   `json:"id"`
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
}

type sellerOffer struct {
	offerPrice
	Seller            seller `json:"seller"`
	AvailableQuantity int64  `json:"availableQuantity"`
}

type productDetail struct {
	ProductSummary
	Description string        `json:"description"`
	Offers      []sellerOffer `json:"offers"`
}

type productFilters struct {
	Platforms []string `json:"platforms"`
	Regions   []string `json:"regions"`
}

func (p *ProductSummary) setCheapestOffer(id *int64, price, originalPrice *int32) {
	if id != nil {
		p.InStock = true
		p.CheapestOffer = &offerPrice{ID: *id, PriceCents: *price, OriginalPriceCents: originalPrice}
	}
}

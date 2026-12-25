package models

// Product is an observation of one colour-specific article.
type Product struct {
	Listing     string    `json:"listing_url,omitempty"`
	Supplement  string    `json:"supplement_url,omitempty"`
	ID          string    `json:"product_id"`
	URL         string    `json:"url"`
	Name        string    `json:"product_name"`
	Category    string    `json:"category"`
	Breadcrumb  []string  `json:"breadcrumb"`
	Price       int       `json:"price_jpy,omitempty"`
	ListPrice   int       `json:"list_price_jpy,omitempty"`
	Color       string    `json:"color,omitempty"`
	Images      []string  `json:"images"`
	Fit         string    `json:"sense_of_size,omitempty"`
	Title       string    `json:"description_title,omitempty"`
	Description string    `json:"description,omitempty"`
	Bullets     []string  `json:"details,omitempty"`
	Features    []Feature `json:"features,omitempty"`
	Keywords    []string  `json:"keywords,omitempty"`
	Sizes       []Size    `json:"sizes,omitempty"`
	Reviews     []Review  `json:"reviews,omitempty"`
	Ratings     Ratings   `json:"ratings"`
	Coordinated []Related `json:"coordinated,omitempty"`
	Source      string    `json:"source"`
	Observed    string    `json:"observed_at,omitempty"`
	Notes       []string  `json:"notes,omitempty"`
}
type Size struct {
	StockSource  string            `json:"stock_source,omitempty"`
	Source       string            `json:"source,omitempty"`
	Label        string            `json:"size"`
	Available    *bool             `json:"available,omitempty"`
	Measurements map[string]string `json:"measurements,omitempty"`
}
type Feature struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type Review struct {
	Truncated bool    `json:"truncated,omitempty"`
	Source    string  `json:"source,omitempty"`
	ID        string  `json:"review_id,omitempty"`
	Author    string  `json:"reviewer_id"`
	Date      string  `json:"date"`
	Rating    float64 `json:"rating"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
}
type Ratings struct {
	Overall     float64            `json:"overall,omitempty"`
	Count       *int               `json:"count,omitempty"`
	Recommended *float64           `json:"recommended_percent,omitempty"`
	Criteria    map[string]float64 `json:"criteria,omitempty"`
}
type Related struct {
	ID    string `json:"product_id"`
	Name  string `json:"product_name"`
	Price int    `json:"price_jpy,omitempty"`
	Image string `json:"image_url,omitempty"`
	URL   string `json:"url"`
}

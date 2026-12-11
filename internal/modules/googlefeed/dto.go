package googlefeed

import "encoding/xml"

// ProductRecord represents catalogue data fetched from PostgreSQL.
type ProductRecord struct {
	ID           string `db:"id"`
	Name         string `db:"name"`
	Slug         string `db:"slug"`
	Description  string `db:"description"`
	BrandName    string `db:"brand_name"`
	CategoryName string `db:"category_name"`
	ImageURL     string `db:"image_url"`
}

// RSS represents the root XML element.
type RSS struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	XmlnsG  string   `xml:"xmlns:g,attr"`
	Channel Channel  `xml:"channel"`
}

// Channel contains website information and catalogue products.
type Channel struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	Items       []Item `xml:"item"`
}

// Item represents an individual product in the XML catalogue.
type Item struct {
	ID                   string   `xml:"g:id"`
	Title                string   `xml:"g:title"`
	Description          string   `xml:"g:description"`
	Link                 string   `xml:"g:link"`
	ImageLink            string   `xml:"g:image_link"`
	AdditionalImageLinks []string `xml:"g:additional_image_link,omitempty"`
	Brand                string   `xml:"g:brand,omitempty"`
	ProductType          string   `xml:"g:product_type,omitempty"`
	Condition            string   `xml:"g:condition,omitempty"`
	MPN                  string   `xml:"g:mpn,omitempty"`
	GTIN                 string   `xml:"g:gtin,omitempty"`
	Availability         string   `xml:"g:availability,omitempty"`
	Price                string   `xml:"g:price,omitempty"`
}

type ProductIssue struct {
	ProductID   string   `json:"product_id"`
	ProductName string   `json:"product_name"`
	Reasons     []string `json:"reasons"`
}

type PreviewResponse struct {
	TotalProducts    int            `json:"total_products"`
	ExportedProducts int            `json:"exported_products"`
	SkippedProducts  int            `json:"skipped_products"`
	MerchantEligible int            `json:"merchant_eligible"`
	BusinessModel    string         `json:"business_model"`
	MerchantReady    bool           `json:"merchant_ready"`
	MerchantBlockers []string       `json:"merchant_blockers"`
	Issues           []ProductIssue `json:"issues"`
}

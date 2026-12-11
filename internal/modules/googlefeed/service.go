package googlefeed

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const googleNamespace = "http://base.google.com/ns/1.0"

var (
	htmlTagPattern    = regexp.MustCompile(`<[^>]*>`)
	htmlBlockPattern  = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)\s*>`)
	whitespacePattern = regexp.MustCompile(`\s+`)
)

type Service struct {
	repository *Repository
	websiteURL string
}

func NewService(repository *Repository, websiteURL string) *Service {
	return &Service{
		repository: repository,
		websiteURL: strings.TrimRight(websiteURL, "/"),
	}
}

func (s *Service) Preview(ctx context.Context) (*PreviewResponse, error) {
	_, preview, err := s.buildCatalogue(ctx)
	if err != nil {
		return nil, err
	}

	return preview, nil
}

func (s *Service) GenerateXML(ctx context.Context) ([]byte, error) {
	items, _, err := s.buildCatalogue(ctx)
	if err != nil {
		return nil, err
	}

	feed := RSS{
		Version: "2.0",
		XmlnsG:  googleNamespace,
		Channel: Channel{
			Title:       "Smart Safety Hub",
			Link:        s.websiteURL,
			Description: "Industrial Safety Equipment and PPE Supplier in UAE",
			Items:       items,
		},
	}

	content, err := xml.MarshalIndent(feed, "", "    ")

	if err != nil {
		return nil, fmt.Errorf("failed to generate catalogue XML: %w", err)
	}

	result := append([]byte(xml.Header), content...)
	return result, nil
}

func (s *Service) buildCatalogue(ctx context.Context) ([]Item, *PreviewResponse, error) {
	if !isValidHTTPSURL(s.websiteURL) {
		return nil, nil, fmt.Errorf("invalid catalogue website URL")
	}

	products, err := s.repository.GetActiveProducts(ctx)
	if err != nil {
		return nil, nil, err
	}

	items := make([]Item, 0, len(products))

	preview := &PreviewResponse{
		TotalProducts:    len(products),
		MerchantEligible: 0,
		BusinessModel:    "RFQ_ONLY",
		MerchantReady:    false,
		MerchantBlockers: []string{"Public selling prices are not available Verified stock availability is not available Online checkout is not supported"},
		Issues:           make([]ProductIssue, 0),
	}

	for _, product := range products {
		item := s.mapProduct(product)
		reasons := validateProduct(item)

		if len(reasons) > 0 {
			preview.SkippedProducts++
			preview.Issues = append(
				preview.Issues,
				ProductIssue{
					ProductID:   product.ID,
					ProductName: product.Name,
					Reasons:     reasons,
				},
			)

			continue
		}

		items = append(items, item)
		preview.ExportedProducts++
	}
	return items, preview, nil
}

func (s *Service) mapProduct(product ProductRecord) Item {
	return Item{
		ID:          strings.TrimSpace(product.ID),
		Title:       truncateText(cleanDescription(product.Name), 150),
		Description: truncateText(cleanDescription(product.Description), 5000),
		Link:        s.buildProductURL(product.Slug),
		ImageLink:   strings.TrimSpace(product.ImageURL),
		Brand:       strings.TrimSpace(product.BrandName),
		ProductType: strings.TrimSpace(product.CategoryName),
		// Do not submit unverified product information.
		Condition:    "",
		Availability: "",
		Price:        "",
	}
}

func (s *Service) buildProductURL(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ""
	}

	return fmt.Sprintf("%s/products/%s", s.websiteURL, url.PathEscape(slug))
}

func validateProduct(item Item) []string {
	reasons := make([]string, 0)
	if item.ID == "" {
		reasons = append(reasons, "Missing product ID")
	}

	if item.Title == "" {
		reasons = append(reasons, "Missing product title")
	}

	if item.Description == "" {
		reasons = append(reasons, "Missing product description")
	}

	if !isValidHTTPSURL(item.Link) {
		reasons = append(reasons, "Missing or invalid product URL")
	}

	if !isValidHTTPSURL(item.ImageLink) {
		reasons = append(reasons, "Missing or invalid product image URL")
	}

	return reasons
}

func cleanDescription(value string) string {
	value = html.UnescapeString(value)
	value = htmlBlockPattern.ReplaceAllString(value, " ")
	value = htmlTagPattern.ReplaceAllString(value, " ")
	value = whitespacePattern.ReplaceAllString(value, " ")
	return strings.TrimSpace(value)
}

func truncateText(value string, maxLength int) string {
	if utf8.RuneCountInString(value) <= maxLength {
		return value
	}

	characters := []rune(value)
	return strings.TrimSpace(string(characters[:maxLength]))
}

func isValidHTTPSURL(value string) bool {
	parsedURL, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return false
	}
	return parsedURL.Scheme == "https" && parsedURL.Hostname() != "" && parsedURL.User == nil
}

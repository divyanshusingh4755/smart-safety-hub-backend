package googlefeed

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
)

type Repository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) GetActiveProducts(ctx context.Context) ([]ProductRecord, error) {
	query := `
		SELECT
			p.id::text AS id,
			p.name,
			p.slug,
			COALESCE(p.description, '') AS description,
			COALESCE(b.name, '') AS brand_name,
			COALESCE(c.name, '') AS category_name,
			COALESCE(media.url, '') AS image_url
		FROM products p

		LEFT JOIN brands b ON p.brand_id = b.id
		LEFT JOIN categories c ON p.category_id = c.id

		LEFT JOIN LATERAL (
			SELECT pm.url
			FROM product_media pm
			WHERE pm.product_id = p.id
				AND pm.type = 'image'
				AND TRIM(pm.url) <> ''
			ORDER BY
				pm.display_order ASC NULLS LAST,
				pm.id ASC
			LIMIT 1
		) media ON TRUE

		WHERE p.status = 'ACTIVE'

		ORDER BY p.id ASC
	`

	products := make([]ProductRecord, 0)

	if err := r.db.SelectContext(ctx, &products, query); err != nil {
		return nil, fmt.Errorf("failed to fetch catalogue products: %w", err)
	}

	return products, nil
}

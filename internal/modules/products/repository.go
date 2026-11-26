package products

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/smart-safety-hub/backend/shared"
)

type ProductRepo struct {
	db *sqlx.DB
}

func NewProductRepo(db *sqlx.DB) *ProductRepo {
	return &ProductRepo{
		db: db,
	}
}

func (r *ProductRepo) SaveProduct(ctx context.Context, request ProductRequestDTO) (*string, error) {
	query := "INSERT INTO products(name, slug, description, seller_id, brand_id, category_id, status) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id"
	var lastInsertId string
	if err := r.db.QueryRowContext(ctx, query, request.Name, request.Slug, request.Description, request.SellerID, request.BrandID, request.CategoryID, request.Status).Scan(&lastInsertId); err != nil {
		return nil, shared.PostgresError(err)
	}
	return &lastInsertId, nil
}

func (r *ProductRepo) UpdateProduct(ctx context.Context, productID string, request ProductRequestDTO) error {
	query := `
    UPDATE products
    SET
        name = COALESCE(NULLIF($1, ''), name),
        slug = COALESCE(NULLIF($2, ''), slug),
        description = COALESCE(NULLIF($3, ''), description),
        seller_id = COALESCE(NULLIF($4, '')::UUID, seller_id),
        brand_id = COALESCE(NULLIF($5, '')::UUID, brand_id),
        category_id = COALESCE(NULLIF($6, '')::UUID, category_id),
        status = COALESCE(NULLIF($7, '')::status_enum, status),
        updated_at = CURRENT_TIMESTAMP
    WHERE id = $8
`
	if _, err := r.db.ExecContext(ctx, query, request.Name, request.Slug, request.Description, request.SellerID, request.BrandID, request.CategoryID, request.Status, productID); err != nil {
		return shared.PostgresError(err)
	}

	return nil
}

func (r *ProductRepo) DeleteProduct(ctx context.Context, productID string, status string) error {
	query := "UPDATE products SET status=$1 WHERE id=$2"
	if _, err := r.db.ExecContext(ctx, query, status, productID); err != nil {
		return shared.PostgresError(err)
	}

	return nil
}

func (r *ProductRepo) GetProductByID(ctx context.Context, productID string) (*Product, error) {
	var product Product
	query := "SELECT * FROM products WHERE id=$1"
	if err := r.db.GetContext(ctx, &product, query, productID); err != nil {
		fmt.Println("err", err)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("product not found")
		}
		return nil, shared.PostgresError(err)
	}
	return &product, nil
}

func (r *ProductRepo) GetProductBySlug(ctx context.Context, slug string) (*ProductDetail, error) {
	var product ProductDetail
	query := `
		SELECT
		    p.id,
		    p.name,
		    p.slug,
		    p.description,
		    p.seller_id,
		    p.brand_id,
		    p.category_id,
		    p.status,
		    p.created_at,
		    p.updated_at,
		    b.name AS brand_name,
		    c.name AS category_name,
		    b.slug AS brand_slug,
		    c.slug AS category_slug
		FROM products p
		LEFT JOIN brands b ON p.brand_id = b.id
		LEFT JOIN categories c ON p.category_id = c.id
		WHERE p.slug = $1 AND p.status = 'ACTIVE'
		LIMIT 1
		`

	err := r.db.GetContext(ctx, &product, query, slug)
	if err != nil {
		return nil, err
	}
	return &product, nil
}

func (r *ProductRepo) GetAllProducts(ctx context.Context, request ProductFilters) ([]GetProducts, int, error) {
	baseQuery := ` FROM products p
        LEFT JOIN brands b ON p.brand_id = b.id
        LEFT JOIN categories c ON p.category_id = c.id
        LEFT JOIN LATERAL (
            SELECT url
            FROM product_media pm
            WHERE pm.product_id = p.id AND type = 'image'
            ORDER BY display_order ASC
            LIMIT 1
        ) media ON true
        WHERE 1=1`

	var args []interface{}
	var whereClauses string

	if request.Status != "" {
		whereClauses += " AND p.status = ?"
		args = append(args, request.Status)
	}

	if len(request.Category) > 0 {
		q, inArgs, err := sqlx.In(" AND c.slug IN (?)", request.Category)
		if err != nil {
			return nil, 0, err
		}
		whereClauses += q
		args = append(args, inArgs...)
	}

	if len(request.Brand) > 0 {
		q, inArgs, err := sqlx.In(" AND b.slug IN (?)", request.Brand)
		if err != nil {
			return nil, 0, err
		}
		whereClauses += q
		args = append(args, inArgs...)
	}

	if search := strings.TrimSpace(request.Search); search != "" {
		whereClauses += `
        AND (p.name ILIKE ? OR p.slug ILIKE ? OR p.description ILIKE ?)
    `
		searchTerm := "%" + search + "%"
		args = append(args, searchTerm, searchTerm, searchTerm)
	}

	// 1. GET TOTAL COUNT FIRST (Arguments map completely correctly here)
	countQuery := r.db.Rebind("SELECT COUNT(p.id)" + baseQuery + whereClauses)
	var totalCount int
	if err := r.db.GetContext(ctx, &totalCount, countQuery, args...); err != nil {
		return nil, 0, shared.PostgresError(err)
	}

	if totalCount == 0 {
		return []GetProducts{}, 0, nil
	}

	// Default pagination settings

	if request.Page <= 0 {
		request.Page = 1
	}

	if request.Limit <= 0 {
		request.Limit = 50
	}
	offset := (request.Page - 1) * request.Limit

	// 2. GET THE ACTUAL PRODUCTS FOR THIS PAGE
	selectFields := `SELECT
        p.id,
        p.name,
        p.slug,
        p.description,
        p.status,
        p.created_at,
        p.updated_at,
        COALESCE(b.name, '') AS brand_name,
        COALESCE(c.name, '') AS category_name,
        COALESCE(media.url, '') AS image_url`

	orderBy := `
            CASE c.slug
                WHEN 'head-protection' THEN 1
                WHEN 'eye-protection' THEN 2
                WHEN 'hearing-protection' THEN 3
                WHEN 'respiratory-protection' THEN 4
                WHEN 'welding-ppe' THEN 5
                WHEN 'high-visibility-safety-wear' THEN 6
                WHEN 'body-protection' THEN 7
                WHEN 'fire-resistant-clothing' THEN 8
                WHEN 'chemical-protective-clothing' THEN 9
                WHEN 'hand-protection' THEN 10
                WHEN 'cut-resistant-protection' THEN 11
                WHEN 'fall-protection' THEN 12
                WHEN 'foot-protection' THEN 13
                WHEN 'electrical-safety-ppe' THEN 14
                WHEN 'first-aid-emergency' THEN 15
                ELSE 999 
            END ASC, 
            p.created_at DESC 
	`
	switch strings.ToLower(request.SortBy) {
	case "brand":
		orderBy = `
			CASE b.slug
				WHEN '3m' THEN 1
				WHEN 'honeywell' THEN 2
				WHEN 'ansell' THEN 3
				WHEN 'delta-plus' THEN 4
				WHEN 'portwest' THEN 5
				WHEN 'dpl' THEN 6
				WHEN 'atg-golves-solutions' THEN 7
				WHEN 'bullard' THEN 8
				WHEN 'draeger' THEN 9
				WHEN 'msa-safety' THEN 10
				WHEN 'tyvek' THEN 11
				WHEN 'uvex' THEN 12
				WHEN 'pelican' THEN 13
				ELSE 999
			END ASC,
			p.created_at DESC`

	case "name":
		if strings.EqualFold(request.SortDir, "desc") {
			orderBy = "p.name DESC"
		} else {
			orderBy = "p.name ASC"
		}

	case "created_at":
		if strings.EqualFold(request.SortDir, "asc") {
			orderBy = "p.created_at ASC"
		} else {
			orderBy = "p.created_at DESC"
		}
	}

	productQuery := selectFields + baseQuery + whereClauses +
		" ORDER BY " + orderBy + ", p.id ASC" +
		" LIMIT ? OFFSET ?"

	productArgs := append(args, request.Limit, offset)
	productQuery = r.db.Rebind(productQuery)

	var products []GetProducts
	if err := r.db.SelectContext(ctx, &products, productQuery, productArgs...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return []GetProducts{}, 0, nil
		}
		return nil, 0, shared.PostgresError(err)
	}

	return products, totalCount, nil
}

func (r *ProductRepo) GetProductMediaForListing(ctx context.Context, productIDs []string) (map[string][]ProductMediaDTO, error) {
	result := make(map[string][]ProductMediaDTO)
	if len(productIDs) == 0 {
		return result, nil
	}

	query, args, err := sqlx.In(`
		SELECT id, product_id, variant_id, url, type, COALESCE(display_order, 0) AS display_order FROM product_media
		WHERE product_id IN (?) AND type = 'image' ORDER BY product_id, display_order ASC
	`, productIDs)

	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	type mediaRow struct {
		ID           *string     `db:"id"`
		ProductID    string      `db:"product_id"`
		VariantID    *string     `db:"variant_id"`
		URL          string      `db:"url"`
		MediaType    ProductType `db:"type"`
		DisplayOrder int         `db:"display_order"`
	}

	var rows []mediaRow

	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	for _, row := range rows {
		result[row.ProductID] = append(result[row.ProductID], ProductMediaDTO{
			ID:           row.ID,
			ProductID:    row.ProductID,
			VariantID:    row.VariantID,
			Url:          row.URL,
			MediaType:    row.MediaType,
			DisplayOrder: row.DisplayOrder,
		})
	}

	return result, nil
}

func (r *ProductRepo) AddProductAttribute(ctx context.Context, productID string, request []ProductAttributeArrayDTO) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return shared.PostgresError((err))
	}

	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, "DELETE FROM products_attributes WHERE product_id=$1", productID)
	if err != nil {
		return shared.PostgresError(err)
	}

	if len(request) > 0 {
		numFields := 3
		placeholders := make([]string, len(request))
		values := make([]interface{}, 0, len(request)*numFields)

		for i, attr := range request {
			offset := i * numFields
			placeholders[i] = fmt.Sprintf("($%d, $%d, $%d)", offset+1, offset+2, offset+3)

			// Append values
			values = append(values, attr.ProductID, attr.AttributeKey, attr.AttributeValue)
		}

		query := fmt.Sprintf(`INSERT INTO products_attributes (product_id, attribute_key, attribute_value) VALUES %s ON CONFLICT (product_id, attribute_key) DO UPDATE SET attribute_value = EXCLUDED.attribute_value, updated_at = CURRENT_TIMESTAMP`, strings.Join(placeholders, ","))
		_, err := tx.ExecContext(ctx, query, values...)
		if err != nil {
			return shared.PostgresError(err)
		}
	}
	return tx.Commit()
}

func (r *ProductRepo) GetProductAttributeByID(ctx context.Context, productID string) ([]ProductAttribute, error) {
	var productAttribute []ProductAttribute
	query := "SELECT * FROM products_attributes WHERE product_id=$1"
	if err := r.db.SelectContext(ctx, &productAttribute, query, productID); err != nil {
		fmt.Println("err", err)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("product not found")
		}
		return nil, shared.PostgresError(err)
	}
	return productAttribute, nil
}

func (r *ProductRepo) SyncProductVariants(ctx context.Context, productId string, req VariantRequestDTO) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return shared.PostgresError(err)
	}

	defer tx.Rollback()

	// Delete on old data
	if _, err := tx.ExecContext(ctx, "DELETE FROM product_options WHERE product_id = $1", productId); err != nil {
		return shared.PostgresError(err)
	}

	// We keep existing variants to preserve their IDs, but clear their old option associations
	if _, err := tx.ExecContext(ctx, "DELETE FROM variant_option_values WHERE variant_id IN (SELECT id FROM product_variants WHERE product_id = $1)", productId); err != nil {
		return shared.PostgresError(err)
	}

	// Insert OPTIONs and VALUES (Capturing IDs for mapping)
	valueMap := make(map[string]string)
	for _, opt := range req.Options {
		var optionID string
		if err := tx.QueryRowContext(ctx, "INSERT INTO product_options (product_id, name) VALUES ($1,$2) RETURNING id", productId, opt.Name).Scan(&optionID); err != nil {
			return shared.PostgresError(err)
		}

		for _, val := range opt.Values {
			var valID string
			if err := tx.QueryRowContext(ctx, "INSERT INTO product_option_values (option_id, value) VALUES ($1, $2) RETURNING id", optionID, val).Scan(&valID); err != nil {
				return shared.PostgresError(err)
			}
			valueMap[val] = valID
		}
	}

	// Bulk Upsert Variants
	if len(req.Variants) > 0 {
		variantPlaceholders := []string{}
		variantValues := []interface{}{}
		numFields := 5

		for i, v := range req.Variants {
			offset := i * numFields
			variantPlaceholders = append(variantPlaceholders, fmt.Sprintf("($%d, $%d, $%d, $%d, $%d)", offset+1, offset+2, offset+3, offset+4, offset+5))
			variantValues = append(variantValues, productId, v.SKU, v.Price, v.Weight, v.IsActive)
		}
		variantQuery := fmt.Sprintf(`INSERT INTO product_variants (product_id, sku, price, weight, is_active) VALUES %s ON CONFLICT (sku) DO UPDATE SET price = EXCLUDED.price, weight = EXCLUDED.weight, is_active = EXCLUDED.is_active, updated_at = CURRENT_TIMESTAMP RETURNING id, sku`, strings.Join(variantPlaceholders, ","))
		rows, err := tx.QueryContext(ctx, variantQuery, variantValues...)
		if err != nil {
			return shared.PostgresError(err)
		}

		defer rows.Close()

		// Bulk insert linking table (variant_option_values)
		linkPlaceholders := []string{}
		linkValues := []interface{}{}
		linkCount := 1

		// Map sku to returned id for linking
		skuToID := make(map[string]string)
		for rows.Next() {
			var id, sku string
			if err := rows.Scan(&id, &sku); err != nil {
				return shared.PostgresError(err)
			}
			skuToID[sku] = id
		}

		for _, v := range req.Variants {
			vID := skuToID[v.SKU]
			for _, optValName := range v.OptionValues {
				if valID, ok := valueMap[optValName]; ok {
					linkPlaceholders = append(linkPlaceholders, fmt.Sprintf("($%d, $%d)", linkCount, linkCount+1))
					linkValues = append(linkValues, vID, valID)
					linkCount += 2
				}
			}
		}

		if len(linkPlaceholders) > 0 {
			linkQuery := fmt.Sprintf("INSERT INTO variant_option_values (variant_id, option_value_id) VALUES %s ON CONFLICT DO NOTHING", strings.Join(linkPlaceholders, ","))
			if _, err := tx.ExecContext(ctx, linkQuery, linkValues...); err != nil {
				return shared.PostgresError(err)
			}
		}
	}

	return tx.Commit()
}

func (r *ProductRepo) GetProductVariants(ctx context.Context, productId string) (*ProductVariants, error) {
	query := `
	WITH product_options_data AS (
	SELECT po.id, po.name, jsonb_agg(pov.value) AS values FROM product_options po JOIN product_option_values pov ON po.id = pov.option_id WHERE po.product_id = $1 GROUP BY po.id, po.name
	),
	variants_data AS (
	SELECT pv.id, pv.sku, pv.price, pv.weight, pv.is_active, jsonb_agg(pov.value) AS option_values FROM product_variants pv JOIN variant_option_values vov ON pv.id = vov.variant_id JOIN product_option_values pov ON vov.option_value_id = pov.id WHERE pv.product_id = $1 GROUP BY pv.id, pv.sku, pv.price, pv.weight, pv.is_active
	)
	SELECT
	$1 AS product_id,
	(SELECT jsonb_agg(jsonb_build_object('name', name, 'values', values )) FROM product_options_data) AS options,
	(SELECT jsonb_agg(jsonb_build_object('id', id, 'sku', sku, 'price', price, 'weight', weight, 'is_active', is_active, 'option_values', option_values)) FROM variants_data) AS variants;
	`

	var result ProductVariants

	if err := r.db.GetContext(ctx, &result, query, productId); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	return &result, nil
}

func (r *ProductRepo) GetProductVariantForListing(ctx context.Context, productIDs []string) (map[string][]ProductVariant, error) {
	result := make(map[string][]ProductVariant)
	if len(productIDs) == 0 {
		return result, nil
	}

	query, args, err := sqlx.In(`
		SELECT
		    pv.product_id,
		    pv.id,
		    pv.sku,
		    pv.price,
		    pv.weight,
		    pv.is_active,
		    COALESCE(
		        jsonb_agg(pov.value ORDER BY po.name, pov.value)
		            FILTER (WHERE pov.id IS NOT NULL),
		        '[]'::jsonb
		    ) AS option_values
		FROM product_variants pv
		LEFT JOIN variant_option_values vov
		    ON vov.variant_id = pv.id
		LEFT JOIN product_option_values pov
		    ON pov.id = vov.option_value_id
		LEFT JOIN product_options po
		    ON po.id = pov.option_id
		WHERE pv.product_id IN (?)
		GROUP BY
		    pv.product_id,
		    pv.id,
		    pv.sku,
		    pv.price,
		    pv.weight,
		    pv.is_active
		ORDER BY pv.product_id, pv.sku
	`, productIDs)

	if err != nil {
		return nil, err
	}

	query = r.db.Rebind(query)

	type variantRow struct {
		ProductID    string          `db:"product_id"`
		ID           string          `db:"id"`
		SKU          string          `db:"sku"`
		Price        float64         `db:"price"`
		Weight       float64         `db:"weight"`
		IsActive     bool            `db:"is_active"`
		OptionValues json.RawMessage `db:"option_values"`
	}

	var rows []variantRow
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	for _, row := range rows {
		var values []string
		if err := json.Unmarshal(row.OptionValues, &values); err != nil {
			return nil, fmt.Errorf("failed to decode option values for variant %s: %w", row.ID, err)
		}

		variantID := row.ID
		result[row.ProductID] = append(result[row.ProductID], ProductVariant{
			ID:           &variantID,
			SKU:          row.SKU,
			Price:        row.Price,
			Weight:       row.Weight,
			IsActive:     row.IsActive,
			OptionValues: values,
		})
	}
	return result, nil
}

func (r *ProductRepo) AddProductMedia(ctx context.Context, productId string, media []ProductMediaDTO) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return shared.PostgresError(err)
	}

	defer tx.Rollback()

	// Delete old media to sync with current one
	_, err = tx.ExecContext(ctx, "DELETE FROM product_media WHERE product_id = $1", productId)
	if err != nil {
		return shared.PostgresError(err)
	}

	if len(media) == 0 {
		return tx.Commit()
	}

	// Prepare Bulk Insert
	numFields := 5
	placeholders := make([]string, len(media))
	values := make([]interface{}, 0, len(media)*numFields)

	for i, m := range media {
		offset := i * numFields
		placeholders[i] = fmt.Sprintf("($%d, $%d, $%d, $%d, $%d)", offset+1, offset+2, offset+3, offset+4, offset+5)

		values = append(values, productId, m.VariantID, m.Url, m.MediaType, m.DisplayOrder)
	}

	query := fmt.Sprintf(`INSERT INTO product_media (product_id, variant_id, url, type, display_order) VALUES %s`, strings.Join(placeholders, ","))
	if _, err = tx.ExecContext(ctx, query, values...); err != nil {
		return shared.PostgresError(err)
	}

	return tx.Commit()
}

func (r *ProductRepo) GetProductMedia(ctx context.Context, productId string) ([]ProductMedia, error) {
	var productMedia []ProductMedia

	query := `
		SELECT id, product_id, variant_id, url, type, display_order
		FROM product_media
		WHERE product_id = $1
		ORDER BY display_order ASC`

	if err := r.db.SelectContext(ctx, &productMedia, query, productId); err != nil {
		return nil, shared.PostgresError(err)
	}

	return productMedia, nil
}

func (r *ProductRepo) SaveProductSEO(ctx context.Context, seo ProductSEO, isPublish ...bool) error {
	shouldPublish := true
	if len(isPublish) > 0 {
		shouldPublish = isPublish[0]
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return shared.PostgresError(err)
	}

	defer tx.Rollback()

	query := `
		INSERT INTO product_seo (product_id, meta_title, meta_description, og_image_url, keywords)
		VALUES (:product_id, :meta_title, :meta_description, :og_image_url, :keywords)
		ON CONFLICT (product_id) DO UPDATE SET
			meta_title = EXCLUDED.meta_title,
			meta_description = EXCLUDED.meta_description,
			og_image_url = EXCLUDED.og_image_url,
			keywords = EXCLUDED.keywords`

	_, err = tx.NamedExecContext(ctx, query, seo)
	if err != nil {
		return shared.PostgresError(err)
	}

	if shouldPublish {
		publishProduct := `
        UPDATE products
        SET status = 'ACTIVE'
        WHERE id = $1
    `

		_, err = tx.ExecContext(ctx, publishProduct, seo.ProductID)
		if err != nil {
			return shared.PostgresError(err)
		}
	}

	// Update product modification timestamp after saving SEO
	_, err = tx.ExecContext(
		ctx,
		`UPDATE products
		SET updated_at = CURRENT_TIMESTAMP
		WHERE id = $1`,
		seo.ProductID,
	)

	if err != nil {
		return shared.PostgresError(err)
	}

	if err := tx.Commit(); err != nil {
		return shared.PostgresError(err)
	}

	return nil
}

func (r *ProductRepo) GetProductSEO(ctx context.Context, productId string) (*ProductSEO, error) {
	var seo ProductSEO
	query := `
		SELECT product_id, meta_title, meta_description, og_image_url, keywords
		FROM product_seo
		WHERE product_id = $1`

	err := r.db.GetContext(ctx, &seo, query, productId)
	if err != nil {
		return nil, shared.PostgresError(err)
	}

	return &seo, nil
}

func (r *ProductRepo) GetProductsBySlugs(ctx context.Context, slugs []string) ([]GetProducts, error) {
	products := make([]GetProducts, 0)
	if len(slugs) == 0 {
		return products, nil
	}

	query := `
		SELECT 
			p.id, 
			p.name, 
			p.slug, 
			p.description, 
			p.status,
			COALESCE(b.name, '') AS brand_name,
			COALESCE(c.name, '') AS category_name,
			COALESCE(media.url, '') AS image_url
		FROM unnest($1::text[]) WITH ORDINALITY AS SELECTED(slug, position)
		JOIN products p ON p.slug = selected.slug
		LEFT JOIN brands b ON p.brand_id = b.id
		LEFT JOIN categories c ON p.category_id = c.id
		LEFT JOIN LATERAL (SELECT pm.url FROM product_media pm WHERE pm.product_id = p.id
		AND pm.type = 'image' ORDER BY pm.display_order ASC LIMIT 1) media ON true
		WHERE p.status = 'ACTIVE' ORDER BY selected.position
	`

	// Uses postgresql array binding via lib/pg
	err := r.db.SelectContext(ctx, &products, query, pq.Array(slugs))
	if err != nil {
		return nil, fmt.Errorf("fetching products by slugs: %w", err)
	}
	return products, nil
}

func (r *ProductRepo) IsProductActive(ctx context.Context, productID string) (bool, error) {
	var active bool
	err := r.db.GetContext(ctx, &active, `SELECT EXISTS (SELECT 1 FROM products WHERE id::text = $1 AND status = 'ACTIVE')`, productID)

	return active, err
}

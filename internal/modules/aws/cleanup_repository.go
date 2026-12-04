package aws

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/jmoiron/sqlx"
)

type CleanUpRepository struct {
	db *sqlx.DB
}

func NewCleanupRepository(db *sqlx.DB) *CleanUpRepository {
	return &CleanUpRepository{
		db: db,
	}
}

var cleanupReferenceTables = []string{
	"brands",
	"categories",
	"products",
	"product_media",
	"product_seo",
	"products_attributes",
	"product_options",
	"product_option_values",
	"product_variants",
	"variant_option_values",
	"blogs",
	"blog_page_configs",
	"blog_page_images",
	"blog_page_internal_links",
	"blog_page_insertions",
	"quote_requests",
	"quote_request_items",
	"social_accounts",
}

var cleanupURLPattern = regexp.MustCompile(`https?://[^\s"'<>||]+`)

// GetUsedObjectKeys returns all known S3 object keys referenced by the database.
func (r *CleanUpRepository) GetUsedObjectKeys(ctx context.Context, bucket string, region string) (map[string]struct{}, error) {
	if bucket == "" || region == "" {
		return nil, fmt.Errorf("S3 bucket or region is missing")
	}

	usedKeys := make(map[string]struct{})

	for _, table := range cleanupReferenceTables {
		if err := r.collectTableReferences(ctx, table, bucket, region, usedKeys); err != nil {
			return nil, err
		}
	}
	return usedKeys, nil
}

func (r *CleanUpRepository) collectTableReferences(ctx context.Context, table string, bucket string, region string, usedKeys map[string]struct{}) error {
	query := fmt.Sprintf(`SELECT to_jsonb(t)::text FROM %s AS t`, table)

	rows, err := r.db.QueryxContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to scan table %s: %w", table, err)
	}

	if rows == nil || rows.Rows == nil {
		return fmt.Errorf("database returned nil rows for table %s", table)
	}

	defer rows.Close()

	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			return fmt.Errorf("failed to read table %s: %w", table, err)
		}

		collectS3ObjectKeys(content, bucket, region, usedKeys)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to complete scan of table %s: %w", table, err)
	}

	return nil
}

func collectS3ObjectKeys(content string, bucket string, region string, usedKeys map[string]struct{}) {
	content = html.UnescapeString(content)
	content = strings.ReplaceAll(content, `\/`, `/`)
	matches := cleanupURLPattern.FindAllString(content, -1)

	for _, rawURL := range matches {
		key := extractS3ObjectKey(rawURL, bucket, region)
		if key != "" {
			usedKeys[key] = struct{}{}
		}
	}
}

func extractS3ObjectKey(rawURL string, bucket string, region string) string {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	if parsedURL.Scheme != "https" && parsedURL.Scheme != "http" {
		return ""
	}

	host := strings.ToLower(parsedURL.Hostname())
	path := strings.TrimPrefix(parsedURL.Path, "/")
	virtualHosts := []string{
		bucket + ".s3.amazonaws.com",
		bucket + ".s3." + region + ".amazonaws.com",
		bucket + ".s3-" + region + ".amazonaws.com",
	}

	for _, allowedHost := range virtualHosts {
		if host == strings.ToLower(allowedHost) {
			return path
		}
	}

	pathStyleHosts := []string{
		"s3.amazonaws.com",
		"s3." + region + ".amazonaws.com",
		"s3-" + region + ".amazonaws.com",
	}

	for _, allowedHost := range pathStyleHosts {
		if host == strings.ToLower(allowedHost) {
			prefix := bucket + "/"
			if strings.HasPrefix(path, prefix) {
				return strings.TrimPrefix(path, prefix)
			}
		}
	}

	return ""
}

package blogs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/smart-safety-hub/backend/shared"
)

type BlogRepo struct {
	db *sqlx.DB
}

func NewBlogRepo(db *sqlx.DB) *BlogRepo {
	return &BlogRepo{
		db: db,
	}
}

func upsertPageConfigTx(ctx context.Context, tx *sqlx.Tx, blogID string, request PageConfigRequestDTO) error {
	query := `
		INSERT INTO blog_page_configs (
			blog_id, layout, market, hero, trust, components, sections, final_cta, products	
		)
		SELECT id, $2, $3, $4, $5, $6, $7, $8, $9
		FROM blogs WHERE id  = $1 AND type IN ('post', 'page') ON CONFLICT (blog_id) Do UPDATE SET
			layout = EXCLUDED.layout,
            market = EXCLUDED.market,
            hero = EXCLUDED.hero,
            trust = EXCLUDED.trust,
            components = EXCLUDED.components,
            sections = EXCLUDED.sections,
            final_cta = EXCLUDED.final_cta,
            products = EXCLUDED.products,
            updated_at = CURRENT_TIMESTAMP
		`

	result, err := tx.ExecContext(
		ctx,
		query,
		blogID,
		request.Layout,
		string(request.Market),
		string(request.Hero),
		string(request.Trust),
		string(request.Components),
		string(request.Sections),
		string(request.FinalCTA),
		string(request.Products),
	)
	if err != nil {
		return shared.PostgresError(err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

func (r *BlogRepo) SaveBlog(ctx context.Context, request BlogRequestDTO) error {
	query := `
		INSERT INTO blogs (
			title,
			slug,
			type,
			excerpt,
			content,
			featured_image,
			meta_title,
			meta_description,
			is_published,
			published_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, COALESCE($9, FALSE), CASE WHEN COALESCE($9, FALSE) = TRUE THEN CURRENT_TIMESTAMP ELSE NULL END)
	`

	_, err := r.db.ExecContext(
		ctx,
		query,
		request.Title,
		request.Slug,
		request.Type,
		request.Excerpt,
		request.Content,
		request.FeaturedImage,
		request.MetaTitle,
		request.MetaDescription,
		request.IsPublished,
	)

	if err != nil {
		return shared.PostgresError(err)
	}

	return nil
}

func (r *BlogRepo) UpdateBlog(ctx context.Context, blogID string, request UpdateBlogDTO) error {

	var isPublished interface{}

	if request.IsPublished != nil {
		isPublished = *request.IsPublished
	} else {
		isPublished = nil
	}

	query := `
		UPDATE blogs
		SET
			title = COALESCE($1, title),
			slug = COALESCE($2, slug),
			type = COALESCE($3, type),
			excerpt = COALESCE($4, excerpt),
			content = COALESCE($5, content),
			featured_image = COALESCE($6, featured_image),
			meta_title = COALESCE($7, meta_title),
			meta_description = COALESCE($8, meta_description),

			published_at = CASE
				WHEN $9::boolean = TRUE
					AND is_published = FALSE
				THEN CURRENT_TIMESTAMP

				WHEN $9::boolean = FALSE
				THEN NULL

				ELSE published_at
			END,

			is_published = COALESCE(
				$9::boolean,
				is_published
			),

			updated_at = CURRENT_TIMESTAMP

		WHERE id = $10
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		request.Title,
		request.Slug,
		request.Type,
		request.Excerpt,
		request.Content,
		request.FeaturedImage,
		request.MetaTitle,
		request.MetaDescription,
		isPublished,
		blogID,
	)

	if err != nil {
		return shared.PostgresError(err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("blog not found")
	}

	return nil
}

func (r *BlogRepo) DeleteBlog(ctx context.Context, blogID string) error {
	query := `DELETE FROM blogs WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, blogID)
	if err != nil {
		return shared.PostgresError(err)
	}

	return nil
}

func (r *BlogRepo) GetBlogByID(ctx context.Context, blogID string) (*Blog, error) {
	var blog Blog

	query := `
		SELECT
			id,
			title,
			slug,
			type,
			excerpt,
			content,
			featured_image,
			meta_title,
			meta_description,
			is_published,
			published_at,
			created_at,
			updated_at
		FROM blogs
		WHERE id = $1
	`

	if err := r.db.GetContext(ctx, &blog, query, blogID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("blog not found")
		}

		return nil, shared.PostgresError(err)
	}

	return &blog, nil
}

func (r *BlogRepo) GetBlogBySlug(ctx context.Context, slug string) (*Blog, error) {
	var blog Blog
	query := `SELECT * FROM blogs WHERE slug = $1 AND is_published = TRUE`

	if err := r.db.GetContext(ctx, &blog, query, slug); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("blog not found")
		}
		return nil, shared.PostgresError(err)
	}
	return &blog, nil
}

func (r *BlogRepo) GetAllBlogs(ctx context.Context) ([]Blog, error) {
	var blogs []Blog
	query := `SELECT * FROM blogs ORDER BY created_at DESC`
	if err := r.db.SelectContext(ctx, &blogs, query); err != nil {
		return nil, shared.PostgresError(err)
	}
	return blogs, nil
}

func (r *BlogRepo) GetPublishedBlogs(ctx context.Context) ([]Blog, error) {
	var blogs []Blog

	query := `
		SELECT
			id,
			title,
			slug,
			type,
			excerpt,
			content,
			featured_image,
			meta_title,
			meta_description,
			is_published,
			published_at,
			created_at,
			updated_at
		FROM blogs
		WHERE is_published = TRUE
		  AND type = 'post'
		ORDER BY published_at DESC
	`

	if err := r.db.SelectContext(ctx, &blogs, query); err != nil {
		return nil, shared.PostgresError(err)
	}

	return blogs, nil
}

func (r *BlogRepo) GetPublishedPages(ctx context.Context) ([]Blog, error) {

	var pages []Blog

	query := `
		SELECT
			id,
			title,
			slug,
			type,
			excerpt,
			content,
			featured_image,
			meta_title,
			meta_description,
			is_published,
			published_at,
			created_at,
			updated_at
		FROM blogs
		WHERE is_published = TRUE
		  AND type = 'page'
		ORDER BY created_at DESC
	`

	if err := r.db.SelectContext(ctx, &pages, query); err != nil {
		return nil, shared.PostgresError(err)
	}

	return pages, nil
}

func (r *BlogRepo) UpsertPageConfig(ctx context.Context, blogID string, request PageConfigRequestDTO) (err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := upsertPageConfigTx(ctx, tx, blogID, request); err != nil {
		return err
	}

	// Replace component insertions
	if _, err := tx.ExecContext(ctx, `DELETE FROM blog_page_insertions WHERE blog_id = $1`, blogID); err != nil {
		return err
	}

	for i, item := range request.Insertions {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO blog_page_insertions(blog_id, component, target, position, sort_order)
			VALUES ($1, $2, $3, $4, $5)
		`, blogID, item.Component, item.Target, item.Position, i)

		if err != nil {
			return shared.PostgresError(err)
		}
	}

	// Replace internal links
	if _, err := tx.ExecContext(ctx, `DELETE FROM blog_page_internal_links WHERE blog_id = $1`, blogID); err != nil {
		return err
	}

	for i, item := range request.InternalLinks {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO blog_page_internal_links (blog_id, text, href, max_occurrences, sort_order)
			VALUES ($1, $2, $3, $4, $5)
		`, blogID, item.Text, item.Href, item.MaxOccurrences, i)

		if err != nil {
			return shared.PostgresError(err)
		}
	}

	// Replace content images.
	if _, err := tx.ExecContext(ctx, `DELETE FROM blog_page_images WHERE blog_id = $1`, blogID); err != nil {
		return err
	}

	for i, item := range request.Images {
		_, err := tx.ExecContext(ctx, `
            INSERT INTO blog_page_images (blog_id, target, position, src, alt, sort_order)
            VALUES ($1, $2, $3, $4, $5, $6)
        `, blogID, item.Target, item.Position, item.Src, item.Alt, i)

		if err != nil {
			return shared.PostgresError(err)
		}
	}

	return tx.Commit()
}

func (r *BlogRepo) GetPageConfig(ctx context.Context, blogID string) (*BlogPageConfig, error) {
	var config BlogPageConfig
	query := ` SELECT id, blog_id, layout, market, hero, trust, components, sections, final_cta, products, created_at, updated_at FROM blog_page_configs WHERE blog_id = $1 `

	err := r.db.GetContext(ctx, &config, query, blogID)
	if err != nil {
		return nil, err
	}

	return &config, nil
}

func (r *BlogRepo) GetPageInsertions(ctx context.Context, blogID string) ([]BlogPageInsertion, error) {
	items := make([]BlogPageInsertion, 0)
	err := r.db.SelectContext(ctx, &items, `
		SELECT component, target, position, sort_order FROM blog_page_insertions WHERE blog_id = $1 ORDER BY sort_order ASC, id ASC
	`, blogID)

	return items, err
}

func (r *BlogRepo) GetPageInternalLinks(ctx context.Context, blogID string) ([]BlogPageInternalLink, error) {
	items := make([]BlogPageInternalLink, 0)
	err := r.db.SelectContext(ctx, &items, `
		SELECT text, href, max_occurrences, sort_order FROM blog_page_internal_links WHERE blog_id = $1 ORDER BY sort_order ASC, id ASC
	`, blogID)

	return items, err
}

func (r *BlogRepo) GetPageImages(ctx context.Context, blogID string) ([]BlogPageImage, error) {
	items := make([]BlogPageImage, 0)
	err := r.db.SelectContext(ctx, &items, `
		SELECT target, position, src, alt, sort_order FROM blog_page_images WHERE blog_id = $1 ORDER BY sort_order ASC, id ASC
	`, blogID)

	return items, err
}

func (r *BlogRepo) UpsertLandingPage(ctx context.Context, request UpsertLandingPageRequestDTO) (*UpsertLandingPageResponseDTO, error) {

	response, err := r.UpsertContent(ctx, UpsertContentRequestDTO{
		Title:           request.Title,
		Slug:            request.Slug,
		Type:            "page",
		Excerpt:         request.Excerpt,
		Content:         request.Content,
		MetaTitle:       request.MetaTitle,
		MetaDescription: request.MetaDescription,
		IsPublished:     request.IsPublished,
		PageConfig:      request.PageConfig,
	})

	if err != nil {
		return nil, err
	}

	return &UpsertLandingPageResponseDTO{
		Status:      response.Status,
		Message:     "Landing page saved successfully",
		ID:          response.ID,
		Slug:        response.Slug,
		IsPublished: response.IsPublished,
	}, nil
}

func (r *BlogRepo) UpsertContent(ctx context.Context, request UpsertContentRequestDTO) (*UpsertContentResponseDTO, error) {

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	var blogID string
	var isPublished bool

	query := `
		INSERT INTO blogs (
			title,
			slug,
			type,
			excerpt,
			content,
			meta_title,
			meta_description,
			is_published,
			published_at
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6,
			$7,
			COALESCE($8::boolean, FALSE),
			CASE
				WHEN $8::boolean = TRUE
				THEN CURRENT_TIMESTAMP
				ELSE NULL
			END
		)
		ON CONFLICT (slug) DO UPDATE SET
			title = EXCLUDED.title,
			excerpt = EXCLUDED.excerpt,
			content = EXCLUDED.content,
			meta_title = EXCLUDED.meta_title,
			meta_description = EXCLUDED.meta_description,

			is_published = COALESCE(
				$8::boolean,
				blogs.is_published
			),

			published_at = CASE
				WHEN $8::boolean = TRUE
					AND blogs.is_published = FALSE
				THEN CURRENT_TIMESTAMP

				WHEN $8::boolean = FALSE
				THEN NULL

				ELSE blogs.published_at
			END,

			updated_at = CURRENT_TIMESTAMP

		WHERE blogs.type = EXCLUDED.type

		RETURNING id, is_published
	`

	err = tx.QueryRowxContext(
		ctx,
		query,
		request.Title,
		request.Slug,
		request.Type,
		request.Excerpt,
		request.Content,
		request.MetaTitle,
		request.MetaDescription,
		request.IsPublished,
	).Scan(&blogID, &isPublished)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrLandingPageSlugConflict
		}

		return nil, shared.PostgresError(err)
	}

	// Prevent accidental changes between standard and country landing layouts.
	var existingLayout string

	err = tx.GetContext(
		ctx,
		&existingLayout,
		`SELECT layout
		 FROM blog_page_configs
		 WHERE blog_id = $1`,
		blogID,
	)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if err == nil && existingLayout != request.PageConfig.Layout {
		return nil, ErrContentLayoutConflict
	}

	if err := r.mergePendingPageImages(
		ctx,
		tx,
		blogID,
		request.PageConfig.Images,
	); err != nil {
		return nil, fmt.Errorf("merging page images: %w", err)
	}

	// Save configuration.
	if err := upsertPageConfigTx(
		ctx,
		tx,
		blogID,
		request.PageConfig,
	); err != nil {
		return nil, fmt.Errorf("saving content configuration: %w", err)
	}

	// Replace component insertions.
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM blog_page_insertions
		 WHERE blog_id = $1`,
		blogID,
	); err != nil {
		return nil, err
	}

	for i, item := range request.PageConfig.Insertions {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO blog_page_insertions (
				blog_id,
				component,
				target,
				position,
				sort_order
			)
			VALUES ($1, $2, $3, $4, $5)
		`,
			blogID,
			item.Component,
			item.Target,
			item.Position,
			i,
		)

		if err != nil {
			return nil, shared.PostgresError(err)
		}
	}

	// Replace internal links.
	if _, err := tx.ExecContext(
		ctx,
		`DELETE FROM blog_page_internal_links
		 WHERE blog_id = $1`,
		blogID,
	); err != nil {
		return nil, err
	}

	for i, item := range request.PageConfig.InternalLinks {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO blog_page_internal_links (
				blog_id,
				text,
				href,
				max_occurrences,
				sort_order
			)
			VALUES ($1, $2, $3, $4, $5)
		`,
			blogID,
			item.Text,
			item.Href,
			item.MaxOccurrences,
			i,
		)

		if err != nil {
			return nil, shared.PostgresError(err)
		}
	}

	// Preserve manually uploaded images. Do not update blogs.featured_image. Do not delete or replace blog_page_images.

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &UpsertContentResponseDTO{
		Status:      "success",
		Message:     "Content saved successfully",
		ID:          blogID,
		Slug:        request.Slug,
		Type:        request.Type,
		Layout:      request.PageConfig.Layout,
		IsPublished: isPublished,
	}, nil
}

func (r *BlogRepo) mergePendingPageImages(ctx context.Context, tx *sqlx.Tx, blogID string, images []BlogPageImage) error {
	if len(images) == 0 {
		return nil
	}

	var nextSortOrder int

	err := tx.GetContext(
		ctx,
		&nextSortOrder,
		`
        SELECT COALESCE(MAX(sort_order), -1) + 1
        FROM blog_page_images
        WHERE blog_id = $1
        `,
		blogID,
	)

	if err != nil {
		return fmt.Errorf("getting image sort order: %w", err)
	}

	for _, item := range images {
		result, err := tx.ExecContext(
			ctx,
			`
            UPDATE blog_page_images
            SET alt = $4
            WHERE id = (
                SELECT id
                FROM blog_page_images
                WHERE blog_id = $1
                  AND target = $2
                  AND position = $3
                ORDER BY sort_order ASC, id ASC
                LIMIT 1
            )
            `,
			blogID,
			item.Target,
			item.Position,
			item.Alt,
		)

		if err != nil {
			return fmt.Errorf("updating image configuration: %w", err)
		}

		affected, err := result.RowsAffected()

		if err != nil {
			return fmt.Errorf("checking image update: %w", err)
		}

		if affected > 0 {
			continue
		}

		_, err = tx.ExecContext(
			ctx,
			`
            INSERT INTO blog_page_images (
                blog_id,
                target,
                position,
                src,
                alt,
                sort_order
            )
            VALUES ($1, $2, $3, $4, $5, $6)
            `,
			blogID,
			item.Target,
			item.Position,
			"",
			item.Alt,
			nextSortOrder,
		)

		if err != nil {
			return fmt.Errorf("creating pending image configuration: %w", err)
		}
		nextSortOrder++
	}

	return nil
}

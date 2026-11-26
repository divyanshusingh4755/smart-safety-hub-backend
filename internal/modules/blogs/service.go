package blogs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"go.uber.org/zap"
)

type BlogService struct {
	logger *zap.Logger
	repo   *BlogRepo
}

var unsafeEncodedPath = regexp.MustCompile(
	`(?i)%(?:2f|5c|0[0-9a-f]|1[0-9a-f]|7f)`,
)

func isSafeLandingPath(value string) bool {
	value = strings.TrimSpace(value)

	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.Contains(value, "\\") || unsafeEncodedPath.MatchString(value) {
		return false
	}

	for _, ch := range value {
		if ch < 32 || ch == 127 {
			return false
		}
	}

	return true
}

type landingButton struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

func isValidLandingButton(button landingButton) bool {
	label := strings.TrimSpace(button.Label)
	href := strings.TrimSpace(button.Href)

	if label == "" && href == "" {
		return true
	}

	return label != "" && href != "" && isSafeLandingPath(href)
}

func NewBlogService(logger *zap.Logger, repo *BlogRepo) *BlogService {
	return &BlogService{
		logger: logger,
		repo:   repo,
	}
}

func (s *BlogService) CreateBlog(ctx context.Context, request BlogRequestDTO) (*GenericResponseDTO, error) {
	if err := s.repo.SaveBlog(ctx, request); err != nil {
		return nil, fmt.Errorf("error while saving blog to DB: %v", err)
	}

	return &GenericResponseDTO{
		Status:  "success",
		Message: "Blog Created Successfully",
	}, nil
}

func (s *BlogService) UpdateBlog(ctx context.Context, blogID string, request UpdateBlogDTO) (*GenericResponseDTO, error) {
	if err := s.repo.UpdateBlog(ctx, blogID, request); err != nil {
		return nil, fmt.Errorf("error while updating blog in DB: %v", err)
	}

	return &GenericResponseDTO{
		Status:  "success",
		Message: "Blog Updated Successfully",
	}, nil
}

func (s *BlogService) DeleteBlog(ctx context.Context, blogID string) (*GenericResponseDTO, error) {
	if err := s.repo.DeleteBlog(ctx, blogID); err != nil {
		return nil, fmt.Errorf("error while deleting blog from DB: %v", err)
	}

	return &GenericResponseDTO{
		Status:  "success",
		Message: "Blog Deleted Successfully",
	}, nil
}

func (s *BlogService) GetBlogByID(ctx context.Context, blogID string) (*BlogResponse, error) {
	blog, err := s.repo.GetBlogByID(ctx, blogID)
	if err != nil {
		return nil, fmt.Errorf("error while getting blog from DB: %v", err)
	}

	return mapBlogResponse(blog), nil
}

func (s *BlogService) GetBlogBySlug(ctx context.Context, slug string) (*BlogResponse, error) {

	blog, err := s.repo.GetBlogBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("error while getting blog from DB: %w", err)
	}

	response := mapBlogResponse(blog)

	pageConfig, err := s.GetPageConfig(ctx, blog.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return response, nil
		}

		return nil, fmt.Errorf("getting content configuration: %w", err)
	}

	response.PageConfig = pageConfig
	return response, nil
}

func (s *BlogService) GetAllBlogs(ctx context.Context) (*GetAllBlogs, error) {
	blogs, err := s.repo.GetAllBlogs(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while getting blogs from DB: %v", err)
	}

	blogList := make([]BlogResponse, len(blogs))
	for i, blog := range blogs {
		blogList[i] = *mapBlogResponse(&blog)
	}

	return &GetAllBlogs{
		Blogs: blogList,
	}, nil
}

func (s *BlogService) GetPublishedBlogs(ctx context.Context) (*GetAllBlogs, error) {

	blogs, err := s.repo.GetPublishedBlogs(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while getting published blogs from DB: %v", err)
	}

	response := make([]BlogResponse, 0, len(blogs))

	for _, blog := range blogs {
		response = append(response, *mapBlogResponse(&blog))
	}

	return &GetAllBlogs{Blogs: response}, nil
}

func (s *BlogService) GetPublishedPages(ctx context.Context) (*GetAllBlogs, error) {
	pages, err := s.repo.GetPublishedPages(ctx)
	if err != nil {
		return nil, fmt.Errorf("error while getting published pages from DB: %v", err)
	}

	response := make([]BlogResponse, 0, len(pages))
	for _, page := range pages {
		response = append(response, *mapBlogResponse(&page))
	}

	return &GetAllBlogs{Blogs: response}, nil
}

func mapBlogResponse(blog *Blog) *BlogResponse {
	return &BlogResponse{
		ID:              blog.ID,
		Title:           blog.Title,
		Slug:            blog.Slug,
		Type:            blog.Type,
		Excerpt:         blog.Excerpt,
		Content:         blog.Content,
		FeaturedImage:   blog.FeaturedImage,
		MetaTitle:       blog.MetaTitle,
		MetaDescription: blog.MetaDescription,
		IsPublished:     blog.IsPublished,
		PublishedAt:     blog.PublishedAt,
		CreatedAt:       blog.CreatedAt,
		UpdatedAt:       blog.UpdatedAt,
	}
}

func (s *BlogService) UpsertPageConfig(ctx context.Context, blogID string, request PageConfigRequestDTO) (*GenericResponseDTO, error) {
	if err := s.repo.UpsertPageConfig(ctx, blogID, request); err != nil {
		return nil, fmt.Errorf("error saving page configuration: %w", err)
	}

	return &GenericResponseDTO{
		Status:  "success",
		Message: "Page Configuration Saved Successfully ",
	}, nil
}

func (s *BlogService) GetPageConfig(ctx context.Context, blogID string) (*PageConfigResponseDTO, error) {
	config, err := s.repo.GetPageConfig(ctx, blogID)
	if err != nil {
		return nil, fmt.Errorf("error fetching page configuration: %w", err)
	}

	insertions, err := s.repo.GetPageInsertions(ctx, blogID)
	if err != nil {
		return nil, fmt.Errorf("getting insertions: %w", err)
	}

	links, err := s.repo.GetPageInternalLinks(ctx, blogID)
	if err != nil {
		return nil, fmt.Errorf("getting interal links: %w", err)
	}

	images, err := s.repo.GetPageImages(ctx, blogID)
	if err != nil {
		return nil, fmt.Errorf("getting page images: %w", err)
	}

	return &PageConfigResponseDTO{
		BlogID:        config.BlogID,
		Layout:        config.Layout,
		Market:        config.Market,
		Hero:          config.Hero,
		Trust:         config.Trust,
		Components:    config.Components,
		Sections:      config.Sections,
		FinalCTA:      config.FinalCTA,
		Products:      config.Products,
		Insertions:    insertions,
		InternalLinks: links,
		Images:        images,
	}, nil
}

var ErrInvalidLandingPage = errors.New("invalid content request")
var ErrLandingPageSlugConflict = errors.New("slug is already used by a different content type")

var ErrContentLayoutConflict = errors.New(
	"slug is already used by a different content layout",
)

var landingPageSlugPattern = regexp.MustCompile(
	`^[a-z0-9]+(-[a-z0-9]+)*$`,
)

func (s *BlogService) UpsertLandingPage(ctx context.Context, request UpsertLandingPageRequestDTO) (*UpsertLandingPageResponseDTO, error) {

	if request.PageConfig.Layout != "country-landing" {
		return nil, fmt.Errorf("%w: layout must be country-landing", ErrInvalidLandingPage)
	}

	response, err := s.UpsertContent(
		ctx,
		UpsertContentRequestDTO{
			Title:           request.Title,
			Slug:            request.Slug,
			Type:            "page",
			Excerpt:         request.Excerpt,
			Content:         request.Content,
			MetaTitle:       request.MetaTitle,
			MetaDescription: request.MetaDescription,
			IsPublished:     request.IsPublished,
			PageConfig:      request.PageConfig,
		},
	)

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

func (s *BlogService) UpsertContent(ctx context.Context, request UpsertContentRequestDTO) (*UpsertContentResponseDTO, error) {

	request.Title = strings.TrimSpace(request.Title)
	request.Slug = strings.TrimSpace(request.Slug)
	request.Type = strings.TrimSpace(request.Type)
	request.Content = strings.TrimSpace(request.Content)

	if request.Title == "" || request.Content == "" {
		return nil, fmt.Errorf("%w: title and content are required", ErrInvalidLandingPage)
	}

	if !landingPageSlugPattern.MatchString(request.Slug) {
		return nil, fmt.Errorf("%w: invalid slug format", ErrInvalidLandingPage)
	}

	if request.Type != "post" && request.Type != "page" {
		return nil, fmt.Errorf("%w: type must be post or page", ErrInvalidLandingPage)
	}

	config := &request.PageConfig

	// Validate supported layouts.
	if config.Layout != "standard" &&
		config.Layout != "country-landing" {

		return nil, fmt.Errorf("%w: invalid content layout", ErrInvalidLandingPage)
	}

	// Blog articles must use the standard layout.
	if request.Type == "post" &&
		config.Layout != "standard" {

		return nil, fmt.Errorf("%w: blog posts must use standard layout", ErrInvalidLandingPage)
	}

	// Validate JSON configuration fields.
	fields := []struct {
		name     string
		value    json.RawMessage
		expected byte
	}{
		{"market", config.Market, '{'},
		{"hero", config.Hero, '{'},
		{"trust", config.Trust, '['},
		{"components", config.Components, '{'},
		{"sections", config.Sections, '{'},
		{"finalCta", config.FinalCTA, '{'},
		{"products", config.Products, '{'},
	}

	for _, field := range fields {
		value := strings.TrimSpace(string(field.value))

		if value == "" || !json.Valid([]byte(value)) || value[0] != field.expected {
			return nil, fmt.Errorf("%w: invalid pageConfig.%s", ErrInvalidLandingPage, field.name)
		}
	}

	// Market name is only required for country landing pages.
	var market struct {
		Name   string `json:"name"`
		Region string `json:"region"`
	}

	if err := json.Unmarshal(config.Market, &market); err != nil {
		return nil, fmt.Errorf("%w: invalid market configuration", ErrInvalidLandingPage)
	}

	if config.Layout == "country-landing" &&
		strings.TrimSpace(market.Name) == "" {

		return nil, fmt.Errorf("%w: market name is required", ErrInvalidLandingPage)
	}

	// Validate hero and final CTA buttons.
	for _, raw := range []json.RawMessage{
		config.Hero,
		config.FinalCTA,
	} {
		var buttons struct {
			PrimaryButton   landingButton `json:"primaryButton"`
			SecondaryButton landingButton `json:"secondaryButton"`
		}

		if err := json.Unmarshal(raw, &buttons); err != nil {
			return nil, fmt.Errorf("%w: invalid button configuration", ErrInvalidLandingPage)
		}

		if !isValidLandingButton(buttons.PrimaryButton) ||
			!isValidLandingButton(buttons.SecondaryButton) {
			return nil, fmt.Errorf("%w: invalid button label or URL", ErrInvalidLandingPage)
		}
	}

	// Validate featured products.
	var products struct {
		Mode  string   `json:"mode"`
		Slugs []string `json:"slugs"`
	}

	if err := json.Unmarshal(config.Products, &products); err != nil {
		return nil, fmt.Errorf("%w: invalid products configuration", ErrInvalidLandingPage)
	}

	if products.Mode != "" && products.Mode != "manual" && products.Mode != "filter" {
		return nil, fmt.Errorf("%w: invalid product selection mode", ErrInvalidLandingPage)
	}

	if len(products.Slugs) > 50 {
		return nil, fmt.Errorf("%w: maximum 50 featured products allowed", ErrInvalidLandingPage)
	}

	for _, slug := range products.Slugs {
		if strings.TrimSpace(slug) == "" {
			return nil, fmt.Errorf("%w: empty product slug", ErrInvalidLandingPage)
		}
	}

	// Validate section visibility values.
	var sections map[string]bool

	if err := json.Unmarshal(config.Sections, &sections); err != nil {
		return nil, fmt.Errorf("%w: invalid section visibility", ErrInvalidLandingPage)
	}

	allowedSections := map[string]bool{
		"trustStrip":  true,
		"brands":      true,
		"categories":  true,
		"whyChooseUs": true,
		"industries":  true,
		"products":    true,
		"leadForm":    true,
		"faq":         true,
		"finalCta":    true,
	}

	for section := range sections {
		if !allowedSections[section] {
			return nil, fmt.Errorf("%w: unsupported section %s", ErrInvalidLandingPage, section)
		}
	}

	// Validate component insertions.
	allowedComponents := map[string]bool{
		"brands":      true,
		"categories":  true,
		"whyChooseUs": true,
		"industries":  true,
		"products":    true,
		"leadForm":    true,
		"faq":         true,
	}

	for i := range config.Insertions {
		item := &config.Insertions[i]

		item.Target = strings.TrimSpace(item.Target)

		if !allowedComponents[item.Component] || item.Target == "" || (item.Position != "before" && item.Position != "after") {
			return nil, fmt.Errorf("%w: invalid component insertion", ErrInvalidLandingPage)
		}
	}

	// Validate internal links.
	for i := range config.InternalLinks {
		item := &config.InternalLinks[i]
		item.Text = strings.TrimSpace(item.Text)
		item.Href = strings.TrimSpace(item.Href)

		if item.MaxOccurrences == 0 {
			item.MaxOccurrences = 1
		}

		if item.Text == "" || !isSafeLandingPath(item.Href) || item.MaxOccurrences < 1 || item.MaxOccurrences > 100 {

			return nil, fmt.Errorf("%w: invalid internal link", ErrInvalidLandingPage)
		}
	}

	// Validate pending image configurations.
	if len(config.Images) > 50 {
		return nil, fmt.Errorf("%w: maximum 50 image configurations allowed", ErrInvalidLandingPage)
	}

	seenImages := make(map[string]struct{})

	for i := range config.Images {
		item := &config.Images[i]

		item.Target = strings.TrimSpace(item.Target)
		item.Position = strings.TrimSpace(item.Position)
		item.Src = strings.TrimSpace(item.Src)
		item.Alt = strings.TrimSpace(item.Alt)

		if item.Target == "" {
			return nil, fmt.Errorf("%w: image target is required", ErrInvalidLandingPage)
		}

		if item.Position != "before" && item.Position != "after" {
			return nil, fmt.Errorf("%w: invalid image position", ErrInvalidLandingPage)
		}

		if item.Alt == "" {
			return nil, fmt.Errorf("%w: image alt text is required", ErrInvalidLandingPage)
		}

		// Actual images must still be uploaded through the dashboard.
		if item.Src != "" {
			return nil, fmt.Errorf("%w: image src must be empty during content upsert", ErrInvalidLandingPage)
		}

		key := item.Target + "\x00" + item.Position

		if _, exists := seenImages[key]; exists {
			return nil, fmt.Errorf("%w: duplicate image target and position", ErrInvalidLandingPage)
		}

		seenImages[key] = struct{}{}
	}

	return s.repo.UpsertContent(ctx, request)
}

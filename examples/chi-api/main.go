package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Article represents a blog article
type Article struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Slug        string    `json:"slug"`
	Content     string    `json:"content"`
	Excerpt     string    `json:"excerpt,omitempty"`
	AuthorID    string    `json:"author_id"`
	Tags        []string  `json:"tags,omitempty"`
	Published   bool      `json:"published"`
	PublishedAt time.Time `json:"published_at,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

// CreateArticleRequest is the request for creating an article
type CreateArticleRequest struct {
	Title    string   `json:"title"`
	Content  string   `json:"content"`
	Excerpt  string   `json:"excerpt,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	AuthorID string   `json:"author_id"`
}

// Author represents a blog author
type Author struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Bio       string    `json:"bio,omitempty"`
	AvatarURL string    `json:"avatar_url,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Comment represents a comment on an article
type Comment struct {
	ID        string    `json:"id"`
	ArticleID string    `json:"article_id"`
	AuthorID  string    `json:"author_id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateCommentRequest is the request for creating a comment
type CreateCommentRequest struct {
	Content  string `json:"content"`
	AuthorID string `json:"author_id"`
}

// Tag represents a tag for categorizing articles
type Tag struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	ArticleCount int    `json:"article_count"`
}

// SearchResult represents search results
type SearchResult struct {
	Articles []Article `json:"articles"`
	Authors  []Author  `json:"authors"`
	Tags     []Tag     `json:"tags"`
	Query    string    `json:"query"`
	Total    int       `json:"total"`
}

// APIResponse wraps API responses
type APIResponse struct {
	Success bool   `json:"success"`
	Data    any    `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
}

func main() {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Health check
	r.Get("/health", healthCheck)

	// API routes
	r.Route("/api/v1", func(r chi.Router) {
		// Articles
		r.Route("/articles", func(r chi.Router) {
			r.Get("/", listArticles)
			r.Post("/", createArticle)
			r.Get("/featured", getFeaturedArticles)
			r.Get("/search", searchArticles)

			r.Route("/{slug}", func(r chi.Router) {
				r.Get("/", getArticle)
				r.Put("/", updateArticle)
				r.Delete("/", deleteArticle)
				r.Post("/publish", publishArticle)

				// Comments
				r.Route("/comments", func(r chi.Router) {
					r.Get("/", getArticleComments)
					r.Post("/", createComment)
				})
			})
		})

		// Authors
		r.Route("/authors", func(r chi.Router) {
			r.Get("/", listAuthors)
			r.Get("/{id}", getAuthor)
			r.Get("/{id}/articles", getAuthorArticles)
		})

		// Tags
		r.Route("/tags", func(r chi.Router) {
			r.Get("/", listTags)
			r.Get("/{slug}", getTag)
			r.Get("/{slug}/articles", getTagArticles)
		})
	})

	http.ListenAndServe(":8080", r)
}

// healthCheck returns API health status
// @Summary Health check
// @Tags system
// @Success 200 {object} map[string]string
func healthCheck(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// listArticles returns all articles
// @Summary List articles
// @Description Get a paginated list of articles
// @Tags articles
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Param tag query string false "Filter by tag"
// @Success 200 {array} Article
func listArticles(w http.ResponseWriter, r *http.Request) {
	articles := []Article{
		{ID: "1", Title: "Getting Started with Go", Slug: "getting-started-go", Published: true},
		{ID: "2", Title: "Building REST APIs", Slug: "building-rest-apis", Published: true},
	}
	json.NewEncoder(w).Encode(articles)
}

// createArticle creates a new article
// @Summary Create article
// @Description Create a new blog article
// @Tags articles
// @Param body body CreateArticleRequest true "Article data"
// @Success 201 {object} Article
// @Failure 400 {object} APIResponse
func createArticle(w http.ResponseWriter, r *http.Request) {
	var req CreateArticleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(APIResponse{Success: false, Error: err.Error()})
		return
	}

	article := Article{
		ID:        "new-article-id",
		Title:     req.Title,
		Content:   req.Content,
		Tags:      req.Tags,
		AuthorID:  req.AuthorID,
		CreatedAt: time.Now(),
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(article)
}

// getArticle returns an article by slug
// @Summary Get article
// @Description Get an article by its slug
// @Tags articles
// @Param slug path string true "Article slug"
// @Success 200 {object} Article
// @Failure 404 {object} APIResponse
func getArticle(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	article := Article{
		ID:        "1",
		Title:     "Sample Article",
		Slug:      slug,
		Content:   "Article content here...",
		Published: true,
		CreatedAt: time.Now(),
	}
	json.NewEncoder(w).Encode(article)
}

// updateArticle updates an article
// @Summary Update article
// @Description Update an existing article
// @Tags articles
// @Param slug path string true "Article slug"
// @Param body body CreateArticleRequest true "Updated article data"
// @Success 200 {object} Article
// @Failure 400 {object} APIResponse
// @Failure 404 {object} APIResponse
func updateArticle(w http.ResponseWriter, r *http.Request) {
	var req CreateArticleRequest
	json.NewDecoder(r.Body).Decode(&req)

	article := Article{
		ID:        "1",
		Title:     req.Title,
		Slug:      chi.URLParam(r, "slug"),
		Content:   req.Content,
		UpdatedAt: time.Now(),
	}
	json.NewEncoder(w).Encode(article)
}

// deleteArticle deletes an article
// @Summary Delete article
// @Description Delete an article by slug
// @Tags articles
// @Param slug path string true "Article slug"
// @Success 204
// @Failure 404 {object} APIResponse
func deleteArticle(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// publishArticle publishes an article
// @Summary Publish article
// @Description Publish a draft article
// @Tags articles
// @Param slug path string true "Article slug"
// @Success 200 {object} Article
// @Failure 404 {object} APIResponse
func publishArticle(w http.ResponseWriter, r *http.Request) {
	article := Article{
		Slug:        chi.URLParam(r, "slug"),
		Published:   true,
		PublishedAt: time.Now(),
	}
	json.NewEncoder(w).Encode(article)
}

// getFeaturedArticles returns featured articles
// @Summary Get featured articles
// @Description Get list of featured articles
// @Tags articles
// @Success 200 {array} Article
func getFeaturedArticles(w http.ResponseWriter, r *http.Request) {
	articles := []Article{
		{ID: "1", Title: "Featured Article", Slug: "featured", Published: true},
	}
	json.NewEncoder(w).Encode(articles)
}

// searchArticles searches for articles
// @Summary Search articles
// @Description Search articles by query
// @Tags articles
// @Param q query string true "Search query"
// @Success 200 {object} SearchResult
func searchArticles(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	result := SearchResult{
		Query: query,
		Total: 0,
	}
	json.NewEncoder(w).Encode(result)
}

// getArticleComments returns comments for an article
// @Summary Get article comments
// @Description Get all comments for an article
// @Tags comments
// @Param slug path string true "Article slug"
// @Success 200 {array} Comment
func getArticleComments(w http.ResponseWriter, r *http.Request) {
	comments := []Comment{
		{ID: "1", ArticleID: "1", Content: "Great article!"},
	}
	json.NewEncoder(w).Encode(comments)
}

// createComment creates a comment on an article
// @Summary Create comment
// @Description Create a new comment on an article
// @Tags comments
// @Param slug path string true "Article slug"
// @Param body body CreateCommentRequest true "Comment data"
// @Success 201 {object} Comment
// @Failure 400 {object} APIResponse
func createComment(w http.ResponseWriter, r *http.Request) {
	var req CreateCommentRequest
	json.NewDecoder(r.Body).Decode(&req)

	comment := Comment{
		ID:        "new-comment-id",
		ArticleID: chi.URLParam(r, "slug"),
		Content:   req.Content,
		AuthorID:  req.AuthorID,
		CreatedAt: time.Now(),
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(comment)
}

// listAuthors returns all authors
// @Summary List authors
// @Description Get list of all authors
// @Tags authors
// @Success 200 {array} Author
func listAuthors(w http.ResponseWriter, r *http.Request) {
	authors := []Author{
		{ID: "1", Name: "John Writer", Email: "john@example.com"},
	}
	json.NewEncoder(w).Encode(authors)
}

// getAuthor returns an author by ID
// @Summary Get author
// @Description Get an author by their ID
// @Tags authors
// @Param id path string true "Author ID"
// @Success 200 {object} Author
// @Failure 404 {object} APIResponse
func getAuthor(w http.ResponseWriter, r *http.Request) {
	author := Author{
		ID:        chi.URLParam(r, "id"),
		Name:      "John Writer",
		Email:     "john@example.com",
		CreatedAt: time.Now(),
	}
	json.NewEncoder(w).Encode(author)
}

// getAuthorArticles returns articles by an author
// @Summary Get author's articles
// @Description Get all articles written by an author
// @Tags authors
// @Param id path string true "Author ID"
// @Success 200 {array} Article
func getAuthorArticles(w http.ResponseWriter, r *http.Request) {
	articles := []Article{
		{ID: "1", Title: "Article by Author", AuthorID: chi.URLParam(r, "id")},
	}
	json.NewEncoder(w).Encode(articles)
}

// listTags returns all tags
// @Summary List tags
// @Description Get list of all tags
// @Tags tags
// @Success 200 {array} Tag
func listTags(w http.ResponseWriter, r *http.Request) {
	tags := []Tag{
		{ID: "1", Name: "Go", Slug: "go", ArticleCount: 10},
		{ID: "2", Name: "API", Slug: "api", ArticleCount: 5},
	}
	json.NewEncoder(w).Encode(tags)
}

// getTag returns a tag by slug
// @Summary Get tag
// @Description Get a tag by its slug
// @Tags tags
// @Param slug path string true "Tag slug"
// @Success 200 {object} Tag
// @Failure 404 {object} APIResponse
func getTag(w http.ResponseWriter, r *http.Request) {
	tag := Tag{
		ID:           "1",
		Name:         "Go",
		Slug:         chi.URLParam(r, "slug"),
		ArticleCount: 10,
	}
	json.NewEncoder(w).Encode(tag)
}

// getTagArticles returns articles with a specific tag
// @Summary Get tag's articles
// @Description Get all articles with a specific tag
// @Tags tags
// @Param slug path string true "Tag slug"
// @Success 200 {array} Article
func getTagArticles(w http.ResponseWriter, r *http.Request) {
	articles := []Article{
		{ID: "1", Title: "Tagged Article", Tags: []string{chi.URLParam(r, "slug")}},
	}
	json.NewEncoder(w).Encode(articles)
}

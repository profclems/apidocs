package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// Book represents a book in the library
type Book struct {
	ID          string    `json:"id"`
	ISBN        string    `json:"isbn"`
	Title       string    `json:"title"`
	Author      string    `json:"author"`
	Publisher   string    `json:"publisher,omitempty"`
	PublishYear int       `json:"publish_year,omitempty"`
	Genre       string    `json:"genre"`
	Pages       int       `json:"pages,omitempty"`
	Available   bool      `json:"available"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateBookRequest is the request for adding a book
type CreateBookRequest struct {
	ISBN        string `json:"isbn"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Publisher   string `json:"publisher,omitempty"`
	PublishYear int    `json:"publish_year,omitempty"`
	Genre       string `json:"genre"`
	Pages       int    `json:"pages,omitempty"`
}

// Member represents a library member
type Member struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	MembershipID string    `json:"membership_id"`
	JoinedAt     time.Time `json:"joined_at"`
	Active       bool      `json:"active"`
}

// Loan represents a book loan
type Loan struct {
	ID         string     `json:"id"`
	BookID     string     `json:"book_id"`
	MemberID   string     `json:"member_id"`
	BorrowedAt time.Time  `json:"borrowed_at"`
	DueDate    time.Time  `json:"due_date"`
	ReturnedAt *time.Time `json:"returned_at,omitempty"`
	Status     string     `json:"status"`
}

// CreateLoanRequest is the request for borrowing a book
type CreateLoanRequest struct {
	BookID   string `json:"book_id"`
	MemberID string `json:"member_id"`
	Days     int    `json:"days"`
}

// Stats represents library statistics
type Stats struct {
	TotalBooks     int `json:"total_books"`
	AvailableBooks int `json:"available_books"`
	TotalMembers   int `json:"total_members"`
	ActiveLoans    int `json:"active_loans"`
	OverdueLoans   int `json:"overdue_loans"`
}

// Response wraps API responses
type Response struct {
	Success bool   `json:"success"`
	Data    any    `json:"data,omitempty"`
	Message string `json:"message,omitempty"`
}

func main() {
	mux := http.NewServeMux()

	// Health and stats
	mux.HandleFunc("/health", handleHealth)
	mux.HandleFunc("/api/stats", handleStats)

	// Books endpoints
	mux.HandleFunc("/api/books", handleBooks)
	mux.HandleFunc("/api/books/", handleBook)
	mux.HandleFunc("/api/books/search", handleBookSearch)

	// Members endpoints
	mux.HandleFunc("/api/members", handleMembers)
	mux.HandleFunc("/api/members/", handleMember)

	// Loans endpoints
	mux.HandleFunc("/api/loans", handleLoans)
	mux.HandleFunc("/api/loans/", handleLoan)

	http.ListenAndServe(":8080", mux)
}

// handleHealth returns API health status
// @Summary Health check
// @Tags system
// @Success 200 {object} map[string]string
func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// handleStats returns library statistics
// @Summary Get library statistics
// @Tags system
// @Success 200 {object} Stats
func handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	stats := Stats{
		TotalBooks:     1000,
		AvailableBooks: 850,
		TotalMembers:   500,
		ActiveLoans:    150,
		OverdueLoans:   10,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

// handleBooks handles /api/books requests
func handleBooks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodGet:
		// @Summary List all books
		// @Description Get a list of all books in the library
		// @Tags books
		// @Param genre query string false "Filter by genre"
		// @Param available query bool false "Filter by availability"
		// @Success 200 {array} Book
		listBooks(w, r)

	case http.MethodPost:
		// @Summary Add a new book
		// @Description Add a new book to the library
		// @Tags books
		// @Param body body CreateBookRequest true "Book data"
		// @Success 201 {object} Book
		// @Failure 400 {object} Response
		createBook(w, r)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func listBooks(w http.ResponseWriter, r *http.Request) {
	books := []Book{
		{ID: "1", ISBN: "978-0-13-468599-1", Title: "The Go Programming Language", Author: "Donovan & Kernighan", Genre: "programming", Available: true},
		{ID: "2", ISBN: "978-1-59327-584-6", Title: "The Linux Command Line", Author: "William Shotts", Genre: "technology", Available: true},
	}
	json.NewEncoder(w).Encode(books)
}

func createBook(w http.ResponseWriter, r *http.Request) {
	var req CreateBookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(Response{Success: false, Message: "Invalid request body"})
		return
	}

	book := Book{
		ID:          "new-book-id",
		ISBN:        req.ISBN,
		Title:       req.Title,
		Author:      req.Author,
		Publisher:   req.Publisher,
		PublishYear: req.PublishYear,
		Genre:       req.Genre,
		Pages:       req.Pages,
		Available:   true,
		CreatedAt:   time.Now(),
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(book)
}

// handleBook handles /api/books/{id} requests
func handleBook(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := strings.TrimPrefix(r.URL.Path, "/api/books/")

	switch r.Method {
	case http.MethodGet:
		// @Summary Get a book by ID
		// @Description Get details of a specific book
		// @Tags books
		// @Param id path string true "Book ID"
		// @Success 200 {object} Book
		// @Failure 404 {object} Response
		getBook(w, r, id)

	case http.MethodPut:
		// @Summary Update a book
		// @Description Update details of a book
		// @Tags books
		// @Param id path string true "Book ID"
		// @Param body body CreateBookRequest true "Updated book data"
		// @Success 200 {object} Book
		// @Failure 400 {object} Response
		// @Failure 404 {object} Response
		updateBook(w, r, id)

	case http.MethodDelete:
		// @Summary Remove a book
		// @Description Remove a book from the library
		// @Tags books
		// @Param id path string true "Book ID"
		// @Success 204
		// @Failure 404 {object} Response
		deleteBook(w, r, id)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func getBook(w http.ResponseWriter, r *http.Request, id string) {
	book := Book{
		ID:        id,
		ISBN:      "978-0-13-468599-1",
		Title:     "Sample Book",
		Author:    "Sample Author",
		Available: true,
		CreatedAt: time.Now(),
	}
	json.NewEncoder(w).Encode(book)
}

func updateBook(w http.ResponseWriter, r *http.Request, id string) {
	var req CreateBookRequest
	json.NewDecoder(r.Body).Decode(&req)

	book := Book{
		ID:     id,
		Title:  req.Title,
		Author: req.Author,
	}
	json.NewEncoder(w).Encode(book)
}

func deleteBook(w http.ResponseWriter, r *http.Request, id string) {
	w.WriteHeader(http.StatusNoContent)
}

// handleBookSearch handles /api/books/search
// @Summary Search books
// @Description Search for books by title or author
// @Tags books
// @Param q query string true "Search query"
// @Success 200 {array} Book
func handleBookSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	books := []Book{}
	json.NewEncoder(w).Encode(books)
}

// handleMembers handles /api/members requests
func handleMembers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodGet:
		// @Summary List all members
		// @Description Get a list of all library members
		// @Tags members
		// @Success 200 {array} Member
		members := []Member{
			{ID: "1", Name: "John Doe", Email: "john@example.com", MembershipID: "MEM001", Active: true},
		}
		json.NewEncoder(w).Encode(members)

	case http.MethodPost:
		// @Summary Register a new member
		// @Description Register a new library member
		// @Tags members
		// @Success 201 {object} Member
		member := Member{
			ID:           "new-member-id",
			MembershipID: "MEM002",
			JoinedAt:     time.Now(),
			Active:       true,
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(member)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleMember handles /api/members/{id} requests
func handleMember(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := strings.TrimPrefix(r.URL.Path, "/api/members/")

	switch r.Method {
	case http.MethodGet:
		// @Summary Get a member by ID
		// @Description Get details of a specific member
		// @Tags members
		// @Param id path string true "Member ID"
		// @Success 200 {object} Member
		// @Failure 404 {object} Response
		member := Member{
			ID:           id,
			Name:         "John Doe",
			Email:        "john@example.com",
			MembershipID: "MEM001",
			JoinedAt:     time.Now(),
			Active:       true,
		}
		json.NewEncoder(w).Encode(member)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleLoans handles /api/loans requests
func handleLoans(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	switch r.Method {
	case http.MethodGet:
		// @Summary List all loans
		// @Description Get a list of all book loans
		// @Tags loans
		// @Param status query string false "Filter by status (active, returned, overdue)"
		// @Success 200 {array} Loan
		loans := []Loan{
			{ID: "1", BookID: "1", MemberID: "1", Status: "active", BorrowedAt: time.Now()},
		}
		json.NewEncoder(w).Encode(loans)

	case http.MethodPost:
		// @Summary Create a new loan
		// @Description Borrow a book
		// @Tags loans
		// @Param body body CreateLoanRequest true "Loan data"
		// @Success 201 {object} Loan
		// @Failure 400 {object} Response
		var req CreateLoanRequest
		json.NewDecoder(r.Body).Decode(&req)

		loan := Loan{
			ID:         "new-loan-id",
			BookID:     req.BookID,
			MemberID:   req.MemberID,
			BorrowedAt: time.Now(),
			DueDate:    time.Now().AddDate(0, 0, req.Days),
			Status:     "active",
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(loan)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleLoan handles /api/loans/{id} requests
func handleLoan(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := strings.TrimPrefix(r.URL.Path, "/api/loans/")

	// Check for return action
	if strings.HasSuffix(id, "/return") {
		id = strings.TrimSuffix(id, "/return")
		if r.Method == http.MethodPost {
			// @Summary Return a book
			// @Description Mark a loan as returned
			// @Tags loans
			// @Param id path string true "Loan ID"
			// @Success 200 {object} Loan
			returnedAt := time.Now()
			loan := Loan{
				ID:         id,
				ReturnedAt: &returnedAt,
				Status:     "returned",
			}
			json.NewEncoder(w).Encode(loan)
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		// @Summary Get a loan by ID
		// @Description Get details of a specific loan
		// @Tags loans
		// @Param id path string true "Loan ID"
		// @Success 200 {object} Loan
		// @Failure 404 {object} Response
		loan := Loan{
			ID:         id,
			BookID:     "1",
			MemberID:   "1",
			BorrowedAt: time.Now(),
			Status:     "active",
		}
		json.NewEncoder(w).Encode(loan)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

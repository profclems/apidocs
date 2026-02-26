package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Product represents a product in the catalog
type Product struct {
	ID          string    `json:"id"`
	Name        string    `json:"name" validate:"required"`
	Description string    `json:"description,omitempty"`
	Price       float64   `json:"price" validate:"required,min=0"`
	Currency    string    `json:"currency"`
	Category    string    `json:"category"`
	InStock     bool      `json:"in_stock"`
	Quantity    int       `json:"quantity"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateProductRequest is the request for creating a product
type CreateProductRequest struct {
	Name        string  `json:"name" binding:"required"`
	Description string  `json:"description"`
	Price       float64 `json:"price" binding:"required,min=0"`
	Currency    string  `json:"currency"`
	Category    string  `json:"category" binding:"required"`
	Quantity    int     `json:"quantity"`
}

// OrderStatus represents the status of an order
type OrderStatus string

// Order status enum values
const (
	OrderStatusPending    OrderStatus = "pending"
	OrderStatusProcessing OrderStatus = "processing"
	OrderStatusShipped    OrderStatus = "shipped"
	OrderStatusDelivered  OrderStatus = "delivered"
	OrderStatusCancelled  OrderStatus = "cancelled"
)

// Order represents a customer order
type Order struct {
	ID         string      `json:"id"`
	CustomerID string      `json:"customer_id"`
	Items      []OrderItem `json:"items"`
	Total      float64     `json:"total"`
	Status     OrderStatus `json:"status"`
	CreatedAt  time.Time   `json:"created_at"`
}

// OrderItem represents an item in an order
type OrderItem struct {
	ProductID string  `json:"product_id"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"`
}

// CreateOrderRequest is the request for creating an order
type CreateOrderRequest struct {
	CustomerID string      `json:"customer_id" binding:"required"`
	Items      []OrderItem `json:"items" binding:"required,min=1"`
}

// Customer represents a customer
type Customer struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone,omitempty"`
	Address   Address   `json:"address,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Address represents a physical address
type Address struct {
	Street  string `json:"street"`
	City    string `json:"city"`
	State   string `json:"state"`
	Country string `json:"country"`
	ZipCode string `json:"zip_code"`
}

// PaginatedResponse wraps paginated data
type PaginatedResponse struct {
	Data       any `json:"data"`
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

// APIError represents an API error
type APIError struct {
	Message string `json:"message"`
	Code    int    `json:"code"`
	Field   string `json:"field,omitempty"`
}

func main() {
	r := gin.Default()

	// Health
	r.GET("/health", healthCheck)

	// Products API
	products := r.Group("/api/products")
	{
		products.GET("", listProducts)
		products.POST("", createProduct)
		products.GET("/:id", getProduct)
		products.PUT("/:id", updateProduct)
		products.DELETE("/:id", deleteProduct)
		products.GET("/category/:category", getProductsByCategory)
	}

	// Orders API
	orders := r.Group("/api/orders")
	{
		orders.GET("", listOrders)
		orders.POST("", createOrder)
		orders.GET("/:id", getOrder)
		orders.PATCH("/:id/status", updateOrderStatus)
		orders.POST("/:id/cancel", cancelOrder)
	}

	// Customers API
	customers := r.Group("/api/customers")
	{
		customers.GET("/:id", getCustomer)
		customers.GET("/:id/orders", getCustomerOrders)
	}

	r.Run(":8080")
}

// healthCheck returns API health status
// @Summary Health check
// @Tags system
// @Success 200 {object} map[string]string
func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// listProducts returns all products
// @Summary List products
// @Description Get paginated list of products
// @Tags products
// @Param page query int false "Page number"
// @Param per_page query int false "Items per page"
// @Param category query string false "Filter by category"
// @Success 200 {object} PaginatedResponse
func listProducts(c *gin.Context) {
	products := []Product{
		{ID: "1", Name: "Laptop", Price: 999.99, Category: "electronics", InStock: true},
		{ID: "2", Name: "Headphones", Price: 149.99, Category: "electronics", InStock: true},
	}

	c.JSON(http.StatusOK, PaginatedResponse{
		Data:       products,
		Page:       1,
		PerPage:    10,
		Total:      2,
		TotalPages: 1,
	})
}

// createProduct creates a new product
// @Summary Create product
// @Description Create a new product in the catalog
// @Tags products
// @Param body body CreateProductRequest true "Product data"
// @Success 201 {object} Product
// @Failure 400 {object} APIError
func createProduct(c *gin.Context) {
	var req CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, APIError{Message: err.Error(), Code: 400})
		return
	}

	product := Product{
		ID:          "new-product-id",
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		Currency:    req.Currency,
		Category:    req.Category,
		Quantity:    req.Quantity,
		InStock:     req.Quantity > 0,
		CreatedAt:   time.Now(),
	}

	c.JSON(http.StatusCreated, product)
}

// getProduct returns a product by ID
// @Summary Get product
// @Description Get a product by its ID
// @Tags products
// @Param id path string true "Product ID"
// @Success 200 {object} Product
// @Failure 404 {object} APIError
func getProduct(c *gin.Context) {
	product := Product{
		ID:        c.Param("id"),
		Name:      "Sample Product",
		Price:     99.99,
		InStock:   true,
		CreatedAt: time.Now(),
	}
	c.JSON(http.StatusOK, product)
}

// updateProduct updates a product
// @Summary Update product
// @Description Update an existing product
// @Tags products
// @Param id path string true "Product ID"
// @Param body body CreateProductRequest true "Updated product data"
// @Success 200 {object} Product
// @Failure 400 {object} APIError
// @Failure 404 {object} APIError
func updateProduct(c *gin.Context) {
	var req CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, APIError{Message: err.Error(), Code: 400})
		return
	}

	product := Product{
		ID:    c.Param("id"),
		Name:  req.Name,
		Price: req.Price,
	}
	c.JSON(http.StatusOK, product)
}

// deleteProduct deletes a product
// @Summary Delete product
// @Description Delete a product from the catalog
// @Tags products
// @Param id path string true "Product ID"
// @Success 204
// @Failure 404 {object} APIError
func deleteProduct(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// getProductsByCategory returns products by category
// @Summary Get products by category
// @Description Get all products in a specific category
// @Tags products
// @Param category path string true "Category name"
// @Success 200 {array} Product
func getProductsByCategory(c *gin.Context) {
	products := []Product{
		{ID: "1", Name: "Product 1", Category: c.Param("category")},
	}
	c.JSON(http.StatusOK, products)
}

// listOrders returns all orders
// @Summary List orders
// @Description Get paginated list of orders
// @Tags orders
// @Success 200 {object} PaginatedResponse
func listOrders(c *gin.Context) {
	orders := []Order{
		{ID: "1", CustomerID: "cust-1", Total: 199.99, Status: "pending"},
	}
	c.JSON(http.StatusOK, PaginatedResponse{Data: orders, Page: 1, PerPage: 10, Total: 1})
}

// createOrder creates a new order
// @Summary Create order
// @Description Create a new order
// @Tags orders
// @Param body body CreateOrderRequest true "Order data"
// @Success 201 {object} Order
// @Failure 400 {object} APIError
func createOrder(c *gin.Context) {
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, APIError{Message: err.Error(), Code: 400})
		return
	}

	order := Order{
		ID:         "new-order-id",
		CustomerID: req.CustomerID,
		Items:      req.Items,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}
	c.JSON(http.StatusCreated, order)
}

// getOrder returns an order by ID
// @Summary Get order
// @Description Get an order by its ID
// @Tags orders
// @Param id path string true "Order ID"
// @Success 200 {object} Order
// @Failure 404 {object} APIError
func getOrder(c *gin.Context) {
	order := Order{
		ID:        c.Param("id"),
		Status:    "pending",
		CreatedAt: time.Now(),
	}
	c.JSON(http.StatusOK, order)
}

// updateOrderStatus updates order status
// @Summary Update order status
// @Description Update the status of an order
// @Tags orders
// @Param id path string true "Order ID"
// @Success 200 {object} Order
func updateOrderStatus(c *gin.Context) {
	order := Order{ID: c.Param("id"), Status: "shipped"}
	c.JSON(http.StatusOK, order)
}

// cancelOrder cancels an order
// @Summary Cancel order
// @Description Cancel an existing order
// @Tags orders
// @Param id path string true "Order ID"
// @Success 200 {object} Order
// @Failure 400 {object} APIError
func cancelOrder(c *gin.Context) {
	order := Order{ID: c.Param("id"), Status: "cancelled"}
	c.JSON(http.StatusOK, order)
}

// getCustomer returns a customer by ID
// @Summary Get customer
// @Description Get a customer by their ID
// @Tags customers
// @Param id path string true "Customer ID"
// @Success 200 {object} Customer
// @Failure 404 {object} APIError
func getCustomer(c *gin.Context) {
	customer := Customer{
		ID:        c.Param("id"),
		Email:     "customer@example.com",
		Name:      "John Customer",
		CreatedAt: time.Now(),
	}
	c.JSON(http.StatusOK, customer)
}

// getCustomerOrders returns orders for a customer
// @Summary Get customer orders
// @Description Get all orders for a specific customer
// @Tags customers
// @Param id path string true "Customer ID"
// @Success 200 {array} Order
func getCustomerOrders(c *gin.Context) {
	orders := []Order{
		{ID: "1", CustomerID: c.Param("id"), Status: "delivered"},
	}
	c.JSON(http.StatusOK, orders)
}

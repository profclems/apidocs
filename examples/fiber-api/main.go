package main

import (
	"time"

	"github.com/gofiber/fiber/v2"
)

// User represents a user in the system
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email" validate:"required,email"`
	Name      string    `json:"name" validate:"required,min=2,max=100"`
	Role      string    `json:"role" validate:"oneof=admin user guest"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// CreateUserRequest is the request body for creating a user
type CreateUserRequest struct {
	Email string `json:"email" validate:"required,email"`
	Name  string `json:"name" validate:"required"`
	Role  string `json:"role,omitempty"`
}

// UpdateUserRequest is the request body for updating a user
type UpdateUserRequest struct {
	Email string `json:"email,omitempty" validate:"omitempty,email"`
	Name  string `json:"name,omitempty"`
	Role  string `json:"role,omitempty"`
}

// UserListResponse is the response for listing users
type UserListResponse struct {
	Users []User `json:"users"`
	Total int    `json:"total"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details any    `json:"details,omitempty"`
}

// Task represents a task assigned to a user
type Task struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Status      string    `json:"status"`
	UserID      string    `json:"user_id"`
	DueDate     time.Time `json:"due_date,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateTaskRequest is the request body for creating a task
type CreateTaskRequest struct {
	Title       string `json:"title" validate:"required"`
	Description string `json:"description,omitempty"`
	UserID      string `json:"user_id" validate:"required"`
	DueDate     string `json:"due_date,omitempty"`
}

func main() {
	app := fiber.New()

	// Health check
	app.Get("/health", healthCheck)

	// User routes
	api := app.Group("/api/v1")

	// @Tags users
	api.Get("/users", listUsers)
	api.Post("/users", createUser)
	api.Get("/users/:id", getUser)
	api.Put("/users/:id", updateUser)
	api.Delete("/users/:id", deleteUser)

	// Task routes
	// @Tags tasks
	api.Get("/users/:id/tasks", getUserTasks)
	api.Post("/tasks", createTask)
	api.Get("/tasks/:id", getTask)
	api.Patch("/tasks/:id/status", updateTaskStatus)

	app.Listen(":3000")
}

// healthCheck returns the health status of the service
// @Summary Health check endpoint
// @Description Returns the health status of the API
// @Tags system
// @Success 200 {object} map[string]string
func healthCheck(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

// listUsers returns a paginated list of users
// @Summary List all users
// @Description Get a paginated list of users
// @Tags users
// @Param page query int false "Page number"
// @Param limit query int false "Items per page"
// @Success 200 {object} UserListResponse
func listUsers(c *fiber.Ctx) error {
	// Mock implementation
	users := []User{
		{ID: "1", Email: "john@example.com", Name: "John Doe", Role: "admin"},
		{ID: "2", Email: "jane@example.com", Name: "Jane Smith", Role: "user"},
	}

	return c.JSON(UserListResponse{
		Users: users,
		Total: len(users),
		Page:  1,
		Limit: 10,
	})
}

// createUser creates a new user
// @Summary Create a new user
// @Description Create a new user with the provided details
// @Tags users
// @Param body body CreateUserRequest true "User data"
// @Success 201 {object} User
// @Failure 400 {object} ErrorResponse
func createUser(c *fiber.Ctx) error {
	var req CreateUserRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(ErrorResponse{Error: "Invalid request body"})
	}

	user := User{
		ID:        "new-id",
		Email:     req.Email,
		Name:      req.Name,
		Role:      req.Role,
		CreatedAt: time.Now(),
	}

	return c.Status(201).JSON(user)
}

// getUser returns a user by ID
// @Summary Get user by ID
// @Description Get a specific user by their ID
// @Tags users
// @Param id path string true "User ID"
// @Success 200 {object} User
// @Failure 404 {object} ErrorResponse
func getUser(c *fiber.Ctx) error {
	id := c.Params("id")

	user := User{
		ID:        id,
		Email:     "user@example.com",
		Name:      "Example User",
		Role:      "user",
		CreatedAt: time.Now(),
	}

	return c.JSON(user)
}

// updateUser updates an existing user
// @Summary Update a user
// @Description Update an existing user's details
// @Tags users
// @Param id path string true "User ID"
// @Param body body UpdateUserRequest true "Updated user data"
// @Success 200 {object} User
// @Failure 400 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
func updateUser(c *fiber.Ctx) error {
	id := c.Params("id")

	var req UpdateUserRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(ErrorResponse{Error: "Invalid request body"})
	}

	user := User{
		ID:        id,
		Email:     req.Email,
		Name:      req.Name,
		Role:      req.Role,
		UpdatedAt: time.Now(),
	}

	return c.JSON(user)
}

// deleteUser deletes a user by ID
// @Summary Delete a user
// @Description Delete a user by their ID
// @Tags users
// @Param id path string true "User ID"
// @Success 204
// @Failure 404 {object} ErrorResponse
func deleteUser(c *fiber.Ctx) error {
	return c.SendStatus(204)
}

// getUserTasks returns all tasks for a user
// @Summary Get user's tasks
// @Description Get all tasks assigned to a specific user
// @Tags tasks
// @Param id path string true "User ID"
// @Success 200 {array} Task
func getUserTasks(c *fiber.Ctx) error {
	tasks := []Task{
		{ID: "1", Title: "Complete project", Status: "in_progress", UserID: c.Params("id")},
	}
	return c.JSON(tasks)
}

// createTask creates a new task
// @Summary Create a task
// @Description Create a new task
// @Tags tasks
// @Param body body CreateTaskRequest true "Task data"
// @Success 201 {object} Task
// @Failure 400 {object} ErrorResponse
func createTask(c *fiber.Ctx) error {
	var req CreateTaskRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(400).JSON(ErrorResponse{Error: "Invalid request body"})
	}

	task := Task{
		ID:          "new-task-id",
		Title:       req.Title,
		Description: req.Description,
		Status:      "pending",
		UserID:      req.UserID,
		CreatedAt:   time.Now(),
	}

	return c.Status(201).JSON(task)
}

// getTask returns a task by ID
// @Summary Get task by ID
// @Description Get a specific task by its ID
// @Tags tasks
// @Param id path string true "Task ID"
// @Success 200 {object} Task
// @Failure 404 {object} ErrorResponse
func getTask(c *fiber.Ctx) error {
	task := Task{
		ID:        c.Params("id"),
		Title:     "Sample Task",
		Status:    "pending",
		CreatedAt: time.Now(),
	}
	return c.JSON(task)
}

// updateTaskStatus updates the status of a task
// @Summary Update task status
// @Description Update the status of a task
// @Tags tasks
// @Param id path string true "Task ID"
// @Success 200 {object} Task
func updateTaskStatus(c *fiber.Ctx) error {
	task := Task{
		ID:     c.Params("id"),
		Status: "completed",
	}
	return c.JSON(task)
}

---
title: Getting Started
description: Learn how to get started with the E-Commerce API
order: 1
---

# Getting Started with the E-Commerce API

Welcome to the E-Commerce API! This guide will help you get up and running quickly.

## Prerequisites

Before you begin, make sure you have:

- An API key (contact support@example.com to get one)
- Basic understanding of REST APIs
- A tool for making HTTP requests (curl, Postman, etc.)

## Base URL

All API requests should be made to:

```
https://api.example.com/v1
```

## Authentication

Include your API key in the `Authorization` header:

```bash
curl -H "Authorization: Bearer YOUR_API_KEY" \
  https://api.example.com/v1/products
```

## Quick Example

Here's a quick example to list all products:

```bash
curl -X GET "https://api.example.com/v1/api/products" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -H "Content-Type: application/json"
```

Response:

```json
{
  "data": [
    {
      "id": "prod_123",
      "name": "Laptop",
      "price": 999.99,
      "category": "electronics",
      "in_stock": true
    }
  ],
  "page": 1,
  "per_page": 10,
  "total": 1,
  "total_pages": 1
}
```

## Next Steps

- [Authentication Guide](/guides/authentication) - Learn about authentication methods
- [Error Handling](/guides/errors) - Understand error responses
- [API Reference](/api-reference) - Explore all available endpoints

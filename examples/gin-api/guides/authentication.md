---
title: Authentication
description: How to authenticate with the E-Commerce API
order: 2
---

# Authentication

The E-Commerce API uses API keys to authenticate requests. You can view and manage your API keys in the Dashboard.

## API Keys

Your API keys carry many privileges, so be sure to keep them secure! Do not share your secret API keys in publicly accessible areas such as GitHub, client-side code, and so forth.

### Types of API Keys

| Key Type | Description | Use Case |
|----------|-------------|----------|
| **Live** | For production use | Real transactions |
| **Test** | For development | Testing without real data |

## Making Authenticated Requests

Include your API key in the `Authorization` header using the Bearer scheme:

```bash
Authorization: Bearer sk_live_your_api_key_here
```

### Example Request

```bash
curl https://api.example.com/v1/api/products \
  -H "Authorization: Bearer sk_live_51234567890"
```

### Example with POST

```bash
curl https://api.example.com/v1/api/products \
  -H "Authorization: Bearer sk_live_51234567890" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "New Product",
    "price": 29.99,
    "category": "electronics",
    "description": "A great product",
    "currency": "USD",
    "quantity": 100
  }'
```

## Error Responses

### 401 Unauthorized

If your API key is invalid or missing:

```json
{
  "message": "Invalid API key provided",
  "code": 401
}
```

### 403 Forbidden

If your API key doesn't have permission for the requested resource:

```json
{
  "message": "You do not have permission to access this resource",
  "code": 403
}
```

## Best Practices

1. **Never expose your API keys** in client-side code or public repositories
2. **Use environment variables** to store API keys in your applications
3. **Rotate keys regularly** if you suspect they may have been compromised
4. **Use test keys** during development to avoid affecting production data

## Rate Limiting

API requests are rate limited to:

- **100 requests per minute** for test keys
- **1000 requests per minute** for live keys

When you exceed the rate limit, you'll receive a `429 Too Many Requests` response.

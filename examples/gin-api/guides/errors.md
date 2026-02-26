---
title: Error Handling
description: Understanding API error responses and how to handle them
order: 3
---

# Error Handling

The E-Commerce API uses conventional HTTP response codes to indicate the success or failure of an API request.

## HTTP Status Codes

| Code | Description |
|------|-------------|
| `200` | OK - Request succeeded |
| `201` | Created - Resource was created |
| `204` | No Content - Request succeeded, no content to return |
| `400` | Bad Request - Invalid request parameters |
| `401` | Unauthorized - Invalid or missing API key |
| `403` | Forbidden - Insufficient permissions |
| `404` | Not Found - Resource doesn't exist |
| `429` | Too Many Requests - Rate limit exceeded |
| `500` | Internal Server Error - Something went wrong on our end |

## Error Response Format

All errors return a JSON object with the following structure:

```json
{
  "message": "A human-readable error message",
  "code": 400,
  "field": "email"  // Optional: the field that caused the error
}
```

## Common Errors

### Validation Errors (400)

When request validation fails:

```json
{
  "message": "Price must be greater than 0",
  "code": 400,
  "field": "price"
}
```

### Resource Not Found (404)

When the requested resource doesn't exist:

```json
{
  "message": "Product not found",
  "code": 404
}
```

### Order Cannot Be Cancelled (400)

When trying to cancel an order that's already shipped:

```json
{
  "message": "Cannot cancel order that has already been shipped",
  "code": 400,
  "field": "status"
}
```

## Handling Errors in Code

### JavaScript/TypeScript

```javascript
async function createProduct(data) {
  try {
    const response = await fetch('/api/products', {
      method: 'POST',
      headers: {
        'Authorization': `Bearer ${apiKey}`,
        'Content-Type': 'application/json'
      },
      body: JSON.stringify(data)
    });

    if (!response.ok) {
      const error = await response.json();
      throw new Error(error.message);
    }

    return await response.json();
  } catch (error) {
    console.error('Failed to create product:', error.message);
    throw error;
  }
}
```

### Go

```go
resp, err := http.Post(url, "application/json", body)
if err != nil {
    return nil, err
}
defer resp.Body.Close()

if resp.StatusCode >= 400 {
    var apiError APIError
    json.NewDecoder(resp.Body).Decode(&apiError)
    return nil, fmt.Errorf("API error: %s", apiError.Message)
}
```

### Python

```python
import requests

def create_product(data):
    response = requests.post(
        'https://api.example.com/v1/api/products',
        json=data,
        headers={'Authorization': f'Bearer {api_key}'}
    )

    if not response.ok:
        error = response.json()
        raise Exception(f"API Error: {error['message']}")

    return response.json()
```

## Retry Strategy

For transient errors (5xx status codes), we recommend implementing exponential backoff:

1. Wait 1 second, then retry
2. Wait 2 seconds, then retry
3. Wait 4 seconds, then retry
4. Give up after 3 retries

```javascript
async function fetchWithRetry(url, options, maxRetries = 3) {
  for (let i = 0; i < maxRetries; i++) {
    const response = await fetch(url, options);

    if (response.status < 500) {
      return response;
    }

    await new Promise(r => setTimeout(r, Math.pow(2, i) * 1000));
  }

  throw new Error('Max retries exceeded');
}
```

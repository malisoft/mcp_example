# Step 4 — Users CRUD (API)

Endpoints:
- `GET /api/users`
- `POST /api/users`
- `GET /api/users/{id}`
- `PUT /api/users/{id}`
- `DELETE /api/users/{id}`

Create example:

```bash
curl -X POST http://127.0.0.1:8787/api/users \
  -H "Content-Type: application/json" \
  -d '{"name":"Ana","email":"ana@demo.com"}'
```

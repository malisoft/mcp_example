# Step 3 — SQLite Migrations

Migrations live in `migrations/` and are applied automatically on startup.

Ejemplo (`001_create_users.sql`):

```sql
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  email TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
```

The backend creates a `migrations` table to track applied scripts.

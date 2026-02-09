import fs from "node:fs";
import path from "node:path";
import { Database } from "bun:sqlite";
import { runMigrations } from "./migrations";

export type User = {
  id: number;
  name: string;
  email: string;
  created_at: string;
};

export function initDb(dbPath: string, migrationsDir: string) {
  const absolutePath = path.resolve(dbPath);
  fs.mkdirSync(path.dirname(absolutePath), { recursive: true });
  const db = new Database(absolutePath);
  runMigrations(db, migrationsDir);
  return db;
}

export function listUsers(db: Database): User[] {
  return db
    .prepare("SELECT id, name, email, created_at FROM users ORDER BY id DESC")
    .all() as User[];
}

export function getUser(db: Database, id: number): User | null {
  const row = db
    .prepare("SELECT id, name, email, created_at FROM users WHERE id = ?")
    .get(id) as User | undefined;
  return row ?? null;
}

export function createUser(db: Database, data: { name: string; email: string }) {
  const result = db
    .prepare("INSERT INTO users (name, email) VALUES (?, ?)")
    .run(data.name, data.email);
  return getUser(db, Number(result.lastInsertRowid));
}

export function updateUser(
  db: Database,
  id: number,
  data: { name: string; email: string }
) {
  db
    .prepare("UPDATE users SET name = ?, email = ? WHERE id = ?")
    .run(data.name, data.email, id);
  return getUser(db, id);
}

export function deleteUser(db: Database, id: number) {
  db.prepare("DELETE FROM users WHERE id = ?").run(id);
}

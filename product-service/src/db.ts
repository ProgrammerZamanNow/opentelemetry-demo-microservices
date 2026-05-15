import postgres from "postgres";

const connectionString =
  process.env.DATABASE_URL ?? "postgres://demo:demo@localhost:5432/productdb";

export const sql = postgres(connectionString, {
  max: 10,
  idle_timeout: 20,
});

export async function migrate() {
  await sql`
    CREATE TABLE IF NOT EXISTS products (
      id SERIAL PRIMARY KEY,
      name VARCHAR(255) NOT NULL,
      description TEXT,
      price NUMERIC(12, 2) NOT NULL,
      stock INTEGER NOT NULL DEFAULT 0,
      created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    )
  `;

  const count = await sql<{ count: string }[]>`SELECT COUNT(*) FROM products`;
  if (count[0].count === "0") {
    await sql`
      INSERT INTO products (name, description, price, stock) VALUES
      ('Laptop', 'High-end developer laptop', 25000000, 10),
      ('Mechanical Keyboard', '75% layout, hot-swappable', 1500000, 50),
      ('Monitor 4K', '27-inch 4K display', 5500000, 20)
    `;
  }
}

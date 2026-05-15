import pg from "pg";

const { Pool } = pg;

export const pool = new Pool({
  connectionString:
    process.env.DATABASE_URL ??
    "postgres://demo:demo@localhost:5432/notificationdb",
});

export async function migrate() {
  await pool.query(`
    CREATE TABLE IF NOT EXISTS notifications (
      id SERIAL PRIMARY KEY,
      recipient VARCHAR(255) NOT NULL,
      channel VARCHAR(50) NOT NULL,
      subject VARCHAR(255) NOT NULL,
      message TEXT NOT NULL,
      reference_id VARCHAR(100),
      status VARCHAR(50) NOT NULL DEFAULT 'SENT',
      created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    )
  `);
}

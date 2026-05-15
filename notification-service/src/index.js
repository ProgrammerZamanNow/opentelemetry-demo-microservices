import express from "express";
import { pool, migrate } from "./db.js";

const PORT = Number(process.env.PORT ?? 3001);

await migrate();

const app = express();
app.use(express.json());

app.get("/health", (_req, res) => {
  res.json({ status: "ok" });
});

app.get("/notifications", async (_req, res) => {
  const { rows } = await pool.query(
    "SELECT * FROM notifications ORDER BY id DESC LIMIT 100",
  );
  res.json(rows);
});

app.get("/notifications/:id", async (req, res) => {
  const id = Number(req.params.id);
  const { rows } = await pool.query(
    "SELECT * FROM notifications WHERE id = $1",
    [id],
  );
  if (rows.length === 0) {
    return res.status(404).json({ error: "Notification not found" });
  }
  res.json(rows[0]);
});

app.post("/notifications", async (req, res) => {
  const { recipient, channel, subject, message, reference_id } = req.body ?? {};

  if (!recipient || !channel || !subject || !message) {
    return res.status(400).json({
      error: "recipient, channel, subject and message are required",
    });
  }

  const { rows } = await pool.query(
    `INSERT INTO notifications (recipient, channel, subject, message, reference_id)
     VALUES ($1, $2, $3, $4, $5)
     RETURNING *`,
    [recipient, channel, subject, message, reference_id ?? null],
  );

  console.log(
    `[notification] -> ${channel} to ${recipient}: ${subject} (ref=${reference_id ?? "-"})`,
  );

  res.status(201).json(rows[0]);
});

app.use((err, _req, res, _next) => {
  console.error(err);
  res.status(500).json({ error: "Internal server error", detail: String(err) });
});

app.listen(PORT, () => {
  console.log(`notification-service listening on http://localhost:${PORT}`);
});

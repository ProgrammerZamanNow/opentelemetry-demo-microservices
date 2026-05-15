import { sql, migrate } from "./db";

await migrate();

type Product = {
  id: number;
  name: string;
  description: string | null;
  price: string;
  stock: number;
  created_at: string;
};

const PORT = Number(process.env.PORT ?? 3000);

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const server = Bun.serve({
  port: PORT,
  async fetch(req) {
    const url = new URL(req.url);
    const { pathname } = url;
    const method = req.method;

    try {
      if (method === "GET" && pathname === "/health") {
        return json({ status: "ok" });
      }

      if (method === "GET" && pathname === "/products") {
        const rows = await sql<Product[]>`SELECT * FROM products ORDER BY id`;
        return json(rows);
      }

      const idMatch = pathname.match(/^\/products\/(\d+)$/);
      if (method === "GET" && idMatch) {
        const id = Number(idMatch[1]);
        const rows = await sql<Product[]>`SELECT * FROM products WHERE id = ${id}`;
        if (rows.length === 0) return json({ error: "Product not found" }, 404);
        return json(rows[0]);
      }

      if (method === "POST" && pathname === "/products") {
        const body = (await req.json()) as Partial<Product>;
        const rows = await sql<Product[]>`
          INSERT INTO products (name, description, price, stock)
          VALUES (${body.name ?? ""}, ${body.description ?? null}, ${body.price ?? 0}, ${body.stock ?? 0})
          RETURNING *
        `;
        return json(rows[0], 201);
      }

      const reserveMatch = pathname.match(/^\/products\/(\d+)\/reserve$/);
      if (method === "POST" && reserveMatch) {
        const id = Number(reserveMatch[1]);
        const body = (await req.json()) as { quantity: number };
        const quantity = Number(body.quantity ?? 0);

        if (quantity <= 0) return json({ error: "Invalid quantity" }, 400);

        const rows = await sql<Product[]>`
          UPDATE products
          SET stock = stock - ${quantity}
          WHERE id = ${id} AND stock >= ${quantity}
          RETURNING *
        `;

        if (rows.length === 0) {
          return json({ error: "Insufficient stock or product not found" }, 409);
        }
        return json(rows[0]);
      }

      return json({ error: "Not found" }, 404);
    } catch (err) {
      console.error(err);
      return json({ error: "Internal server error", detail: String(err) }, 500);
    }
  },
});

console.log(`product-service listening on http://localhost:${server.port}`);

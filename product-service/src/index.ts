import "./tracing";
import {
  context,
  propagation,
  SpanKind,
  SpanStatusCode,
  trace,
} from "@opentelemetry/api";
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
const tracer = trace.getTracer("product-service");

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

async function dbSpan<T>(name: string, fn: () => Promise<T>): Promise<T> {
  return tracer.startActiveSpan(
    name,
    { kind: SpanKind.CLIENT, attributes: { "db.system": "postgresql" } },
    async (span) => {
      try {
        return await fn();
      } catch (err) {
        span.recordException(err as Error);
        span.setStatus({ code: SpanStatusCode.ERROR });
        throw err;
      } finally {
        span.end();
      }
    },
  );
}

async function handle(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const { pathname } = url;
  const method = req.method;

  if (method === "GET" && pathname === "/health") {
    return json({ status: "ok" });
  }

  if (method === "GET" && pathname === "/products") {
    const rows = await dbSpan(
      "SELECT products",
      () => sql<Product[]>`SELECT * FROM products ORDER BY id`,
    );
    return json(rows);
  }

  const idMatch = pathname.match(/^\/products\/(\d+)$/);
  if (method === "GET" && idMatch) {
    const id = Number(idMatch[1]);
    const rows = await dbSpan(
      "SELECT product",
      () => sql<Product[]>`SELECT * FROM products WHERE id = ${id}`,
    );
    if (rows.length === 0) return json({ error: "Product not found" }, 404);
    return json(rows[0]);
  }

  if (method === "POST" && pathname === "/products") {
    const body = (await req.json()) as Partial<Product>;
    const rows = await dbSpan(
      "INSERT product",
      () => sql<Product[]>`
        INSERT INTO products (name, description, price, stock)
        VALUES (${body.name ?? ""}, ${body.description ?? null}, ${body.price ?? 0}, ${body.stock ?? 0})
        RETURNING *
      `,
    );
    return json(rows[0], 201);
  }

  const reserveMatch = pathname.match(/^\/products\/(\d+)\/reserve$/);
  if (method === "POST" && reserveMatch) {
    const id = Number(reserveMatch[1]);
    const body = (await req.json()) as { quantity: number };
    const quantity = Number(body.quantity ?? 0);

    if (quantity <= 0) return json({ error: "Invalid quantity" }, 400);

    const rows = await dbSpan(
      "UPDATE product stock",
      () => sql<Product[]>`
        UPDATE products
        SET stock = stock - ${quantity}
        WHERE id = ${id} AND stock >= ${quantity}
        RETURNING *
      `,
    );

    if (rows.length === 0) {
      return json({ error: "Insufficient stock or product not found" }, 409);
    }
    return json(rows[0]);
  }

  return json({ error: "Not found" }, 404);
}

const server = Bun.serve({
  port: PORT,
  async fetch(req) {
    const url = new URL(req.url);
    const headers: Record<string, string> = {};
    req.headers.forEach((v, k) => {
      headers[k] = v;
    });
    const parentCtx = propagation.extract(context.active(), headers);

    return context.with(parentCtx, () =>
      tracer.startActiveSpan(
        `${req.method} ${url.pathname}`,
        {
          kind: SpanKind.SERVER,
          attributes: {
            "http.request.method": req.method,
            "url.path": url.pathname,
            "http.route": url.pathname,
          },
        },
        async (span) => {
          try {
            const res = await handle(req);
            span.setAttribute("http.response.status_code", res.status);
            if (res.status >= 500) {
              span.setStatus({ code: SpanStatusCode.ERROR });
            }
            return res;
          } catch (err) {
            span.recordException(err as Error);
            span.setStatus({ code: SpanStatusCode.ERROR });
            console.error(err);
            return json({ error: "Internal server error" }, 500);
          } finally {
            span.end();
          }
        },
      ),
    );
  },
});

console.log(`product-service listening on http://localhost:${server.port}`);

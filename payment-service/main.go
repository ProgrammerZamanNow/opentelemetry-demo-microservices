package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
)

type Payment struct {
	ID        int64     `json:"id"`
	OrderID   int64     `json:"order_id"`
	Customer  string    `json:"customer"`
	Amount    float64   `json:"amount"`
	Method    string    `json:"method"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type PaymentRequest struct {
	OrderID  int64   `json:"order_id"`
	Customer string  `json:"customer"`
	Amount   float64 `json:"amount"`
	Method   string  `json:"method"`
}

type App struct {
	db                  *pgxpool.Pool
	notificationBaseURL string
	httpClient          *http.Client
}

func main() {
	port := getenv("PORT", "8081")
	dbURL := getenv("DATABASE_URL", "postgres://demo:demo@localhost:5432/paymentdb?sslmode=disable")
	notifURL := getenv("NOTIFICATION_SERVICE_URL", "http://localhost:3001")

	ctx := context.Background()
	otelShutdown, err := setupOTelSDK(ctx)
	if err != nil {
		log.Fatalf("setup otel: %v", err)
	}
	defer func() {
		_ = otelShutdown(context.Background())
	}()

	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		log.Fatalf("parse db url: %v", err)
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	if err := migrate(pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	app := &App{
		db:                  pool,
		notificationBaseURL: notifURL,
		httpClient: &http.Client{
			Timeout:   5 * time.Second,
			Transport: otelhttp.NewTransport(http.DefaultTransport),
		},
	}

	mux := http.NewServeMux()
	mux.Handle("/health", otelhttp.NewHandler(http.HandlerFunc(app.handleHealth), "GET /health"))
	mux.Handle("/payments", otelhttp.NewHandler(http.HandlerFunc(app.handlePayments), "/payments"))
	mux.Handle("/payments/", otelhttp.NewHandler(http.HandlerFunc(app.handlePaymentByID), "/payments/{id}"))

	addr := ":" + port
	log.Printf("payment-service listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func migrate(pool *pgxpool.Pool) error {
	_, err := pool.Exec(context.Background(), `
		CREATE TABLE IF NOT EXISTS payments (
			id          BIGSERIAL PRIMARY KEY,
			order_id    BIGINT NOT NULL,
			customer    VARCHAR(255) NOT NULL,
			amount      NUMERIC(14, 2) NOT NULL,
			method      VARCHAR(50) NOT NULL,
			status      VARCHAR(50) NOT NULL,
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	return err
}

func (a *App) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) handlePayments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.createPayment(w, r)
	case http.MethodGet:
		a.listPayments(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *App) handlePaymentByID(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/payments/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	row := a.db.QueryRow(r.Context(),
		`SELECT id, order_id, customer, amount, method, status, created_at FROM payments WHERE id = $1`,
		id)

	var p Payment
	if err := row.Scan(&p.ID, &p.OrderID, &p.Customer, &p.Amount, &p.Method, &p.Status, &p.CreatedAt); err != nil {
		http.Error(w, "payment not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *App) listPayments(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(),
		`SELECT id, order_id, customer, amount, method, status, created_at FROM payments ORDER BY id DESC LIMIT 100`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	out := []Payment{}
	for rows.Next() {
		var p Payment
		if err := rows.Scan(&p.ID, &p.OrderID, &p.Customer, &p.Amount, &p.Method, &p.Status, &p.CreatedAt); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		out = append(out, p)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) createPayment(w http.ResponseWriter, r *http.Request) {
	var req PaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if req.OrderID == 0 || req.Amount <= 0 || req.Customer == "" {
		http.Error(w, "order_id, customer, amount required", http.StatusBadRequest)
		return
	}
	if req.Method == "" {
		req.Method = "CARD"
	}

	status := "SUCCESS"
	if req.Amount > 100_000_000 {
		status = "FAILED"
	}

	var p Payment
	err := a.db.QueryRow(r.Context(),
		`INSERT INTO payments (order_id, customer, amount, method, status)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, order_id, customer, amount, method, status, created_at`,
		req.OrderID, req.Customer, req.Amount, req.Method, status,
	).Scan(&p.ID, &p.OrderID, &p.Customer, &p.Amount, &p.Method, &p.Status, &p.CreatedAt)

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Fire-and-forget notification: copy trace context onto a background context
	// so the work survives the request returning (per OTel Go docs guidance on
	// propagating context to detached goroutines).
	notifCtx := trace.ContextWithSpanContext(context.Background(), trace.SpanContextFromContext(r.Context()))
	go a.sendNotification(notifCtx, p)

	writeJSON(w, http.StatusCreated, p)
}

func (a *App) sendNotification(ctx context.Context, p Payment) {
	subject := fmt.Sprintf("Payment %s for order #%d", p.Status, p.OrderID)
	message := fmt.Sprintf("Your payment of %.2f via %s has %s.", p.Amount, p.Method, strings.ToLower(p.Status))

	payload := map[string]any{
		"recipient":    p.Customer,
		"channel":      "EMAIL",
		"subject":      subject,
		"message":      message,
		"reference_id": fmt.Sprintf("payment-%d", p.ID),
	}

	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.notificationBaseURL+"/notifications", bytes.NewReader(body))
	if err != nil {
		log.Printf("notification request build failed: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		log.Printf("notification dispatch failed: %v", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Printf("notification non-2xx: %d", resp.StatusCode)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

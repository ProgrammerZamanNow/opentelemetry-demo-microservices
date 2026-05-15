package main

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// setupOTelSDK configures the OpenTelemetry SDK following the official Go docs:
// https://opentelemetry.io/docs/languages/go/getting-started/
//
// Endpoint / protocol / service name are read from standard OTEL_* env vars
// by the OTLP exporter and resource.Default(). Caller must invoke the returned
// shutdown function before program exit to flush pending spans.
func setupOTelSDK(ctx context.Context) (shutdown func(context.Context) error, err error) {
	// W3C TraceContext + Baggage propagators so traceparent/baggage headers
	// are extracted from incoming requests and injected into outgoing ones.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("otlp http exporter: %w", err)
	}

	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(getenv("OTEL_SERVICE_NAME", "payment-service")),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("build resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)

	return tp.Shutdown, nil
}

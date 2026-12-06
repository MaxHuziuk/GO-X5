package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

type LoggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *LoggingResponseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func requestLoggingMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		wrapped := func(w http.ResponseWriter, r *http.Request) {
			loggingW := &LoggingResponseWriter{
				ResponseWriter: w,
				status:         http.StatusOK,
			}

			startTime := time.Now()
			next.ServeHTTP(loggingW, r)
			duration := time.Since(startTime)
			logger.Info("request completed", slog.String("method", r.Method), slog.String("path", r.URL.Path),
				slog.Duration("duration", duration), slog.Int("status", loggingW.status), slog.String("request_id", middleware.GetReqID(r.Context())))
		}
		return http.HandlerFunc(wrapped)
	}
}

func recoveryMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		wrapped := func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				cause := recover()
				if cause == nil {
					return
				}
				logger.Error("panic during HTTP request", "panic", cause, "request_id", middleware.GetReqID(r.Context()))
				writeError(w, errRequestPanic)
			}()
			next.ServeHTTP(w, r)
		}
		return http.HandlerFunc(wrapped)
	}
}

func requestDeadlineMiddleware(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

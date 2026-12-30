package trace

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"sync/atomic"
)

type ctxKeyTraceID int

// TraceIDKey is the key that holds the unique request ID in a request context.
const TraceIDKey ctxKeyTraceID = 0

var prefix = makePrefix()

var sequence atomic.Uint64

func makePrefix() string {
	hostname, err := os.Hostname()
	if hostname == "" || err != nil {
		hostname = "localhost"
	}
	return hostname + "/" + rand.Text()[:10]
}

// GetTraceID returns a request ID from the given context if one is present.
// Returns the empty string if a request ID cannot be found.
func GetTraceID(ctx context.Context) string {
	if ctx != nil {
		value, _ := ctx.Value(TraceIDKey).(string)
		return value
	}
	return ""
}

// NextRequestID generates the next request ID in the sequence.
func NextRequestID() uint64 {
	return sequence.Add(1)
}

func GenerateTraceID() string {
	return fmt.Sprintf("%s-%06d", prefix, NextRequestID())
}

// AttachTraceIDToContext attaches a generated trace ID to the current context.
func AttachTraceIDToContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, TraceIDKey, GenerateTraceID())
}

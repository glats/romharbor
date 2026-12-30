package trace

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetTraceID(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want string
	}{
		{name: "empty context", ctx: context.Background(), want: ""},
		{name: "value of another type", ctx: context.WithValue(context.Background(), TraceIDKey, 42), want: ""},
		{name: "string value", ctx: context.WithValue(context.Background(), TraceIDKey, "abc"), want: "abc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, GetTraceID(tt.ctx))
		})
	}
}

func TestAttachTraceIDToContext(t *testing.T) {
	first := GetTraceID(AttachTraceIDToContext(context.Background()))
	second := GetTraceID(AttachTraceIDToContext(context.Background()))

	assert.True(t, len(first) > len(prefix))
	assert.Contains(t, first, prefix)
	assert.NotEqual(t, first, second)
}

func TestGenerateTraceIDFormat(t *testing.T) {
	next := NextRequestID()

	assert.Equal(t, fmt.Sprintf("%s-%06d", prefix, next+1), GenerateTraceID())
}

func TestNextRequestIDIncrements(t *testing.T) {
	first := NextRequestID()

	assert.Equal(t, first+1, NextRequestID())
}

package decorator

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"strings"

	"app.ddd/internal/common/trace"
)

func generateActionName(value any) string {
	if value == nil {
		return "unknown"
	}
	t := reflect.TypeOf(value)
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if name := t.Name(); name != "" {
		return name
	}
	return t.String()
}

func emitAction(ctx context.Context, kind, action string, value any, completed bool) {
	message := "Executing " + kind
	if completed {
		message = strings.ToUpper(kind[:1]) + kind[1:] + " executed successfully"
	}
	slog.DebugContext(ctx, message,
		"traceId", trace.GetTraceID(ctx),
		kind, action,
		kind+"_body", fmt.Sprintf("%#v", value),
	)
}

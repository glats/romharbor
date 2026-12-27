package dlarchiveapi

import (
	"context"
	"net/http"
)

func WithHeaders(values map[string]string) ClientOption {
	return WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
		for name, value := range values {
			req.Header.Set(name, value)
		}
		return nil
	})
}

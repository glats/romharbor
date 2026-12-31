package web

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCatalogRenderBuffersTemplateErrorsBeforeWritingHeaders(t *testing.T) {
	tmpl := template.Must(template.New("catalog.html").Parse(`{{.MissingField}}`))
	h := &Handler{catalogPages: tmpl}
	rec := httptest.NewRecorder()

	h.catalogRender(rec, http.StatusOK, catalogPageData{Title: "Broken"})

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, genericErrorMessage+"\n", rec.Body.String())
}

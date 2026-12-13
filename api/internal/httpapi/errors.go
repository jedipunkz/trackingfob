package httpapi

import (
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// APIError is the error response body defined in docs/design.md 4.4:
// {"error": {"code": "string", "message": "string"}}.
type APIError struct {
	status int
	Body   ErrorBody `json:"error"`
}

// ErrorBody is the content of the "error" field.
type ErrorBody struct {
	Code    string   `json:"code" doc:"Machine-readable error code" example:"service_unavailable"`
	Message string   `json:"message" doc:"Human-readable error message" example:"database unavailable"`
	Details []string `json:"details,omitempty" doc:"Validation error details"`
}

func (e *APIError) Error() string  { return e.Body.Message }
func (e *APIError) GetStatus() int { return e.status }

// NewError builds an APIError. It replaces huma's default RFC 7807 error.
func NewError(status int, msg string, errs ...error) huma.StatusError {
	e := &APIError{
		status: status,
		Body:   ErrorBody{Code: codeFor(status), Message: msg},
	}
	for _, err := range errs {
		if err != nil {
			e.Body.Details = append(e.Body.Details, err.Error())
		}
	}
	return e
}

// codeFor converts an HTTP status to a snake_case code, e.g. 503 -> "service_unavailable".
func codeFor(status int) string {
	text := http.StatusText(status)
	if text == "" {
		return "error"
	}
	text = strings.ToLower(text)
	text = strings.NewReplacer(" ", "_", "-", "_", "'", "").Replace(text)
	return text
}

func init() {
	huma.NewError = NewError
}

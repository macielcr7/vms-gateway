package middleware

import "net/http"

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details []any  `json:"details,omitempty"`
}

type HTTPError struct {
	Status  int
	Code    string
	Message string
	Details []any
	Headers map[string]string
}

type JSONHandler func(r *http.Request) (int, any, *HTTPError)

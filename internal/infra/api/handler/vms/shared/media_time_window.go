package shared

import (
	"net/http"
	"net/url"
	"regexp"

	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

// The generated binder validates calendar dates but also accepts date-only
// strings. Require the complete RFC3339 representation with an explicit zone.
var mediaTimestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

func ValidateMediaWindowQuery(query url.Values) *middleware.HTTPError {
	for _, key := range []string{"from", "to"} {
		if values, ok := query[key]; ok && (len(values) != 1 || !mediaTimestamp.MatchString(values[0])) {
			return &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: key + " must be one RFC3339 timestamp with a time zone"}
		}
	}
	return nil
}

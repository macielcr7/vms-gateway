package recordingschedules

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	schedule "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/recording_schedule"
)

func TestCoverageHidesIncompleteResults(t *testing.T) {
	t0 := time.Now().UTC()
	report := schedule.CoverageReport{Items: []schedule.Observation{{CameraID: 12, State: "pending"}, {CameraID: 13, State: "gap", Gaps: []schedule.Gap{{Start: t0, End: t0.Add(time.Minute)}}}}}
	data, err := json.Marshal(coverageResponse(report))
	if err != nil || strings.Contains(string(data), "observed_at") || !strings.Contains(string(data), `"gaps":[]`) || !strings.Contains(string(data), `"gaps":[{`) {
		t.Fatal(string(data), err)
	}
	report.Truncated = true
	report.NextPageToken = "YQ"
	res := coverageResponse(report)
	if !res.Truncated || res.Items == nil || len(res.Items) != 0 || res.NextPageToken != nil {
		t.Fatal(res)
	}
}

func TestCoveragePagination(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query url.Values
		size  uint32
		token string
		bad   bool
	}{
		{name: "legacy", query: url.Values{}},
		{name: "first page", query: url.Values{"page_size": {"1"}}, size: 1},
		{name: "last allowed size", query: url.Values{"page_size": {"500"}, "page_token": {"Y3Vyc29yLTE"}}, size: 500, token: "Y3Vyc29yLTE"},
		{name: "maximum token", query: url.Values{"page_size": {"1"}, "page_token": {strings.Repeat("A", 256)}}, size: 1, token: strings.Repeat("A", 256)},
		{name: "empty size", query: url.Values{"page_size": {""}}, bad: true},
		{name: "zero size", query: url.Values{"page_size": {"0"}}, bad: true},
		{name: "negative size", query: url.Values{"page_size": {"-1"}}, bad: true},
		{name: "above size", query: url.Values{"page_size": {"501"}}, bad: true},
		{name: "overflow", query: url.Values{"page_size": {"4294967296"}}, bad: true},
		{name: "duplicate size", query: url.Values{"page_size": {"1", "2"}}, bad: true},
		{name: "token without size", query: url.Values{"page_token": {"YQ"}}, bad: true},
		{name: "empty token", query: url.Values{"page_size": {"1"}, "page_token": {""}}, bad: true},
		{name: "duplicate token", query: url.Values{"page_size": {"1"}, "page_token": {"YQ", "Yg"}}, bad: true},
		{name: "padding", query: url.Values{"page_size": {"1"}, "page_token": {"YQ=="}}, bad: true},
		{name: "invalid alphabet", query: url.Values{"page_size": {"1"}, "page_token": {"++"}}, bad: true},
		{name: "invalid length", query: url.Values{"page_size": {"1"}, "page_token": {"A"}}, bad: true},
		{name: "noncanonical encoding", query: url.Values{"page_size": {"1"}, "page_token": {"YR"}}, bad: true},
		{name: "newline", query: url.Values{"page_size": {"1"}, "page_token": {"YQ\n"}}, bad: true},
		{name: "token too long", query: url.Values{"page_size": {"1"}, "page_token": {strings.Repeat("A", 257)}}, bad: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size, token, err := coveragePagination(tc.query)
			if tc.bad {
				if err == nil || err.Status != http.StatusBadRequest {
					t.Fatalf("size=%d token=%q error=%v", size, token, err)
				}
			} else if err != nil || size != tc.size || token != tc.token {
				t.Fatalf("size=%d token=%q error=%v", size, token, err)
			}
		})
	}
}

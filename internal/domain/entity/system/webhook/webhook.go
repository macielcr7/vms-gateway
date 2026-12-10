package webhook

import (
	"net/url"
	"strings"
	"time"

	alertentity "github.com/macielcr7/vms-gateway/internal/domain/entity/system/alert"
)

type EndpointStatus string

const (
	EndpointStatusActive   EndpointStatus = "active"
	EndpointStatusInactive EndpointStatus = "inactive"
)

type DeliveryScope string

const (
	DeliveryScopeManaged     DeliveryScope = "managed"
	DeliveryScopeEnvironment DeliveryScope = "environment"
)

type DeliveryStatus string

const (
	DeliveryStatusSuccess DeliveryStatus = "success"
	DeliveryStatusFailed  DeliveryStatus = "failed"
)

type TestMode string

const (
	TestModeManual      TestMode = "manual"
	TestModeAlertOpened TestMode = "alert_opened"
)

type Endpoint struct {
	ID                      uint64
	Name                    string
	Description             *string
	URL                     string
	Status                  EndpointStatus
	MinSeverity             alertentity.Severity
	TimeoutSeconds          uint32
	RetryMaxAttempts        uint32
	RetryBackoffSeconds     uint32
	HasBearerToken          bool
	HasSecret               bool
	LastDeliveryStatus      *DeliveryStatus
	LastDeliveryAttemptedAt *time.Time
	LastErrorMessage        *string
	SuccessCount24h         uint32
	FailedCount24h          uint32
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

type Delivery struct {
	ID                  uint64
	EndpointID          *uint64
	EndpointName        string
	EndpointURL         string
	EndpointScope       DeliveryScope
	AlertID             uint64
	WebhookEvent        string
	Status              DeliveryStatus
	HTTPStatus          *uint32
	DurationMs          uint32
	ErrorMessage        *string
	RetryOfDeliveryID   *uint64
	AttemptNumber       uint32
	MaxAttempts         uint32
	RetryBackoffSeconds uint32
	NextAttemptAt       *time.Time
	AttemptedAt         time.Time
	CreatedAt           time.Time
}

type EndpointInput struct {
	Name                string
	Description         *string
	URL                 string
	Status              EndpointStatus
	MinSeverity         alertentity.Severity
	TimeoutSeconds      uint32
	RetryMaxAttempts    uint32
	RetryBackoffSeconds uint32
	BearerToken         *string
	ClearBearerToken    bool
	Secret              *string
	ClearSecret         bool
}

type TestInput struct {
	Mode     TestMode
	Severity alertentity.Severity
	Title    string
	Message  string
	Source   string
}

func (s EndpointStatus) IsValid() bool {
	switch s {
	case EndpointStatusActive, EndpointStatusInactive:
		return true
	default:
		return false
	}
}

func (s DeliveryScope) IsValid() bool {
	switch s {
	case DeliveryScopeManaged, DeliveryScopeEnvironment:
		return true
	default:
		return false
	}
}

func (s DeliveryStatus) IsValid() bool {
	switch s {
	case DeliveryStatusSuccess, DeliveryStatusFailed:
		return true
	default:
		return false
	}
}

func (s TestMode) IsValid() bool {
	switch s {
	case TestModeManual, TestModeAlertOpened:
		return true
	default:
		return false
	}
}

func (in EndpointInput) Normalize() EndpointInput {
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	if in.RetryBackoffSeconds == 0 {
		in.RetryBackoffSeconds = 5
	}
	if in.Description != nil {
		value := strings.TrimSpace(*in.Description)
		if value == "" {
			in.Description = nil
		} else {
			in.Description = &value
		}
	}
	if in.BearerToken != nil {
		value := strings.TrimSpace(*in.BearerToken)
		if value == "" {
			in.BearerToken = nil
		} else {
			in.BearerToken = &value
		}
	}
	if in.Secret != nil {
		value := strings.TrimSpace(*in.Secret)
		if value == "" {
			in.Secret = nil
		} else {
			in.Secret = &value
		}
	}
	return in
}

func (in EndpointInput) IsValid() bool {
	parsed, err := url.ParseRequestURI(in.URL)
	return in.Name != "" &&
		in.Status.IsValid() &&
		in.MinSeverity.IsValid() &&
		in.TimeoutSeconds >= 1 &&
		in.TimeoutSeconds <= 30 &&
		in.RetryMaxAttempts <= 5 &&
		in.RetryBackoffSeconds >= 1 &&
		in.RetryBackoffSeconds <= 300 &&
		err == nil &&
		parsed != nil &&
		parsed.Scheme != "" &&
		parsed.Host != ""
}

func (in TestInput) Normalize() TestInput {
	in.Mode = TestMode(strings.TrimSpace(strings.ToLower(string(in.Mode))))
	if in.Mode == "" {
		in.Mode = TestModeManual
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	in.Source = strings.TrimSpace(in.Source)
	if in.Mode == TestModeAlertOpened {
		if in.Title == "" {
			in.Title = "Teste manual de webhook"
		}
		if in.Message == "" {
			in.Message = "Evento sintético disparado manualmente a partir do VMS."
		}
		if in.Source == "" {
			in.Source = "vms-admin-ui"
		}
	}
	return in
}

func (in TestInput) IsValid() bool {
	switch in.Mode {
	case TestModeManual:
		return true
	case TestModeAlertOpened:
		return in.Severity.IsValid() && in.Title != "" && in.Message != "" && in.Source != ""
	default:
		return false
	}
}

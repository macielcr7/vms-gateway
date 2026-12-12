package camera

import (
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type Camera struct {
	ID                      uint64
	DvrID                   uint64       `valid:"required"`
	DvrName                 string       `valid:"-"`
	Channel                 uint32       `valid:"range(0|2147483647)"`
	Name                    string       `valid:"required,stringlength(1|100)"`
	Description             string       `valid:"stringlength(0|255)"`
	Model                   string       `valid:"stringlength(0|100)"`
	StreamType              StreamType   `valid:"in(main|sub)"`
	Status                  CameraStatus `valid:"in(active|inactive|error|offline)"`
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

func NewCamera(dvrID uint64, name string) (*Camera, error) {
	c := &Camera{
		DvrID:  dvrID,
		Name:   name,
		Status: CameraStatusActive,
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Camera) normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.Description = strings.TrimSpace(c.Description)
	c.Model = strings.TrimSpace(c.Model)

	st := strings.ToLower(strings.TrimSpace(string(c.StreamType)))
	c.StreamType = StreamType(st)
	if c.StreamType == "" || c.StreamType == StreamTypeUnspecified {
		c.StreamType = StreamTypeMain
	}

	s := strings.ToLower(strings.TrimSpace(string(c.Status)))
	c.Status = CameraStatus(s)
	if c.Status == "" || c.Status == CameraStatusUnspecified {
		c.Status = CameraStatusActive
	}
}

func (c *Camera) Validate() error {
	if c == nil {
		return errors.New("camera is nil")
	}
	c.normalize()
	if err := (validation.Govalidator{}).ValidateStruct(c); err != nil {
		return err
	}
	return nil
}

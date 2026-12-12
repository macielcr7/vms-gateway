package dvr

import (
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/validation"
)

type Dvr struct {
	ID              uint64
	Name            string `valid:"required,stringlength(1|100)"`
	Description     string `valid:"stringlength(0|255)"`
	CondominiumID   uint64
	CondominiumName string    `valid:"-"`
	IPAddress       string    `valid:"required,ip,stringlength(1|45)"`
	Port            uint32    `valid:"range(1|65535)"`
	Username        string    `valid:"required,stringlength(1|50)"`
	Password        string    `valid:"stringlength(0|100)"`
	Manufacturer    string    `valid:"required,stringlength(1|50)"`
	Model           string    `valid:"stringlength(0|100)"`
	FirmwareVersion string    `valid:"stringlength(0|50)"`
	SerialNumber    string    `valid:"stringlength(0|100)"`
	Status          DvrStatus `valid:"in(active|inactive|error|offline)"`
	MaxChannels     uint32    `valid:"range(1|2147483647)"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func NewDvr(name, ipAddress, username, manufacturer string) (*Dvr, error) {
	d := &Dvr{
		Name:         name,
		IPAddress:    ipAddress,
		Username:     username,
		Manufacturer: manufacturer,
		Status:       DvrStatusActive,
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Dvr) normalize() {
	d.Name = strings.TrimSpace(d.Name)
	d.Description = strings.TrimSpace(d.Description)
	d.IPAddress = strings.TrimSpace(d.IPAddress)
	d.Username = strings.TrimSpace(d.Username)
	d.Password = strings.TrimSpace(d.Password)
	d.Manufacturer = NormalizeManufacturer(d.Manufacturer)
	d.Model = strings.TrimSpace(d.Model)
	d.FirmwareVersion = strings.TrimSpace(d.FirmwareVersion)
	d.SerialNumber = strings.TrimSpace(d.SerialNumber)

	if d.Port == 0 {
		d.Port = 37777
	}
	if d.MaxChannels == 0 {
		d.MaxChannels = 32
	}

	s := strings.ToLower(strings.TrimSpace(string(d.Status)))
	d.Status = DvrStatus(s)
	if d.Status == "" || d.Status == DvrStatusUnspecified {
		d.Status = DvrStatusActive
	}
}

func (d *Dvr) Validate() error {
	if d == nil {
		return errors.New("dvr is nil")
	}
	d.normalize()
	if err := (validation.Govalidator{}).ValidateStruct(d); err != nil {
		return err
	}
	if err := ValidateManufacturer(d.Manufacturer); err != nil {
		return err
	}
	return nil
}

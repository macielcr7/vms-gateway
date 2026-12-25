package dvr

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/catalog/dvr"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	bulkoperationjobsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/bulk_operation_jobs"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type dvrCreateRequestDTO struct {
	Name            string  `json:"name" valid:"required,stringlength(1|100)"`
	Description     *string `json:"description,omitempty" valid:"optional,stringlength(0|255)"`
	CondominiumID   *int64  `json:"condominium_id,omitempty"`
	IPAddress       string  `json:"ip_address" valid:"required,ip,stringlength(1|45)"`
	Port            *int    `json:"port,omitempty"`
	Username        string  `json:"username" valid:"required,stringlength(1|50)"`
	Password        *string `json:"password,omitempty" valid:"optional,stringlength(0|100)"`
	Manufacturer    string  `json:"manufacturer" valid:"required,stringlength(1|50)"`
	Model           *string `json:"model,omitempty" valid:"optional,stringlength(0|100)"`
	FirmwareVersion *string `json:"firmware_version,omitempty" valid:"optional,stringlength(0|50)"`
	SerialNumber    *string `json:"serial_number,omitempty" valid:"optional,stringlength(0|100)"`
	Status          string  `json:"status,omitempty" valid:"optional,in(active|inactive|error|offline)"`
	MaxChannels     *int    `json:"max_channels,omitempty"`
}

type dvrImportJobRequestDTO struct {
	SourceName *string              `json:"source_name,omitempty"`
	Rows       []dvrImportJobRowDTO `json:"rows"`
}

type dvrImportJobRowDTO struct {
	RowNumber int64                    `json:"row_number"`
	Data      openapi.DvrCreateRequest `json:"data"`
}

func (r *dvrCreateRequestDTO) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.IPAddress = strings.TrimSpace(r.IPAddress)
	r.Username = strings.TrimSpace(r.Username)
	r.Manufacturer = dvr.NormalizeManufacturer(r.Manufacturer)
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))

	if r.Description != nil {
		*r.Description = strings.TrimSpace(*r.Description)
	}
	if r.Model != nil {
		*r.Model = strings.TrimSpace(*r.Model)
	}
	if r.FirmwareVersion != nil {
		*r.FirmwareVersion = strings.TrimSpace(*r.FirmwareVersion)
	}
	if r.SerialNumber != nil {
		*r.SerialNumber = strings.TrimSpace(*r.SerialNumber)
	}
}

func (h Handler) GetV1DatabaseDvrs(c *gin.Context, params openapi.GetV1DatabaseDvrsParams) {
	h.ctx.ServeAuthJSON(c, "db.dvrs.list", "dvrs.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var order *string
		if params.Order != nil {
			o := strings.TrimSpace(string(*params.Order))
			order = &o
		}
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, params.Sort, order, params.Q)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		st := ""
		if params.Status != nil {
			st = strings.TrimSpace(string(*params.Status))
		}
		if httpErr := shared.ValidateStruct(struct {
			Status string `json:"status" valid:"optional,in(active|inactive|error|offline)"`
		}{Status: st}); httpErr != nil {
			return 0, nil, httpErr
		}
		status := dvr.DvrStatusUnspecified
		if st != "" {
			status = dvr.DvrStatus(st)
		}

		manufacturer := ""
		if params.Manufacturer != nil {
			manufacturer = dvr.NormalizeManufacturer(string(*params.Manufacturer))
			if manufacturer != "" && !dvr.IsSupportedManufacturer(manufacturer) {
				return 0, nil, shared.ValidationFailed([]shared.ValidationDetail{{
					Field:   "manufacturer",
					Message: "must be one of: dahua, hikvision",
				}})
			}
		}

		items, meta, err := h.ctx.Deps.CatalogUC.ListDvrs(r.Context(), middleware.RequestContext(r), p, status, manufacturer)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.Dvr, 0, len(items))
		includeCondominiumNames := len(items) > 0 && h.ctx.HasOptionalPermission(r, "condominiums.read")
		for _, it := range items {
			mapped := toOpenAPIDvr(it)
			if includeCondominiumNames {
				mapped.CondominiumName = shared.StringPtrIfNonEmpty(it.CondominiumName)
			}
			out = append(out, mapped)
		}

		return http.StatusOK, openapi.DvrListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) PostV1DatabaseDvrs(c *gin.Context) {
	policy := shared.ReplayCreatedResource(h.ctx.Deps.CatalogUC.GetDvr)
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.create", "dvrs.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.dvrs.create", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req dvrCreateRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			req.Normalize()
			if httpErr := shared.ValidateStruct(&req); httpErr != nil {
				return 0, nil, httpErr
			}
			if !dvr.IsSupportedManufacturer(req.Manufacturer) {
				return 0, nil, shared.ValidationFailed([]shared.ValidationDetail{{
					Field:   "manufacturer",
					Message: "must be one of: dahua, hikvision",
				}})
			}

			if req.Port != nil {
				if httpErr := shared.ValidateStruct(struct {
					Port int `json:"port" valid:"range(0|65535)"`
				}{Port: *req.Port}); httpErr != nil {
					return 0, nil, httpErr
				}
			}
			if req.CondominiumID != nil {
				if httpErr := shared.ValidateStruct(struct {
					CondominiumID int64 `json:"condominium_id" valid:"required~must be greater than 0,positive"`
				}{CondominiumID: *req.CondominiumID}); httpErr != nil {
					return 0, nil, httpErr
				}
			}
			if req.MaxChannels != nil {
				if httpErr := shared.ValidateStruct(struct {
					MaxChannels int `json:"max_channels" valid:"range(0|2147483647)"`
				}{MaxChannels: *req.MaxChannels}); httpErr != nil {
					return 0, nil, httpErr
				}
			}

			in := dvr.Dvr{
				Name:         req.Name,
				IPAddress:    req.IPAddress,
				Username:     req.Username,
				Manufacturer: req.Manufacturer,
			}
			if req.Description != nil {
				in.Description = *req.Description
			}
			if req.CondominiumID != nil {
				in.CondominiumID = uint64(*req.CondominiumID)
			}
			if req.Port != nil {
				in.Port = uint32(*req.Port)
			}
			if req.Model != nil {
				in.Model = *req.Model
			}
			if req.FirmwareVersion != nil {
				in.FirmwareVersion = *req.FirmwareVersion
			}
			if req.SerialNumber != nil {
				in.SerialNumber = *req.SerialNumber
			}
			if req.MaxChannels != nil {
				in.MaxChannels = uint32(*req.MaxChannels)
			}
			if req.Status != "" {
				in.Status = dvr.DvrStatus(req.Status)
			}
			if strings.TrimSpace(string(in.Status)) == "" {
				in.Status = dvr.DvrStatusActive
			}

			password := ""
			if req.Password != nil {
				password = *req.Password
			}

			created, err := h.ctx.Deps.CatalogUC.CreateDvr(r.Context(), middleware.RequestContext(r), in, password)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusCreated, openapi.DvrResponse{Data: toOpenAPIDvr(created)}, nil
		}),
	)
}

func (h Handler) PostV1DatabaseDvrsImportJobs(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.import_jobs.create", "dvrs.write",
		middleware.Idempotent(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.dvrs.import_jobs.create", func(r *http.Request) (int, any, *middleware.HTTPError) {
			var req dvrImportJobRequestDTO
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}
			if len(req.Rows) == 0 {
				return 0, nil, &middleware.HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "rows is required"}
			}

			rows := make([]vmsops.DvrImportJobRowParams, 0, len(req.Rows))
			for _, row := range req.Rows {
				if httpErr := shared.ValidateStruct(struct {
					RowNumber int64 `json:"row_number" valid:"required~must be greater than 0,positive"`
				}{RowNumber: row.RowNumber}); httpErr != nil {
					return 0, nil, httpErr
				}

				input, password, httpErr := toDvrImportJobRowParams(row.Data)
				if httpErr != nil {
					return 0, nil, httpErr
				}
				rows = append(rows, vmsops.DvrImportJobRowParams{
					RowNumber: uint64(row.RowNumber),
					Dvr:       input,
					Password:  password,
				})
			}

			sourceName := ""
			if req.SourceName != nil {
				sourceName = strings.TrimSpace(*req.SourceName)
			}

			job, err := h.ctx.Deps.VmsUC.RunDvrImportJob(r.Context(), middleware.RequestContext(r), vmsops.DvrImportJobParams{
				SourceName: sourceName,
				Rows:       rows,
			})
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}

			return http.StatusOK, openapi.BulkOperationJobResponse{Data: bulkoperationjobsh.ToOpenAPIBulkOperationJob(job)}, nil
		}),
	)
}

func (h Handler) DeleteV1DatabaseDvrsId(c *gin.Context, id int64) {
	policy := shared.ReplayDeletedResource(id, h.ctx.Deps.CatalogUC.GetDvr)
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.delete", "dvrs.delete",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.dvrs.delete", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}
			_, err := h.ctx.Deps.CatalogUC.DeleteDvr(r.Context(), middleware.RequestContext(r), uint64(id))
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusNoContent, nil, nil
		}),
	)
}

func (h Handler) GetV1DatabaseDvrsId(c *gin.Context, id int64) {
	h.ctx.ServeAuthJSON(c, "db.dvrs.get", "dvrs.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		if httpErr := shared.ValidateStruct(struct {
			ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
		}{ID: id}); httpErr != nil {
			return 0, nil, httpErr
		}
		d, err := h.ctx.Deps.CatalogUC.GetDvr(r.Context(), middleware.RequestContext(r), uint64(id))
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}
		return http.StatusOK, openapi.DvrResponse{Data: toOpenAPIDvr(d)}, nil
	})
}

func (h Handler) PatchV1DatabaseDvrsId(c *gin.Context, id int64) {
	policy := shared.ReplayResource(id, h.ctx.Deps.CatalogUC.GetDvr)
	h.ctx.ServeAuthJSON(c, "gateway.dvrs.update", "dvrs.write",
		middleware.IdempotentWithPolicy(h.ctx.Cfg, h.ctx.Deps.Idempotency, "gateway.dvrs.update", policy, func(r *http.Request) (int, any, *middleware.HTTPError) {
			if httpErr := shared.ValidateStruct(struct {
				ID int64 `json:"id" valid:"required~must be greater than 0,positive"`
			}{ID: id}); httpErr != nil {
				return 0, nil, httpErr
			}

			var req openapi.DvrUpdateRequest
			if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
				return 0, nil, httpErr
			}

			var namePtr *string
			if req.Name != nil {
				s := strings.TrimSpace(*req.Name)
				if httpErr := shared.ValidateStruct(struct {
					Name string `json:"name" valid:"required,stringlength(1|100)"`
				}{Name: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				namePtr = &s
			}

			var descriptionPtr *string
			if req.Description != nil {
				s := strings.TrimSpace(*req.Description)
				if httpErr := shared.ValidateStruct(struct {
					Description string `json:"description" valid:"stringlength(0|255)"`
				}{Description: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				descriptionPtr = &s
			}

			var ipAddressPtr *string
			if req.IpAddress != nil {
				s := strings.TrimSpace(*req.IpAddress)
				if httpErr := shared.ValidateStruct(struct {
					IPAddress string `json:"ip_address" valid:"required,ip,stringlength(1|45)"`
				}{IPAddress: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				ipAddressPtr = &s
			}

			var usernamePtr *string
			if req.Username != nil {
				s := strings.TrimSpace(*req.Username)
				if httpErr := shared.ValidateStruct(struct {
					Username string `json:"username" valid:"required,stringlength(1|50)"`
				}{Username: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				usernamePtr = &s
			}

			var manufacturerPtr *string
			if req.Manufacturer != nil {
				s := dvr.NormalizeManufacturer(string(*req.Manufacturer))
				if httpErr := shared.ValidateStruct(struct {
					Manufacturer string `json:"manufacturer" valid:"required,stringlength(1|50)"`
				}{Manufacturer: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				if !dvr.IsSupportedManufacturer(s) {
					return 0, nil, shared.ValidationFailed([]shared.ValidationDetail{{
						Field:   "manufacturer",
						Message: "must be one of: dahua, hikvision",
					}})
				}
				manufacturerPtr = &s
			}

			var modelPtr *string
			if req.Model != nil {
				s := strings.TrimSpace(*req.Model)
				if httpErr := shared.ValidateStruct(struct {
					Model string `json:"model" valid:"stringlength(0|100)"`
				}{Model: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				modelPtr = &s
			}

			var firmwareVersionPtr *string
			if req.FirmwareVersion != nil {
				s := strings.TrimSpace(*req.FirmwareVersion)
				if httpErr := shared.ValidateStruct(struct {
					FirmwareVersion string `json:"firmware_version" valid:"stringlength(0|50)"`
				}{FirmwareVersion: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				firmwareVersionPtr = &s
			}

			var serialNumberPtr *string
			if req.SerialNumber != nil {
				s := strings.TrimSpace(*req.SerialNumber)
				if httpErr := shared.ValidateStruct(struct {
					SerialNumber string `json:"serial_number" valid:"stringlength(0|100)"`
				}{SerialNumber: s}); httpErr != nil {
					return 0, nil, httpErr
				}
				serialNumberPtr = &s
			}

			if req.Password != nil {
				if httpErr := shared.ValidateStruct(struct {
					Password string `json:"password" valid:"stringlength(0|100)"`
				}{Password: *req.Password}); httpErr != nil {
					return 0, nil, httpErr
				}
			}

			patch := dvr.DvrPatch{
				Name:            namePtr,
				Description:     descriptionPtr,
				IPAddress:       ipAddressPtr,
				Username:        usernamePtr,
				Password:        req.Password,
				Manufacturer:    manufacturerPtr,
				Model:           modelPtr,
				FirmwareVersion: firmwareVersionPtr,
				SerialNumber:    serialNumberPtr,
			}
			patch.ClearCondominium = req.ClearCondominium != nil && *req.ClearCondominium
			if req.CondominiumId != nil {
				if httpErr := shared.ValidateStruct(struct {
					CondominiumID int64 `json:"condominium_id" valid:"required~must be greater than 0,positive"`
				}{CondominiumID: *req.CondominiumId}); httpErr != nil {
					return 0, nil, httpErr
				}
				value := uint64(*req.CondominiumId)
				patch.CondominiumID = &value
			}

			if req.Port != nil {
				if httpErr := shared.ValidateStruct(struct {
					Port int `json:"port" valid:"required~must be between 1 and 65535,range(1|65535)"`
				}{Port: *req.Port}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint32(*req.Port)
				patch.Port = &v
			}
			if req.MaxChannels != nil {
				if httpErr := shared.ValidateStruct(struct {
					MaxChannels int `json:"max_channels" valid:"required~must be between 1 and 2147483647,range(1|2147483647)"`
				}{MaxChannels: *req.MaxChannels}); httpErr != nil {
					return 0, nil, httpErr
				}
				v := uint32(*req.MaxChannels)
				patch.MaxChannels = &v
			}
			if req.Status != nil {
				stRaw := strings.ToLower(strings.TrimSpace(string(*req.Status)))
				switch stRaw {
				case "active", "inactive", "error", "offline":
				default:
					return 0, nil, shared.ValidationFailed([]shared.ValidationDetail{{
						Field:   "status",
						Message: "must be one of active/inactive/error/offline",
					}})
				}
				st := dvr.DvrStatus(stRaw)
				patch.Status = &st
			}

			updated, err := h.ctx.Deps.CatalogUC.UpdateDvr(r.Context(), middleware.RequestContext(r), uint64(id), patch)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
			return http.StatusOK, openapi.DvrResponse{Data: toOpenAPIDvr(updated)}, nil
		}),
	)
}

func toDvrImportJobRowParams(req openapi.DvrCreateRequest) (dvr.Dvr, string, *middleware.HTTPError) {
	dto := dvrCreateRequestDTO{
		Name:         req.Name,
		IPAddress:    req.IpAddress,
		Username:     req.Username,
		Manufacturer: string(req.Manufacturer),
	}
	if req.Description != nil {
		value := *req.Description
		dto.Description = &value
	}
	if req.Port != nil {
		value := int(*req.Port)
		dto.Port = &value
	}
	if req.Password != nil {
		value := *req.Password
		dto.Password = &value
	}
	if req.Model != nil {
		value := *req.Model
		dto.Model = &value
	}
	if req.FirmwareVersion != nil {
		value := *req.FirmwareVersion
		dto.FirmwareVersion = &value
	}
	if req.SerialNumber != nil {
		value := *req.SerialNumber
		dto.SerialNumber = &value
	}
	if req.Status != nil {
		dto.Status = string(*req.Status)
	}
	if req.MaxChannels != nil {
		value := int(*req.MaxChannels)
		dto.MaxChannels = &value
	}

	dto.Normalize()
	if httpErr := shared.ValidateStruct(&dto); httpErr != nil {
		return dvr.Dvr{}, "", httpErr
	}
	if !dvr.IsSupportedManufacturer(dto.Manufacturer) {
		return dvr.Dvr{}, "", shared.ValidationFailed([]shared.ValidationDetail{{
			Field:   "manufacturer",
			Message: "must be one of: dahua, hikvision",
		}})
	}

	if dto.Port != nil {
		if httpErr := shared.ValidateStruct(struct {
			Port int `json:"port" valid:"range(0|65535)"`
		}{Port: *dto.Port}); httpErr != nil {
			return dvr.Dvr{}, "", httpErr
		}
	}
	if dto.MaxChannels != nil {
		if httpErr := shared.ValidateStruct(struct {
			MaxChannels int `json:"max_channels" valid:"range(0|2147483647)"`
		}{MaxChannels: *dto.MaxChannels}); httpErr != nil {
			return dvr.Dvr{}, "", httpErr
		}
	}

	input := dvr.Dvr{
		Name:         dto.Name,
		IPAddress:    dto.IPAddress,
		Username:     dto.Username,
		Manufacturer: dto.Manufacturer,
	}
	if dto.Description != nil {
		input.Description = *dto.Description
	}
	if dto.Port != nil {
		input.Port = uint32(*dto.Port)
	}
	if dto.Model != nil {
		input.Model = *dto.Model
	}
	if dto.FirmwareVersion != nil {
		input.FirmwareVersion = *dto.FirmwareVersion
	}
	if dto.SerialNumber != nil {
		input.SerialNumber = *dto.SerialNumber
	}
	if dto.MaxChannels != nil {
		input.MaxChannels = uint32(*dto.MaxChannels)
	}
	if dto.Status != "" {
		input.Status = dvr.DvrStatus(dto.Status)
	}
	if strings.TrimSpace(string(input.Status)) == "" {
		input.Status = dvr.DvrStatusActive
	}

	password := ""
	if dto.Password != nil {
		password = *dto.Password
	}

	return input, password, nil
}

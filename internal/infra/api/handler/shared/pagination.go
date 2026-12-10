package shared

import (
	"strings"

	"github.com/macielcr7/vms-gateway/internal/domain/repository/shared/pagination"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func PaginationFromParams(page, perPage *int, sort, order, q *string) (pagination.Pagination, *middleware.HTTPError) {
	out := pagination.Pagination{
		Page:    1,
		PerPage: 50,
	}

	if page != nil {
		if httpErr := ValidateStruct(struct {
			Page int `json:"page" valid:"required~must be greater than 0,positive"`
		}{Page: *page}); httpErr != nil {
			return pagination.Pagination{}, httpErr
		}
		out.Page = uint32(*page)
	}
	if perPage != nil {
		if httpErr := ValidateStruct(struct {
			PerPage int `json:"per_page" valid:"required~must be greater than 0,positive"`
		}{PerPage: *perPage}); httpErr != nil {
			return pagination.Pagination{}, httpErr
		}
		out.PerPage = uint32(*perPage)
	}

	if sort != nil {
		out.Sort = strings.TrimSpace(*sort)
	}
	if order != nil {
		o := strings.TrimSpace(*order)
		if httpErr := ValidateStruct(struct {
			Order string `json:"order" valid:"optional,in(asc|desc)"`
		}{Order: o}); httpErr != nil {
			return pagination.Pagination{}, httpErr
		}
		out.Order = o
	}
	if q != nil {
		out.Query = strings.TrimSpace(*q)
	}

	return out, nil
}

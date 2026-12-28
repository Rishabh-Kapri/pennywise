package handler

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

var monthKeyRegex = regexp.MustCompile(`^\d{4}-\d{2}$`)

type ReportHandler struct{ Service *service.ReportService }

func (h ReportHandler) GetSpending(c *gin.Context)      { answerReport(c, h.Service.GetSpending) }
func (h ReportHandler) GetIncomeExpense(c *gin.Context) { answerReport(c, h.Service.GetIncomeExpense) }
func (h ReportHandler) GetNetWorth(c *gin.Context)      { answerReport(c, h.Service.GetNetWorth) }
func (h ReportHandler) GetCashFlow(c *gin.Context)      { answerReport(c, h.Service.GetCashFlow) }
func (h ReportHandler) GetLoanHistories(c *gin.Context) { answerReport(c, h.Service.GetLoanHistories) }

func answerReport[T any](c *gin.Context, read func(context.Context, model.ReportParams) (T, error)) {
	if params, ok := parseReportParams(c); ok {
		report, err := read(c.Request.Context(), params)
		errorMap{cases: []errorCase{{service.ErrInvalidReportRange, http.StatusBadRequest, ""}}}.
			answer(c, http.StatusOK, report, err)
	}
}

func parseReportParams(c *gin.Context) (model.ReportParams, bool) {
	params := model.ReportParams{
		StartMonth: c.Query("startMonth"),
		EndMonth:   c.Query("endMonth"),
	}
	switch person := model.ReportPerson(c.Query("person")); person {
	case "", model.ReportJoint, model.ReportUnknown:
		params.Person = person
	default:
		id, err := uuid.Parse(string(person))
		if err != nil || id == uuid.Nil {
			refuse(c, http.StatusBadRequest, "expected a person ID, joint or unknown")
			return params, false
		}
		params.Person = model.ReportPerson(id.String())
	}
	for _, name := range []string{"startMonth", "endMonth"} {
		if month := c.Query(name); month != "" && !monthKeyRegex.MatchString(month) {
			refuse(c, http.StatusBadRequest, "invalid "+name+", expected YYYY-MM")
			return params, false
		}
	}
	for _, list := range []struct {
		name string
		into *[]uuid.UUID
	}{
		{"accountIds", &params.AccountIDs},
		{"categoryIds", &params.CategoryIDs},
		{"tagIds", &params.TagIDs},
	} {
		ids, err := parseUUIDList(c.Query(list.name))
		if err != nil {
			refuse(c, http.StatusBadRequest, "invalid "+list.name)
			return params, false
		}
		*list.into = ids
	}
	return params, true
}

func parseUUIDList(value string) ([]uuid.UUID, error) {
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	ids := make([]uuid.UUID, 0, len(parts))
	for _, part := range parts {
		id, err := uuid.Parse(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

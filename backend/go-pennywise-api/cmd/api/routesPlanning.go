package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

// planningRoutes serve bills, loans, reports, forecasts and goals.
func (a *app) planningRoutes(r routes) {
	loanMetadataHandler := handler.LoanMetadataHandler{Service: service.NewLoanMetadataService(a.db.LoanMetadata)}
	reports := service.NewReportService(a.db.Report)
	reportHandler := handler.ReportHandler{Service: reports}

	billHandler := handler.Bills{Service: a.bills, Message: a.jobServices.Review.SourceMessage}
	billGroup := r.budget("/api/bills")
	billGroup.GET("", r.read, r.access.Load, billHandler.List)
	billGroup.GET("/:id/files/:fileId", r.read, r.access.Load, billHandler.SavedFile)
	billGroup.POST("", r.write, billHandler.Create)
	billGroup.POST("/email-file", r.read, billHandler.File)
	billGroup.GET("/:id/message", r.read, r.access.Load, billHandler.SourceMessage)
	billGroup.GET("/:id/message/files/:n", r.read, r.access.Load, billHandler.SourceFile)
	billGroup.GET("/cards", r.read, billHandler.CardDues)
	billGroup.PUT("/:id/cards/:accountId", r.write, billHandler.ConfirmCardDue)
	billGroup.DELETE("/:id/cards/:accountId", r.write, billHandler.ConfirmCardDue)
	billGroup.GET("/suggestions", r.read, billHandler.Suggestions)
	billGroup.DELETE("/suggestions/:payeeId", r.write, billHandler.DismissSuggestion)
	billGroup.PUT("/:id", r.write, billHandler.Update)
	billGroup.GET("/:id/candidates", r.read, billHandler.Candidates)
	billGroup.PUT("/:id/payment/:transactionId", r.write, billHandler.Match)
	billGroup.DELETE("/:id/payment", r.write, billHandler.Unmatch)

	emiHandler := handler.EMIPlans{Service: service.EMIPlans{Repo: a.db.EMIPlans, Audit: a.db.AuditedTxn}}
	emiGroup := r.budget("/api/emi-plans")
	emiGroup.GET("", r.read, emiHandler.List)
	emiGroup.PUT("", r.write, emiHandler.Save)
	emiGroup.DELETE("/:id", r.write, emiHandler.Delete)
	emiGroup.PUT("/:id/credit/:transactionId", r.write, emiHandler.SetCredit)
	emiGroup.DELETE("/:id/credit", r.write, emiHandler.SetCredit)
	emiGroup.PUT("/:id/instalments/:transactionId", r.write, emiHandler.SetInstalment)
	emiGroup.DELETE("/:id/instalments/:transactionId", r.write, emiHandler.SetInstalment)

	expected := handler.ExpectedPayments{Service: a.expected}
	expectedGroup := r.budget("/api/expected-payments")
	expectedGroup.GET("", r.read, expected.List)
	expectedGroup.GET("/notices", r.read, expected.Notices)
	expectedGroup.POST("/notices/:id", r.write, expected.AcceptNotice)
	expectedGroup.DELETE("/notices/:id", r.write, expected.DismissNotice)
	expectedGroup.POST("", r.write, expected.Create)
	expectedGroup.PUT("/:id", r.write, expected.Update)
	expectedGroup.DELETE("/:id", r.write, expected.Delete)
	expectedGroup.GET("/:id/candidates", r.read, expected.Candidates)
	expectedGroup.PUT("/:id/refused/:transactionId", r.write, expected.Refuse)
	expectedGroup.PUT("/:id/matches/:transactionId", r.write, expected.Match)
	expectedGroup.DELETE("/:id/matches/:transactionId", r.write, expected.Unmatch)
	expectedGroup.DELETE("/:id/answers/:transactionId", r.write, expected.Undo)

	loanMetadataGroup := r.budget("/api/loan-metadata")
	links := handler.LoanLinks{Service: service.LoanLinks{Repo: a.db.LoanLinks, Audit: a.db.AuditedTxn, Report: a.db.Report}}
	prepayments := handler.LoanPrepayments{
		Service: service.LoanPrepayments{Repo: a.db.LoanLinks, Audit: a.db.AuditedTxn, Report: a.db.Report},
	}
	loanMetadataGroup.GET("/links", r.read, links.List)
	loanMetadataGroup.POST("/links", r.write, links.Save)
	loanMetadataGroup.POST("/links/review", r.write, links.Review)
	loanMetadataGroup.GET("/:accountId/balance-checks", r.read, links.Checks)
	loanMetadataGroup.PUT("/:accountId/balance-checks", r.write, links.SaveCheck)
	loanMetadataGroup.GET("/:accountId/prepayments", r.read, prepayments.Postings)
	loanMetadataGroup.GET("/:accountId/prepayments/quote", r.read, prepayments.Quote)
	loanMetadataGroup.PUT("/:accountId/prepayments/:paymentId", r.write, prepayments.Save)
	loanMetadataGroup.DELETE("/:accountId/prepayments/:paymentId", r.write, prepayments.Remove)
	loanMetadataGroup.PUT("/:accountId/settlement", r.write, links.Settle)
	loanMetadataGroup.DELETE("/:accountId/settlement", r.write, links.Reopen)
	loanMetadataGroup.GET("", r.read, loanMetadataHandler.List)
	loanMetadataGroup.GET(":accountId", r.read, loanMetadataHandler.GetByAccountId)
	loanMetadataGroup.POST("", r.write, loanMetadataHandler.Create)
	loanMetadataGroup.PATCH(":accountId", r.write, loanMetadataHandler.Update)
	loanMetadataGroup.DELETE(":accountId", r.del, loanMetadataHandler.Delete)

	reportGroup := r.budget("/api/reports")
	reportGroup.GET("/spending", r.read, reportHandler.GetSpending)
	reportGroup.GET("/income-expense", r.read, reportHandler.GetIncomeExpense)
	reportGroup.GET("/networth", r.read, reportHandler.GetNetWorth)
	reportGroup.GET("/cashflow", r.read, reportHandler.GetCashFlow)
	reportGroup.GET("/loans", r.read, reportHandler.GetLoanHistories)

	monthReviews := handler.MonthReviews{Service: service.MonthReviews{Repo: a.db.MonthReviews}}
	planning := r.budget("/api/planning")
	planning.GET("/months/:month", r.read, monthReviews.Get)
	planning.GET("/months/:month/categories/:id", r.read, monthReviews.Detail)
	planning.PUT("/months/:month/reviewed", r.write, monthReviews.Reviewed)
	forecasts := service.Forecasts{Repo: a.db.Forecasts, Bills: a.bills, Expected: a.db.ExpectedPayments, EMIs: a.db.EMIPlans, Accounts: a.db.Account}
	forecast := handler.Forecasts{Service: forecasts}
	planning.GET("/forecast", r.read, forecast.Balances)
	planning.GET("/preview", r.read, forecast.Months)
	planning.PUT("/minimums/:id", r.write, forecast.SetMinimum)
	planGoals := service.PlanGoals{Repo: a.db.PlanGoals, Forecasts: forecasts, Reports: a.db.Report, Loans: a.db.LoanMetadata, Targets: a.db.CategoryGoal, Audit: a.db.AuditedTxn}
	goals := handler.PlanGoals{Service: planGoals}
	planning.GET("/health", r.read, handler.Health{Service: service.Health{Goals: planGoals, Reports: reports}}.Get)
	planning.GET("/goals", r.read, goals.List)
	planning.GET("/goals/options", r.read, goals.Options)
	planning.POST("/goals", r.write, goals.Create)
	planning.PUT("/goals/:id", r.write, goals.Update)
	planning.DELETE("/goals/:id", r.write, goals.Delete)
	scenarios := handler.Scenarios{Service: service.Scenarios{Repo: a.db.Scenarios, Goals: planGoals}}
	planning.GET("/scenarios", r.read, scenarios.List)
	planning.GET("/scenarios/compare", r.read, scenarios.Compare)
	planning.POST("/scenarios", r.write, scenarios.Create)
	planning.PUT("/scenarios/:id", r.write, scenarios.Update)
	planning.DELETE("/scenarios/:id", r.write, scenarios.Delete)
	planning.POST("/goals/:id/targets", r.write, goals.Apply)
	planning.POST("/goals/:id/category", r.write, goals.Fund)

	alertHandler := handler.Alerts{Service: a.alerts}
	alertGroup := r.budget("/api/alerts")
	alertGroup.GET("", r.read, alertHandler.List)
	alertGroup.PUT("/read", r.read, alertHandler.ReadAll)
	alertGroup.PUT("/:id/read", r.read, alertHandler.Read)
}

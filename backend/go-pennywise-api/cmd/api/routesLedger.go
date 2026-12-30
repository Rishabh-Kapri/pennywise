package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

// ledgerRoutes serve accounts, categories, payees and transactions.
func (a *app) ledgerRoutes(r routes) {
	auditHandler := handler.AuditHandler{Service: a.audit}
	accountHandler := handler.AccountHandler{Service: service.NewAccountService(a.db.Account, a.db.Payee, a.db.DBTxn)}
	categoryGroupHandler := handler.CategoryGroupHandler{Service: service.NewCategoryGroupService(a.db.CategoryGroup)}
	categoryHandler := handler.CategoryHandler{Service: service.NewCategoryService(
		a.db.Category,
		a.db.MonthlyBudget,
		a.db.Transaction,
		service.NewCipherClient(a.cipher),
		a.audit,
	)}
	categoryGoalHandler := handler.CategoryGoalHandler{Service: service.NewCategoryGoalService(a.db.CategoryGoal)}
	payeeHandler := handler.PayeeHandler{Service: a.payees}
	payeeRuleHandler := handler.PayeeRuleHandler{Service: service.PayeeRules{Repo: a.db.PayeeRule, Payees: a.db.Payee, Budgets: a.db.Budget}}
	tagHandler := handler.TagHandler{Service: service.NewTagService(a.db.Tag)}
	recurringTransactionHandler := handler.RecurringTransactionHandler{Service: a.recurring}
	transactionHandler := handler.TransactionHandler{
		Queries:   a.transactions.Queries,
		Writer:    a.transactions.Writer,
		Review:    a.transactions.Review,
		Locations: a.transactions.Locations,
		Deletion:  a.transactions.Deletion,
	}
	documentHandler := handler.DocumentHandler{
		Service: a.files,
		Library: service.ReceiptLibrary{Receipts: a.receiptReader, Files: a.files},
	}
	transactionSourceHandler := handler.TransactionSourceHandler{
		Service: service.NewTransactionSourceService(a.db.TransactionSource),
	}

	accountGroup := r.budget("/api/accounts")
	accountGroup.GET("/search", r.read, accountHandler.Search)
	accountGroup.GET("", r.read, accountHandler.List)
	accountGroup.POST("", r.write, accountHandler.Create)
	loans := handler.LoanAccounts{Service: service.LoanAccounts{
		Accounts: a.db.Account, Payees: a.db.Payee, Tx: a.db.DBTxn,
		Groups: categoryGroupHandler.Service, Categories: categoryHandler.Service, Metadata: service.NewLoanMetadataService(a.db.LoanMetadata),
	}}
	accountGroup.POST("/loan", r.write, loans.Create)
	accountGroup.PATCH("/:id", r.write, accountHandler.Update)
	removal := handler.AccountRemoval{Service: service.AccountRemoval{Repo: a.db.AccountRemoval, Audit: a.db.AuditedTxn}}
	accountGroup.GET("/:id/usage", r.read, removal.Usage)
	accountGroup.DELETE("/:id", r.del, removal.Delete)
	valuations := handler.AssetValuations{Service: service.AssetValuations{Repo: a.db.AssetValuations, Audit: a.db.AuditedTxn}}
	accountGroup.GET("/:id/valuations", r.read, valuations.List)
	accountGroup.PUT("/:id/valuations", r.write, valuations.Save)

	groupGroup := r.budget("/api/category-groups")
	groupGroup.GET("", r.read, categoryGroupHandler.List)
	groupGroup.POST("", r.write, categoryGroupHandler.Create)
	groupGroup.PUT(":id", r.write, categoryGroupHandler.Update)
	groupGroup.DELETE(":id", r.del, categoryGroupHandler.DeleteById)

	categoryGroup := r.budget("/api/categories")
	categoryGroup.POST("/move", r.write, auditHandler.Move)
	categoryGroup.POST("", r.write, categoryHandler.Create)
	categoryGroup.GET("", r.read, categoryHandler.List)
	categoryGroup.GET("/inflow", r.read, categoryHandler.GetInflowBalance)
	categoryGroup.PATCH("/:id/:month", r.write, categoryHandler.UpdateBudget)
	categoryGroup.GET("/search", r.read, categoryHandler.Search)
	categoryGroup.GET(":id", r.read, categoryHandler.GetById)
	categoryGroup.PUT(":id", r.write, categoryHandler.Update)
	categoryGroup.PUT(":id/details", r.write, categoryHandler.UpdateDetails)
	categoryGroup.POST(":id/description/suggest", r.write, categoryHandler.SuggestDescription)
	categoryGroup.PUT(":id/goal", r.write, categoryGoalHandler.Upsert)
	categoryGroup.DELETE(":id/goal", r.write, categoryGoalHandler.Delete)
	categoryGroup.DELETE(":id", r.del, categoryHandler.DeleteById)

	payeeGroup := r.budget("/api/payees")
	payeeGroup.GET("", r.read, payeeHandler.List)
	payeeGroup.GET("/search", r.read, payeeHandler.Search)
	payeeGroup.GET("/stats", r.read, payeeHandler.Stats)
	payeeGroup.GET("/rules", r.read, payeeRuleHandler.ListRules)
	payeeGroup.POST("/merge", r.write, payeeHandler.Merge)
	payeeGroup.GET("/:id", r.read, payeeHandler.GetById)
	payeeGroup.GET("/:id/rules", r.read, payeeRuleHandler.GetRules)
	payeeGroup.POST("/:id/rules", r.write, payeeRuleHandler.CreateRule)
	payeeGroup.PATCH("/:id/rules/:ruleId", r.write, payeeRuleHandler.UpdateRule)
	payeeGroup.DELETE("/:id/rules/:ruleId", r.del, payeeRuleHandler.DeleteRule)
	payeeGroup.POST("", r.write, payeeHandler.Create)
	payeeGroup.PATCH(":id", r.write, payeeHandler.Update)
	payeeGroup.DELETE(":id", r.del, payeeHandler.DeleteById)

	tagGroup := r.budget("/api/tags")
	tagGroup.GET("", r.read, tagHandler.List)
	tagGroup.GET("/search", r.read, tagHandler.Search)
	tagGroup.POST("", r.write, tagHandler.Create)
	tagGroup.PATCH(":id", r.write, tagHandler.Update)
	tagGroup.DELETE(":id", r.del, tagHandler.DeleteById)

	transactionGroup := r.budget("/api/transactions")
	transactionGroup.GET("", r.read, transactionHandler.List)
	transactionGroup.GET("/normalized", r.read, transactionHandler.ListNormalized)
	transactionGroup.GET("/facets", r.read, transactionHandler.Facets)
	transactionGroup.POST("", r.write, transactionHandler.Create)
	transactionGroup.PATCH(":id", r.write, transactionHandler.Update)
	transactionGroup.PATCH(":id/status", r.write, transactionHandler.UpdateStatus)
	transactionGroup.PATCH(":id/location", r.write, transactionHandler.UpdateLocation)
	transactionGroup.DELETE(":id", r.del, transactionHandler.DeleteById)
	transactionGroup.POST("bulk-approve", r.write, transactionHandler.BulkApprove)
	transactionGroup.POST("bulk-delete", r.del, transactionHandler.BulkDelete)
	transactionGroup.POST(":id/documents", r.write, r.access.Load, documentHandler.Upload)
	transactionGroup.POST(":id/documents/scan", r.write, r.access.Load, documentHandler.UploadScan)
	transactionGroup.GET(":id/documents", r.read, r.access.Load, documentHandler.ListByTransaction)
	transactionGroup.GET(":id/sources", r.read, r.access.Load, transactionSourceHandler.ListByTransaction)

	documentGroup := r.budget("/api/documents", r.access.Load)
	documentGroup.GET("", r.read, documentHandler.List)
	documentGroup.GET("/reading", r.read, documentHandler.Automation)
	documentGroup.PUT("/reading", r.write, documentHandler.SetAutomatic)
	documentGroup.POST("/reading", r.write, documentHandler.CatchUp)
	documentGroup.GET(":docId/content", r.read, documentHandler.Content)
	documentGroup.DELETE(":docId", r.del, documentHandler.Delete)

	recurringGroup := r.budget("/api/recurring-transactions")
	recurringGroup.GET("", r.read, recurringTransactionHandler.List)
	recurringGroup.POST("", r.write, recurringTransactionHandler.Create)
	recurringGroup.POST("/run", r.write, recurringTransactionHandler.Run)
	recurringGroup.PATCH(":id", r.write, recurringTransactionHandler.Update)
	recurringGroup.DELETE(":id", r.del, recurringTransactionHandler.DeleteById)
}

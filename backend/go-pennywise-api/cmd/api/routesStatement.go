package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
)

// statementRoutes serve bank and card statements.
func (a *app) statementRoutes(r routes) {
	statementHandler := handler.StatementHandler{
		Uploads:    a.statements.Uploads,
		Imports:    a.statements.Imports,
		Jobs:       a.statements.Jobs,
		Reconciler: a.statements.Reconciler,
	}
	statementRowHandler := handler.StatementRowHandler{
		Editor:  a.statements.Editor,
		Links:   a.statements.Links,
		Booking: a.statements.Booking,
	}
	statementPasswordHandler := handler.StatementPasswordHandler{Service: a.statements.Passwords}

	statementGroup := r.budget("/api/statements", r.access.Load)
	statementGroup.GET("", r.read, statementHandler.List)
	statementGroup.POST("", r.write, statementHandler.Upload)
	statementGroup.GET("passwords", r.read, statementPasswordHandler.ListPasswords)
	statementGroup.PUT("passwords/:accountId", r.write, statementPasswordHandler.SetPassword)
	statementGroup.GET(":id", r.read, statementHandler.Get)
	statementGroup.GET(":id/file", r.read, statementHandler.File)
	statementGroup.GET(":id/pdf", r.read, statementHandler.PDF)
	statementGroup.PATCH(":id/sections/:section", r.write, statementRowHandler.SetSectionAccount)
	statementGroup.PUT(":id/sections/:section/aside/:transactionId", r.write, statementRowHandler.SetAside)
	statementGroup.POST(":id/transactions", r.write, statementRowHandler.CreateMissing)
	statementGroup.PUT(":id/rows/:rowId/link", r.write, statementRowHandler.LinkRow)
	statementGroup.DELETE(":id/rows/:rowId/link", r.write, statementRowHandler.UnlinkRow)
	statementGroup.POST(":id/links", r.write, statementRowHandler.Link)
	statementGroup.PATCH(":id/rows/:rowId", r.write, statementRowHandler.EditRow)
	statementGroup.DELETE(":id/rows/:rowId/edit", r.write, statementRowHandler.RevertRow)
	statementGroup.PUT(":id/rows/:rowId/emi", r.write, statementRowHandler.SetRowEMI)
	statementGroup.POST(":id/rows/:rowId/difference", r.write, statementRowHandler.AddDifference)
	statementGroup.POST(":id/retry", r.write, statementHandler.Retry)
	statementGroup.DELETE(":id", r.del, statementHandler.Delete)
}

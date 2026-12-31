package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
)

// receiptRoutes serve the receipts on a payment and the bills added on their own.
func (a *app) receiptRoutes(r routes) {
	receiptHandler := handler.ReceiptHandler{Receipts: a.receiptReader}
	uploadHandler := handler.ReceiptUploadHandler{
		Intake:  a.receipts.Intake,
		Answers: a.receipts.Answers,
		Inbox:   a.receipts.Inbox,
	}

	paymentGroup := r.budget("/api/transactions/:id/receipt")
	paymentGroup.POST("", r.write, r.access.Load, receiptHandler.Read)
	paymentGroup.PUT("/items/:line", r.write, r.access.Load, receiptHandler.Place)
	paymentGroup.GET("", r.read, r.access.Load, receiptHandler.View)
	// for cipher only; see service.Receipts.File
	paymentGroup.GET("/files/:docId", r.read, receiptHandler.File)

	receiptGroup := r.budget("/api/receipts", r.access.Load)
	receiptGroup.GET("", r.read, forMember, uploadHandler.List)
	receiptGroup.POST("", r.write, uploadHandler.Add)
	receiptGroup.GET("/:id/file", r.read, uploadHandler.File)
	receiptGroup.POST("/:id/finish", r.write, uploadHandler.Finish)
	receiptGroup.POST("/:id/separate", r.write, uploadHandler.Separate)
	receiptGroup.POST("/:id/read", r.write, uploadHandler.Again)
	receiptGroup.DELETE("/:id", r.write, uploadHandler.Clear)

	emailed := handler.EmailedReceiptHandler{Receipts: a.emailedReceipts}
	emailedGroup := r.budget("/api/emailed-receipts", r.access.Load)
	emailedGroup.GET("", r.read, emailed.List)
	emailedGroup.POST("/:id/attach", r.write, emailed.Attach)
	emailedGroup.DELETE("/:id", r.write, emailed.Dismiss)
}

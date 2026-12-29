package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

// receiptRoutes serve the receipts on a payment and the bills added on their own.
func (a *app) receiptRoutes(r routes) {
	receiptHandler := handler.ReceiptHandler{Receipts: service.Receipts{
		Documents:    a.db.TransactionDocument,
		Files:        a.files,
		Access:       a.access,
		Transactions: a.db.Transaction,
		Categories:   a.db.Category,
		Memory:       a.receiptMemory,
		Reads:        a.db.ReceiptRead,
		Broker:       a.jobs.Broker,
		DBTxn:        a.db.DBTxn,
	}}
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
}

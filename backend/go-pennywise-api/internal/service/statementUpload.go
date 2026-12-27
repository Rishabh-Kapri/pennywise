package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MaxStatementSizeBytes is the largest statement file accepted.
const MaxStatementSizeBytes = 20 << 20

// StatementUploads turns a statement file into an import and has cipher read it.
type StatementUploads struct {
	imports  statementStore
	accounts repository.AccountRepository
	// files keeps the uploaded PDFs, in the same store as receipts.
	files storage.Store
	// box seals a typed password; nil when LLM_CREDENTIALS_KEY is unset.
	box    *utils.SecretBox
	broker job.Broker
	tx     repository.DBTxn
}

// ImportFromEmail is the statement.import job: a statement PDF fetched from
// email becomes an import like an upload, without a typed password or account.
// The same file imported again returns the existing import.
func (s *StatementUploads) ImportFromEmail(
	ctx context.Context,
	p model.StatementImportPayload,
) (*model.StatementImport, error) {
	if p.ImportedBy != nil {
		ctx = utils.WithUserID(ctx, *p.ImportedBy)
	}
	imp, _, err := s.Upload(ctx, p.FileName, p.Data, "", nil)
	return imp, err
}

// statementFileExt is how a statement upload is stored: ".pdf", or ".csv" for
// a bank's export (a .csv name and text content); false for anything else.
func statementFileExt(fileName string, data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(bytes.TrimLeft(data, "\x00\t\r\n "), []byte("%PDF-")):
		return ".pdf", true
	case strings.EqualFold(path.Ext(fileName), ".csv") && utf8.Valid(data) && !bytes.ContainsRune(data, 0):
		return ".csv", true
	}
	return "", false
}

// Upload stores the PDF or CSV, queues its statement.extract and creates the
// import. The extract gets the typed password, if any, sealed; cipher tries it
// first on a locked PDF, then the accounts' saved passwords. The same file
// uploaded again returns the existing import.
func (s *StatementUploads) Upload(
	ctx context.Context,
	fileName string,
	pdf []byte,
	password string,
	defaultAccountID *uuid.UUID,
) (*model.StatementImport, bool, error) {
	budgetID := utils.MustBudgetID(ctx)

	ext, ok := statementFileExt(fileName, pdf)
	if !ok {
		return nil, false, errs.New(errs.CodeInvalidArgument, "file is not a PDF or a CSV")
	}
	if defaultAccountID != nil {
		if _, err := s.accounts.GetById(ctx, budgetID, *defaultAccountID); err != nil {
			return nil, false, errs.New(errs.CodeInvalidArgument, "account not found")
		}
	}
	if s.broker == nil {
		return nil, false, errs.New(errs.CodeJobEnqueueFailed, "reading statements needs the job queue (JOB_DRIVER)")
	}

	sum := sha256.Sum256(pdf)
	hash := hex.EncodeToString(sum[:])
	// One upload of a file at a time per budget: two at once would both find
	// no import and each create one.
	var imp *model.StatementImport
	var duplicate bool
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.imports.LockFileHash(ctx, budgetID, hash); err != nil {
			return errs.Wrap(errs.CodeInternalError, "error checking for a duplicate statement", err)
		}
		var err error
		imp, duplicate, err = s.createLocked(ctx, budgetID, hash, fileName, ext, pdf, password, defaultAccountID)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return imp, duplicate, nil
}

// createLocked is Upload's work once the file's hash is locked.
func (s *StatementUploads) createLocked(
	ctx context.Context,
	budgetID uuid.UUID,
	hash, fileName, ext string,
	pdf []byte,
	password string,
	defaultAccountID *uuid.UUID,
) (*model.StatementImport, bool, error) {
	if existing, err := s.imports.FindByHash(ctx, budgetID, hash); err != nil {
		return nil, false, errs.Wrap(errs.CodeInternalError, "error checking for a duplicate statement", err)
	} else if existing != nil {
		// The caller supplied all the bytes, and Upload holds the file hash lock.
		if u := access(ctx).user; existing.ImportedBy == nil && u != uuid.Nil {
			if err := s.imports.ClaimOriginal(ctx, budgetID, existing.ID, hash, u); err != nil {
				return nil, false, err
			}
			existing.ImportedBy = &u
		}
		if _, scoped := ctx.Value(accessKey{}).(documentAccess); scoped && !access(ctx).statement(existing.ImportedBy) {
			return nil, false, ErrStatementNotFound
		}
		return existing, true, nil
	}

	// The import row exists before its statement.extract is queued, so the
	// job always has a row to report to. The job's key is the new import,
	// not the file: a failed import's file may be uploaded again.
	importID := uuid.New()
	input := model.StatementInput{ImportID: importID, FileName: fileName, Data: pdf}
	if password != "" {
		if s.box == nil {
			return nil, false, errs.New(errs.CodeAdapterNotConfigured,
				"reading a locked statement needs LLM_CREDENTIALS_KEY on the API")
		}
		sealed, err := s.box.Seal(password)
		if err != nil {
			return nil, false, errs.Wrap(errs.CodeInternalError, "error sealing password", err)
		}
		input.SealedPassword = sealed
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return nil, false, errs.Wrap(errs.CodeInternalError, "error encoding statement", err)
	}

	// The PDF is kept so the user can open it later. Its key is the import,
	// not the file name, which the user chose and may repeat.
	filePath, err := s.files.Save(
		path.Join("statements", budgetID.String()),
		importID.String()+ext,
		bytes.NewReader(pdf),
	)
	if err != nil {
		return nil, false, errs.Wrap(errs.CodeInternalError, "error storing statement", err)
	}

	var importer *uuid.UUID
	if user, err := utils.UserIDFromContext(ctx); err == nil && user != uuid.Nil {
		importer = &user
	}
	imp, err := s.imports.Create(ctx, model.StatementImport{
		ImportedBy:       importer,
		ID:               importID,
		BudgetID:         budgetID,
		FileName:         fileName,
		FileHash:         hash,
		Status:           model.StatementImportProcessing,
		DefaultAccountID: defaultAccountID,
		FilePath:         filePath,
	})
	if err != nil {
		deleteStatementFile(ctx, s.files, filePath)
		return nil, false, errs.Wrap(errs.CodeInternalError, "error saving statement", err)
	}

	queued, err := s.broker.Enqueue(
		ctx,
		model.JobTypeStatementExtract,
		payload,
		job.WithQueue(model.QueueCipher),
		job.WithBudgetID(&budgetID),
		job.WithIdempotencyKey("statement:"+importID.String()),
	)
	if err != nil {
		// The caller's transaction rolls the row back.
		deleteStatementFile(ctx, s.files, filePath)
		return nil, false, errs.Wrap(errs.CodeJobEnqueueFailed, "error queueing "+model.JobTypeStatementExtract, err)
	}
	if err := s.imports.SetJobID(ctx, importID, queued.JobID); err != nil {
		deleteStatementFile(ctx, s.files, filePath)
		return nil, false, errs.Wrap(errs.CodeInternalError, "error saving statement", err)
	}
	imp.JobID = &queued.JobID
	return imp, false, nil
}

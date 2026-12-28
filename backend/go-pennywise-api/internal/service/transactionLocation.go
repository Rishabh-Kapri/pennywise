package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// TransactionLocations sets where a transaction happened.
type TransactionLocations struct {
	store transactionStore
	// geocode names a place from its coordinates; nil leaves them unnamed.
	geocode GeocodeService
	tx      repository.DBTxn
}

// enrich fills in a missing place name via reverse geocoding and
// defaults the source to manual. Best-effort: geocoding failures leave the
// coordinates as-is and never fail the write.
func (s *TransactionLocations) enrich(ctx context.Context, txn *model.Transaction) {
	if txn.LocationLat == nil || txn.LocationLng == nil {
		return
	}
	if txn.LocationSource == nil || !txn.LocationSource.Valid() {
		src := model.LocationSourceManual
		txn.LocationSource = &src
	}
	if s.geocode == nil || (txn.LocationName != nil && *txn.LocationName != "") {
		return
	}
	geoCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	name, err := s.geocode.Reverse(geoCtx, *txn.LocationLat, *txn.LocationLng)
	if err != nil {
		logger.Logger(ctx).Warn("reverse geocoding failed, keeping coordinates only", "err", err)
		return
	}
	txn.LocationName = &name
}

// UpdateLocation sets or clears just the location of a transaction. Used by the
// mobile app's push-triggered auto-tagging and by the manual pin editors.
func (s *TransactionLocations) UpdateLocation(
	ctx context.Context,
	id uuid.UUID,
	req model.TransactionLocationReq,
	ifMatch *int64,
) (*model.Transaction, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()
	budgetId := utils.MustBudgetID(txCtx)

	if (req.Lat == nil) != (req.Lng == nil) {
		return nil, errs.New(errs.CodeInvalidArgument, "lat and lng must both be set or both be null")
	}

	// Clearing the coordinates clears the name and source with them.
	var place model.Transaction
	if req.Lat != nil {
		if *req.Lat < -90 || *req.Lat > 90 || *req.Lng < -180 || *req.Lng > 180 {
			return nil, errs.New(errs.CodeInvalidArgument, "lat/lng out of range")
		}
		place = model.Transaction{
			LocationLat: req.Lat, LocationLng: req.Lng, LocationName: req.Name, LocationSource: &req.Source,
		}
		s.enrich(txCtx, &place)
	}

	var updated *model.Transaction
	err := write(txCtx, s.tx, "UPDATE_LOCATION", func(txCtx context.Context) error {
		if err := s.store.lockRow(txCtx, budgetId, id, ifMatch); err != nil {
			return err
		}
		if err := s.store.UpdateLocation(
			txCtx, budgetId, id, place.LocationLat, place.LocationLng, place.LocationName, place.LocationSource,
		); err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transaction location", err)
		}
		// Reloaded in the same database transaction, so the version returned
		// is the one this write left.
		var err error
		if updated, err = s.store.GetById(txCtx, budgetId, id); err != nil {
			return errs.Wrap(errs.CodeTransactionLookupFailed, "error reloading transaction", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

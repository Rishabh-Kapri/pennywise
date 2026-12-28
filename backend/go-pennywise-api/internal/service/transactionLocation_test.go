package service

import (
	"context"
	"errors"
	"testing"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTxnUpdateLocation_Validation(t *testing.T) {
	tests := map[string]model.TransactionLocationReq{
		"lat without lng":   {Lat: new(12.97)},
		"lng without lat":   {Lng: new(77.59)},
		"lat out of range":  {Lat: new(91.0), Lng: new(77.59)},
		"lng out of range":  {Lat: new(12.97), Lng: new(-181.0)},
		"both out of range": {Lat: new(-90.5), Lng: new(180.5)},
	}
	for name, req := range tests {
		t.Run(name, func(t *testing.T) {
			svc, d, f := setupTxn()

			_, err := svc.UpdateLocation(f.ctx, f.txnID, req, nil)

			assert.Equal(t, errs.CodeInvalidArgument, appCode(t, err))
			assert.Zero(t, d.dbTxn.counts(), "no transaction was opened")
			assert.Zero(t, d.geo.calls)
		})
	}
}

func TestTxnUpdateLocation_GeocodesMissingNameAndDefaultsSource(t *testing.T) {
	svc, d, f := setupTxn()
	lat, lng := 12.97, 77.64
	d.repo.On("UpdateLocation", txCtx, f.budgetID, f.txnID, &lat, &lng,
		mock.MatchedBy(func(n *string) bool { return n != nil && *n == "Blue Tokai, Indiranagar" }),
		mock.MatchedBy(func(s *model.LocationSource) bool { return s != nil && *s == model.LocationSourceManual }),
	).Return(nil).Once()
	reloaded := &model.Transaction{ID: f.txnID}
	// Reloaded inside the write's database transaction, so the version it
	// carries is the one this write left.
	d.repo.On("GetById", txCtx, f.budgetID, f.txnID).Return(reloaded, nil).Once()

	got, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{Lat: &lat, Lng: &lng, Source: "bogus"}, nil)

	require.NoError(t, err)
	assert.Same(t, reloaded, got)
	assert.Equal(t, 1, d.geo.calls)
	d.assertExpectations(t)
}

func TestTxnUpdateLocation_KeepsGivenNameAndSource(t *testing.T) {
	svc, d, f := setupTxn()
	lat, lng, name := 12.97, 77.64, "Office"
	auto := model.LocationSourceAuto
	d.repo.On("UpdateLocation", txCtx, f.budgetID, f.txnID, &lat, &lng, &name, &auto).Return(nil).Once()
	d.repo.On("GetById", mock.Anything, f.budgetID, f.txnID).Return(&model.Transaction{ID: f.txnID}, nil).Once()

	_, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{Lat: &lat, Lng: &lng, Name: &name, Source: auto}, nil)

	require.NoError(t, err)
	assert.Zero(t, d.geo.calls)
	d.assertExpectations(t)
}

func TestTxnUpdateLocation_GeocodeFailureStillSavesCoordinates(t *testing.T) {
	svc, d, f := setupTxn()
	d.geo.err = errors.New("nominatim timeout")
	lat, lng := 12.97, 77.64
	d.repo.On("UpdateLocation", txCtx, f.budgetID, f.txnID, &lat, &lng, (*string)(nil), mock.Anything).Return(nil).Once()
	d.repo.On("GetById", mock.Anything, f.budgetID, f.txnID).Return(&model.Transaction{ID: f.txnID}, nil).Once()

	_, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{Lat: &lat, Lng: &lng}, nil)

	require.NoError(t, err)
	d.assertExpectations(t)
}

func TestTxnUpdateLocation_ClearingPassesNils(t *testing.T) {
	svc, d, f := setupTxn()
	d.repo.On("UpdateLocation", txCtx, f.budgetID, f.txnID,
		(*float64)(nil), (*float64)(nil), (*string)(nil), (*model.LocationSource)(nil)).Return(nil).Once()
	d.repo.On("GetById", mock.Anything, f.budgetID, f.txnID).Return(&model.Transaction{ID: f.txnID}, nil).Once()

	_, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{}, nil)

	require.NoError(t, err)
	assert.Zero(t, d.geo.calls)
	d.assertExpectations(t)
}

func TestTxnUpdateLocation_Failures(t *testing.T) {
	t.Run("write fails", func(t *testing.T) {
		svc, d, f := setupTxn()
		d.repo.On("UpdateLocation", txCtx, f.budgetID, f.txnID, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(repository.ErrNotFound).Once()

		_, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{}, nil)

		assert.Equal(t, errs.CodeTransactionUpdateFailed, appCode(t, err))
		assert.ErrorIs(t, err, repository.ErrNotFound)
		d.repo.AssertNotCalled(t, "GetById", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("reload fails", func(t *testing.T) {
		svc, d, f := setupTxn()
		d.repo.On("UpdateLocation", txCtx, f.budgetID, f.txnID, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(nil).Once()
		d.repo.On("GetById", mock.Anything, f.budgetID, f.txnID).Return(nil, errors.New("boom")).Once()

		_, err := svc.UpdateLocation(f.ctx, f.txnID, model.TransactionLocationReq{}, nil)

		assert.Equal(t, errs.CodeTransactionLookupFailed, appCode(t, err))
	})
}

func TestTxnEnrichLocation(t *testing.T) {
	lat, lng := 12.97, 77.64
	auto := model.LocationSourceAuto
	bogus := model.LocationSource("bogus")

	tests := []struct {
		name       string
		txn        model.Transaction
		geo        *fakeGeocoder
		wantName   *string
		wantSource *model.LocationSource
		wantCalls  int
	}{
		{name: "no coordinates leaves the row alone", txn: model.Transaction{}, geo: &fakeGeocoder{name: "x"}},
		{name: "one coordinate leaves the row alone", txn: model.Transaction{LocationLat: &lat}, geo: &fakeGeocoder{name: "x"}},
		{
			name:       "missing name is geocoded, source defaults to manual",
			txn:        model.Transaction{LocationLat: &lat, LocationLng: &lng},
			geo:        &fakeGeocoder{name: "Indiranagar"},
			wantName:   new("Indiranagar"),
			wantSource: new(model.LocationSourceManual),
			wantCalls:  1,
		},
		{
			name:       "invalid source is replaced, existing name kept",
			txn:        model.Transaction{LocationLat: &lat, LocationLng: &lng, LocationName: new("Home"), LocationSource: &bogus},
			geo:        &fakeGeocoder{name: "x"},
			wantName:   new("Home"),
			wantSource: new(model.LocationSourceManual),
		},
		{
			name:       "valid source is kept",
			txn:        model.Transaction{LocationLat: &lat, LocationLng: &lng, LocationName: new("Home"), LocationSource: &auto},
			geo:        &fakeGeocoder{name: "x"},
			wantName:   new("Home"),
			wantSource: &auto,
		},
		{
			name:       "geocode failure keeps coordinates only",
			txn:        model.Transaction{LocationLat: &lat, LocationLng: &lng},
			geo:        &fakeGeocoder{err: errors.New("timeout")},
			wantSource: new(model.LocationSourceManual),
			wantCalls:  1,
		},
		{
			name:       "no geocoder configured",
			txn:        model.Transaction{LocationLat: &lat, LocationLng: &lng},
			wantSource: new(model.LocationSourceManual),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestTransactions(TransactionDeps{})
			if tt.geo != nil {
				svc.Locations.geocode = tt.geo
			}
			txn := tt.txn

			svc.Locations.enrich(context.Background(), &txn)

			assert.Equal(t, tt.wantName, txn.LocationName)
			assert.Equal(t, tt.wantSource, txn.LocationSource)
			if tt.geo != nil {
				assert.Equal(t, tt.wantCalls, tt.geo.calls)
			}
		})
	}
}

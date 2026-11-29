package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/anvayalabs/battery-api/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestDeleteEmptyDraftBatchPostgres(t *testing.T) {
	r := issuanceTestRepository(t)
	ctx := context.Background()
	exec := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := r.db.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	seed := func(t *testing.T, status string) (uuid.UUID, uuid.UUID) {
		t.Helper()
		tenantID, batchID := uuid.New(), uuid.New()
		exec(t, `INSERT INTO tenants(id) VALUES ($1)`, tenantID)
		exec(t, `INSERT INTO batches(id, tenant_id, status, batch_name) VALUES ($1,$2,$3,'Deletion fixture')`, batchID, tenantID, status)
		return tenantID, batchID
	}

	type state struct {
		status                                string
		passports, events, ledger, quota, net int
	}
	assertState := func(t *testing.T, tenantID, batchID uuid.UUID, want state) {
		t.Helper()
		var got state
		err := r.db.Pool.QueryRow(ctx, `
			SELECT COALESCE((SELECT status FROM batches WHERE id=$2), ''),
			       (SELECT count(*) FROM passports WHERE batch_id=$2 AND deleted_at IS NULL),
			       (SELECT count(*) FROM passport_events e JOIN passports p ON p.uuid=e.passport_id WHERE p.batch_id=$2),
			       (SELECT count(*) FROM transactions WHERE batch_id=$2),
			       t.quota_balance,
			       (SELECT COALESCE(sum(quota_change),0) FROM transactions WHERE batch_id=$2)
			FROM tenants t WHERE t.id=$1`, tenantID, batchID).Scan(&got.status, &got.passports, &got.events, &got.ledger, &got.quota, &got.net)
		if err != nil || got != want {
			t.Fatalf("batch state = %+v, want %+v; error = %v", got, want, err)
		}
	}

	t.Run("only an owned empty draft is deleted", func(t *testing.T) {
		tenantID, batchID := seed(t, models.BatchStatusDraft)
		otherTenant, _ := seed(t, models.BatchStatusDraft)
		if _, err := r.DeleteEmptyDraftBatch(ctx, batchID, otherTenant); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("foreign deletion: %v", err)
		}
		if _, err := r.DeleteEmptyDraftBatch(ctx, uuid.New(), tenantID); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("unknown batch deletion: %v", err)
		}
		assertState(t, tenantID, batchID, state{status: models.BatchStatusDraft, quota: 20})

		name, err := r.DeleteEmptyDraftBatch(ctx, batchID, tenantID)
		if err != nil || name != "Deletion fixture" {
			t.Fatalf("empty draft deletion = %q, %v", name, err)
		}
		assertState(t, tenantID, batchID, state{quota: 20})
		if _, err := r.GetBatch(ctx, batchID, tenantID); err == nil {
			t.Fatal("deleted batch is still visible")
		}
		if _, err := r.DeleteEmptyDraftBatch(ctx, batchID, tenantID); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("repeated deletion: %v", err)
		}
	})
	t.Run("active archived and drafts with historical passports are retained", func(t *testing.T) {
		for _, status := range []string{models.BatchStatusActive, models.BatchStatusArchived} {
			tenantID, batchID := seed(t, status)
			if _, err := r.DeleteEmptyDraftBatch(ctx, batchID, tenantID); !errors.Is(err, ErrBatchNotEmptyDraft) {
				t.Fatalf("delete %s: %v", status, err)
			}
			assertState(t, tenantID, batchID, state{status: status, quota: 20})
		}
		tenantID, batchID := seed(t, models.BatchStatusDraft)
		passportID, serial := uuid.New(), uuid.NewString()
		exec(t, `INSERT INTO passports(uuid,batch_id,serial_number,deleted_at) VALUES ($1,$2,$3,NOW())`, passportID, batchID, serial)
		exec(t, `INSERT INTO passport_events(id,passport_id) VALUES ($1,$2)`, uuid.New(), passportID)
		if _, err := r.DeleteEmptyDraftBatch(ctx, batchID, tenantID); !errors.Is(err, ErrBatchNotEmptyDraft) {
			t.Fatalf("delete draft with soft-deleted passport: %v", err)
		}
		assertState(t, tenantID, batchID, state{status: models.BatchStatusDraft, events: 1, quota: 20})
	})

	t.Run("draft with quota ledger history is retained", func(t *testing.T) {
		tenantID, batchID := seed(t, models.BatchStatusDraft)
		exec(t, `INSERT INTO transactions(id,tenant_id,batch_id,quota_change) VALUES ($1,$2,$3,0)`, uuid.New(), tenantID, batchID)
		if _, err := r.DeleteEmptyDraftBatch(ctx, batchID, tenantID); !errors.Is(err, ErrBatchNotEmptyDraft) {
			t.Fatalf("delete draft with quota history: %v", err)
		}
		assertState(t, tenantID, batchID, state{status: models.BatchStatusDraft, ledger: 1, quota: 20})
	})

	// Hold the winner's transaction open until PostgreSQL confirms the other
	// operation is blocked on it. This exercises both commit orderings.
	runRace := func(t *testing.T, winner func(context.Context, pgx.Tx) error, loser func(context.Context) error, wantErr error) {
		t.Helper()
		raceCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		tx, err := r.db.Pool.BeginTx(raceCtx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(raceCtx)
		if err := winner(raceCtx, tx); err != nil {
			t.Fatal(err)
		}
		result := make(chan error, 1)
		go func() { result <- loser(raceCtx) }()

		winnerPID := int32(tx.Conn().PgConn().PID())
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			var waiting bool
			if err := r.db.Pool.QueryRow(raceCtx, `
				SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`,
				winnerPID).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case err := <-result:
				t.Fatalf("second operation completed before the winner committed: %v", err)
			case <-raceCtx.Done():
				t.Fatal("second operation did not block on the winning transaction")
			case <-ticker.C:
			}
		}
		if err := tx.Commit(raceCtx); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-result:
			if !errors.Is(err, wantErr) {
				t.Fatalf("second operation returned %v, want %v", err, wantErr)
			}
		case <-raceCtx.Done():
			t.Fatal("second operation did not complete after commit")
		}
	}

	for _, tt := range []struct {
		name       string
		insertFrom string
		deleteWins bool
		want       state
	}{
		{"activation wins", "", false, state{status: models.BatchStatusActive, ledger: 1, quota: 20}},
		{"draft passport insertion wins", models.BatchStatusDraft, false, state{status: models.BatchStatusDraft, passports: 1, events: 1, quota: 20}},
		{"active passport issuance wins", models.BatchStatusActive, false, state{status: models.BatchStatusActive, passports: 1, events: 1, ledger: 1, quota: 19, net: -1}},
		{"deletion wins against activation", "", true, state{quota: 20}},
		{"deletion wins against passport insertion", models.BatchStatusDraft, true, state{quota: 20}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			initialStatus := models.BatchStatusDraft
			if tt.insertFrom != "" {
				initialStatus = tt.insertFrom
			}
			tenantID, batchID := seed(t, initialStatus)
			passportID := uuid.New()
			passports := []*models.Passport{{
				UUID: passportID, BatchID: batchID, SerialNumber: uuid.NewString(), Status: models.PassportStatusCreated,
				ManufactureDate: time.Now(), CreatedAt: time.Now(),
			}}
			events := []*models.PassportEvent{{ID: uuid.New(), PassportID: passportID, CreatedAt: time.Now(), Hash: "fixture-genesis"}}
			prepare := func(*models.Batch, *models.Tenant, []*ComponentTreeNode) (json.RawMessage, error) {
				return json.RawMessage(`{"version":2}`), nil
			}

			deleteInTx := func(ctx context.Context, tx pgx.Tx) error {
				_, err := deleteEmptyDraftBatchTx(ctx, tx, batchID, tenantID)
				return err
			}
			deleteBatch := func(ctx context.Context) error {
				_, err := r.DeleteEmptyDraftBatch(ctx, batchID, tenantID)
				return err
			}
			writeInTx := func(ctx context.Context, tx pgx.Tx) error {
				if tt.insertFrom == "" {
					_, err := activateBatchTx(ctx, tx, batchID, tenantID, prepare)
					return err
				}
				_, err := insertPassportsTx(ctx, tx, batchID, tenantID, tt.insertFrom, passports, events, prepare)
				return err
			}
			writeBatch := func(ctx context.Context) error {
				if tt.insertFrom == "" {
					_, err := r.ActivateBatchAtomic(ctx, batchID, tenantID, prepare)
					return err
				}
				_, err := r.InsertPassportsAtomic(ctx, batchID, tenantID, tt.insertFrom, passports, events, prepare)
				return err
			}

			if tt.deleteWins {
				runRace(t, deleteInTx, writeBatch, ErrIssuanceChanged)
			} else {
				runRace(t, writeInTx, deleteBatch, ErrBatchNotEmptyDraft)
			}
			assertState(t, tenantID, batchID, tt.want)
			if tt.want.passports > 0 {
				var hash, version string
				err := r.db.Pool.QueryRow(ctx, `
					SELECT e.hash, COALESCE(p.batch_snapshot->>'version','')
					FROM passports p JOIN passport_events e ON e.passport_id=p.uuid WHERE p.uuid=$1`, passportID).Scan(&hash, &version)
				wantVersion := ""
				if tt.insertFrom == models.BatchStatusActive {
					wantVersion = "2"
				}
				if err != nil || hash != "fixture-genesis" || version != wantVersion {
					t.Fatalf("passport and genesis state = version %q, hash %q, error %v", version, hash, err)
				}
			}
		})
	}
}

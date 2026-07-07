package repository

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/hamidovnorbek/task/internal/models"
)

// testPool is a live pool against a throwaway Postgres container, shared by all
// integration tests in this package. It is nil in -short mode.
var testPool *pgxpool.Pool

// TestMain spins up one Postgres container for the whole package (unless
// -short), applies the real migration files via the container's init scripts,
// and tears everything down afterwards.
func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run()) // integration tests skip themselves; unit tests still run
	}

	ctx := context.Background()

	scripts, err := upMigrationScripts()
	if err != nil {
		fmt.Fprintf(os.Stderr, "locate migrations: %v\n", err)
		os.Exit(1)
	}

	pgc, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("drivers"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		postgres.WithInitScripts(scripts...),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}

	connStr, err := pgc.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "connection string: %v\n", err)
		os.Exit(1)
	}

	testPool, err = pgxpool.New(ctx, connStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create pool: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()

	testPool.Close()
	if err := pgc.Terminate(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "terminate container: %v\n", err)
	}
	os.Exit(code)
}

// upMigrationScripts returns the .up.sql migration files in version order, so
// the integration tests exercise exactly the schema that ships.
func upMigrationScripts() ([]string, error) {
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.up.sql"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no *.up.sql migration files found")
	}
	sort.Strings(files)
	return files, nil
}

func resetDrivers(t *testing.T) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), "TRUNCATE drivers"); err != nil {
		t.Fatalf("truncate drivers: %v", err)
	}
}

func newDriver(phone, license, plate string) *models.Driver {
	return &models.Driver{
		ID:            uuid.New(),
		FullName:      "Ali Valiyev",
		Phone:         phone,
		LicenseNumber: license,
		CarModel:      "Chevrolet Cobalt",
		CarPlate:      plate,
		Status:        models.StatusActive,
	}
}

func TestIntegration_CRUDCycle(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	resetDrivers(t)
	ctx := context.Background()
	repo := NewDriverRepository(testPool)

	d := newDriver("+998901112233", "LIC-1", "01A111AA")
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if d.CreatedAt.IsZero() || d.UpdatedAt.IsZero() {
		t.Fatal("Create did not populate created_at/updated_at")
	}

	got, err := repo.GetByID(ctx, d.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Phone != d.Phone || got.Status != models.StatusActive {
		t.Errorf("GetByID returned %+v", got)
	}

	newModel := "Chevrolet Malibu"
	upd, err := repo.Update(ctx, d.ID, models.DriverUpdate{CarModel: &newModel})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if upd.CarModel != newModel {
		t.Errorf("car_model = %q, want %q", upd.CarModel, newModel)
	}
	if upd.UpdatedAt.Before(d.CreatedAt) {
		t.Error("updated_at was not refreshed")
	}

	st, err := repo.UpdateStatus(ctx, d.ID, models.StatusBlocked)
	if err != nil {
		t.Fatalf("UpdateStatus: %v", err)
	}
	if st.Status != models.StatusBlocked {
		t.Errorf("status = %q, want blocked", st.Status)
	}

	_, total, err := repo.List(ctx, models.ListFilter{Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}

	if err := repo.SoftDelete(ctx, d.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	if _, err := repo.GetByID(ctx, d.ID); !errors.Is(err, models.ErrDriverNotFound) {
		t.Errorf("GetByID after delete = %v, want ErrDriverNotFound", err)
	}
	if _, total, _ := repo.List(ctx, models.ListFilter{Page: 1, Limit: 20}); total != 0 {
		t.Errorf("total after delete = %d, want 0", total)
	}
	if err := repo.SoftDelete(ctx, d.ID); !errors.Is(err, models.ErrDriverNotFound) {
		t.Errorf("double SoftDelete = %v, want ErrDriverNotFound", err)
	}
}

func TestIntegration_PartialUniqueIndexFreesOnDelete(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	resetDrivers(t)
	ctx := context.Background()
	repo := NewDriverRepository(testPool)

	const phone = "+998907654321"
	a := newDriver(phone, "LIC-A", "01A222BB")
	if err := repo.Create(ctx, a); err != nil {
		t.Fatalf("create A: %v", err)
	}

	// An active duplicate phone collides.
	b := newDriver(phone, "LIC-B", "01A333CC")
	if err := repo.Create(ctx, b); !errors.Is(err, models.ErrPhoneExists) {
		t.Fatalf("create B = %v, want ErrPhoneExists", err)
	}

	// Soft-deleting A frees the phone for a new active driver.
	if err := repo.SoftDelete(ctx, a.ID); err != nil {
		t.Fatalf("soft delete A: %v", err)
	}
	c := newDriver(phone, "LIC-C", "01A444DD")
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create C after freeing phone = %v, want success", err)
	}
}

func TestIntegration_ConflictMapping(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	resetDrivers(t)
	ctx := context.Background()
	repo := NewDriverRepository(testPool)

	base := newDriver("+998900000001", "LIC-BASE", "01A000AA")
	if err := repo.Create(ctx, base); err != nil {
		t.Fatalf("create base: %v", err)
	}

	tests := []struct {
		name    string
		driver  *models.Driver
		wantErr error
	}{
		{"duplicate phone", newDriver("+998900000001", "LIC-X", "01A000XX"), models.ErrPhoneExists},
		{"duplicate license", newDriver("+998900000002", "LIC-BASE", "01A000YY"), models.ErrLicenseExists},
		{"duplicate plate", newDriver("+998900000003", "LIC-Z", "01A000AA"), models.ErrPlateExists},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := repo.Create(ctx, tt.driver)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Create = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestIntegration_Idempotency(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	if _, err := testPool.Exec(context.Background(), "TRUNCATE drivers, idempotency_keys"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	ctx := context.Background()
	repo := NewDriverRepository(testPool)

	const key = "order-42"
	fp := "fingerprint-A"

	first := newDriver("+998905550001", "LIC-IDEM", "01A555AA")
	got, replayed, err := repo.CreateIdempotent(ctx, key, fp, first)
	if err != nil || replayed {
		t.Fatalf("first CreateIdempotent = (replayed %v, err %v), want (false, nil)", replayed, err)
	}
	originalID := got.ID

	// Same key + fingerprint, even with a different candidate driver: replay the
	// original, do not create a second row.
	retry := newDriver("+998905550001", "LIC-IDEM", "01A555AA")
	got, replayed, err = repo.CreateIdempotent(ctx, key, fp, retry)
	if err != nil {
		t.Fatalf("replay error: %v", err)
	}
	if !replayed || got.ID != originalID {
		t.Fatalf("replay = (replayed %v, id %s), want (true, %s)", replayed, got.ID, originalID)
	}
	if _, total, _ := repo.List(ctx, models.ListFilter{Page: 1, Limit: 20}); total != 1 {
		t.Errorf("total = %d, want 1 (no duplicate created)", total)
	}

	// Same key, different fingerprint: conflict.
	if _, _, err := repo.CreateIdempotent(ctx, key, "fingerprint-B", newDriver("+998905550009", "LIC-X", "01A555XX")); !errors.Is(err, models.ErrIdempotencyKeyConflict) {
		t.Fatalf("mismatched fingerprint = %v, want ErrIdempotencyKeyConflict", err)
	}

	// A fresh key whose driver violates a unique constraint fails and rolls the
	// key back (so it is not persisted).
	if _, _, err := repo.CreateIdempotent(ctx, "order-99", "fp", newDriver("+998905550001", "LIC-DUP", "01A999ZZ")); !errors.Is(err, models.ErrPhoneExists) {
		t.Fatalf("duplicate phone under new key = %v, want ErrPhoneExists", err)
	}
	var count int
	if err := testPool.QueryRow(ctx, "SELECT count(*) FROM idempotency_keys WHERE key = 'order-99'").Scan(&count); err != nil {
		t.Fatalf("count keys: %v", err)
	}
	if count != 0 {
		t.Errorf("rolled-back key was persisted (count=%d)", count)
	}
}

func TestIntegration_ListFilterAndSearch(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}
	resetDrivers(t)
	ctx := context.Background()
	repo := NewDriverRepository(testPool)

	jasur := newDriver("+998901000001", "LIC-1", "01A001AA")
	jasur.FullName = "Jasur Karimov"
	bekzod := newDriver("+998902000002", "LIC-2", "01A002BB")
	bekzod.FullName = "Bekzod Rahimov"
	bekzod.Status = models.StatusInactive
	for _, d := range []*models.Driver{jasur, bekzod} {
		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("seed create: %v", err)
		}
	}

	active := models.StatusActive
	if _, total, err := repo.List(ctx, models.ListFilter{Page: 1, Limit: 20, Status: &active}); err != nil || total != 1 {
		t.Fatalf("status filter total = %d (err %v), want 1", total, err)
	}

	got, total, err := repo.List(ctx, models.ListFilter{Page: 1, Limit: 20, Search: "karimov"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if total != 1 || got[0].FullName != "Jasur Karimov" {
		t.Errorf("case-insensitive search 'karimov' returned total=%d %+v", total, got)
	}

	// Search also matches a phone fragment.
	if _, total, err := repo.List(ctx, models.ListFilter{Page: 1, Limit: 20, Search: "901000001"}); err != nil || total != 1 {
		t.Errorf("phone search total = %d (err %v), want 1", total, err)
	}
}

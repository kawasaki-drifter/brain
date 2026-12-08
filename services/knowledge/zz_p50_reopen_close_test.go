package knowledge

import (
	"path/filepath"
	"testing"
)

// 24SPILL-P50: ReopenUnsealed must close the store it REPLACES. The caller publishes the returned store and
// relies (in its own comment) on the reopen having closed the one that was serving; before the fix the
// unsealed path left the replaced store's DB connection and WAL open on every /v1/provision/ingest.
func TestReopenUnsealed_ClosesTheReplacedStore(t *testing.T) {
	dir := t.TempDir()
	old, err := Open(filepath.Join(dir, "old.db"))
	if err != nil {
		t.Fatalf("open old: %v", err)
	}
	served, err := ReopenUnsealed(filepath.Join(dir, "new.db"), old)
	if err != nil {
		t.Fatalf("ReopenUnsealed: %v", err)
	}
	t.Cleanup(func() { _ = served.Close() })

	if !old.closed.Load() {
		t.Fatalf("24SPILL-P50: ReopenUnsealed returned a served store but did NOT close the store it replaced " +
			"— its DB connection and WAL leak on every re-provision.")
	}
	if served.closed.Load() {
		t.Fatalf("the SERVED store must stay open — only the replaced one is closed.")
	}
}

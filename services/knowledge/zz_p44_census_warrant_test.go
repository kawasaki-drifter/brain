package knowledge

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// 24SPILL-P44: the census warrant must be produced THROUGH parseCertify/certifySealedImage so that removing
// a detector from the product path is visible. The §6.1 probe previously called certifyImageDeclaresTheMission
// and certifyImageReadsOut directly, so the warrant measured the detectors and never the product — unwiring
// either from parseCertify left the warrant at 130/130 (100.0 %) on a product with one detector deleted.
//
// FIX: p38CertifyHalves now calls parseCertify for the primary verdict (see p38_readback_coverage_probe_test.go).
//
// P-b/c: the domain must contain at least one payload from the non-nesting row where membership detects but
// quick_check is blind: DROP TABLE record. Verified here: parseCertify REFUSES this image.

func TestP44_DropRecordTableIsRefusedByParseCertify(t *testing.T) {
	// Build a mission image and drop the record table.
	path := p38BuildMission(t, 60, 40)

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("SETUP: open for drop: %v", err)
	}
	if _, err := raw.Exec(`DROP TABLE record`); err != nil {
		_ = raw.Close()
		t.Fatalf("SETUP: DROP TABLE record: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("SETUP: close after drop: %v", err)
	}

	// parseCertify must REFUSE a record-table-dropped image.
	// This is P44 (P-c): the gateable property is behavioural, not a grep.
	if err := parseCertify(path); err == nil {
		t.Fatalf("24SPILL-P44 (P-c): parseCertify returned nil over an image with DROP TABLE record — "+
			"the membership detector is not wired into the product's certification path, or the DROP had "+
			"no effect. The census warrant is over a product that cannot detect this input class.")
	}
}

func TestP44_CertifySealedImageRefusesDropRecord(t *testing.T) {
	// P44 (P-c) via certifySealedImage — the Seal's own certification path.
	dir := t.TempDir()
	path := p38BuildMission(t, 60, 40)

	raw, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("SETUP: open for drop: %v", err)
	}
	if _, err := raw.Exec(`DROP TABLE record`); err != nil {
		_ = raw.Close()
		t.Fatalf("SETUP: DROP TABLE record: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("SETUP: close after drop: %v", err)
	}

	pt, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("SETUP: read image bytes: %v", err)
	}

	workPath := filepath.Join(dir, "work.db")
	if err := certifySealedImage(pt, workPath); err == nil {
		t.Fatalf("24SPILL-P44 (P-c): certifySealedImage returned nil over a DROP TABLE record image — "+
			"the Seal's certification path does not check appliance-table membership. " +
			"An image missing the record table would be sealed and accepted.")
	}
}

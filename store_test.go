package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/buyer-social-audit-capa-tracker/internal/audit"
)

func TestMissingFileStartsEmptyAndWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("opening: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("opening the store created the file; looking at the tool should leave nothing behind")
	}
	store.Read(func(r *audit.Register) {
		if len(r.Docs) != 0 || len(r.Ledger.Entries) != 0 {
			t.Error("a fresh register is not empty")
		}
	})
}

// A data file the tool cannot read must stop the tool, never start it with an
// empty register: a manager shown an empty corrective-action list would
// reasonably conclude there was nothing outstanding.
func TestCorruptFileRefusesToStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(`{"ledger": {"entries": [ this is not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenStore(path)
	if err == nil {
		t.Fatal("a corrupt data file started quietly")
	}
	if !strings.Contains(err.Error(), "must never be shown as an empty one") {
		t.Errorf("error %q should say why it refuses", err)
	}
}

func TestEmptyFileIsNotCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Errorf("a zero-length file should load as an empty register: %v", err)
	}
}

func TestSaveIsOwnerOnlyAndSurvivesAReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *audit.Register) error {
		_, err := r.PutDocument(audit.Document{
			Label: "Age proof file", Sensitive: true, Locator: "HR cabinet 1",
		}, "2026-12-15T10:00:00Z")
		return err
	}); err != nil {
		t.Fatalf("writing: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("permissions %o, want 600 — this file points at age proofs", perm)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	reopened.Read(func(r *audit.Register) {
		if len(r.Docs) != 1 || r.Docs[0].Label != "Age proof file" {
			t.Errorf("the row did not survive the reopen: %+v", r.Docs)
		}
		if r.Docs[0].Key == "" {
			t.Error("the key was lost")
		}
	})
}

func TestRejectedWriteSavesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Write(func(r *audit.Register) error {
		_, putErr := r.PutDocument(audit.Document{}, "2026-12-15T10:00:00Z") // no label
		return putErr
	})
	if err == nil {
		t.Fatal("an invalid row was accepted")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Error("a rejected write created the data file")
	}
	store.Read(func(r *audit.Register) {
		if len(r.Docs) != 0 {
			t.Error("a rejected write left a row in memory")
		}
	})
}

func TestNoTemporaryFilesAreLeftBehind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := store.Write(func(r *audit.Register) error {
			_, err := r.PutDocument(audit.Document{Label: "row"}, "2026-12-15T10:00:00Z")
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("a temporary file was left behind: %s", e.Name())
		}
	}
}

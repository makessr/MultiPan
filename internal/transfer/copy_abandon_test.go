package transfer

import (
	"path/filepath"
	"testing"
	"time"
)

func abandonCopyFixture(t *testing.T) *Manager {
	t.Helper()
	m, err := NewManager(filepath.Join(t.TempDir(), "state.enc"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	p := Account{ID: "p", Kind: "pan123", Endpoint: Pan123API, Secret: "fixture"}
	m.accounts = []Account{p}
	now := time.Now()
	entry := MoveBatchEntry{Input: MoveFileInput{AccountID: "p", ParentID: "0", EntryID: "file", Name: "file.txt", DestinationID: "0"}}
	m.copies["stale"] = &copyOperation{saved: diskCopy{Scope: downloadScope(p), Submitted: true, Input: entry, Receipt: CopyReceipt{ID: "stale", AccountID: "p", Name: "file.txt", State: "unknown", Created: now}}}
	m.copies["done"] = &copyOperation{saved: diskCopy{Scope: downloadScope(p), Submitted: true, Input: entry, Receipt: CopyReceipt{ID: "done", AccountID: "p", Name: "file.txt", State: "confirmed", Created: now}}}
	m.copies["running"] = &copyOperation{running: true, saved: diskCopy{Scope: downloadScope(p), Submitted: true, Input: entry, Receipt: CopyReceipt{ID: "running", AccountID: "p", Name: "file.txt", State: "unknown", Created: now}}}
	return m
}

func TestAbandonCopyRemovesOnlyUnknownRecords(t *testing.T) {
	m := abandonCopyFixture(t)
	if err := m.AbandonCopy("p", "stale"); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.copies["stale"]; ok {
		t.Fatal("stale record still present")
	}
	if err := m.AbandonCopy("p", "done"); err == nil {
		t.Fatal("confirmed record abandoned")
	}
	if err := m.AbandonCopy("p", "running"); err == nil {
		t.Fatal("running record abandoned")
	}
	if err := m.AbandonCopy("other", "done"); err == nil {
		t.Fatal("wrong account accepted")
	}
	if err := m.AbandonCopy("p", "missing"); err == nil {
		t.Fatal("missing record accepted")
	}
	saved, err := readState(m.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range saved.Copies {
		if d.Receipt.ID == "stale" {
			t.Fatal("abandoned record came back after reload")
		}
	}
}

package transfer

import (
	"testing"
)

func TestCopyManifestRejectsInvalidPersistedSnapshot(t *testing.T) {
	size := int64(0)
	d := diskCopy{Input: MoveBatchEntry{Input: MoveFileInput{AccountID: "a", ParentID: "/s", DestinationID: "/d", EntryID: "/s/f", Name: "f"}}, Source: CloudEntry{ID: "/s/f", Name: "f", Size: &size}, Manifest: []CopyManifestItem{{Size: 0}}}
	if !validCopyManifest(d) {
		t.Fatal("zero byte manifest rejected")
	}
	d.Manifest = append(d.Manifest, CopyManifestItem{Path: "../escape"})
	if validCopyManifest(d) {
		t.Fatal("invalid manifest accepted")
	}
}

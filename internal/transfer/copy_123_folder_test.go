package transfer

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPreparePan123FolderCreateUsesInfoFileID(t *testing.T) {
	client := &http.Client{Transport: quarkTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/b/api/file/upload_request" {
			t.Errorf("unexpected path %s", r.URL.Path)
			return quarkResponse(`{"code":0,"data":{}}`, nil), nil
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		if body["parentFileId"] != "7" || body["fileName"] != "MultiPan-复制-x" || body["type"] != float64(1) || body["duplicate"] != float64(1) {
			t.Errorf("unexpected create payload %s", raw)
			return quarkResponse(`{"code":0,"data":{}}`, nil), nil
		}
		return quarkResponse(`{"code":0,"data":{"FileId":0,"Reuse":false,"Info":{"FileId":37841278,"FileName":"MultiPan-复制-x","Type":1,"Size":0,"ParentFileId":7}}}`, nil), nil
	})}
	create, err := preparePan123FolderCreate(context.Background(), client, Account{Kind: "pan123", Endpoint: Pan123API, Secret: "x"}, "7", "MultiPan-复制-x")
	if err != nil {
		t.Fatal(err)
	}
	id, err := create()
	if err != nil {
		t.Fatal(err)
	}
	if id != "37841278" {
		t.Fatalf("id = %q", id)
	}
}

func TestPreparePan123FolderCreateRejectsMismatchedFileIDs(t *testing.T) {
	client := &http.Client{Transport: quarkTransport(func(*http.Request) (*http.Response, error) {
		return quarkResponse(`{"code":0,"data":{"FileId":111,"Info":{"FileId":222,"FileName":"x","Type":1}}}`, nil), nil
	})}
	create, err := preparePan123FolderCreate(context.Background(), client, Account{Kind: "pan123", Endpoint: Pan123API, Secret: "x"}, "7", "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := create(); err == nil || !strings.Contains(err.Error(), "受理信息不一致") {
		t.Fatalf("err = %v", err)
	}
}

package transfer

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShareCtwebCreatesLinkAndKeepsPasscodeQuery(t *testing.T) {
	var submitted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/home/workspace/manage/list":
			io.WriteString(w, `{"code":200,"total":1,"data":[{"id":7,"is_default":1}]}`)
		case "/home/file/share/create-individual-links":
			json.NewDecoder(r.Body).Decode(&submitted)
			if submitted["workspace_id"] != float64(7) {
				io.WriteString(w, `{"code":400,"message":"workspace_id 参数无效"}`)
				return
			}
			io.WriteString(w, `{"code":200,"message":"Success","message_key":"api.share.links_ready","data":{"passcode":"xP6959wU","share_links":[{"id":"d169438256","name":"test","passcode":"xP6959wU","size":0,"type":"folder","url":"https://url65.ctfile.com/d/66549965-169438256-3782b8?p=xP6959wU"}]}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	op := &shareOperation{in: ShareInput{ParentID: "d0", EntryID: "d169438256", Name: "test", Folder: true, Action: "create"}}
	result := shareCtweb(context.Background(), srv.Client(), ctWebTestAccount(srv.URL), op, false)
	if result.State != "ready" {
		t.Fatalf("state = %q, message = %q", result.State, result.Message)
	}
	if result.URL != "https://url65.ctfile.com/d/66549965-169438256-3782b8?p=xP6959wU" {
		t.Fatalf("url = %q", result.URL)
	}
	if result.Password != "xP6959wU" {
		t.Fatalf("password = %q", result.Password)
	}
	if submitted["ids"] != "d169438256" {
		t.Fatalf("ids = %v", submitted["ids"])
	}
}

func TestShareCtwebCheckIsUnknown(t *testing.T) {
	op := &shareOperation{in: ShareInput{ParentID: "d0", EntryID: "d169438256", Name: "test", Folder: true, Action: "create"}}
	result := shareCtweb(context.Background(), http.DefaultClient, ctWebTestAccount("https://api.ctfile.com"), op, true)
	if result.State != "unknown" {
		t.Fatalf("state = %q", result.State)
	}
}

func TestValidCtwebShareURL(t *testing.T) {
	if _, e := shareURL("ctweb", "https://url65.ctfile.com/d/66549965-169438256-3782b8?p=xP6959wU"); e != nil {
		t.Fatalf("valid link rejected: %v", e)
	}
	for _, raw := range []string{
		"https://ctfile.com/f/1-2-3",
		"https://url65.ctfile.com.evil.com/d/66549965-169438256-3782b8",
		"https://url65.ctfile.com/d/short",
	} {
		if _, e := shareURL("ctweb", raw); e == nil {
			t.Fatalf("invalid link accepted: %s", raw)
		}
	}
}

func TestValidateShareCtwebRejectsAccessOptions(t *testing.T) {
	a := Account{ID: "ct", Kind: "ctweb", Endpoint: CtWebAPI, Secret: "token"}
	base := ShareInput{ParentID: "d0", EntryID: "d169438256", Name: "test", Folder: true, Action: "create"}
	if e := validateShare(a, base); e != nil {
		t.Fatalf("valid request rejected: %v", e)
	}
	if e := validateShare(a, ShareInput{ParentID: "d0", EntryID: "d169438256", Name: "test", Folder: true, Action: "create", Days: 7}); e == nil {
		t.Fatal("days accepted for ctweb")
	}
	if e := validateShare(a, ShareInput{ParentID: "d0", EntryID: "d169438256", Name: "test", Folder: true, Action: "create", Password: "abcd"}); e == nil {
		t.Fatal("password accepted for ctweb")
	}
	// Accounts saved without an explicit endpoint fall back to the CTFile web
	// API, so sharing must accept them too.
	noEndpoint := Account{ID: "ct", Kind: "ctweb", Secret: "token"}
	if e := validateShare(noEndpoint, base); e != nil {
		t.Fatalf("empty endpoint rejected: %v", e)
	}
	if e := validateShare(a, ShareInput{ParentID: "d0", EntryID: "", Name: "test", Folder: true, Action: "create"}); e == nil {
		t.Fatal("empty entry accepted for ctweb")
	}
}

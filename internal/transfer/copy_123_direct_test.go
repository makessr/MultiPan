package transfer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestPan123DirectCopyBatchPreflight(t *testing.T) {
	for _, scenario := range []string{"valid", "target-conflict", "selection-conflict", "mixed", "mixed-conflict",
		"folder-child-missing-md5", "folder-child-limit", "missing-md5"} {
		t.Run(scenario, func(t *testing.T) {
			a := Account{ID: "fixture", Kind: "pan123", Endpoint: Pan123API}
			makeEntry := func(id, name string) MoveBatchEntry {
				return MoveBatchEntry{Input: MoveFileInput{
					AccountID: a.ID, EntryID: id, Name: name, ParentID: "0", DestinationID: "50",
					SourceTrail: []CloudFolder{{ID: "0"}}, DestinationTrail: []CloudFolder{{ID: "0"}, {ID: "50"}},
				}}
			}
			batch := []MoveBatchEntry{makeEntry("12", "first"), makeEntry("13", "second")}
			if scenario == "selection-conflict" {
				batch[1].Input.Name = "FIRST"
			}
			batch[1].Folder = scenario == "mixed" || scenario == "mixed-conflict" ||
				scenario == "folder-child-missing-md5" || scenario == "folder-child-limit"
			reads := 0
			client := &http.Client{Transport: quarkTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != "/b/api/file/list/new" {
					t.Fatal("preflight attempted a non-listing request", r.URL)
				}
				reads++
				const hash = "d41d8cd98f00b204e9800998ecf8427e"
				row := func(id, parent, kind int, name, digest string) map[string]any {
					return map[string]any{"FileId": id, "ParentFileId": parent, "FileName": name, "Type": kind, "Size": 10, "Etag": digest}
				}
				entries := []map[string]any{}
				switch r.URL.Query().Get("parentFileId") {
				case "0":
					secondHash := hash
					if scenario == "missing-md5" {
						secondHash = ""
					}
					secondKind := 0
					if batch[1].Folder {
						secondKind, secondHash = 1, ""
					}
					entries = append(entries, row(12, 0, 0, "first", hash), row(13, 0, secondKind, "second", secondHash), row(50, 0, 1, "Target", ""))
				case "13":
					switch scenario {
					case "folder-child-missing-md5":
						entries = append(entries, row(99, 13, 0, "child", ""))
					case "folder-child-limit":
						for i := 0; i < 51; i++ {
							entries = append(entries, row(100+i, 13, 0, fmt.Sprintf("child-%d", i), hash))
						}
					default:
						entries = append(entries, row(99, 13, 0, "child", hash))
					}
				case "50":
					if scenario == "target-conflict" || scenario == "mixed-conflict" {
						entries = append(entries, row(80, 50, 1, "SECOND", ""))
					}
				}
				return quarkResponse(quarkData(map[string]any{"InfoList": entries, "Next": -1}), nil), nil
			})}
			manager := &Manager{accounts: []Account{a}}
			err := manager.validateNativeCopyBatch(context.Background(), client, batch, "pan123", true)
			if (err == nil) != (scenario == "valid" || scenario == "mixed") || len(manager.copies) != 0 {
				t.Fatalf("unexpected read-only preflight outcome: %v", err)
			}
			if (reads == 0) != (scenario == "selection-conflict") {
				t.Fatalf("unexpected directory reads: %d", reads)
			}
		})
	}
}

func TestPan123DirectCopyUsesNativeCopy(t *testing.T) {
	const hash = "d41d8cd98f00b204e9800998ecf8427e"
	old := pan123CopyPollInterval
	pan123CopyPollInterval = time.Millisecond
	defer func() { pan123CopyPollInterval = old }()
	for _, scenario := range []string{"success", "immediate", "same-name", "task-failed", "missing-entry"} {
		t.Run(scenario, func(t *testing.T) {
			a := Account{ID: "fixture", Kind: "pan123", Endpoint: Pan123API}
			d := diskCopy{Direct123: true, Receipt: CopyReceipt{ID: "c1", State: "working"}, Input: MoveBatchEntry{Input: MoveFileInput{
				AccountID: a.ID, EntryID: "12", ParentID: "0", DestinationID: "50", Name: "file",
				SourceTrail: []CloudFolder{{ID: "0"}}, DestinationTrail: []CloudFolder{{ID: "0"}, {ID: "50"}},
			}}}
			row := func(id, parent, kind int, name, md5 string) map[string]any {
				return map[string]any{"FileId": id, "ParentFileId": parent, "FileName": name, "Type": kind, "Size": 512 << 20, "Etag": md5}
			}
			var checkpoint diskCopy
			copyRequests, taskRequests := 0, 0
			client := &http.Client{Transport: quarkTransport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case "/b/api/file/list/new":
					entries := []map[string]any{}
					switch r.URL.Query().Get("parentFileId") {
					case "0":
						entries = append(entries, row(12, 0, 0, "file", hash), row(50, 0, 1, "Target", ""))
					case "50":
						if scenario == "same-name" {
							entries = append(entries, row(80, 50, 0, "file", hash))
						}
						if copyRequests > 0 && scenario != "task-failed" && scenario != "missing-entry" {
							entries = append(entries, row(75, 50, 0, "file", hash))
						}
					}
					return quarkResponse(quarkData(map[string]any{"InfoList": entries, "Next": -1}), nil), nil
				case "/b/api/restful/goapi/v1/file/copy/async":
					copyRequests++
					if !checkpoint.Submitted || checkpoint.Pan123 == nil || checkpoint.Pan123.TaskID != "" || checkpoint.Pan123.Immediate {
						t.Fatal("copy without an earlier checkpoint")
					}
					var body struct {
						FileList []struct {
							FileID json.Number `json:"fileId"`
							Parent json.Number `json:"parentFileId"`
							Size   int64       `json:"size"`
							ETag   string      `json:"etag"`
						} `json:"fileList"`
						Target json.Number `json:"targetFileId"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.FileList) != 1 ||
						body.FileList[0].FileID != "12" || body.FileList[0].Parent != "0" ||
						body.FileList[0].Size != 512<<20 || body.FileList[0].ETag != hash || body.Target != "50" {
						t.Fatalf("incorrect native copy payload: %#v, %v", body, err)
					}
					if scenario == "immediate" {
						return quarkResponse(quarkData(map[string]any{"mode": 2}), nil), nil
					}
					return quarkResponse(quarkData(map[string]any{"mode": 1, "taskId": 9}), nil), nil
				case "/b/api/restful/goapi/v1/file/copy/task":
					taskRequests++
					if r.URL.Query().Get("taskId") != "9" {
						t.Fatalf("unexpected task query: %s", r.URL.RawQuery)
					}
					status := 2
					if scenario == "task-failed" {
						status = 3
					}
					return quarkResponse(quarkData(map[string]any{"taskId": 9, "status": status}), nil), nil
				default:
					t.Fatal("unexpected request", r.URL)
					return nil, nil
				}
			})}
			entry, err := startPan123DirectCopy(context.Background(), client, a, d, func(saved diskCopy) error {
				if !validSavedCopy(saved) || !validCopyManifest(saved) {
					t.Fatal("invalid checkpoint")
				}
				checkpoint = saved
				proof := *saved.Pan123
				checkpoint.Pan123 = &proof
				return nil
			})
			switch scenario {
			case "success", "immediate":
				if err != nil || entry.ID != "75" || copyRequests != 1 {
					t.Fatalf("unexpected result: %v, %d copy requests, entry ID %q", err, copyRequests, entry.ID)
				}
				if scenario == "immediate" && taskRequests != 0 {
					t.Fatalf("immediate copy polled a task: %d", taskRequests)
				}
				if scenario == "success" && taskRequests == 0 {
					t.Fatal("asynchronous copy did not poll the task")
				}
				if _, err := checkPan123DirectCopy(context.Background(), client, a, checkpoint); err != nil || copyRequests != 1 {
					t.Fatalf("unexpected read-only recovery result: %v, %d copy requests", err, copyRequests)
				}
			default:
				if err == nil {
					t.Fatal("expected a failure")
				}
				if scenario == "same-name" && copyRequests != 0 {
					t.Fatalf("same-name conflict still sent a copy request: %d", copyRequests)
				}
			}
		})
	}
}

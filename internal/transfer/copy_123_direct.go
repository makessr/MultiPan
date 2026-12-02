package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (m *Manager) ValidatePan123DirectCopyBatch(ctx context.Context, rows []MoveBatchEntry) error {
	return m.validateNativeCopyBatch(ctx, NewHTTPUploader().Client, rows, "pan123", true)
}

func checkDirectCopyName(page FilePage, name string) error {
	for _, row := range page.Entries {
		if strings.EqualFold(row.Name, name) {
			return fmt.Errorf("目标已有同名项目「%s」，未提交", name)
		}
	}
	return nil
}

func validSavedPan123DirectCopy(d diskCopy) bool {
	if !d.Direct123 || d.Input.Folder || d.Guangya != nil || d.Receipt.OutputFolder != "" || !validPan123CopyInput(d.Input) {
		return false
	}
	p := d.Pan123
	if !d.Submitted {
		return p == nil
	}
	in := d.Input.Input
	if p == nil || p.FolderID != "" || !validContentVersion("pan123", p.MD5) {
		return false
	}
	if p.FileID != "" && (!valid123Folder(p.FileID) || p.FileID == "0" || p.FileID == in.EntryID ||
		p.FileID == in.ParentID || p.FileID == in.DestinationID) {
		return false
	}
	return p.TaskID == "" || !p.Immediate && valid123Folder(p.TaskID) && p.TaskID != "0"
}

func startPan123DirectCopy(ctx context.Context, client *http.Client, a Account, d diskCopy, persist func(diskCopy) error) (CloudEntry, error) {
	in := d.Input.Input
	if a.Kind != "pan123" || a.Endpoint != Pan123API || !validSavedPan123DirectCopy(d) || d.Submitted {
		return CloudEntry{}, errors.New("123 直接复制来源或目标无效")
	}
	if _, _, _, err := verifiedMoveTrails(ctx, client, a, in); err != nil {
		return CloudEntry{}, errors.New("123 复制目录层级无法确认，请重新浏览")
	}
	source, err := readPan123CopySource(ctx, client, a, d.Input)
	if err != nil {
		return CloudEntry{}, err
	}
	before, err := strictDirectoryPage(ctx, client, a, in.DestinationID)
	if err != nil {
		return CloudEntry{}, err
	}
	if err := checkDirectCopyName(before, source.Name); err != nil {
		return CloudEntry{}, err
	}
	d.Source = source
	d.Pan123 = &pan123CopyProof{MD5: source.revision}
	d.Manifest = []CopyManifestItem{{Size: *source.Size}}
	d.Submitted = true
	if err := persist(d); err != nil {
		return CloudEntry{}, err
	}
	body := map[string]any{
		"fileList":     []map[string]any{pan123CopyRequestEntry(source.ID, in.ParentID, source.Name, source.revision, 0, *source.Size)},
		"targetFileId": json.Number(in.DestinationID),
	}
	var ack struct {
		Mode *int        `json:"mode"`
		Task json.Number `json:"taskId"`
	}
	pan := pan123Client{client, a}
	if err := pan.request(ctx, http.MethodPost, "/restful/goapi/v1/file/copy/async", nil, body, &ack); err != nil || ack.Mode == nil {
		return CloudEntry{}, errors.New("123 复制未获得明确受理，请到目标目录核对")
	}
	switch {
	case *ack.Mode == 2:
		d.Pan123.Immediate = true
	case valid123Folder(string(ack.Task)) && ack.Task != "0":
		d.Pan123.TaskID = string(ack.Task)
	default:
		return CloudEntry{}, errors.New("123 复制受理信息缺少可核对的任务")
	}
	if err := persist(d); err != nil {
		return CloudEntry{}, err
	}
	return checkPan123DirectCopy(ctx, client, a, d)
}

func checkPan123DirectCopy(ctx context.Context, client *http.Client, a Account, d diskCopy) (CloudEntry, error) {
	if a.Kind != "pan123" || a.Endpoint != Pan123API || !d.Submitted || !validSavedPan123DirectCopy(d) ||
		!validCopyManifest(d) {
		return CloudEntry{}, errors.New("123 直接复制缺少可核对的受理记录，请到目标目录核对")
	}
	proof := d.Pan123
	in := d.Input.Input
	if _, _, _, err := verifiedMoveTrails(ctx, client, a, in); err != nil {
		return CloudEntry{}, err
	}
	source, err := readPan123CopySource(ctx, client, a, d.Input)
	if err != nil || *source.Size != *d.Source.Size || source.revision != proof.MD5 {
		return CloudEntry{}, errors.New("123 源文件大小或 MD5 已变化")
	}
	if proof.TaskID != "" {
		if err := waitPan123CopyTask(ctx, client, a, proof.TaskID); err != nil {
			return CloudEntry{}, err
		}
	}
	return waitPan123DirectCopyEntry(ctx, client, a, in.DestinationID, source, proof)
}

// waitPan123DirectCopyEntry 等待目标目录出现唯一副本。复制任务返回成功时目录列表可能尚未刷新，
// 因此按 1 秒间隔最多读 5 次；出现多个同名同内容项目时停止，交由人工确认。
func waitPan123DirectCopyEntry(ctx context.Context, client *http.Client, a Account, parent string, source CloudEntry, proof *pan123CopyProof) (CloudEntry, error) {
	var last error
	for i := 0; ; i++ {
		page, err := strictDirectoryPage(ctx, client, a, parent)
		if err == nil {
			var found []CloudEntry
			for _, row := range page.Entries {
				if row.Folder || row.Name != source.Name || row.Size == nil || *row.Size != *source.Size ||
					row.revision != proof.MD5 || row.ID == source.ID || row.ID == parent {
					continue
				}
				if proof.FileID != "" && row.ID != proof.FileID {
					continue
				}
				found = append(found, row)
			}
			switch len(found) {
			case 1:
				return found[0], nil
			case 0:
			default:
				return CloudEntry{}, errors.New("123 目标出现多个同名同内容副本，请到目标目录核对")
			}
		} else {
			last = err
		}
		if i == 4 {
			if last != nil {
				return CloudEntry{}, last
			}
			if proof.TaskID != "" || proof.Immediate {
				return CloudEntry{}, errors.New("123 复制任务已完成，但目标目录暂未出现可核对的副本，请刷新目标目录后核对")
			}
			return CloudEntry{}, errors.New("目标目录暂未出现可核对的副本，请刷新目标目录后核对")
		}
		select {
		case <-ctx.Done():
			return CloudEntry{}, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

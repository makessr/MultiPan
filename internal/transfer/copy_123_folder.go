package transfer

import (
	"context"
	"errors"
	"net/http"
)

// preparePan123FolderCreate validates the target and returns a closure that
// performs exactly one 123 directory-creation request, with no retry or merge.
// The closure must be called only after the durable write checkpoint.
func preparePan123FolderCreate(ctx context.Context, client *http.Client, b Account, parent, name string) (func() (string, error), error) {
	if !valid123Folder(parent) {
		return nil, errors.New("123目标父目录ID无效，未创建")
	}
	if !validEntryName(name) {
		return nil, errors.New("123目标目录名称无效，未创建")
	}
	return func() (string, error) {
		var response pan123Pre
		err := (pan123Client{client, b}).request(ctx, "POST", "/file/upload_request", nil, map[string]any{"driveId": 0, "parentFileId": parent, "fileName": name, "type": 1, "size": 0, "etag": "", "duplicate": 1}, &response)
		id := string(response.FileID)
		if response.Info != nil {
			r := response.Info
			if r.Name != name || string(r.ParentID) != parent || r.Type != 1 || r.Size != 0 || id != "" && id != string(r.ID) {
				return "", errors.New("123目录创建受理信息不符，保持待核对")
			}
			id = string(r.ID)
		}
		if err != nil || response.Reuse || !valid123Folder(id) || id == "0" || id == parent {
			return "", errors.New("123目录创建缺少准确ID受理凭据，保持待核对，不重发或合并")
		}
		return id, nil
	}, nil
}

package transfer

import (
	"context"
	"errors"
	"fmt"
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
		if id == "0" {
			// 123 以 0 表示“顶层未填写”，实际目录 ID 只在 Info 里。
			id = ""
		}
		if response.Info != nil {
			r := response.Info
			// 只约束“两个字段必须指向同一目录”；名称、父目录与类型交由紧随其后的
			// 严格列目录核对（verifyCreatedFolder），避免因服务端多填字段误判。
			if id != "" && id != string(r.ID) {
				return "", fmt.Errorf("123目录创建受理信息不一致，保持待核对（FileId=%q Info.FileId=%q）", id, string(r.ID))
			}
			id = string(r.ID)
		}
		if err != nil || response.Reuse || !valid123Folder(id) || id == "0" || id == parent {
			return "", fmt.Errorf("123目录创建缺少准确ID受理凭据，保持待核对，不重发或合并（reuse=%v ID=%q 错误=%v）",
				response.Reuse, id, err)
		}
		return id, nil
	}, nil
}

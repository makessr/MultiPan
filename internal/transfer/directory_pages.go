package transfer

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// strictDirectoryPage reads one directory with an explicit row count and strict
// page accounting. It is used where a complete, unambiguous listing is required
// before a write: native copy preflight and upload target rechecks.
func strictDirectoryPage(ctx context.Context, client *http.Client, a Account, parent string) (FilePage, error) {
	if a.Kind == "webdav" || a.Kind == "ctdav" {
		return listDAVFiles(ctx, client, a, parent, true)
	}
	if a.Kind == "guangya" && a.Endpoint == GuangyaAPI {
		return readGuangyaDirectoryPage(ctx, client, a, parent, true)
	}
	if a.Kind == "quark" && a.Endpoint == QuarkAPI {
		return strictQuarkDirectoryPage(ctx, client, a, parent)
	}
	result := FilePage{CurrentID: parent, Entries: []CloudEntry{}}
	seen, names := map[string]bool{}, map[string]bool{}
	objects := map[string]bool{}
	add := func(row CloudEntry) error {
		key := strings.ToLower(row.Name)
		if !validEntryName(row.Name) || seen[row.ID] || names[key] || row.ObjectID != "" && objects[row.ObjectID] {
			return errors.New("源目录有无效或重复项目，预检不完整")
		}
		seen[row.ID] = true
		if row.ObjectID != "" {
			objects[row.ObjectID] = true
		}
		names[key] = true
		result.Entries = append(result.Entries, row)
		return nil
	}
	if a.Kind == "pan123" && a.Endpoint == Pan123API && valid123Folder(parent) {
		totalKnown := -1
		for page := 1; page <= 5; page++ {
			var data struct {
				Next  json.RawMessage `json:"Next"`
				Total *int            `json:"Total"`
				Rows  *[]struct {
					ID     json.Number `json:"FileId"`
					Parent json.Number `json:"ParentFileId"`
					Name   string      `json:"FileName"`
					Type   *int        `json:"Type"`
					Size   *int64      `json:"Size"`
					MD5    string      `json:"Etag"`
				} `json:"InfoList"`
			}
			q := url.Values{"driveId": {"0"}, "limit": {"100"}, "next": {"0"}, "orderBy": {"file_name"}, "orderDirection": {"asc"}, "parentFileId": {parent}, "trashed": {"false"}, "SearchData": {""}, "Page": {strconv.Itoa(page)}, "OnlyLookAbnormalFile": {"0"}, "event": {"homeListFile"}, "operateType": {"4"}, "inDirectSpace": {"false"}}
			if e := (pan123Client{client, a}).request(ctx, "GET", "/file/list/new", q, nil, &data); e != nil {
				return FilePage{}, e
			}
			if data.Rows == nil || len(*data.Rows) > 100 {
				return FilePage{}, errors.New("123目录缺少明确清单或超出分页大小，预检不完整")
			}
			if data.Total != nil {
				if *data.Total < 0 || totalKnown >= 0 && *data.Total != totalKnown {
					return FilePage{}, errors.New("123分页总数变化，预检不完整")
				}
				totalKnown = *data.Total
			}
			for _, r := range *data.Rows {
				if !valid123Folder(string(r.ID)) || r.ID == "0" || r.ID == json.Number(parent) || string(r.Parent) != parent || r.Type == nil || (*r.Type != 0 && *r.Type != 1) {
					return FilePage{}, errors.New("123目录缺少可靠ID/父目录/类型，预检不完整")
				}
				if e := add(CloudEntry{ID: string(r.ID), Name: r.Name, Folder: *r.Type == 1, Size: r.Size, revision: strings.ToLower(r.MD5)}); e != nil {
					return FilePage{}, e
				}
			}
			next := strings.Trim(string(data.Next), "\"")
			count := len(result.Entries)
			if totalKnown >= 0 && count > totalKnown {
				return FilePage{}, errors.New("123分页项目数矛盾，预检不完整")
			}
			if next == "-1" || totalKnown >= 0 && count == totalKnown {
				if totalKnown >= 0 && count != totalKnown {
					return FilePage{}, errors.New("123分页提前结束，预检不完整")
				}
				return result, nil
			}
			if len(*data.Rows) == 0 || next != "0" {
				return FilePage{}, errors.New("123分页没有完整结束依据，预检不完整")
			}
			select {
			case <-ctx.Done():
				return FilePage{}, ctx.Err()
			case <-time.After(700):
			}
		}
		return FilePage{}, errors.New("123单目录预检超过500条，预检不完整")
	}
	if a.Kind == "baidu" && a.Endpoint == BaiduAPI && validBaiduPath(parent) {
		c := newBaiduClient(client, a)
		for page := 1; page <= 2; page++ {
			var data struct {
				Rows *[]baiduEntry `json:"list"`
			}
			q := url.Values{"dir": {parent}, "page": {strconv.Itoa(page)}, "num": {"1000"}, "order": {"name"}, "desc": {"0"}, "showempty": {"0"}}
			if e := c.api(ctx, "GET", "list", q, nil, &data); e != nil {
				return FilePage{}, e
			}
			if data.Rows == nil || len(*data.Rows) > 1000 {
				return FilePage{}, errors.New("百度目录缺少明确清单或超出分页大小，预检不完整")
			}
			for _, r := range *data.Rows {
				if !validBaiduPath(r.Path) || r.Path == parent || path.Dir(r.Path) != parent || r.Name != path.Base(r.Path) || r.Dir == nil || (*r.Dir != 0 && *r.Dir != 1) || !valid123Folder(string(r.ID)) || r.ID == "0" {
					return FilePage{}, errors.New("百度目录缺少可靠路径/ID/类型，预检不完整")
				}
				if e := add(CloudEntry{ID: r.Path, ObjectID: string(r.ID), Name: r.Name, Folder: *r.Dir == 1, Size: r.Size, revision: string(r.ID) + ":" + strings.ToLower(r.MD5)}); e != nil {
					return FilePage{}, e
				}
			}
			if len(*data.Rows) < 1000 {
				return result, nil
			}
			select {
			case <-ctx.Done():
				return FilePage{}, ctx.Err()
			case <-time.After(300):
			}
		}
		return FilePage{}, errors.New("百度单目录预检超过2000条，预检不完整")
	}
	return FilePage{}, errors.New("此来源不支持严格目录读取")
}

func strictQuarkDirectoryPage(ctx context.Context, client *http.Client, a Account, parent string) (FilePage, error) {
	if !validQuarkFolder(parent) {
		return FilePage{}, errors.New("夸克目录 ID 无效")
	}
	result := FilePage{CurrentID: parent, Entries: []CloudEntry{}}
	seen := map[string]bool{}
	total := -1
	c := newQuarkClient(client, a)
	for page := 1; page <= 5; page++ {
		query := url.Values{"pdir_fid": {parent}, "_page": {strconv.Itoa(page)}, "_size": {"100"},
			"_fetch_total": {"1"}, "_fetch_sub_dirs": {"0"}, "_sort": {"file_type:asc,file_name:asc"},
			"fetch_all_file": {"1"}, "fetch_risk_file_name": {"1"}}
		var rows struct {
			List []quarkEntry `json:"list"`
		}
		meta, err := c.request(ctx, http.MethodGet, "/file/sort", query, nil, &rows)
		if err != nil {
			return FilePage{}, err
		}
		var count struct {
			Total *int `json:"_total"`
		}
		if json.Unmarshal(meta, &count) != nil || count.Total == nil || *count.Total < 0 ||
			rows.List == nil || len(rows.List) > 100 || total >= 0 && total != *count.Total {
			return FilePage{}, errors.New("夸克目录清单或分页总数无法核对")
		}
		total = *count.Total
		for _, row := range rows.List {
			if !validQuarkFolder(row.FID) || row.FID == "0" || row.FID == parent || seen[row.FID] ||
				shareScalar(row.ParentID) != parent || !validEntryName(row.Name) ||
				row.FileType == nil || (*row.FileType != 0 && *row.FileType != 1) ||
				(!row.isDir() && (row.Size == nil || *row.Size < 0)) {
				return FilePage{}, errors.New("夸克目录项目的身份、父目录、类型或大小无法核对")
			}
			seen[row.FID] = true
			result.Entries = append(result.Entries, CloudEntry{ID: row.FID, Name: row.Name, Folder: row.isDir(), Size: row.Size, revision: string(row.UpdatedAt)})
		}
		if len(seen) == total {
			return result, nil
		}
		if len(seen) > total || len(rows.List) < 100 {
			return FilePage{}, errors.New("夸克目录列表不完整")
		}
	}
	return FilePage{}, errors.New("夸克目录超过 500 项，无法完整核对")
}

func guangyaDirectoryPage(ctx context.Context, client *http.Client, a Account, parent string) (FilePage, error) {
	return readGuangyaDirectoryPage(ctx, client, a, parent, false)
}

func readGuangyaDirectoryPage(ctx context.Context, client *http.Client, a Account, parent string, strict bool) (FilePage, error) {
	if !validQuarkFolder(parent) {
		return FilePage{}, errors.New("光鸭来源目录ID无效")
	}
	pid := parent
	if pid == guangyaRoot {
		pid = ""
	}
	p := FilePage{CurrentID: parent, Entries: []CloudEntry{}}
	seen := map[string]bool{}
	total := -1
	maxPages := 100
	if strict {
		maxPages = 5
	}
	for page := 0; page < maxPages; page++ {
		var data struct {
			List []struct {
				ID     string  `json:"fileId"`
				Parent *string `json:"parentId"`
				Name   string  `json:"fileName"`
				Size   *int64  `json:"fileSize"`
				Type   *int    `json:"resType"`
			} `json:"list"`
			Total *int `json:"total"`
		}
		if _, e := (gyClient{client, a}).call(ctx, "/userres/v1/file/get_file_list", map[string]any{"parentId": pid, "page": page, "pageSize": 100, "orderBy": 3, "sortType": 1}, &data); e != nil {
			return FilePage{}, e
		}
		if strict && (data.List == nil || len(data.List) > 100 || data.Total == nil || total >= 0 && *data.Total != total) {
			return FilePage{}, errors.New("光鸭目录清单或分页总数无法核对")
		}
		for _, r := range data.List {
			if r.Parent == nil || *r.Parent != pid || !validQuarkFolder(r.ID) || r.ID == "0" || r.ID == guangyaRoot || r.ID == parent || seen[r.ID] || !validEntryName(r.Name) || r.Type == nil || (*r.Type != 1 && *r.Type != 2) || *r.Type == 1 && (r.Size == nil || *r.Size < 0) {
				return FilePage{}, errors.New("光鸭来源父目录、类型、大小或ID依据缺失/矛盾")
			}
			seen[r.ID] = true
			p.Entries = append(p.Entries, CloudEntry{ID: r.ID, Name: r.Name, Folder: *r.Type == 2, Size: r.Size})
		}
		total = 0
		if data.Total != nil {
			total = *data.Total
		}
		if total < 0 || strict && (len(seen) > total || len(data.List) < 100 && len(seen) != total) {
			return FilePage{}, errors.New("光鸭目录数量无效或列表不完整")
		}
		if len(data.List) < 100 {
			if total > len(seen) {
				return FilePage{}, errors.New("光鸭来源目录列表不完整，未列出可复制项目")
			}
			return p, nil
		}
		if total > 0 && len(seen) >= total {
			return p, nil
		}
	}
	return FilePage{}, errors.New("光鸭目录超过可核对页数，请拆分目录")
}

// validSHA256Version reports whether value is "sha256:" followed by a
// lowercase 64-character digest.
func validSHA256Version(value string) bool {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return false
	}
	b, e := hex.DecodeString(parts[1])
	return parts[0] == "sha256" && e == nil && len(b) == 32 && parts[1] == strings.ToLower(parts[1])
}

// strongTag accepts a quoted HTTP entity tag with visible ASCII payload.
func strongTag(tag string) bool {
	if len(tag) < 2 || len(tag) > 512 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		return false
	}
	for _, b := range []byte(tag[1 : len(tag)-1]) {
		if b < 0x21 || b == 0x7f || b == '"' {
			return false
		}
	}
	return true
}

func validContentVersion(kind, value string) bool {
	if kind == "guangya" {
		return validSHA256Version(value)
	}
	if kind == "baidu" {
		parts := strings.Split(value, ":")
		return len(parts) == 2 && valid123Folder(parts[0]) && parts[0] != "0" && validContentVersion("pan123", parts[1])
	}
	if kind == "pan123" {
		b, e := hex.DecodeString(value)
		return e == nil && len(b) == md5.Size && value == strings.ToLower(value)
	}
	return (kind == "" || kind == "webdav" || kind == "ctdav") && strongTag(value)
}

// validTargetFolderID checks a target directory identifier for the disk kinds
// whose copy or upload path requires one.
func validTargetFolderID(kind, id string) bool {
	if kind == "quark" {
		return validQuarkFolder(id) && id != "0"
	}
	if kind == "guangya" {
		return validGuangyaCopyFileID(id)
	}
	return (kind == "baidu" || kind == "pan123") && valid123Folder(id) && id != "0"
}

// readTargetEntryIDs lists a target directory, rejects an existing
// case-insensitive name, and returns the IDs already present.
func readTargetEntryIDs(ctx context.Context, client *http.Client, a Account, parent, name string) (map[string]bool, error) {
	page, err := strictDirectoryPage(ctx, client, a, parent)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(page.Entries))
	for _, item := range page.Entries {
		if strings.EqualFold(item.Name, name) {
			return nil, errors.New("目标目录已有同名项目")
		}
		ids[item.ID] = true
	}
	return ids, nil
}

// verifyCreatedFolder confirms that exactly one entry with the expected name
// exists in parent and that it is the directory previously created (folderID).
// It is read-only and performs no retry or creation.
func verifyCreatedFolder(ctx context.Context, client *http.Client, a Account, parent, name, folderID string) error {
	page, err := strictDirectoryPage(ctx, client, a, parent)
	if err != nil {
		return err
	}
	count := 0
	matched := false
	for _, r := range page.Entries {
		if strings.EqualFold(r.Name, name) {
			count++
			matched = r.Name == name && r.Folder && r.ID == folderID
		}
	}
	if count != 1 || !matched {
		return errors.New("目标目录路径、类型或原目录ID不匹配，保持待核对")
	}
	return nil
}

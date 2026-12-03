package installation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// StageInstaller downloads only the named asset on the verified release
// origin. The temporary file stays open through verification and publication.
func (u VerifiedUpdate) StageInstaller(ctx context.Context, dir string) (output string, err error) {
	return u.stageInstaller(ctx, dir, nil)
}

// StageVerifiedInstaller additionally applies the Windows trust policy on the
// same open file before publication. The signed manifest decides whether
// Authenticode is mandatory; an unsigned installer is accepted when it is not.
func (u VerifiedUpdate) StageVerifiedInstaller(ctx context.Context, dir string) (string, error) {
	return u.stageInstaller(ctx, dir, func(file *os.File) error {
		return verifyUpdateAuthenticodePolicy(file, windows.WTD_MOTW, u.manifest.RequireAuthenticode)
	})
}

func (u VerifiedUpdate) stageInstaller(ctx context.Context, dir string, verifySignature func(*os.File) error) (output string, err error) {
	m := u.manifest
	if u.origin == nil || !m.Expires.After(time.Now()) {
		return "", errors.New("需要未过期的线上签名清单")
	}
	target, release, err := pinUpdateDirectory(dir)
	if err != nil {
		return "", err
	}
	defer release()
	destination := filepath.Join(dir, m.Asset)
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		return "", errors.New("安装包目标已存在或无法核对，未下载")
	}

	tmp, err := newUpdateTemporaryFile(dir)
	if err != nil {
		return "", err
	}
	published := false
	defer func() {
		if !published {
			if cleanupErr := disposeMachineFile(tmp); cleanupErr != nil {
				err = errors.Join(err, errors.New("更新临时文件清理待核对"))
			}
		}
		_ = tmp.Close()
	}()
	if err := u.downloadUpdate(ctx, tmp); err != nil {
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := u.VerifyInstallerArchitecture(tmp); err != nil {
		return "", err
	}
	if verifySignature != nil {
		signatureErr := verifySignature(tmp)
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if signatureErr != nil {
			return "", signatureErr
		}
	}
	if !m.Expires.After(time.Now()) {
		return "", errors.New("签名清单在下载或验签期间到期")
	}
	if err := renameFileInDirectory(tmp, target, m.Asset); err != nil {
		return "", errors.New("无法将已核对的安装包保存到指定目录，请检查目录权限和同名文件")
	}
	published = true
	return destination, nil
}

func (u VerifiedUpdate) downloadUpdate(ctx context.Context, tmp *os.File) error {
	asset := u.origin.JoinPath(u.AssetName())
	if u.githubRoute == "" {
		err := u.readUpdateInstaller(ctx, updateOriginClient(10*time.Minute), asset, tmp, false)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	client := updateAssetClient(updateOriginClient(3*time.Minute), true)
	return u.downloadGitHubUpdate(ctx, client, asset, tmp)
}

func (u VerifiedUpdate) downloadGitHubUpdate(ctx context.Context, client *http.Client, asset *url.URL, tmp *os.File) error {
	var failures error
	for _, route := range githubDownloadRoutes(u.githubRoute) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !u.manifest.Expires.After(time.Now()) {
			return errors.New("签名清单在下载期间到期")
		}
		if err := tmp.Truncate(0); err != nil {
			return err
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return err
		}
		err := u.readUpdateInstaller(ctx, client, githubRouteURL(route, asset), tmp, true)
		if err == nil {
			return nil
		}
		failures = errors.Join(failures, fmt.Errorf("%s：%w", route, err))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return failures
}

func (u VerifiedUpdate) readUpdateInstaller(ctx context.Context, client *http.Client, asset *url.URL, tmp io.Writer, github bool) error {
	var timer *time.Timer
	if github {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		timer = time.AfterFunc(6*time.Second, cancel)
	}
	resp, err := openUpdateOriginFile(ctx, client, asset, u.manifest.Size)
	if timer != nil {
		timer.Stop()
	}
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.ContentLength >= 0 && resp.ContentLength != u.manifest.Size {
		return errors.New("安装包响应长度与签名清单不一致")
	}
	return u.VerifyInstaller(io.TeeReader(resp.Body, tmp))
}

func pinUpdateDirectory(dir string) (windows.Handle, func(), error) {
	volume := filepath.VolumeName(dir)
	if len(volume) != 2 || volume[1] != ':' {
		return 0, nil, errors.New("更新目录需要本机固定磁盘")
	}
	rootName, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil || windows.GetDriveType(rootName) != windows.DRIVE_FIXED {
		return 0, nil, errors.New("更新目录需要本机固定磁盘")
	}
	if err := safeDirectory(dir); err != nil {
		return 0, nil, err
	}
	var ancestry []string
	for p := dir; ; p = filepath.Dir(p) {
		ancestry = append(ancestry, p)
		if p == filepath.Dir(p) {
			break
		}
	}
	var handles []windows.Handle
	release := func() {
		for i := len(handles) - 1; i >= 0; i-- {
			_ = windows.CloseHandle(handles[i])
		}
	}
	for i := len(ancestry) - 1; i >= 0; i-- {
		handle, err := openPinnedDirectory(ancestry[i])
		if err != nil {
			release()
			return 0, nil, err
		}
		handles = append(handles, handle)
	}
	return handles[len(handles)-1], release, nil
}

func newUpdateTemporaryFile(dir string) (*os.File, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".multipan-update-"+hex.EncodeToString(random[:])+".partial")
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE, 0,
		nil, windows.CREATE_NEW, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"multipan/internal/installation"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	metadata := flag.String("manifest", "", "local release manifest")
	signature := flag.String("signature", "", "local detached Ed25519 signature")
	publisher := flag.String("publisher-key", "", "trusted Ed25519 public key in hex")
	current := flag.String("installed-version", "", "installed MultiPan version")
	firstInstall := flag.String("first-install-version", "", "exact release version for local first-install verification")
	installer := flag.String("installer", "", "local installer to verify")
	arch := flag.String("arch", runtime.GOARCH, "Windows installer architecture (amd64 or arm64)")
	releaseURL := flag.String("release-url", "", "trusted HTTPS release directory to check")
	stageDir := flag.String("stage-dir", "", "existing absolute directory for a verified update installer")
	requireAuthenticode := flag.Bool("require-authenticode", false, "verify the embedded Windows signature of a local or staged installer")
	flag.Parse()
	if *publisher == "" || (*current == "") == (*firstInstall == "") || flag.NArg() != 0 {
		flag.Usage()
		return errors.New("请指定可信发布公钥，并在当前安装版本和首次安装发行版本中选择一项")
	}
	key, err := hex.DecodeString(*publisher)
	if err != nil {
		return errors.New("可信发布公钥格式无效")
	}
	if *releaseURL != "" {
		if *metadata != "" || *signature != "" || *installer != "" || *firstInstall != "" {
			return errors.New("在线检查和本地安装包核对请分别执行")
		}
		if *requireAuthenticode && *stageDir == "" {
			return errors.New("在线 Authenticode 核对需要指定下载暂存目录")
		}
		update, err := installation.CheckUpdateOrigin(context.Background(), *releaseURL, key, *current, *arch)
		if errors.Is(err, installation.ErrSameUpdateVersion) {
			return json.NewEncoder(os.Stdout).Encode(map[string]string{"status": "current", "version": *current})
		}
		if err != nil {
			return err
		}
		if *stageDir != "" {
			if *requireAuthenticode && !update.RequiresAuthenticode() {
				return errors.New("更新清单未声明 require_authenticode，无法强制验证安装包签名")
			}
			stage := update.StageInstaller
			if *requireAuthenticode {
				stage = update.StageVerifiedInstaller
			}
			path, err := stage(context.Background(), *stageDir)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(map[string]string{
				"status": "staged", "version": update.Version(), "asset": update.AssetName(), "path": path,
			})
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]string{
			"status": "available", "version": update.Version(), "asset": update.AssetName(),
		})
	}
	if *stageDir != "" {
		return errors.New("下载暂存需要指定 HTTPS 更新源")
	}
	if *metadata == "" || *signature == "" || *installer == "" {
		return errors.New("离线核对需要更新清单、分离签名和安装包")
	}
	manifest, err := openRegular(*metadata)
	if err != nil {
		return err
	}
	defer manifest.Close()
	sig, err := openRegular(*signature)
	if err != nil {
		return err
	}
	defer sig.Close()
	verify := installation.VerifyUpdateManifest
	version := *current
	if *firstInstall != "" {
		verify = installation.VerifyFirstInstallManifest
		version = *firstInstall
	}
	update, err := verify(manifest, sig, key, version, *arch, time.Now())
	if err != nil {
		return err
	}
	if filepath.Base(*installer) != update.AssetName() {
		return errors.New("安装包文件名与签名清单不一致")
	}
	if *requireAuthenticode && !update.RequiresAuthenticode() {
		return errors.New("更新清单未声明 require_authenticode，无法强制验证安装包签名")
	}
	openInstaller := openRegular
	if *requireAuthenticode {
		openInstaller = installation.OpenSignedUpdateInstaller
	}
	asset, err := openInstaller(*installer)
	if err != nil {
		return err
	}
	defer asset.Close()
	if err := update.VerifyInstallerArchitecture(asset); err != nil {
		return err
	}
	if err := update.VerifyInstaller(asset); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"version": update.Version(), "asset": update.AssetName()})
}

func openRegular(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("更新核对仅接受本地普通文件")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	observed, err := file.Stat()
	if err != nil || !os.SameFile(info, observed) || !observed.Mode().IsRegular() {
		_ = file.Close()
		return nil, errors.New("更新核对文件已变化或不是普通文件")
	}
	return file, nil
}

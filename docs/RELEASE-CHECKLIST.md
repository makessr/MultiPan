# 发布前检查

本流程适用于正式版和预览版。发布说明以中文写明用户可见变化、验证结果和已知限制。

1. 从专用分支提交发布 PR。每个开发提交同步更新 README；需要升版时同步界面、应用和安装包的版本，以及中文更新记录。较大改动先通过 Issue 对齐范围。
2. 在 PR 中写明本地验证结果，等待所有必需的 CI 检查通过后合并到受保护的 `main`。
3. 等待合并后 `main` 上**确切发布提交**的构建完成。运行以下命令核对该提交及必需的架构任务。多个源码提交构建的附件需要分别核对。

   ```powershell
   $commit = gh api repos/makessr/MultiPan/branches/main --jq .commit.sha
   ./scripts/check-release-readiness.ps1 -Commit $commit
   ```

   Windows 没有 PowerShell 7 时用 `powershell -NoProfile -ExecutionPolicy Bypass -File ./scripts/check-release-readiness.ps1 -Commit $commit` 运行，脚本在 5.1 和 7 下结果一致。

   含双架构 APT 验证的提交还须通过「验证双架构 APT 仓库」。

4. 从已核对的构建选择发布文件，并检查版本、系统、架构、SHA-256 和许可证。打包 Linux 版本时，为 amd64 和 arm64 各提供一个 Debian 安装包和对应的 SHA-256 文件。正式在线更新按对应平台要求核对发布签名和更新元数据。Windows 产物若已用证书构建，还要按[代码签名](WINDOWS-SIGNING.md)核对 `Get-AuthenticodeSignature` 为 `Valid`、带时间戳、签名者正确，并确认 `.sha256` 是签名之后算出的。macOS 以[未公证预览版](DESKTOP-DISTRIBUTION.md#macos-预览版)分发。准备预发布草稿时，核对 Apple Silicon 和 Intel 的 ZIP 及配套 SHA-256，并在发布说明标注「未公证」。
5. 在 GitHub Releases 创建草稿并核对附件。未签名的预览版标记为预发布，用于手动安装。上传后可用同一脚本加上草稿标签，核对标签、目标 SHA、平台附件和 GitHub SHA-256 摘要。正式标签也检查双架构更新清单及签名文件是否齐全。传入 `-WindowsAssetsDirectory` 可进一步核对 GitHub 摘要和本地正式附件是否一致。产物内容和签名仍按第 4 步核对。确认草稿中的提交和产物都通过检查后再公开。

   示例：`./scripts/check-release-readiness.ps1 -Commit $commit -DraftTag v1.0.0 -Unsigned`。

   按项目决定不采购代码签名证书的正式版，发布物是便携版、当前用户安装程序、全用户 MSI、Debian 安装包和 macOS 压缩包，没有在线更新清单，因此核对草稿时加 `-Unsigned`。该开关仍要求 `LICENSE`、`THIRD_PARTY_NOTICES.md`、各平台附件及对应 SHA-256，只是把安装包命名改为实际发布的名称并跳过 `update.json`、`update.sig` 等正式更新附件。配置证书后可去掉该开关，恢复原有的正式更新核对。

6. 发布公开后，等待「发布 APT 仓库」工作流更新 GitHub Pages，再用 `gpgv` 核对索引签名和哈希链。需要重发或补发时在「Actions → 发布 APT 仓库」手动指定标签运行。工作流缺少 `APT_SIGNING_KEY` 会直接失败，不要跳过签名。

   ```powershell
   $d = Join-Path $env:TEMP 'multipan-apt-verify'; New-Item -ItemType Directory -Force $d | Out-Null
   Invoke-WebRequest 'https://makessr.github.io/MultiPan/multipan-archive-keyring.asc' -OutFile "$d/key.asc" -UseBasicParsing
   Invoke-WebRequest 'https://makessr.github.io/MultiPan/dists/stable/InRelease' -OutFile "$d/InRelease" -UseBasicParsing
   Invoke-WebRequest 'https://makessr.github.io/MultiPan/dists/stable/main/binary-amd64/Packages.gz' -OutFile "$d/Packages.gz" -UseBasicParsing
   gpg --dearmor -o "$d/key.gpg" "$d/key.asc"
   gpgv --keyring "$d/key.gpg" "$d/InRelease"   # 必须 exit 0，且打印 Good signature
   ```

   要求：`gpgv` 输出 `Good signature`，使用的密钥指纹为 `97A1 4173 6BE4 B311 C722 2B2F D0C7 755B 6F08 A8C2`（对应 `docs/DESKTOP-DISTRIBUTION.md:40`）；再把 `Packages.gz` 的 SHA-256 与 `InRelease` 中 `main/binary-amd64/Packages.gz` 条目比对，必须一致。arm64 同理替换为 `binary-arm64`。没有 `gpg` 时先在 Windows 用 `winget install --id GnuPG.GnuPG` 安装；安装后若当前终端仍找不到命令，重开终端或用 `C:\Program Files\GnuPG\bin\gpg.exe`、`gpgv.exe` 的完整路径。Linux 可按[桌面版分发文档](DESKTOP-DISTRIBUTION.md#发布-apt-源)用 `gpgv` 核对。

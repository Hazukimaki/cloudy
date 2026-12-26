# 自用 Fork 发布与上游同步指南（方案 A）

本仓库保持上游的 `mygo.json`、`internal/plugin/release.go`、`internal/app/ui_source_setup.go`、`internal/app/updatesource.go`、`internal/app/bundled/*` 和 `.github/workflows/release.yml` 原样不变，通过独立插件仓库 `alkali210/cloudy-netease` + 构建期脚本 `scripts/fork-prepare` + 独立工作流 `.github/workflows/fork-release.yml` 实现：

- **开箱即用**：内置多人一起听版网易云插件（带签名），无需手工装插件或环境变量；
- **防上游覆盖**：应用更新与插件自动更新均指向你自己的仓库与 Ed25519 公钥；
- **丝滑同步上游**：上游改动 `mygo.json`、`bundled/netease.zip` 或 `release.yml` 时零冲突。

## 首次配置（只需做一次）

1. **生成一套 Ed25519 发布密钥对**（同时用于客户端更新和 `cloudy-netease` 插件签名）：

   ```powershell
   go tool mygo keygen
   ```

   默认会生成：
   - `%APPDATA%\mygo\update-keys\mygo-update.key`（私钥，**切勿提交到仓库**）
   - `%APPDATA%\mygo\update-keys\mygo-update.pub`（公钥）

2. **在两个 GitHub 仓库都配置同一个 Secret**：
   - `alkali210/cloudy` → Settings → Secrets and variables → Actions → New repository secret：
     - Name: `MYGO_UPDATER_PRIVATE_KEY`
     - Value: `mygo-update.key` 的完整内容（单行 base64）
   - `alkali210/cloudy-netease` → Settings → Secrets and variables → Actions → New repository secret：
     - Name: `MYGO_UPDATER_PRIVATE_KEY`
     - Value: **同一个** `mygo-update.key` 内容

## 发布流程

1. **先发布插件**（在 `alkali210/cloudy-netease`）：
   - 在 GitHub Actions 运行 `Draft Release`（`release.yml`），它会用 `MYGO_UPDATER_PRIVATE_KEY` 签出 `cloudy.sig` 并创建草稿 Release；
   - 将该草稿 Release 设为 Published（公开/正式 Release，供下一步下载及客户端插件热更新）。

2. **再发布客户端**（在 `alkali210/cloudy`）：
   - 在 GitHub Actions 手动运行 `Fork Release`（`.github/workflows/fork-release.yml`），或推送 `fork-<版本号>` 标签（例如 `fork-1.5.5-multi.1`）；
   - Workflow 会自动从 `alkali210/cloudy-netease` 拉取最新签名插件、派生公钥并校验 `TestBundledNetEase`，产出：
     - `Cloudy-<version>-amd64-windows-setup.exe`（Windows 安装包）
     - `Cloudy-<version>-amd64-windows-portable.zip`（便携版压缩包）
     - `cloudy-<version>-windows-amd64.tar.gz` + `update-windows-amd64.json`（应用内自动更新清单）

## 本地开发联调

将兄弟仓库 `alkali210/cloudy-netease` 编译后，通过环境变量即可直接调试未签名本地插件（仅开发模式有效）：

```powershell
$env:CLOUDY_DEV_NETEASE_PLUGIN = "D:\github\cloudy-netease\dist\plugin"
go run .
```

## 同步上游

```bash
# 1. 同步客户端上游
git fetch upstream
git checkout feat/multi-listen-together
git rebase upstream/main

# 2. 同步插件上游（在兄弟仓库 D:\github\cloudy-netease）
git fetch upstream
git rebase upstream/main
```

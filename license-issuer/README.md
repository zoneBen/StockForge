# StockForge 授权签发工具

厂商侧独立桌面应用（Tauri 2 + Vue 3），离线签发 StockForge 的 `.sigil` 授权文件。与桌面端使用同一套 Tauri 技术栈，不依赖浏览器或本地 HTTP 服务。

## 功能

- SM2 签发、SM3 派生 Key ID；签名格式与 Sigil / 服务端 `licensekit` 互通。
- 右上角「设置」维护默认私钥和默认参数；启动时自动加载默认私钥并在首页显示 Key ID / 公钥供核对，界面不提供生成密钥按钮。
- 默认参数：版本、桌面客户端数、手机 APP、手机数量、有效期（一年/半年/三个月/永久）、生效提前天数、硬件绑定。
- 客户档案：公司、联系人、手机号、邮箱、备注（只保存在本机，不写入授权文件）。
- 点击生成后自动弹出保存对话框，默认文件名 `公司名称-授权日期.sigil`。
- 授权文件使用 AES-256-GCM 封装，不能一眼读出 JSON；服务端导入时自动解密。
- 机器码文件同样加密为 `.sfm`；签发时可上传，也可在「校验授权」页面解密查看。
- 每份生成的授权都会记录；「客户与到期」显示 30 天内到期、已过期和永久授权。
- 「校验授权」可离线检查加密 `.sigil` 载荷与签名，并解密 `.sfm` 机器码文件。

## 开发

```bash
cd license-issuer
pnpm install
pnpm dev          # 前端 Vite（Tauri 开发时由 tauri dev 启动）
pnpm tauri dev
```

## 构建

```bash
pnpm tauri build
```

Windows 产物：

```text
src-tauri/target/release/bundle/nsis/*.exe
src-tauri/target/release/stockforge-license-issuer.exe
```

GitHub Actions 在 tag 发布时构建并附加到 Release；CI 同时执行 `pnpm typecheck`、`cargo test` 和 `tauri build --no-bundle`。

## 本机数据

客户档案与授权记录写入 Tauri 应用数据目录下的 `issuer-data.json`：

| 平台 | 路径 |
| --- | --- |
| Windows | `%APPDATA%\com.stockforge.license-issuer\issuer-data.json` |
| macOS | `~/Library/Application Support/com.stockforge.license-issuer/issuer-data.json` |
| Linux | `~/.config/com.stockforge.license-issuer/issuer-data.json` |

请与 `issuer.key` 一起备份。数据文件损坏时应用会拒绝启动，先恢复备份。

## 与服务端的配对

服务端的 Sigil Core 在编译时固定受信任公钥。工具生成的 `issuer.pub` / `issuer.keyid` 必须与服务端 `license.issuer_public_key` 和 Core 编译参数一致。更换密钥后需要重建 Core 并更新 `server/internal/modules/license/assets/embed.go` 中的公钥、Key ID 与 Core SM3。

详细流程见 [docs/licensing.md](../docs/licensing.md)。

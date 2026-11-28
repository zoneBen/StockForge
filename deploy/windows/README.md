# Windows 单机安装包（内嵌 MySQL）

发布工作流 `.github/workflows/release.yml` 的 `windows-installer` 作业会：

1. 构建 Tauri 桌面端（`StockForge.exe`，不生成 Tauri 自带安装器）。
2. 构建 `stockforge-server.exe`。
3. 从官方 CDN 下载并校验 `mysql-8.4.13.1-winx64.zip`（约 281 MB，SHA-256 固定），
   解压到 `dist/windows/mysql`。该二进制不进入 git 仓库。
4. 下载 NSSM 2.24 作为 Windows 服务包装器。
5. 用 Inno Setup 生成服务端一体安装版 `StockForge-<version>-windows-x64.exe`。
6. 另生成绿色版 `StockForge-<version>-windows-x64-portable.zip`（bin/ + mysql/ +
   启动脚本，配置与数据均在解压目录内，不安装服务）。
7. 用同一份桌面端构建产物生成单客户端安装版
   `StockForge-Client-<version>-windows-x64.exe`（仅客户端，连接局域网服务端）。
8. 三个 Windows 产物都附加到 GitHub Release；每次 Release 还会附带 Android
   分 ABI APK（`app-*-release.apk`，可选 AAB）。

安装布局（默认）：

```text
C:\Program Files\StockForge\
├── bin\StockForge.exe            # 桌面端
├── bin\stockforge-server.exe     # Go API
├── mysql\                        # 内嵌 MySQL 8.4（无需单独安装）
├── tools\nssm.exe
├── etc\config.yaml               # 安装时生成，ACL 仅 SYSTEM/Administrators
├── etc\my.ini
├── data\mysql                    # MySQL 数据目录
├── data\files / pdf-cache / print-spool
├── logs\
└── share\fonts / templates
```

安装程序创建两个 Windows 服务并设为自动启动：

- `StockForgeMySQL`：`mysqld --defaults-file=C:\Program Files\StockForge\etc\my.ini`，监听 `127.0.0.1:3307`。
- `StockForgeServer`：依赖 `StockForgeMySQL`，监听 `0.0.0.0:8080`（局域网客户端可直连，仍需账号认证）。

安装程序同时添加防火墙入站规则（仅域/专用网络）：TCP 8080（API）与 UDP 47777（局域网发现），卸载时移除。

> 从 v1.0.1 及更早版本升级时，安装程序会保留现有 `config.yaml`。旧配置通常为
> `bind: 127.0.0.1:8080` 且没有 `discovery` 段；如需局域网访问/自动发现，请编辑
> `etc\config.yaml`，将 `bind` 改为 `0.0.0.0:8080`、`public_url` 置空，并加入：
>
> ```yaml
> discovery:
>   enabled: true
>   port: 47777
>   name: ""
> ```

## Windows 绿色版（便携版）

`StockForge-<version>-windows-x64-portable.zip` 解压即用，包含：

```text
bin\StockForge.exe / stockforge-server.exe
mysql\                     # 内嵌 MySQL 8.4
etc\                       # 首次启动生成 my.ini / config.yaml
data\                      # MySQL 数据、附件、打印缓存/队列
logs\
scripts\                   # portable-run.ps1 / stop-portable.ps1
start-stockforge.bat
stop-stockforge.bat
VERSION
```

双击 `start-stockforge.bat`：首次运行初始化 MySQL、生成随机账号与 JWT、启动 API 并打开桌面端；关闭桌面端后自动停止本次启动的进程。所有配置、数据、日志都在解压目录内，不安装服务、不写注册表；整个目录可移动（启动时按新路径重写 `my.ini`）。

## Windows 单客户端安装版

产物：`StockForge-Client-<version>-windows-x64.exe`（Inno Setup 脚本
`deploy/windows/StockForgeClient.iss`，AppId 与服务端一体安装版不同）。

用途：局域网内已有一台机器运行 StockForge 服务端（Windows 一体安装版/绿色版
或 Linux 服务端）时，其余电脑只安装客户端，避免每台机器各起一套 MySQL/API
造成“多主”与数据分裂。

安装布局（默认）：

```text
C:\Program Files\StockForge Client\
├── bin\StockForge.exe     # 桌面客户端
├── bin\*.dll              # Tauri 运行库（如有）
└── README.txt             # 服务器地址与连接说明
```

特性与限制：

- 只安装桌面端 `StockForge.exe` 与随附 DLL；**不包含** MySQL、服务端、
  NSSM、Windows 服务或防火墙规则，卸载时也不会改动服务器。
- 服务器地址不写入安装包：登录页可“扫描局域网”（服务端需启用 UDP 47777
  发现）或手动填写，例如 `http://192.168.1.10:8080`。
- 需要 Windows 10/11 x64；若系统缺少 Microsoft Edge WebView2 Runtime，
  客户端无法启动，请先安装 Evergreen WebView2 Runtime。
- 安装包未签名，首次运行 SmartScreen 可能提示。

首次安装会：

- 初始化 MySQL 数据目录；
- 创建 `stockforge` 库与随机口令业务账号；
- 生成随机 JWT 密钥和 `etc/config.yaml`；
- 启动 MySQL 与 API 并做 `/healthz` 检查。

升级安装会保留现有 `config.yaml`、数据库账号、JWT 密钥与 MySQL 数据目录；卸载会移除两个服务与程序文件，保留 `data`、`logs`、`etc`。

本地无法完整验证 Inno Setup 编译；发布前请用 GitHub Actions 的 `windows-installer` 作业验证。脚本已通过 Windows PowerShell 语法解析检查。

注意：

- MySQL root 账号仅监听本机，安装脚本不设置 root 密码；服务器使用随机口令的 `stockforge` 账号。若主机存在其他不可信本地用户，请在安装后自行设置 root 密码并收紧 ACL。
- 服务默认只监听 `127.0.0.1`，如需局域网访问请修改 `etc/config.yaml` 的 `server.bind`/`public_url` 并放行防火墙。
- 安装包未签名；首次运行 SmartScreen 可能提示。正式分发建议配置代码签名证书。

## 安装失败排查（v1.3.2+）

安装日志：`C:\Program Files\StockForge\logs\install.log`（只记录步骤，不含密码）。
MySQL 日志：`logs\mysql-error.log`；API 日志：`logs\StockForgeServer.err.log`。

常见问题：

- `Failed to open required defaults file: C:\Program`：v1.3.0/1.3.1 的 NSSM 参数空格问题，
  请使用 v1.3.2+；服务参数已改为相对路径。
- `Do you already have another mysqld server running on port: 3307`：安装前请停止占用 3307 的
  MySQL（包括开发用的本地实例），v1.3.2 会在安装时检测并明确报错。
- `Using a password on the command line interface can be insecure`：v1.3.2 已移除
  `--skip-password`，并隔离原生命令的 stderr，避免 PowerShell 5.1 将其当作终止错误。
- 安装中断后重跑：数据目录 `data\mysql` 会保留；若旧服务卡在 Paused，可先执行
  `nssm stop StockForgeMySQL` 与 `sc.exe delete StockForgeMySQL`，再重新安装。

# Windows 单机安装包（内嵌 MySQL）

发布工作流 `.github/workflows/release.yml` 的 `windows-installer` 作业会：

1. 构建 Tauri 桌面端（`StockForge.exe`，不生成 Tauri 自带安装器）。
2. 构建 `stockforge-server.exe`。
3. 解压仓库内 `deploy/mysql-8.4.13.1-winx64.zip` 到 `dist/windows/mysql`。
4. 下载 NSSM 2.24 作为 Windows 服务包装器。
5. 用 Inno Setup 生成 `StockForge-<version>-windows-x64.exe` 并附加到 GitHub Release。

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
- `StockForgeServer`：依赖 `StockForgeMySQL`，监听 `127.0.0.1:8080`。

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

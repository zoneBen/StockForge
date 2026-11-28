StockForge Windows 绿色版（便携版）
====================================

【启动】
1. 解压整个文件夹到任意可写目录（路径不要包含特殊字符）。
2. 双击 start-stockforge.bat。
   - 首次启动会在当前目录初始化内嵌 MySQL 8.4，并生成 etc\config.yaml。
   - 启动完成后自动打开桌面客户端。
3. 关闭桌面客户端后，启动器会停止由它启动的 API 与 MySQL 进程。
4. 如需手动停止，双击 stop-stockforge.bat。

【局域网发现】
- 服务端默认监听 0.0.0.0:8080，并在 UDP 47777 回答局域网探测。
- 手机/桌面客户端可点击“扫描局域网”自动填写服务器地址。
- 外网映射、端口转发或反向代理用户仍可手动填写地址。
- 首次运行时 Windows 可能弹出防火墙提示，请勾选“专用网络”并允许，
  否则局域网客户端无法连接 TCP 8080 / 发现 UDP 47777。
- 如已误点“取消”，可在 Windows 防火墙中手动放行
  bin\stockforge-server.exe 的 TCP 8080 与 UDP 47777 入站。

【打印】
- 内置 bin\SumatraPDF.exe 作为打印引擎，直接发送 PDF 到本机打印机；
  不再依赖系统默认 PDF 阅读器。许可证见 SumatraPDF-LICENSE.txt（GPLv3）。

【目录】
  bin\StockForge.exe            桌面客户端
  bin\stockforge-server.exe     API 服务端
  mysql\                        内嵌 MySQL 8.4（无需单独安装）
  etc\config.yaml               服务端配置（首次启动生成）
  etc\my.ini                    MySQL 配置（每次启动按当前路径生成）
  data\mysql                    MySQL 数据目录（备份时请整体复制）
  data\files / pdf-cache / print-spool
  logs\                         服务端与 MySQL 日志
  scripts\                      启动/停止脚本

【注意】
- 绿色版与安装版使用相同的本机端口（MySQL 3307 / API 8080），请勿在同一台机器上同时运行。
- 整个文件夹可以整体移动；移动后再次启动会按新路径重写 etc\my.ini。
- 请备份 data 目录以保留业务数据。
- 默认仅本机 MySQL（127.0.0.1:3307）；API 对局域网开放但需要账号登录。
- 安装版（StockForge-<版本>-windows-x64.exe）提供 Windows 服务与开机自启；
  绿色版不安装服务、不写注册表。

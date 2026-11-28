StockForge 单客户端说明
======================

本安装包只包含桌面客户端（StockForge.exe + 运行库），
不包含 MySQL、服务端、NSSM、Windows 服务或防火墙规则。
请确保局域网内已有一台运行 StockForge 服务端的机器
（Windows 服务端一体安装版、绿色版或 Linux 服务端均可）。

连接服务器
----------

1. 双击桌面或开始菜单中的 “StockForge Client” 启动客户端。
2. 在登录页填写服务器地址，例如：

       http://192.168.1.10:8080

   - 若服务器与客户端在同一局域网且服务端启用了 UDP 47777 发现，
     可点击“扫描局域网”自动填入服务器地址。
   - 无法自动发现时，请向服务器管理员索取局域网 IP 或域名，
     并手动输入完整地址（默认端口 8080）。
3. 服务器默认监听 TCP 8080；如使用 HTTPS 反向代理，请填写对应的
   https:// 地址。

打印
----

安装目录 bin\SumatraPDF.exe 是内置打印引擎，直接调用本机打印机，
不依赖系统默认 PDF 阅读器。许可证见 share\SumatraPDF-LICENSE.txt（GPLv3）。

系统要求
--------

- Windows 10/11 x64。
- Microsoft Edge WebView2 Runtime（Windows 10/11 通常已内置；
  若客户端无法启动，请安装 Evergreen WebView2 Runtime）。

卸载
----

通过“设置 → 应用 → StockForge Client”或开始菜单中的卸载快捷方式卸载。
卸载不会删除服务器上的业务数据；客户端本地会话/缓存如需要请手动清理。

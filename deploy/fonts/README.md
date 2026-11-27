# 打印字体目录

HTML → PDF 渲染依赖中文字体。仓库**不分发字体文件**（体积与许可证原因），部署前请将以下字体放入本目录：

- `NotoSansCJKsc-Regular.otf`
- `NotoSansCJKsc-Bold.otf`
- 按需补充 `NotoSerifCJKsc-Regular.otf` 等

下载来源：<https://github.com/notofonts/noto-cjk>（SIL Open Font License 1.1）。

挂载/安装位置：

- Docker：`deploy/docker-compose.yml` 将本目录挂到 `/opt/apps/stockforge/share/fonts`
- deb/rpm/tar：安装到 `/opt/apps/stockforge/share/fonts`
- 本地开发：`deploy/env/config.dev.yaml` 的 `print.font_dir` 指向本目录

缺少字体时中文可能显示为方框；`/readyz` 应将字体缺失视为未就绪。armv7 设备上的 Chromium/PDF 支持有限，见 docs/08 §15.2。

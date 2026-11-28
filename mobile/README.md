# StockForge Mobile (Flutter, M3)

StockForge 移动端。目标平台：Android 8+ / iOS 14+。

范围是「查、扫、审、快改」，并覆盖全部单据编辑。M1/M2-A 已打通主数据、采购、销售与库存
单据；M2-B 增加资金账户、收付款与应收应付；M2-C/M2-D 增加服务端 PDF 打印；M3 增加
工作单列表/详情、领料、报工与完工入库，移动端只调用服务端生产接口，不复制成本逻辑。

## 环境

- Flutter 3.44.x / Dart 3.12+
- 本机 Flutter：`/d/softs/flutter_windows_3.44.5-stable/flutter/bin/flutter`
- 不要求本地 Android SDK 或模拟器即可执行静态检查与单元/Widget 测试

## 运行

```bash
cd mobile
flutter pub get
flutter analyze
flutter test
```

连接服务端后启动（示例）：

```bash
flutter run --dart-define=STOCKFORGE_SERVER_URL=http://192.168.1.10:8080
```

`flutter create` 生成的 `android/`、`ios/` 平台目录保留在仓库内，未安装 Android SDK，
因此没有构建过 APK，也没有运行模拟器。

## 服务器地址配置

优先级从高到低：

1. 登录页的「服务器地址」输入框（保存到 `SharedPreferences` 的 `sf.server_url`）
2. `--dart-define=STOCKFORGE_SERVER_URL=...`（`AppConfig.defaultServerUrl`）
3. 内置默认值 `http://localhost:8080`

设置页可以查看并修改服务器地址；修改后会清空当前会话并要求重新登录。
登录页与设置页都校验 `http(s)://` 绝对地址。生产部署必须使用 HTTPS。

## 目录

```text
lib/
├── main.dart                     # SharedPreferences 注入 + 会话恢复 + runApp
├── app/
│   ├── app.dart                  # MaterialApp.router
│   ├── router.dart               # go_router + 登录守卫
│   └── theme.dart                # Material 3 设计令牌
├── core/
│   ├── config/app_config.dart    # 服务器地址、存储键、URL 校验
│   ├── network/                  # dio、信封解析、401 单飞刷新、trace id
│   ├── auth/session_controller.dart
│   ├── storage/secure_store.dart # refresh token 安全存储
│   ├── permissions/capabilities.dart
│   └── utils/money.dart          # 金额字符串格式化与脱敏
├── data/
│   ├── models/                   # 手写 M0 模型（无 codegen）
│   ├── meta/                     # 离线示例单据元数据
│   └── repositories/             # 元数据 API 聚合
├── features/
│   ├── auth/                     # 登录页
│   ├── dashboard/                # 工作台占位
│   ├── documents/                # 单据列表 + 元数据驱动编辑器预览
│   ├── inventory/                # 库存与台账
│   ├── finance/                  # 资金账户、收付款、应收应付
│   ├── printing/                 # 服务端 PDF 预览/分享（系统打印）
│   ├── manufacturing/            # 工作单、领料、报工、完工
│   └── system/                   # 服务器地址、账号、退出登录
└── shared/widgets/               # 金额文本、空状态、导航壳
```

## 已实现（M1 / M2-A / M2-B / M2-C / M2-D）

- 登录 / 退出 / 启动时 refresh token 恢复会话
- access token 仅存内存；refresh token 存 `flutter_secure_storage`
- dio 拦截器：`Authorization`、`X-Trace-Id`、`Idempotency-Key`、401 单飞刷新
- 统一解析 `{data, meta}` 与 `{error}` 信封，错误带可复制的 trace id
- 能力集：`can()`、数据范围、字段策略（可见 / 脱敏 / 隐藏）
- 元数据驱动单据列表与编辑器；草稿/提交/审核/作废与 409 冲突处理
- 采购、销售、调拨、盘点单据；资金账户、收付款核销与应收应付/账龄
- 服务端 PDF 打印：选择模板与份数、`printing` 插件打开系统打印预览或分享
- 零售：收银台（搜索/扫码、购物车、收款方式、结算即审核、小票打印）、零售单据、日结；
- 生产：工作单状态筛选、组件需求、领料（条码/扫码枪 + 批次）、报工、完工入库；
  生产领料/退料/完工单据可调用服务端 PDF 打印/分享，并在单据中心以只读分组展示；
  多选后可合并打印/分享；其他单据列表同样支持多选合并；手机无法直连打印机时
  可“发送到后台打印”，由服务端队列分发
- 金额按字段策略显示，使用十进制字符串格式化（不经过 double）

## 尚未实现（路线图）

- BOM 编辑/成本模拟与模板设计器（桌面端负责）
- 扫码领料（mobile_scanner）与工作单创建
- drift 本地草稿与离线提示、附件上传
- 后续：通知、生物识别、截屏保护、平板横屏专用布局
- 契约稳定后用 OpenAPI 生成客户端替换 `data/models/` 下的手写模型

## 测试

```bash
flutter analyze
flutter test
```

- `test/unit/money_test.dart`：金额格式化、四舍五入、掩码
- `test/widget/login_page_test.dart`：登录页渲染与空输入/地址格式校验

注意：`android/` 与 `ios/` 目录由 `flutter create` 生成；本机未安装 Android SDK，
未验证真机/模拟器构建。接入服务端后请按 08/09 文档补充契约测试与 integration_test。

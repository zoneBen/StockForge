# 软件授权（Sigil）

StockForge 使用 [Sigil](../README.md) 的离线授权格式与 Sigil Core（`sigil_core.wasm`）做签名、有效期和硬件绑定校验。授权文件是 SM2 签名的 `.sigil` 文件，服务端只信任编译进 Core 的签发公钥。

授权系统同时解决两件事：

1. **功能授权**：单机版 / 多机版、手机 APP、桌面与手机客户端数量上限。
2. **客户端管理**：桌面和手机首次连接自动登记，管理员授信后才能登录；移除的客户端会保留黑名单记录，无法重新注册。

## 1. 信任模型

```text
厂商（离线）                         客户服务器
┌────────────────────┐   .sigil    ┌─────────────────────────────┐
│ stockforge-license │ ──────────▶ │ Go 服务端                    │
│ -issuer (Windows)  │             │  - 读取 data/license/*.sigil │
│ 私钥签发 SM2       │             │  - Sigil Core 验签/时间/机器 │
└────────────────────┘             │  - 客户端注册与授信          │
                                   └─────────────────────────────┘
```

- **私钥**：只保存在厂商的离线机器上（`issuer.key`），不进入源码、镜像或发布包。
- **公钥**：公开，固定在 Sigil Core 内；服务端的 Go 校验器使用同一把公钥。
- **授权文件**：自包含的签名 JSON，包含有效期、模块、客户端上限和机器码绑定。
- **客户端注册表**：`sys_client` 表，由服务端维护，不是授权文件的一部分。

仓库内置的 Core 固定了以下公钥（可通过 `license.issuer_public_key` 覆盖 Go 校验器，但 Wasm Core 仍只信任其编译期公钥）：

```text
public key: 04039d0bd7f4de1d80042a14e4f77a358ad7123230263bc3422ddb57e31feda112a0fd9e61dfe044c20b36b497ebc084394631315bc46ef9871cc50647ec6c0472
key id:     429ad1bcd6cfa1c3
core SM3:   5096a569159a3a3e9052409463771e7ba44f3761d2059965cc292d6ac7b0dc8d
```

> 生产环境建议重新生成密钥对，并用自己的公钥重建 Core。步骤见 Sigil 的 [build-and-release.md](../../Sigil/docs/build-and-release.md) 与 `SIGIL_TRUSTED_PUBKEYS`。重建后把新的公钥、key id 和 Core SM3 更新到 `server/internal/modules/license/assets/embed.go`。

## 2. 独立授权签发工具（Tauri）

仓库中的 `license-issuer/` 是与桌面端同技术栈的独立 Tauri 2 + Vue 应用，发布包提供 Windows 安装包和绿色版 exe。它完全离线运行，不打开浏览器，也不内置任何私钥。

工作区：

1. **右上角「设置」**
   - **默认私钥**：粘贴或选择 `issuer.key` 保存为默认私钥；软件启动时自动加载，并在首页显示 Key ID / 公钥用于核对。界面不提供「生成新密钥对」按钮。
   - **默认参数**：版本（单机/多机）、桌面客户端数、是否开通手机 APP、手机 APP 数量、有效期（一年/半年/三个月/永久）、生效日期提前天数（默认 1 天）、硬件绑定方式。
   - 默认参数保存在本机数据文件中；修改后立即应用到签发表单。
2. **签发授权**
   - 打开软件即加载默认私钥；首页展示 Key ID 与公钥，便于确认密钥是否正确。
   - **客户档案**：选择已保存客户，或填写新客户的公司名称、联系人、手机号、邮箱。联系人信息只保存在本机数据文件，**不会写入 `.sigil` 授权**。
   - **授权内容**：版本、桌面/手机客户端上限、是否开通手机 APP、生效日期、有效期、备注；全部按设置预填。
   - **硬件绑定**：严格机器码（推荐）、弹性匹配或不绑定。机器码来自客户服务器「授权管理」导出的加密 `.sfm` 文件，也可以直接粘贴 JSON 或 64 位机器码。
   - 点击「生成授权文件」后自动弹出保存对话框，默认文件名为 **公司名称-授权日期.sigil**。
3. **客户与到期**
   - 汇总：授权总数、30 天内到期、已过期、永久授权。
   - 「即将到期 / 已过期 / 全部」列表，显示客户、授权编号、版本、到期日、剩余天数、联系人、手机号、邮箱。
   - 启动时如果存在 30 天内到期的授权，会在顶部提示；「客户与到期」标签上显示数量徽标。
   - 维护客户档案（新增、编辑、删除）；删除档案不会删除已签发的授权记录。
   - 删除授权记录只删除本地记录，不影响已经交付给客户的 `.sigil`。
4. **校验授权**
   - 读取加密 `.sigil`，填写签发公钥后可校验签名，并查看完整载荷。
   - 同一页面的「机器码文件解密」可读取服务端导出的加密 `.sfm`，解密并展示机器码与组件。

### 本机数据文件

客户档案、授权记录和默认参数（含默认私钥）保存在：

| 平台 | 路径 |
| --- | --- |
| Windows | `%APPDATA%\com.stockforge.license-issuer\issuer-data.json` |
| macOS | `~/Library/Application Support/com.stockforge.license-issuer/issuer-data.json` |
| Linux | `~/.config/com.stockforge.license-issuer/issuer-data.json` |

请与 `issuer.key` 一起备份。数据文件权限在 Unix 下为 `0600`；文件损坏时工具会拒绝启动，请先恢复备份。

### 构建

```bash
cd license-issuer
pnpm install
pnpm tauri build
```

Windows 发布构建由 `.github/workflows/release.yml` 的 `license-issuer-release` 作业完成，产物为 NSIS 安装包与绿色版 `stockforge-license-issuer.exe`，并附加到 GitHub Release。CI 同时执行前端类型检查、Rust 单元测试和 `tauri build --no-bundle`。

## 3. 服务端配置

```yaml
license:
  enabled: true
  dir: ./data/license
  product: stockforge
  core_path: ""
  issuer_public_key: "0403..."
  cache_seconds: 60
  client_cache_seconds: 15
  trust_proxy_headers: false
```

| 配置 | 说明 |
| --- | --- |
| `enabled` | 关闭后跳过客户端授信与授权门禁（业务接口开放），但「授权管理」界面仍可使用，仅用于本地开发。 |
| `dir` | 授权文件目录，默认 `./data/license/license.sigil`。 |
| `core_path` | 留空使用内置 Core；外部 Core 不会固定哈希。 |
| `issuer_public_key` | Go 校验器信任的公钥，应与 Core 编译期公钥一致。 |
| `cache_seconds` | 验签结果缓存，导入/刷新立即失效。 |
| `client_cache_seconds` | 客户端授信状态缓存。 |
| `trust_proxy_headers` | 在受信任的反向代理后启用，使用 `X-Forwarded-For` 判断本机/远程。 |

环境变量前缀为 `STOCKFORGE_`，例如：

```bash
STOCKFORGE_LICENSE_ENABLED=true
STOCKFORGE_LICENSE_DIR=/opt/apps/stockforge/data/license
STOCKFORGE_LICENSE_ISSUER_PUBLIC_KEY=0403...
```

## 4. 授权内容与限制

授权文件中的 `modules` 与 `metadata` 都受 SM2 签名保护：

```json
{
  "fmt": 1,
  "license_id": "SF-20261207-AB12CD34",
  "product": "stockforge",
  "not_before": 1796600000,
  "expires_at": null,
  "modules": ["core", "multi_machine", "mobile_app"],
  "machine": { "mode": "strict", "machine_id": "…" },
  "limits": { "max_resets": 3, "max_clock_skew_secs": 300 },
  "metadata": {
    "customer": "示例客户",
    "edition": "multi",
    "limits": {
      "desktop_clients": 10,
      "mobile_clients": 5
    }
  }
}
```

| 能力 | 判定 |
| --- | --- |
| 单机版 | `multi_machine` 模块不存在，或 `metadata.edition = "single"`。服务端拒绝非本机 IP 的所有 API。 |
| 多机版 | `multi_machine` 模块存在。允许局域网 / 互联网访问。 |
| 手机 APP | `mobile_app` 模块存在。手机客户端才会被放行。 |
| 桌面客户端上限 | `metadata.limits.desktop_clients`，至少为 1，缺省单机 1 / 多机 10。服务器本机管理端不计入该上限。 |
| 手机客户端上限 | `metadata.limits.mobile_clients`，缺省单机 0 / 多机 5；未开通手机 APP 时强制 0。 |

导入更低上限的授权时，服务端会按授信时间保留最早的客户端，把超出的客户端标记为 `BLOCKED`。

## 5. 客户端注册与授信

桌面端（Tauri）和手机端会在首次启动时生成一个稳定的安装 ID：

- 桌面端：`%APPDATA%\StockForge\client.id`（Windows）、`~/Library/Application Support/StockForge/client.id`（macOS）、`~/.config/stockforge/client.id`（Linux）。
- 手机端：`SharedPreferences` 的 `sf.client_id`。

每个 API 请求都会携带：

```text
X-Client-ID: <stable id>
X-Client-Type: desktop | mobile
X-Client-Name: StockForge Desktop / StockForge Mobile
X-Client-Version: <app version>
X-Client-OS: <os>
```

服务端处理顺序：

1. 首次见到的客户端写入 `sys_client`，状态为 `PENDING`。
2. 以下情况自动授信，避免管理员被锁在外面：
   - 请求来自本机地址（回环地址或本机网卡地址）；
   - 该租户还没有任何客户端记录（全新安装的第一个客户端）；
   - 该租户还没有任何桌面客户端（即使手机 APP 先连接，第一个桌面端仍会被授信以进入授权管理）。
3. `PENDING` 客户端登录返回 `CLIENT_PENDING`；`BLOCKED` 返回 `CLIENT_BLOCKED`。
4. 管理员在「授权管理」中授信后，客户端刷新登录即可。
5. 服务器本机管理端（`server-local`）始终自动授信、不计入桌面客户端上限，也不会被降级授权自动移除，确保管理员始终能进入授权管理。
5. 「移除」会把状态改为 `BLOCKED`，记录保留；同一 `X-Client-ID` 再次连接仍会被拒绝。需要恢复时先「恢复」为 `PENDING`，再重新授信。

> 「服务器本机」由 `RemoteAddr` 判断：回环地址或本机网卡地址都视为本机。若部署在 Nginx 等反向代理后，请设置 `license.trust_proxy_headers: true`，并确保代理正确覆盖 `X-Forwarded-For`；否则所有请求都会被当成代理所在机器。

## 6. 导入、导出与机器码

桌面端「系统设置 → 授权管理」提供：

- **状态**：授权编号、客户、版本、有效期、授权模块。硬件绑定方式与匹配分不在界面展示（服务端仍按授权文件强制执行）。
- **机器码**：查看/复制；「导出机器码文件」下载加密的 `stockforge-machine.sfm`，发送给签发方。
- **导入授权文件**：上传加密 `.sigil`；校验失败不会覆盖现有授权。
- **导出当前授权**：下载服务器当前使用的加密 `.sigil`。
- **已连接客户端**：按待授信 / 已授信 / 已移除筛选，执行授信、移除、恢复。

### 文件加密封装

授权文件与机器码文件在 Sigil 原始格式外增加了一层简单的 AES-256-GCM 封装：

```text
SFENC1 | version(1) | nonce(12) | AES-256-GCM ciphertext+tag
```

- 使用软件内固定的应用密钥，目的是让文件不能一眼读出 JSON，**不是密码学意义上的保密边界**。
- 服务端导入/读取授权时自动解密；签发工具生成授权和读取机器码时自动解密。
- 授权工具的「校验授权」页面可以直接解密 `.sfm` 机器码文件并展示机器码与组件。
- 导入接口仍兼容旧版未加密的原始 `.sigil`；导出和签发默认使用加密格式。
- 直接使用 Sigil 官方工具读取这些文件时，需要先解密为原始 `.sigil` / profile JSON。

API：

| 方法 | 路径 | 权限 |
| --- | --- | --- |
| GET | `/api/v1/system/license` | `system.license.view` |
| GET | `/api/v1/system/license/machine` | `system.license.view` |
| GET | `/api/v1/system/license/machine-file` | `system.license.view` |
| GET | `/api/v1/system/license/export` | `system.license.view` |
| POST | `/api/v1/system/license/import` | `system.license.manage` |
| POST | `/api/v1/system/license/refresh` | `system.license.manage` |
| GET | `/api/v1/system/license/clients` | `system.license.view` |
| POST | `/api/v1/system/license/clients/{id}/approve` | `system.license.manage` |
| POST | `/api/v1/system/license/clients/{id}/block` | `system.license.manage` |
| POST | `/api/v1/system/license/clients/{id}/restore` | `system.license.manage` |
| DELETE | `/api/v1/system/license/clients/{id}` | `system.license.manage` |

## 7. 未授权行为

没有授权、授权过期、签名无效或机器码不匹配时：

- 业务 API 全部返回 403，错误码为 `LICENSE_REQUIRED` / `LICENSE_EXPIRED` / `LICENSE_MACHINE_MISMATCH` 等。
- 仍允许：`/api/v1/auth/login`、`/refresh`、`/logout`、`/me`、`/me/capabilities`、`/meta` 和 `/system/license/*`。
- 管理员可以在本机（或全新安装的第一个客户端）登录并导入授权。

## 8. 安全说明

- Sigil 是离线授权，无法防御拥有服务器管理员权限、可修改二进制或长期冻结时钟的攻击者。详见 Sigil 的 [security-model.md](../../Sigil/docs/security-model.md)。
- 私钥必须离线保存。泄露私钥等同于任何人都可以签发授权。签发工具的 `issuer-data.json` 包含默认私钥和客户联系方式，应限制访问并与备份一起保护。
- `.sigil` / `.sfm` 的 AES-GCM 封装使用软件内固定密钥，只用于避免文件被一眼读出，不能替代真正的密钥管理。
- 更换服务器或主板后，严格机器码会失效，需要用新的机器码重新签发。界面隐藏硬件绑定信息不影响服务端校验。
- 单机版只允许回环地址访问；多机版才允许局域网/互联网。
- 客户端 ID 不是秘密，但它是授信与拉黑的依据；不要把它当作认证凭据。真正的认证仍是 JWT + 权限系统。
- `sys_client` 与授权文件应随数据库一起备份。删除 `sys_client` 会让所有客户端回到待授信（本机和第一个客户端除外）。

## 9. 常见错误码

| 错误码 | 含义 | 处理 |
| --- | --- | --- |
| `LICENSE_REQUIRED` | 未导入授权 | 在授权管理中导入 `.sigil` |
| `LICENSE_EXPIRED` | 授权过期 | 签发新授权并导入 |
| `LICENSE_MACHINE_MISMATCH` | 机器码不匹配 | 导出当前机器码并重新签发 |
| `UNTRUSTED_KEY` | 授权不是受信任密钥签发 | 检查 Core/公钥是否配对 |
| `BAD_SIGNATURE` | 签名校验失败 | 重新导出/签发授权 |
| `CLIENT_ID_REQUIRED` | 客户端未携带唯一 ID | 升级客户端或检查代理是否剥离自定义头 |
| `CLIENT_PENDING` | 客户端待授信 | 管理员在授权管理中授信 |
| `CLIENT_BLOCKED` | 客户端已移除/拉黑 | 恢复后重新授信 |
| `CLIENT_LIMIT_REACHED` | 客户端数量达到上限 | 移除不用的客户端或签发更高上限 |
| `SINGLE_MACHINE_ONLY` | 单机版收到远程请求 | 在服务器本机访问或升级多机版 |
| `MOBILE_NOT_LICENSED` | 未开通手机 APP | 签发包含 `mobile_app` 的授权 |

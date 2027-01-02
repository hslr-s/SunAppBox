# Sun-AppBox OpenAPI V1

面向外部开发者和 AI 客户端的集成文档。通过本接口可以把静态网页或在线书签安装到光匣应用库、上传应用图标、删除自己创建的应用，然后在已登录的浏览器中验收。

- 契约版本：`1.1.0`；机器可读定义见同目录 [openapi.yaml](openapi.yaml)
- 基础路径：`http://127.0.0.1:8080/openapi/v1`
- 应用操作按调用主体隔离。OpenAPI 不提供运行时代理或脚本执行。

| 操作 | 权限 | 成功状态 |
| --- | --- | --- |
| `POST /openapi/v1/apps` | `app:create` | `201`，返回应用资源 |
| `PATCH /openapi/v1/apps/{appID}` | `app:update` | `200`，返回更新后的应用资源 |
| `DELETE /openapi/v1/apps/{appID}` | `app:delete` | `204`，无正文 |
| `POST /openapi/v1/icons` | `icon:upload` | `201`，返回图标资源 |
| `GET /openapi/v1/apps`、`GET /openapi/v1/apps/{appID}` | `app:read` | 200，查询本主体应用 |
| `POST /openapi/v1/apps/{appID}/package` | `app:package:update` | 200，预检或确认新版 |
| `GET /openapi/v1/apps/{appID}/network`、`PUT /openapi/v1/apps/{appID}/network` | `app:network:configure` | 200，读取或替换网络策略 |

## 1. 获取 Token

Token 由已登录管理员创建，每个 AI 项目建议单独建一个主体，按需授予权限（默认无权限）。

**方式一：浏览器界面**（推荐）— 登录后在左侧菜单进入「API 令牌」页面（`/tokens`），新建调用主体并勾选权限。密钥只在创建或轮换时显示一次，请立即保存到调用环境的变量中，例如 `APPBOX_API_TOKEN`。

**方式二：管理员 API** — 需要登录会话 Cookie、同源 `Origin` 和 `X-CSRF` 头，仅管理员本机使用。

```bash
base=http://127.0.0.1:8080
# 首次启动时 setup=true 创建唯一管理员（密码 3–72 字节）
csrf=$(curl -s -c cookie.txt -H 'Content-Type: application/json' -H 'X-AppBox: 1' \
  -d '{"user":"admin","password":"<你的密码>","setup":true}' \
  "$base/api/session" | jq -er .csrf)

# 已有管理员时改用：{"user":"admin","password":"<你的密码>"}
resp=$(curl -s -b cookie.txt -H 'X-AppBox: 1' -H "X-CSRF: $csrf" \
  -H 'Content-Type: application/json' \
  -d '{"name":"my-ai","scopes":["app:create","app:update","app:delete","icon:upload"],"ttlDays":30}' \
  "$base/api/principals")
token=$(jq -er .token <<<"$resp")
```

管理端端点（均需登录会话 + `X-CSRF`）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/principals` | 列出主体及其令牌元数据（不含秘密） |
| POST | `/api/principals` | 创建主体并签发首枚令牌，返回 `{"principal":...,"token":"..."}` |
| POST | `/api/principals/:id/tokens` | 为已有主体追加令牌，请求体 `{"scopes":[...],"ttlDays":30}` |
| DELETE | `/api/principals/:id` | 删除主体（归属应用与图标一并失效） |
| POST | `/api/tokens/:id/revoke` | 撤销令牌，立即生效 |
| POST | `/api/tokens/:id/rotate` | 轮换令牌，返回新 `{"token":"..."}`，归属不变 |

`scopes` 见操作表和应用包自动化章节。`ttlDays` 省略或为 `0` 时默认 30 天，最大 365 天；轮换得到的新令牌有效期 30 天。

### 权限与归属

- 应用和图标绑定创建它们的主体 ID，不能指定 owner，不能认领旧数据、手工安装或其他主体的资源。
- 轮换密钥保留归属；撤销后新请求立即被拒绝。
- 引用 `iconID` 只需该主体自己上传过该图标，无需额外授予 `icon:upload`。
- 不要把 Token 写进源码、前端包、iframe、运行 URL、命令行参数或日志；调用时从环境变量注入。

## 2. 通用约定

### 请求头

| 请求头 | 规则 |
| --- | --- |
| `Authorization: Bearer <token>` | 必填，只能有一个 `Authorization` 头。不接受 Cookie、旧式 `X-API-Token`/`X-Token` 头或 URL `?token=` 参数 |
| `Idempotency-Key` | 写入及上传预检必填，每次逻辑操作生成新 UUID（大小写均可），重试时复用原键 |
| `Request-Id` | 可选，1–128 个 ASCII 字母、数字、点、下划线或连字符；缺省由服务端生成，所有响应回传 |
| `Content-Type` | 创建在线应用用 `application/json`；本地包与图标用 `multipart/form-data`；删除无正文 |

URL 不允许带查询参数（包含 `?` 即 `400 INVALID_REQUEST`）。客户端浏览器跨源调用会被拒绝；`curl` 等服务端客户端默认不带 `Origin` 和 `Cookie`。

### 响应约定

- 成功直接返回 UTF-8 JSON 资源本身，不包裹 `code`/`msg`/`data`；`204` 无正文。
- 所有响应包含 `Request-Id` 与 `Cache-Control: no-store`。
- 错误统一为 `application/problem+json`（RFC 9457）：

```json
{
  "type": "/openapi/v1/problems/ENTRY_REQUIRED",
  "reason": "ENTRY_REQUIRED",
  "title": "需要指定入口",
  "status": 422,
  "instance": "/openapi/v1/apps",
  "entries": ["a.html", "b.html"]
}
```

客户端应同时判断 HTTP 状态码和 `reason`；`type` 固定为 `/openapi/v1/problems/` 加 `reason`，`instance` 只含请求路径。可选字段 `detail`、`entries`、`retryAfter` 仅在特定错误出现。`401` 附带 `WWW-Authenticate: Bearer`；`429`、`503` 附带 `Retry-After` 秒数。

### 网络入口

默认**仅回环 Host**（`127.0.0.1`、`::1`、`localhost`）可调用 `/openapi/v1`。非回环调用需要同时满足：

1. `APPBOX_OPENAPI_EXTERNAL=1`
2. `APPBOX_OPENAPI_TLS=1`（受控 HTTPS 网关终止 TLS）或由 Go 进程直接提供 TLS
3. Host 仍受 `APPBOX_ALLOWED_HOSTS` 白名单限制

不要通过局域网 HTTP 开放外部入口，令牌和应用内容会被明文传输；不要把私网 Host 白名单当作来源访问控制，也不信任客户端的 `X-Forwarded-Proto`。

## 3. 创建应用

`POST /openapi/v1/apps` · 权限 `app:create` · 成功 `201`

两种请求共用的字段：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `name` | 普通包和在线书签必填 | 去首尾空白后 1–64 个 Unicode 码点，不含控制字符；可重复，不用于查重或覆盖 |
| `description` | 否 | 最多 200 个码点，默认空串 |
| `iconID` | 否 | 本主体此前上传的有效图标 UUID；未引用时响应中省略 |

创建结果固定 `trustMode: false`；禁止提交 `trustMode`、`Compatible`、`TrustConfirmed` 等提权字段。重复字段、未知字段/JSON 键、多个 `file` 一律拒绝。

### 3.1 本地静态网页（multipart/form-data）

必填字段为 `kind=local` 和 `file`。普通包还须填 `name`；原生包可使用 app.json 中的名称。`file` 是单个非空文件：

- `.html` / `.htm`，`Content-Type: text/html`，内容以 `<` 开头（允许 UTF-8 BOM）
- 或 `.zip`，`Content-Type: application/zip`，ZIP 魔数

可选 `entry`：包内精确相对 HTML 路径（`.html` 或 `.htm`），含包装目录、区分大小写，UTF-8 最多 512 字节、最多 32 段。

自动入口选择顺序：根目录 `index.html` → 唯一包装目录内的 `index.html` → 唯一非空 HTML。若无唯一选择，返回 `422 ENTRY_REQUIRED` 并在 `entries` 中给出排序后的前 20 个候选路径；指定的 `entry` 不存在返回 `422 INVALID_ENTRY`。

限额与安全约束：

| 项目 | 上限 |
| --- | --- |
| 整个 multipart 请求 | 64 MiB |
| 单个文件 | 32 MiB |
| ZIP 条目数 | 2000 |
| 解压总量 | 128 MiB |
| 单项解压比 | 200 倍 |

拒绝绝对路径、空段、点段、反斜杠、盘符、控制字符、大小写冲突、符号链接、特殊文件、加密 ZIP 与压缩炸弹。建议构建时使用相对资源地址（例如 Vite 的 `base: './'`）；检测到固定绝对路径时返回 `warnings: ["FIXED_PATH"]`，不改写第三方代码。服务端不执行包中程序，失败不安装。

示例：

```bash
curl --fail-with-body -H "Authorization: Bearer $APPBOX_API_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -F kind=local -F name=计算器 \
  -F 'file=@build.zip;type=application/zip' \
  -F entry=dist/index.html \
  http://127.0.0.1:8080/openapi/v1/apps
```

### 3.2 在线网站（application/json）

必填 `kind="online"`、`name`、`url`，可选 `description`、`iconID`。禁止 `file`、`entry`。

`url` 为绝对 HTTP(S) 地址，最长 4096 字节，不含 `#` 片段与嵌入凭据。禁止宿主自身主机、回环地址和 `APPBOX_ALLOWED_HOSTS` 中的地址（跨端口同样拒绝）。仅保存书签，服务端不发 DNS 探测或 HTTP 请求，不抓取、不代理。URL 连同查询参数以明文存储，请勿填写私密链接或访问令牌。在线网站仅管理员后续在管理界面明确确认才可开启信任模式。

示例：

```bash
curl --fail-with-body -H "Authorization: Bearer $APPBOX_API_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -H 'Content-Type: application/json' \
  -d '{"kind":"online","name":"在线工具","url":"https://tools.example.invalid/"}' \
  http://127.0.0.1:8080/openapi/v1/apps
```

### 3.3 201 响应

```json
{
  "appID": "a56fe3dc-6978-47b8-b3a6-59fbba402523",
  "kind": "local",
  "name": "计算器",
  "description": "",
  "entry": "dist/index.html",
  "iconID": "db437193-fa07-445b-8841-185939cd401c",
  "trustMode": false,
  "warnings": []
}
```

在线应用返回 `url` 而非 `entry`，二者互斥；未引用图标时省略 `iconID`。`appID` 在本次安装周期内稳定，删除重建会得到新 ID。响应不包含管理会话或 `/run` 临时运行密钥。

## 4. 修改应用

`PATCH /openapi/v1/apps/{appID}` · 权限 `app:update` · 成功 `200`

只修改本主体创建的应用；不存在或归属其他主体统一返回 `404 APP_NOT_FOUND`。请求体为严格 JSON，至少提供一个字段；重复键、未知键（含 `kind`、`appID`、`trustMode`、`Compatible`、`TrustConfirmed` 等提权字段）或非法 JSON 返回 `400 INVALID_REQUEST`，空对象或字段值无效返回 `422 INVALID_FIELD`。

| 字段 | 适用 | 说明 |
| --- | --- | --- |
| `name` | 全部 | 去首尾空白后 1–64 个 Unicode 码点 |
| `description` | 全部 | 最多 200 个码点 |
| `iconID` | 全部 | 本主体上传的有效图标 UUID；传 `""` 清除图标引用 |
| `url` | 仅 `online` | 绝对 HTTP(S) 地址，规则同创建；变更后重置信任模式 |
| `entry` | 仅 `local` | 包内已存在的相对 HTML 路径，规则同创建；会重算 `FIXED_PATH` 警告 |

对错误的应用类型传 `url` 或 `entry` 返回 `422 INVALID_FIELD`；引用其他主体或未上传的 `iconID` 同样返回 `422 INVALID_FIELD`；`entry` 不在包内返回 `422 INVALID_ENTRY`，`url` 不合法返回 `422 INVALID_URL`。在线应用修改 `url` 后 `trustMode` 重置为 `false`（此前由管理员开启的信任需重新确认）。修改不更换 `appID`。

```bash
curl --fail-with-body -X PATCH \
  -H "Authorization: Bearer $APPBOX_API_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -H 'Content-Type: application/json' \
  -d '{"name":"计算器 Pro","description":"更新后的说明","iconID":"<iconID>"}' \
  http://127.0.0.1:8080/openapi/v1/apps/<appID>
```

响应与创建响应结构相同（见 3.3），`trustMode` 反映应用当前信任状态；客户端忽略新增响应字段。

## 5. 删除应用

`DELETE /openapi/v1/apps/{appID}` · 权限 `app:delete` · 成功 `204`

`appID` 为完整 UUID，无请求正文。仅删除本主体创建的应用；不存在、归属其他主体统一返回 `404 APP_NOT_FOUND`。不支持按名称、模糊匹配或批量删除。

首次成功返回 `204`；同键重放在有效期内仍为 `204`，换键再删返回 `404`。删除本地应用会移除托管文件并撤销运行授权，在线应用只删除书签；共享图标不会随单个应用删除。

```bash
curl --fail-with-body -X DELETE \
  -H "Authorization: Bearer $APPBOX_API_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  http://127.0.0.1:8080/openapi/v1/apps/<appID>
```

## 6. 上传图标

`POST /openapi/v1/icons` · 权限 `icon:upload` · 成功 `201`

仅一个 multipart 字段 `file`，扩展名 `.png` / `.jpg` / `.jpeg` 与声明 `Content-Type`（`image/png` / `image/jpeg`）必须一致。请求最大 3 MiB，文件最大 2 MiB。宽、高各 1–2048 像素且总像素不超过 4,194,304。拒绝动画 PNG、多帧 JPEG、畸形文件、尾随载荷、SVG、HTML 及其他格式；SVG 需在客户端可信环境栅格化。

服务端完整解码后按比例缩至最长边最多 512 像素（不放大），丢弃元数据并重编码为静态 PNG。按主体与规范 PNG 摘要去重，命中仍返回 `201` 和同一 `iconID`。

```bash
curl --fail-with-body -H "Authorization: Bearer $APPBOX_API_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -F 'file=@icon.png;type=image/png' \
  http://127.0.0.1:8080/openapi/v1/icons
```

```json
{
  "iconID": "db437193-fa07-445b-8841-185939cd401c",
  "path": "/icons/db437193-fa07-445b-8841-185939cd401c.png",
  "mediaType": "image/png",
  "width": 128,
  "height": 128
}
```

`path` 是资源相对路径，不是 OpenAPI 操作：图标文件仅向已登录管理员提供，前端通过 `GET /api/icons/{iconID}.png` 读取，`/icons/{iconID}.png` 同样要求管理员会话。无引用满 24 小时后清理。

## 7. 幂等、限流与重试

- 幂等键唯一范围为「主体 + HTTP 方法 + 路径 + `Idempotency-Key`」，有效期 24 小时。指纹覆盖规范化的业务字段、文件名与内容摘要，不含 multipart 边界、追踪头和凭据。
- 同键同内容：24 小时内重放首次成功的状态与正文，返回本次 `Request-Id`。资源随后被删除也不会因重放复活。
- 同键不同内容：`409 KEY_CONFLICT`。同一键仍在处理：`409 IN_PROGRESS`。校验失败须修正输入并换用新键。
- 进程重启保留幂等结果；超过 5 分钟的未完成占位会被回滚，客户端可用原键与原请求重试。

| 项目 | 限额（按主体/来源） |
| --- | --- |
| 创建应用 | 10 次/分钟 |
| 包预检与提交 | 合计 10 次/分钟 |
| 白名单配置写入 | 12 次/分钟 |
| 查询 | 每类权限 60 次/分钟 |
| 修改应用 | 20 次/分钟 |
| 删除应用 | 20 次/分钟 |
| 上传图标 | 30 次/分钟 |
| 并发上传 | 2 个 |
| 认证失败 | 来源 IP 10 次/分钟 |

遇到 `409 IN_PROGRESS`、`429` 或 `5xx`：使用**原请求与原幂等键**重试，优先遵循 `Retry-After`，否则从 1 秒起指数退避加抖动，最多 5 次。`4xx` 输入校验错误须修正后生成新键；超过 24 小时或结果不明时先由管理员核对，避免盲目重复安装。

## 8. 错误码

| HTTP | `reason` | 含义与处理 |
| --- | --- | --- |
| 400 | `INVALID_REQUEST` | 请求结构、字段、UUID、Origin 或幂等键无效；修正后换键 |
| 401 | `INVALID_TOKEN` | 令牌缺失、格式错误、过期或已撤销；重新获取令牌 |
| 403 | `INSUFFICIENT_SCOPE` | 令牌未授予该操作所需权限；联系管理员 |
| 404 | `APP_NOT_FOUND` | 目标不存在或不属于当前主体 |
| 409 | `KEY_CONFLICT` / `IN_PROGRESS` | 同键内容不一致 / 请求处理中；核对内容或等待重试 |
| 409 | `APP_ID_CONFLICT` / `VERSION_CONFLICT` / `PACKAGE_CHANGED` | 逻辑 ID 冲突、新版版本过低、包或当前版本已变化；重新查询并预检 |
| 413 | `LIMIT_EXCEEDED` | 请求、文件、解压量超限；减小体积后换键 |
| 415 | `UNSUPPORTED_MEDIA` | `Content-Type` 或文件格式不支持；更正后换键 |
| 422 | `UNSUPPORTED_MANIFEST_VERSION` | 应用包协议大版本高于当前光匣支持值；升级光匣后再安装或更新 |
| 422 | `INVALID_ENTRY` / `ENTRY_REQUIRED` / `INVALID_ARCHIVE` / `INVALID_URL` / `INVALID_ICON` / `INVALID_FIELD` | 输入校验失败；按 `reason` 修正后换键 |
| 429 | `RATE_LIMITED` | 触发每分钟限额或并发上限；按 `Retry-After` 等待 |
| 500 | `INTERNAL` | 内部错误；保留 `Request-Id` 反馈 |
| 503 | `UNAVAILABLE` | 外部入口未开放、存储不可用或目录清理失败；按 `Retry-After` 等待或检查环境配置 |

安装、更新预检和提交可返回 `warnings: ["NEWER_MANIFEST_MINOR"]`，表示应用使用兼容的较新协议小版本。此警告不阻止操作。

## 9. AI 调用流程示例

依赖 Bash、`curl`、`uuidgen`、`jq`。将令牌通过环境变量 `APPBOX_API_TOKEN` 注入；关闭 shell 跟踪，命令不跟随重定向。始终检查 HTTP 状态和响应体，不要把错误 JSON 当作创建结果。

```bash
set -euo pipefail
set +x
base=http://127.0.0.1:8080/openapi/v1
token=$APPBOX_API_TOKEN
call() {
  local key="$1"; shift
  printf 'Authorization: Bearer %s\n' "$token" |
    curl --silent --show-error --fail-with-body -H @- \
      -H "Idempotency-Key: $key" "$@"
}

# 1. 上传图标（可选），记录 iconID
icon_key=$(uuidgen)
icon=$(call "$icon_key" -F 'file=@icon.png;type=image/png' "$base/icons")
icon_id=$(jq -er .iconID <<<"$icon")

# 2. 创建应用，记录 appID 与实际入口
create_key=$(uuidgen)
app=$(call "$create_key" -F kind=local -F name=计算器 \
  -F "iconID=$icon_id" \
  -F 'file=@build.zip;type=application/zip' \
  -F entry=dist/index.html "$base/apps")
app_id=$(jq -er .appID <<<"$app")
echo "$app"
```

单 HTML 与在线书签分别改用：

```bash
html_key=$(uuidgen)
call "$html_key" -F kind=local -F name=单页 \
  -F 'file=@index.html;type=text/html' "$base/apps"

site_key=$(uuidgen)
call "$site_key" -H 'Content-Type: application/json' \
  --data '{"kind":"online","name":"在线工具","url":"https://tools.example.invalid/"}' \
  "$base/apps"
```

3. 在独立、已获授权的登录浏览器中刷新应用库，按返回的 `appID` 核对并打开验收。桌面可用 `/workspace?app=<appID>`。观察控制台、资源加载、交互与窄屏表现；不要向 iframe 传 Token。没有浏览器会话时只能验证契约响应，不能推断真实渲染成功。
4. 仅调整名称、简介、图标或在线地址时直接 PATCH，无需删除重建：

```bash
update_key=$(uuidgen)
call "$update_key" -X PATCH -H 'Content-Type: application/json' \
  --data '{"name":"计算器 Pro","description":"更新后的说明"}' \
  "$base/apps/$app_id"
```

5. 需要重建时，先删除旧 `appID`（新键），再用新键创建新版本；若需保留旧版本，先创建并验收新版本再删除旧 ID。

```bash
delete_key=$(uuidgen)
call "$delete_key" -X DELETE "$base/apps/$app_id"
```

## 10. 调用方须知

- 201 只证明安装成功，不代表页面在浏览器中渲染正常；信任模式默认关闭，浏览器仍可能限制第三方 Cookie、SameSite、混合内容或 iframe 嵌入。
- 外部删除会撤销运行授权并移除目录记录，但宿主端尚无主动失效通知；需刷新目录后清理工作台标签与后台实例，已保存工作台按 Missing 机制提示。不能保证即时停止已离线的网页脚本、关闭独立标签页或清除第三方站点存储。
- 重建后旧工作台不会自动绑定新 `appID`。


## 应用包自动化

| 方法（相对于 /openapi/v1） | 授权 | 结果 |
| --- | --- | --- |
| GET /apps | `app:read` | `{"apps":[...]}`，仅本主体创建的应用 |
| GET /apps/{appID} | `app:read` | 单个应用，跨主体统一 404 |
| POST /apps/{appID}/package | `app:package:update` | 同一路径预检或提交新版 |
| PATCH /apps/{appID} | `app:update` | 原有资料编辑。设置 `compatibleLocal` 另需 `app:compatibility:configure` |
| GET、PUT /apps/{appID}/network | `app:network:configure` | 读取或完整替换本地应用的启用状态与白名单 |

`appID` 一直是安装 UUID。创建与查询另返回本地包的 `logicalAppID`、`version`、`source` 和下载开关 `compatibleLocal`。普通包创建时可以传 `logicalAppID=local.<slug>`，不传由服务生成。原生 ZIP 可省略 name，使用 app.json；如传逻辑 ID 或 entry，须与包一致。旧幂等响应可能不含新增字段，可再查询。

```bash
# install_id 是创建响应的 appID。每次不同操作使用新的幂等键。
api=http://127.0.0.1:8080/openapi/v1
preview_key=$(uuidgen)
preview=$(curl -fsS "$api/apps/$install_id/package" \
  -H "Authorization: Bearer $APPBOX_API_TOKEN" -H "Idempotency-Key: $preview_key" \
  -F 'preview=true' -F 'file=@build.zip;type=application/zip')
old=$(jq -er .oldVersion <<<"$preview")
digest=$(jq -er .digest <<<"$preview")
update_key=$(uuidgen)
curl -fsS "$api/apps/$install_id/package" \
  -H "Authorization: Bearer $APPBOX_API_TOKEN" -H "Idempotency-Key: $update_key" \
  -F "previousVersion=$old" -F "digest=$digest" -F 'file=@build.zip;type=application/zip'
```

单 HTML 使用 `text/html`。多入口可在提交时传预检候选中的 `entry`。原生包必须同逻辑 AppID 且版本更高；普通包自动递增补丁版本。同键重试保持原内容。冲突返回 409，包含 `APP_ID_CONFLICT`、`VERSION_CONFLICT` 或 `PACKAGE_CHANGED`。提交失败保留旧包，成功后保持安装 UUID、工作台、图标与网络设置。

网络配置使用 JSON，例如 `{"enabled":true,"origins":["https://api.example.com"]}`。最多 12 个明确源，遵循管理端规则，可明确授予局域网访问。默认关闭，旧令牌不自动获新增 scope。该接口仅配置白名单，Bearer 令牌不能发起运行时透传。

运行时调用见[应用运行时 API](../sun-appbox-doc/docs/zh_cn/developer/runtime-network.md)。

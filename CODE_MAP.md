# Sun-AppBox 代码地图

核对基线为主仓库 6c140fd，已同步后台窗口、临时放大与四窗独立分割。面向接手开发的 AI 和维护者，路径相对仓库根目录。
先读对应请求链，再看实现和测试。完整安装、许可说明见 [README](README.md)。

## 目录速览

```text
.
├── cmd/sun-appbox/       Go 可执行程序
├── internal/
│   ├── config/           环境配置
│   ├── server/           Gin、鉴权、管理接口、OpenAPI、运行时资源
│   └── library/          导入校验、目录存储、网站地址规则
├── web/
│   ├── index.html        浏览器入口
│   ├── src/              Vue 3 + TypeScript + Naive UI
│   ├── tests/            Playwright Core + Chrome
│   └── vite.config.ts    开发代理、响应头、构建
├── go.mod / go.sum       Go 依赖
└── LICENSE / TRADEMARKS.md
```

- [Go 入口](cmd/sun-appbox/main.go) → [配置](internal/config/config.go) → [路由](internal/server/router.go)。
- [前端入口](web/src/main.ts) → [路由](web/src/router/index.ts) → [Root](web/src/Root.vue) → [App](web/src/App.vue)。
- 前端脚本与版本见 [package.json](web/package.json)，依赖锁见 [pnpm-lock.yaml](web/pnpm-lock.yaml)。
- 构建产物为 `bin/sun-appbox` 和 `web/dist/`，发布时保持两者版本匹配。
- 默认 `data/` 是运行数据。排查代码时无需打开真实数据，测试使用独立临时目录。

## 服务入口与部署边界

- `server.address` / `APPBOX_ADDR` 默认 `127.0.0.1:8300`，`storage.dataDir` / `APPBOX_DATA` 默认相对进程工作目录的 `data/`。
- `APPBOX_WEB_DIR` 指向前端产物时 Go 同时提供页面和接口。未设时不托管前端。
- [router.go](internal/server/router.go) 在 Gin 前检查 Host，按 [embed.go](internal/server/embed.go) 的持久化策略设置宿主嵌套与 opener 隔离响应头。
- 默认接受 localhost 和回环地址。`server.allowedHosts` / `APPBOX_ALLOWED_HOSTS` 统一经配置解析，支持明确的域名与单播 IP。
- OpenAPI 默认仅回环可用。非回环需 `APPBOX_OPENAPI_EXTERNAL=1` 且 `APPBOX_OPENAPI_TLS=1`（受控 HTTPS 网关）或服务直接 TLS；不信任转发头，仍受 Host 白名单约束。
- 仅显式列出逗号分隔的域名或单播 IP，不填端口、通配符或 CIDR。
- 白名单检查目标 Host，不限制客户端来源，也不会改变监听地址。
- 局域网需另配监听或受限转发、来源访问控制。HTTP 明文有风险，不对公网开放。
- 已运行的预览由独立后台服务管理。开发不要复用其端口、进程、构建目录或数据。
- [Vite 配置](web/vite.config.ts) 代理 API 和运行时，开发 HTML 保持防嵌套响应头；`/api`、`/run` 交由 Go 后端下发嵌套策略。
- 内嵌设置默认关闭，关闭时 `X-Frame-Options: DENY` 与 `frame-ancestors 'none'`。开启后在 `/settings` 配置允许的 `http(s)://host[:port]` 来源（最多 20 条，支持域名/IP/IPv6，拒绝通配符、路径与凭据），写入 `auth.sqlite` 的 `embed_settings` 表；宿主响应移除 XFO，仅用 CSP `frame-ancestors` 限定来源。
- [apps.go](internal/server/apps.go) 的 `/run/` 响应同步采用 `'self' <来源>` 祖先链并移除 XFO，确保 AppBox 被内嵌后内部应用仍能打开；`sandbox allow-scripts`、`Sec-Fetch-Site`、COOP、CORP、CSRF 与 Origin 校验保持不变。
- [auth.go](internal/server/auth.go) 的登录 Cookie 保持 `SameSite=Strict`：局域网同站点不同端口可沿用登录态，跨站点 HTTP 不绕过浏览器限制。

## 请求与鉴权

[客户端](web/src/api/client.ts) 统一发 XMLHttpRequest、设置请求头、处理上传进度和会话过期。
[auth.go](internal/server/auth.go) 注册管理路由和登录流程，实际处理分散在下表所列文件。

| 方法与路径 | 用途 | 处理位置 |
| --- | --- | --- |
| GET `/api/health` | 服务存活检查 | router.go |
| GET `/api/session` | 判断首次设置、登录状态 | auth.go |
| POST `/api/session` | 初始化单管理员或登录 | auth.go |
| DELETE `/api/session` | 注销并撤销会话 | auth.go |
| GET / PUT `/api/embed` | 读取、保存允许被内嵌的来源设置 | embed.go |
| GET `/api/apps` | 目录、在线地址或临时运行地址 | apps.go |
| POST `/api/apps` | 预检或安装本地应用 | apps.go |
| POST `/api/sites` | 新增网站书签 | apps.go |
| PATCH / DELETE `/api/apps/:id` | 修改或移除 | apps.go |
| GET `/api/desks` | 工作台列表和保存的布局 | desks.go |
| POST / PUT / DELETE `/api/desks` | 新建、更新、删除 | desks.go |
| GET `/run/:id/:key/*file` | 本地应用受限资源 | apps.go |
| GET/POST `/api/principals` 等 | 管理端 OpenAPI 主体与令牌管理 | admin_tokens.go |
| GET `/icons/:file`、`/api/icons/:file` | 管理员读取归一化 PNG 图标 | openapi_icons.go |
| POST `/openapi/v1/apps` | Bearer 创建本地或在线应用 | openapi.go、openapi_apps.go |
| PATCH `/openapi/v1/apps/:appID` | Bearer 修改本主体应用 | openapi.go、openapi_apps.go |
| DELETE `/openapi/v1/apps/:appID` | Bearer 删除本主体应用 | openapi_apps.go |
| POST `/openapi/v1/icons` | Bearer 上传并转码 PNG 图标 | openapi_icons.go |

- 启动时 App 查询 session，取得 CSRF 值后加载目录。手机模式不主动加载工作台。
- 无通用默认密码。首次设置至少 3 字符、最多 72 字节。保留 bcrypt 与登录限流。
- 管理请求保留 `X-AppBox`、Origin 校验、会话 Cookie 和适用的 `X-CSRF` 校验。
- 侧栏退出先确认，取消不撤销。401 触发客户端过期处理。数据库异常拒绝授权。
- [sessions.go](internal/server/sessions.go) 管理 SQLite 会话，登录令牌仅存摘要；活跃请求按 `auth.sessionHours` 滑动续期（不新增表字段，条件更新 `expires_at` 并刷新 Cookie），空闲超时后撤销。
- OpenAPI 使用独立 Bearer 中间件，主键为 `Idempotency-Key`，认证与权限先于大文件读取；错误统一 RFC 9457 `application/problem+json`，所有响应回传 `Request-Id` 与 `Cache-Control: no-store`。不回退到登录会话，不放宽管理端 Origin/CSRF/CORS。调用契约见 [OPENAPI.md](OPENAPI.md) 与 [openapi.yaml](openapi.yaml)；设计背景见 [开发文档](../sun-appbox-dev-doc/docs/development/openapi.md)。
- 重启可沿用未过期会话。运行资源 key 与登录会话凭证不同，不能把运行 URL 写入工作台。

## 数据归属与兼容

默认 SQLite，数据库文件为 `storage.dataDir/auth.sqlite`（可用 `database.sqlite.path` 覆盖），以下路径以 `APPBOX_DATA` 为根。备份必须包含数据库与文件。可选 MySQL 8 仅支持独立空库和独立空目录，通过 `database.mysql` 分项配置，由驱动生成内部 DSN，禁止复用 SQLite 目录或在日志输出密码。详见内部 docs/development/architecture.md。

- [SQLite v3](internal/repository/migrations/003_sqlite.sql) 在版本事务中重建旧表，保留工作台自增高水位。布局、来源、权限和幂等响应按 JSON 文本保存，摘要为 32 字节二进制。
- [MySQL 入口](internal/repository/mysql.go) 绑定目录标记，使用迁移锁和可续建的 [InnoDB 基线](internal/repository/migrations/003_mysql.sql)。不能用 SQLite 迁移脚本或直接切换已有数据源。
- [共用存储测试](internal/repository/contract_test.go) 与 [v2 回滚测试](internal/repository/v3_test.go)。MySQL 测试使用专属临时库，生产配置不用于测试。

| 位置 | 归属与内容 |
| --- | --- |
| `auth.sqlite` / `admins` | auth.go，管理员与密码哈希 |
| `auth.sqlite` / `sessions` | 会话摘要、CSRF、创建和到期时间 |
| `auth.sqlite` / `workspaces` | 名称、版本、序列化布局 |
| `auth.sqlite` / `embed_settings` | embed.go，允许内嵌开关与规范化来源列表 |
| `auth.sqlite` / `footer_settings` | V6，单行纯文本和可选 HTTP(S) 链接 |
| `auth.sqlite` / `api_*` | OpenAPI 主体、令牌摘要与权限、幂等占位与结果、图标索引 |
| `auth.sqlite` / `apps` | [store.go](internal/library/store.go)，按 UUID 索引的应用元数据，含 `OwnerID`、`IconID` |
| `icons/{UUID}.png` | 归一化后的静态 PNG 图标，仅管理员读取 |
| `apps/{UUID}/` | 本地应用原始目录层级，在线书签不安装文件 |

- [路由注册](internal/server/routes.go) 与请求处理分离。[数据库入口](internal/repository/database.go) 共享 GORM 和原生 SQL 连接池，[表模型](internal/model/tables.go) 与 [应用模型](internal/model/app.go) 对应 [版本迁移](internal/repository/migrate.go)。新变更追加迁移并补升级测试。
- 首次升级前停机备份整个数据目录。迁移在同一事务中导入已有 `admin.json` 和 `catalog.json`，失败回滚。成功后由 `schema_migrations` 记录版本，旧文件只保留备查，不再读写。回退须恢复升级前整套备份，不能直接换回旧程序。
- `auth.sqlite` 使用纯 Go 驱动 `modernc.org/sqlite`（无 CGO，`database/sql` 注册名 `sqlite`），DSN 启用 `busy_timeout(1500)` 与 `journal_mode(WAL)`；运行时可能出现 `-wal` / `-shm` 文件，单实例运行、停机后整体备份。
- 老记录缺 Kind 时按 local 加载。新增记录由服务端分配 AddedOrder，编辑保持原值。
- 最近添加按相对顺序排列。历史无顺序的记录后置并按名称排序，不推测时间。
- 临时工作台保存在浏览器 `localStorage`（`appbox.tempDesks`），使用负数 ID、自动命名「工作台 N」并自动保存窗口顺序与布局，不进入服务端 API；序号由 `appbox.tempDeskSeq` 单调递增维护，删除不回收编号/ID；点击「新建工作台」优先复用已有的空临时工作台，没有空位才新建；删除空工作台无需确认弹窗，非空工作台仍需确认；点击「保存」弹窗命名后写入 `/api/desks` 并沿用当前 iframe。侧栏中临时工作台排在正式工作台下方，不再显示小圆点；手机端不出现工作台概念。
- [服务端工作台](internal/server/desks.go) 与 [前端类型](web/src/desks.ts) 要同步修改。
- 保存校验名称、有效 ID、比例和版本。名称最多 48 字符，IDs 最多 32 项。
- 版本冲突不得直接覆盖。已卸载应用在读取时跳过并标记 Missing，界面提示。
- 删除工作台移除布局和对应运行实例，不卸载应用。保存隐藏窗口 ID、次序、模式和比例。
- Max 仅为旧接口兼容。读取忽略，写入布局时省略。双击和按钮放大都不触发未保存状态。
- [runtimes.ts](web/src/runtimes.ts) 按工作台与应用保留已创建的 iframe，切换用 CSS 隐藏。临时工作台转为正式工作台时沿用实例，另存已有工作台创建独立实例，删除临时工作台时按 ID 丢弃对应实例。
- 每页工作台窗口共限 64 个。超限提示先关闭窗口，不自动淘汰。关闭、删除、卸载和退出按作用域清理。
- 页面内存随刷新或关闭丢失。后台可能被浏览器节流或回收，网页内表单、计时器和登录态不写入布局。

## 应用导入与执行

1. [ImportDialog](web/src/ImportDialog.vue) 收集文件和元数据，[upload.ts](web/src/upload.ts) 处理上传输入。
2. [apps.go](internal/server/apps.go) 接收 multipart。未指定 entry 时返回 entries、suggested 和 warning。
3. 用户选入口后携带 entry 再提交，服务端重新校验并在安装前复核会话。
4. [import.go](internal/library/import.go) 检查路径、链接、数量、体积和 HTML 入口，处理临时文件。
5. store.go 生成随机 UUID，移动目录并保存目录索引。写入失败需回滚。
6. 刷新应用列表获取运行 URL，打开后由 [AppFrame](web/src/AppFrame.vue) 创建 iframe。

- 支持单 HTML、目录和 ZIP，无强制 manifest 或 SDK。保留相对路径和嵌套目录。
- 当前上限常量为 2000 个文件、单文件 32 MiB、总量 128 MiB、上传 64 MiB。
- 优先相对资源地址，如 Vite 的 `base: './'`。固定根路径可能失效，不重写第三方 JS。
- 第一版 iframe 不设 sandbox / allow / credentialless，运行响应仅保留 `frame-ancestors` 与直接导航防护。
- 本地包与主工作台同源，可使用浏览器存储与同源数据；不把 apps 目录直接挂成公共静态目录，仍由 session key 与 `Sec-Fetch-Dest` 限制直接导航。带权限控制的版本保存在 `snapshot/frame-permissions` 分支。

### 在线网站

- [site.go](internal/library/site.go) 与 client.ts 的 siteUrl 共同检查 HTTP(S)、主机与凭据。
- 保存书签不由后端探测、抓取或代理内容。删除不修改远端网站。
- 第一版不设信任门槛与 credentialless，所有在线站以无 sandbox 的 iframe 嵌入；预检仍给出 XFO/CSP 提示但不阻止添加。
- 网站的 Cookie、存储、弹窗及顶层导航由网站来源与浏览器策略决定；XFO、CSP、混合内容和 Cookie 策略仍有效。

## 前端定位

| 文件 | 首先看这里的原因 |
| --- | --- |
| [Root.vue](web/src/Root.vue) | Naive UI 全局主题、语言与消息环境 |
| [App.vue](web/src/App.vue) | 页面装配与窗口顺序。登录页见 [Login](web/src/views/Login.vue)，改名与删除见 [AppChangeDialog](web/src/components/AppChangeDialog.vue) |
| [useSession](web/src/composables/useSession.ts) / [useViewer](web/src/composables/useViewer.ts) | 会话与目录、手机查看器 |
| [Sidebar.vue](web/src/Sidebar.vue) | 主导航（应用库、工作台子菜单、API 令牌、内嵌设置）、折叠、语言、主题和退出入口 |
| [DeskMenu.vue](web/src/DeskMenu.vue) | 多个临时工作台（自动命名、自动保存、转换为正式、删除确认）、正式工作台脏状态与切换确认、三点菜单 |
| [Workspace.vue](web/src/views/Workspace.vue) | 打开选择器、标签高亮、分屏、最大化、布局恢复 |
| [Library.vue](web/src/views/Library.vue) | 等高卡片、搜索、分类、排序、详情与操作入口 |
| [Settings.vue](web/src/views/Settings.vue) | `/settings` 页面：内嵌开关、允许来源管理与风险提示 |
| [ApiTokens.vue](web/src/views/ApiTokens.vue) | `/tokens` 页面：调用主体与令牌列表、轮换、撤销、删除 |
| [PrincipalDialog.vue](web/src/PrincipalDialog.vue) | 独立新建调用主体/追加令牌弹窗，成功时把一次性密钥交给 ApiTokens.vue 的密钥弹窗展示与复制 |
| [SiteInfo.vue](web/src/SiteInfo.vue) | 在线站点橘色问号与风险提示 |
| [Icon.vue](web/src/Icon.vue) | 自绘线性 SVG。功能图标不用字符或 Emoji，用户图标保留 |
| [preferences.ts](web/src/preferences.ts) | 浏览器主题、侧栏偏好 |
| [style.css](web/src/style.css) | 主题变量、壳层网格、断点、短拖柄、查看器 |
| [locales/index.ts](web/src/locales/index.ts) | 八语 JSON、回退、Naive UI locale、错误翻译 |
| [LanguagePicker.vue](web/src/LanguagePicker.vue) | 登录页与侧栏语言选择 |

### 布局不变量

- `/` 是应用库，`/workspace` 是兼容入口（激活首个临时工作台或自动新建），`/desk/:id` 是工作台直达路由（负 ID 为本地临时工作台，正 ID 为服务端正式工作台），`/tokens` 是 API 令牌管理页面，`/settings` 是内嵌设置页面。切换、新建、另存或删除工作台时地址栏同步；直接访问 `/desk/:id` 会加载该工作台布局。切换路由时保留已打开的窗口实例。
- 桌面和平板顶部单行约 49px。标签横向滚动，管理操作在三点菜单中，多窗非最大化时用独立布局按钮选择分屏。空台直接打开选择器，无应用时引导添加。
- 当前可见标签点击只高亮约 1.5 秒。隐藏标签先移到首位，可见后高亮。
- 桌面和平板共用一个 NMenu。工作台用 children 展示列表、计数和未保存标记，折叠时由原生下拉菜单切换。API 令牌和内嵌设置在分隔线下方，分别路由到 `/tokens` 与 `/settings` 显示 [ApiTokens.vue](web/src/views/ApiTokens.vue) 与 [Settings.vue](web/src/views/Settings.vue) 页面（新建主体用独立的 [PrincipalDialog.vue](web/src/PrincipalDialog.vue) 弹窗，一次性密钥的展示与复制也由 ApiTokens.vue 的弹窗承载，不堆在页面里）。底部偏好区只保留语言与主题；手机底部导航保留令牌与内嵌设置图标入口。
- 标题双击最大化或恢复，独立抓手用于换位。保持 iframe DOM 遍历稳定，用槽位改变位置。
- [split.ts](web/src/split.ts) 管网格及方向，[columns.ts](web/src/columns.ts) 管动态并列宽度。
- 四窗仍使用同一网格。Grid.X/Y 控制上行宽度和左列高度，X2/Y2 分别覆盖下行或右列，缺省或 0 表示对齐。服务端拒绝同时错开两轴。
- 拖竖柄时按左列高度对齐，拖横柄时按上行宽度对齐。中央十字整体调整。改动需同步 split.ts、style.css、两端布局类型及 [分屏测试](web/tests/split.mjs)。
- [swap.ts](web/src/swap.ts) 管窗口交换。拖动不重取令牌。轨道透明，只有短柄显示颜色。
- 切换工作台有未保存修改时须允许保存、放弃或取消。恢复布局不应受窄屏容量截断。
- 手机宽度不超过 640px，另覆盖窄横屏触摸设备。应用库直接进入独立全屏查看器。
- 手机无工作台菜单或分屏，打开和关闭不改桌面布局。卡片低于 370px 切为单列。

## 开发与验证

从仓库根目录执行。已验证 Go 1.22.10、Node 18.20.5、pnpm 10.6.5。SQLite 使用纯 Go 驱动 `modernc.org/sqlite`（sun-panel 同类驱动 `glebarez/sqlite` 的底层），无需 CGO，支持交叉编译。

```sh
pnpm -C web install --frozen-lockfile
CGO_ENABLED=0 go test ./...
pnpm -C web typecheck
pnpm -C web build
CGO_ENABLED=0 go build -o bin/sun-appbox ./cmd/sun-appbox
```

开发时另选空闲端口和临时数据目录。两终端分别运行，以下端口仅为示例。

```sh
APPBOX_DATA="$(mktemp -d)" APPBOX_ADDR=127.0.0.1:18081 go run ./cmd/sun-appbox
APPBOX_API=http://127.0.0.1:18081 pnpm -C web dev --port 15173 --strictPort
```

浏览器套件需要本机 Chrome。先构建上述两份产物，再从 web 目录运行。

```sh
cd web
node tests/smoke.mjs
node tests/columns.mjs
node tests/first-paint.mjs
node tests/trust.mjs
```

- [smoke](web/tests/smoke.mjs) 串联导入、登录、工作台、在线网站和移动端。可加 `TEST_VITE=1` 验证开发代理。
- [columns](web/tests/columns.mjs) 检查并列、换位和 iframe 连续性。
- [first-paint](web/tests/first-paint.mjs) 检查异步侧栏与目录加载时的首屏。
- [trust](web/tests/trust.mjs) 检查普通 HTTP 下无 sandbox / 无 credentialless、存储与弹窗可用。
- [embed](web/tests/embed.mjs) 以同 IP 不同端口模拟 Sun-Panel 弹窗，检查默认拦截、设置持久化和风险提示、授权弹窗登录与 SameSite=Strict、内部应用打开、未授权来源拦截及 `frame-ancestors` 保留。

## 常见改动与交接

- 新增应用字段从 [模型](internal/model/app.go)、迁移、store.go、apps.go、[类型](web/src/api/types.ts) 到 ImportDialog 和 Library，补旧目录测试。
- 调整登录从 auth.go、sessions.go 到 App 和 client.ts，检查重启、撤销和 CSRF。
- 改布局从 Workspace 和三个布局模块开始，涉及持久化再改两端 desks 与 DeskMenu。
- 新增文案同步八份 JSON。改宿主安全头同时检查 router.go、embed.go、apps.go、auth.go、Vite 配置、AppFrame 以及 trust / embed 测试。
- 改动 OpenAPI 契约同步 internal/server/openapi*.go、admin_tokens.go、internal/library/store.go、OPENAPI.md、openapi.yaml 与开发文档 openapi.md、public/openapi/v1.yaml；外部响应保持小驼峰 DTO，旧目录缺 `OwnerID`/`IconID` 时按空值加载。
- 同级独立仓库有 [一期范围](../sun-appbox-dev-doc/docs/development/phase-1.md)、[决策](../sun-appbox-dev-doc/docs/development/decisions.md)、[进度](../sun-appbox-dev-doc/docs/development/progress.md)。
- [原型](../sun-appbox-prototype/previews/) 供视觉对照。另有 [公开文档](../sun-appbox-doc/)、[示例](../sun-appbox-examples/) 和 [开发工具](../sun-appbox-devtools/)，单独克隆主仓库时这些链接可能不可用。
- 当前是单管理员静态应用工作台。没有通用 HTTP 代理、独立应用源、应用商店或多用户权限系统。
- [AGPL-3.0-only](LICENSE) 允许商业使用。分发和修改后提供网络服务时遵循对应源码义务。
- [品牌规则](TRADEMARKS.md) 要求保留合理来源、标记修改，衍生项目不得冒用名称或 Logo。独立应用不因加载而自动适用该许可。
- 路由、数据格式、入口或测试变动时同步本索引，更新核对基线，检查链接和 `git diff --check`。不记录私有地址、令牌或真实数据。

### 设置与管理员凭据

- `web/src/views/Settings.vue` 保留内嵌设置，并通过 `AccountSettings.vue` 提供账号安全表单。
- 第一版不提供 iframe 权限面板：[frame_permissions.go](internal/server/frame_permissions.go) 的 `framePolicy` 返回空策略，`PUT /api/apps/:id/frame-permissions` 仅保留鉴权后的空响应；[AppFrame.vue](web/src/AppFrame.vue) 直接渲染无 sandbox / allow / credentialless 的 iframe，本地 `/run/` 响应仅保留 `frame-ancestors`。网络透传白名单独立。
- 自定义页脚由 [FooterSettings.vue](web/src/components/FooterSettings.vue) 编辑，[footer.go](internal/server/footer.go) 提供受会话与 CSRF 保护的 `GET/PUT /api/footer`。登录后 [App.vue](web/src/App.vue) 读取并在主界面显示，工作台最多预留一行。登录页和独立全屏应用不显示页脚。
- `internal/server/account.go` 的会话认证接口 `GET/PUT /api/account` 使用现有 CSRF 与密码尝试限流。更新凭据与撤销全部登录会话在一个数据库事务内完成。API 令牌独立保留。

### 应用包与版本

- `internal/library/{import,manifest,update}.go` 负责归档读取、原生包验证、普通包规范化以及版本化资源提交。应用元数据 V4 迁移在 `internal/repository/{migrate,mysql}.go`。
- `internal/server/packages.go` 提供管理员的版本预检及确认。`web/src/ImportDialog.vue` 和 `views/Library.vue` 连接两步导入和更新。工作台保持原安装 UUID，刷新应用目录后只更新目标 iframe 的运行 URL。
- 本地包默认严格沙箱，可选下载由 `AppFrame.vue` 与运行响应 CSP 共同约束。版本目录在服务运行期间保留，离线回收需核对活动版本和回退备份。

### 本地应用网络透传

- `internal/server/network.go` 规范化每应用白名单并按会话、CSRF、安装 ID 和运行凭据检查请求。配置通过本地应用 PATCH 保存，使用 V5 网络策略字段。
- `web/src/AppFrame.vue` 验证消息来源对应当前本地 iframe，并通过一次性 MessagePort 回传结构化响应。在线网页不接入该通道。应用示例见开发文档的一期应用包开发计划。

### OpenAPI 应用自动化

- `internal/server/openapi_packages.go` 管理主体范围查询、包预检与升级、网络白名单。安装路径参数仍是 UUID，逻辑 ID 见响应 `logicalAppID`。
- 新 scope 声明在 `internal/server/openapi_db.go` 和 `web/src/PrincipalDialog.vue`。调用方式见 `OPENAPI.md` 和 `openapi.yaml`。公开指南在 `sun-appbox-doc/docs/{developer,zh_cn/developer}/openapi.md`。三份 YAML 应保持一致。

### 构建与交付

- `scripts/build.sh` 构建当前平台二进制与 `web/dist`。 `scripts/package.sh` 将前后端与启动脚本打入六个平台的 ZIP，并生成 SHA-256。二进制通过 `APPBOX_WEB_DIR` 读取随包静态目录。
- `Dockerfile` 分阶段构建前后端，`compose.yaml` 本机发布 8300，命名卷挂到 `/data`。
- `.github/workflows/` 包含 CI、标签构建 Release 草稿、正式发布后推送 GHCR。资产同 job 上传，不使用 Actions artifacts。

- [panel.go](internal/server/panel.go) 提供 Sun-Panel 连接设置、来源授权、只读连接测试、分组和卡片联动。V8 保存连接信息，令牌仅用于出站 Bearer 请求。前端入口为 [PanelSettings.vue](web/src/components/PanelSettings.vue) 和 [PanelCardDialog.vue](web/src/components/PanelCardDialog.vue)。后者在浏览器保存上次新建成功的尺寸，[panel_icons.go](internal/server/panel_icons.go) 将本地图片同步到 Sun-Panel 私人图库。
- 新增在线网站时，[ImportDialog.vue](web/src/ImportDialog.vue) 调用 [site_preflight.go](internal/server/site_preflight.go) 的受认证预检。只读取公开目标的响应头并保守判断 CSP / X-Frame-Options，结果不会改变运行时权限。

### GitHub 社区应用商店

- 路由和鉴权在 internal/server/routes.go，浏览器入口为 /store。internal/server/community_settings.go 管理 APPBOX_DATA 下的独立设置文件，不依赖数据库迁移。
- internal/server/community.go 校验并缓存静态索引、条件刷新、受控下载和 SHA256 校验。发布复用 internal/library 的包校验、安装和事务切换，保留安装 ID。
- web/src/views/CommunityStore.vue 管理列表、筛选、详情及信任确认；设置在 web/src/components/CommunitySettings.vue，导航与词条在 Sidebar.vue 和 web/src/locales。
- 独立静态索引模板和维护说明见 [examples/community-catalog](./examples/community-catalog/README.md)。商店只用管理员会话端点，现有 OpenAPI V1 契约不变。
- 商店卡片可读取索引的可选 iconUrl，仅接受与 Release 同仓库、固定提交的 GitHub Raw 根目录 PNG。商店显示与安装包内的 icon 字段分别校验。

## 系统版本和关于页

- [internal/version](internal/version/version.go) 解析和比较 SemVer。发布和本地构建调用 [appbox-version](cmd/appbox-version/main.go) 校验标签，通过 Go 链接参数注入版本。
- [版本 API](internal/server/version.go) 提供登录后读取和手动刷新。它只读官方静态索引，进程内共用缓存，失败时不显示更新点。
- [关于页](web/src/views/About.vue) 和 [侧栏](web/src/Sidebar.vue) 共用 App.vue 的版本状态。光匣只提示更新。

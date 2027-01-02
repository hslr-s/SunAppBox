# SunAppBox（光匣）

让每一个 AI 创意，都成为你自己的应用。

个人 Web 应用工作台。可添加静态网页和第三方在线网站，按卡片管理，在工作台切换和分屏使用。第一版面向自托管、可信应用使用场景。[下载安装](https://github.com/hslr-s/SunAppBox/releases)。

## 首次使用

在空数据目录启动后，请立即在本机创建唯一管理员。没有默认密码或云端找回。密码至少 3 个字符，最多 72 字节。短密码仅供本机预览，请勿将服务公开。登录后选择「添加应用」，拖入单个 HTML、文件夹或 ZIP，也可点击选择文件。若浏览器无法拖入目录，请使用「选择文件夹」。检查文件、确认入口，再安装。图标支持文字或 Emoji。

### 添加在线网站

在「添加应用」选择「在线网站」，输入其他主机的 HTTP(S) 网址和名称，可填图标和简介。应用库用橘色问号标记第三方网站。点击问号可查看联网、隐私与嵌入说明。编辑可修改地址，移除仅删除书签。服务端不会探测、抓取或代理网站。网址连同查询参数会以明文保存到 auth.sqlite 的 apps 表，请勿填写私密链接、访问令牌或密码。同一主机即使端口不同也可能共享 Cookie，因此不能添加光匣自身的主机。

**第一版不提供应用级沙箱或权限隔离。** 本地托管应用与光匣同源运行，可能访问管理员会话和站点存储；应用商店仅为分发索引，不代表安全审核。只安装你明确了解并信任的应用，不要将服务暴露给不可信用户。在线网站仍受浏览器同源策略和各自安全策略约束。普通 HTTP 的传输未经加密。

浏览器仍可能限制第三方 Cookie、SameSite、存储分区、混合内容和弹窗。验证码或登录失败时请尝试「新窗口打开」。

工作台通过 iframe 打开网站。网站的 X-Frame-Options、CSP、混合内容或沙箱限制可能导致空白、登录或交互失败。光匣无法可靠检测跨域加载结果。可从卡片或标题栏选择「新窗口打开」，浏览器会直接访问原站，使用该站自己的浏览器登录状态。只打开可信网址。

### 桌面和平板工作台

点击当前工作台名称展开菜单，可新建空工作台、另存为、重命名、删除或选择已保存的工作台。点击「保存」把最多 32 个已打开应用的顺序、分屏模式和比例、单窗及放大状态写入服务端。切换前有未保存更改时可选择保存、放弃或取消。删除工作台只删除布局。已卸载的应用在恢复时跳过并提示。

新建未命名工作台时自动编号，临时工作台的布局可在当前浏览器保存；正式保存的布局可在同一服务的其他设备选择。每个已保存工作台都有独立路由 `/desk/<ID>`，切换、新建、另存时地址栏会同步更新；直接输入该地址并登录后即可打开对应工作台。工作台不会保存网页内部的输入或登录状态。切换时请先保存网页中的工作。另一设备已更新记录时，请另存或重新选择。

### 手机使用

手机从应用库点卡片进入单应用查看器。顶部箭头返回应用库或在新标签页打开。手机不显示工作台，也不保存或修改桌面窗口。普通局域网 HTTP 也可使用，但部分浏览器能力需要 HTTPS。

### 允许被其他网站内嵌

默认禁止任何网站通过 iframe 嵌套光匣。若要在 Sun-Panel 等局域网面板的弹窗中使用，可在侧栏「内嵌设置」（`/settings`）开启并填写允许来源（`http(s)://域名或IP[:端口]`，支持 IPv6，最多 20 条，不含路径与通配符）。设置持久化在 `auth.sqlite` 的 `embed_settings` 表；开启时仅允许列表中的来源，其他来源仍被拦截。

允许内嵌存在点击劫持和登录界面伪装风险：只添加完全可信的局域网来源，优先 HTTPS，不要把光匣暴露到公网。登录 Cookie 保持 `SameSite=Strict`，局域网同站点（同一 IP/主机名、不同端口）弹窗可沿用登录状态；跨站点 HTTP 不绕过浏览器第三方 Cookie 限制，可能需要在弹窗内重新登录。宿主接口的 CSRF 与 Origin 校验仍生效；它们不等于同源应用之间的安全隔离。

### 使用与数据

- 首次升级前停机备份整个数据目录。迁移在同一事务中导入已有 `admin.json` 和 `catalog.json`，失败回滚。成功后由 `schema_migrations` 记录版本，旧文件只保留备查，不再读写。回退须恢复升级前整套备份，不能直接换回旧程序。
- 默认数据目录为 `data/`（发行包按 `conf/config.yaml` 所在目录解析，旧环境变量按运行目录解析），可在 `storage.dataDir` 或 `APPBOX_DATA` 修改。其中 auth.sqlite 的 admins 表存密码哈希，workspaces 表保存布局，sessions 表保存登录令牌摘要、CSRF 值和创建及到期时间，embed_settings 表保存允许内嵌开关与来源，apps 表存元数据，apps/{UUID}/ 存应用。auth.sqlite 使用 WAL 模式，运行时可能出现 `-wal` / `-shm` 文件。只运行一个服务实例，停机后整体备份，勿把数据目录放进 web/dist 或公开目录。
- 上传请求上限 64 MiB，单文件 32 MiB，解包后总量 128 MiB，最多 2000 项。检查和确认会分别上传一次。未通过检查不会安装。
- 只导入可信静态网站，推荐相对路径，例如 Vite 的 `base: './'`。固定路径提示仅为启发式检测。宿主不改写代码，不运行服务端项目。
- 本地应用使用原生浏览器能力（包括 IndexedDB、localStorage、Worker 等），仍受浏览器自身的 HTTPS、CORS 等限制。浏览器本地数据不会自动跨设备同步；建议应用自行提供导入、导出。运行地址含临时令牌，请勿分享。登录会话默认空闲有效期 7 天，活跃请求自动续期；退出后会话撤销。
- 登录页和导航栏的地球图标可切换八种语言。太阳和月亮图标切换主题。桌面和平板可收起侧栏，手机使用底部导航。浏览器保存语言、主题与侧栏偏好，不改写应用内容。
- 在工作台点击「打开应用」，搜索并选择已安装应用。重复操作可在同一页并排使用多个应用，选择后自动退出放大和手动单窗模式。网格模式最多四窗（2×2），并列竖窗模式按可用宽度自动增加列数。已打开的应用可以通过顶部标签切换。
- 选择「并列竖窗」可在同一排打开多个应用，每列最小宽度 256 像素。拖动暖金短柄只调整相邻两窗，浏览器按列数记住比例。放不下的窗口仍可在标签栏切换。双击标题栏可放大或还原。
- 网格模式下，双窗可切换左右或上下，三窗左侧大窗、右侧上下两窗。拖动横竖分隔线调整尺寸，也可用 Tab 聚焦后按方向键微调，Shift 加速。浏览器保存比例，点击「重置均分」恢复等分。
- 多窗时，拖动标题栏左侧的六点按钮到另一窗口，目标高亮后松手交换位置。按 Esc 或在窗口外松手取消。聚焦六点按钮，按左或上与前一窗交换，按右或下与后一窗交换，首尾循环。窗口尺寸留在原位置。单窗时使用标签切换。
- 窗口右上角依次提供放大或还原、新窗口打开、关闭。本地应用的新窗口加载独立页面实例，不复制原窗口未保存的状态。
- 应用标签切换保留已打开页面，关闭、卸载或刷新会丢失未保存状态。卸载删除托管文件，无法撤销。

## OpenAPI（外部 AI 调用）

左侧菜单「API 令牌」页面（`/tokens`）可创建调用主体并按 `app:create`、`app:update`、`app:delete`、`icon:upload` 授权，密钥仅显示一次。外部客户端使用 `Authorization: Bearer <token>` 和每次操作独立的 `Idempotency-Key` 调用 `/openapi/v1` 的四条操作：创建应用、修改本主体应用、删除本主体应用、上传图标。默认仅回环地址可用；非回环需要在 `conf/config.yaml` 设置 `openapi.external: true` 与 `openapi.gatewayTLS: true`（或对应环境变量 `APPBOX_OPENAPI_EXTERNAL=1`、`APPBOX_OPENAPI_TLS=1`，受控 HTTPS 网关或由 Go 直接提供 TLS），并仍受 `server.allowedHosts`（或 `APPBOX_ALLOWED_HOSTS`）白名单约束。图标与管理端令牌接口仅限已登录管理员读取。开发者与 AI 调用说明见 [OPENAPI.md](OPENAPI.md)，机器可读契约见 [openapi.yaml](openapi.yaml)。

## 本地开发

已验证 Go 1.22.10、Node 18.20.5、pnpm 10.6.5。在项目根目录运行。SQLite 使用纯 Go 驱动 `modernc.org/sqlite`，无需 CGO 或本机 C 编译器，支持跨平台交叉编译。

```sh
pnpm -C web install --frozen-lockfile
go run ./cmd/sun-appbox
```

另开终端执行 `pnpm -C web dev`，访问 http://127.0.0.1:5173/ 。
Vite 将 /api/ 和 /run/ 转发到 http://127.0.0.1:8300 。自定义端口时分别设置后端
`APPBOX_ADDR=127.0.0.1:8301` 和前端 `APPBOX_API=http://127.0.0.1:8301`。
健康检查为 GET /api/health。

## 本地构建与安装

需要 Go 1.22.10 或兼容后续版本、Node.js 和 pnpm 10.6.5。CI 与 Docker 使用 Node.js 22。脚本安装锁定的前端依赖，执行类型检查并构建前后端。

```sh
./scripts/build.sh
CGO_ENABLED=0 go test ./...
APPBOX_ADDR=127.0.0.1:8300 APPBOX_WEB_DIR=web/dist GIN_MODE=release ./bin/sun-appbox
```

从仓库根目录运行。若端口已被占用，调整 `APPBOX_ADDR`。直接运行二进制且没有 `conf/config.yaml` 与根级 `config.yaml` 时，保留仅 API 的启动方式：默认监听 `0.0.0.0:8300`，数据在 `data/`。浏览器使用生产构建时，二进制与 `web/dist` 必须来自同一版本。数据可通过 `APPBOX_DATA` 指定独立目录。

### 命令行与配置文件

采用 POSIX 短选项、GNU 长选项和 Git 风格子命令（短选项单连字符，长选项双连字符，子命令 kebab-case）：

| 命令 | 功能 |
| - | - |
| `sun-appbox` / `sun-appbox start` | 正常启动服务 |
| `sun-appbox -c ./conf` / `--config-dir ./conf` | 指定配置目录并启动 |
| `sun-appbox -V` / `--version` | 仅输出版本并退出 |
| `sun-appbox -h` / `--help` | 查看帮助并退出 |
| `sun-appbox config check` | 只读检查有效配置 |
| `sun-appbox config reset` | 备份并重置配置文件 |
| `sun-appbox admin reset-password` | 重置已存在管理员密码 |

全局 `-c` / `--config-dir` 适用于所有读取配置的操作，例如 `sun-appbox --config-dir /opt/appbox/conf config check`。各子命令支持 `--help`。旧写法 `-version`、`-config <文件路径>` 与 `APPBOX_CONFIG` 继续兼容，但不作为主要写法。帮助、版本与配置检查不会生成或修改文件；执行成功返回 0，参数错误返回 2，执行错误返回非零。

默认配置目录为启动目录下的 `./conf`，包含两个文件：

```text
conf/
├── config.yaml          # 用户实际配置，启动时绝不自动覆盖
└── config.example.yaml  # 当前版本默认模板，仅含默认值，不含用户密钥
```

正常启动时会自动创建目录、生成或原子更新 `config.example.yaml`（内容有变化才替换）；`config.yaml` 不存在时从模板生成，已存在则保持不变。配置选择顺序：显式 CLI 目录或文件 > `APPBOX_CONFIG_DIR` / `APPBOX_CONFIG` > 默认 `./conf/config.yaml`。同一优先级同时指定目录与文件会报错。已有启动目录根级 `config.yaml` 的实例，未显式指定路径且 `./conf/config.yaml` 不存在时，仍兼容读取旧文件，不自动搬迁、不生成抢占旧配置的新文件。

配置值优先级：程序默认值 < YAML < 显式设置的环境变量（区分未设置与显式空值 / `false`）。保留全部 `APPBOX_*` 环境变量覆盖规则。YAML 中的相对路径按配置文件所在目录解析，环境变量中的相对路径按运行目录解析。因此二进制模板使用 `../data` 与 `../web/dist`，使实际目录保持不变；Docker 模板使用 `/data` 与 `/app/web/dist`。

```yaml
server:
  address: "0.0.0.0:8300"
  allowedHosts: []
  trustedProxies: []
auth:
  sessionHours: 168
storage:
  dataDir: "../data"
  webDir: "../web/dist"
database:
  driver: sqlite
  sqlite:
    path: ""
  mysql:
    host: "127.0.0.1"
    port: 3306
    username: ""
    password: ""
    database: ""
limits:
  maxUploadMiB: 64
  maxFileMiB: 32
  maxExtractMiB: 128
log:
  level: "info"
openapi:
  external: false
  gatewayTLS: false
store:
  catalog: "https://sunappbox.github.io/store/catalog.json"
  accelerator: ""
```

- `config check`：只读校验选中的配置文件、环境变量覆盖后的有效配置、地址与路径；错误明确列出字段，禁止打印密码或 Token 等敏感值。
- `config reset`：先将已有配置文件在同目录备份为 `config.yaml.bak-YYYYMMDD-HHMMSS`，交互确认后原子替换为当前版本默认模板；只处理配置，不删除或重置数据库、应用与工作台。
- `admin reset-password`：先停止在线服务；使用当前配置定位实际 SQLite / MySQL 数据库，交互无回显输入新密码并确认，仅重置已存在的管理员账号（id=1），在同一事务中用 bcrypt(12) 更新哈希并撤销全部登录会话。禁止固定默认密码、命令行明文密码或日志输出密码；数据库或账号不存在时报错，不会创建新实例。

默认监听 `0.0.0.0:8300`，Host 自动允许 localhost、回环地址和启动时的本机网卡 IP。反向代理域名或额外 IP 可填入 `server.allowedHosts`，只接受精确域名或 IP。Docker bridge 还接受 RFC 1918 和 IPv6 ULA 私网 IP 字面量作为 Host，以支持通过宿主机局域网地址直连，域名仍须显式配置。若只需本机访问，普通二进制可显式绑定 `127.0.0.1:8300`；Docker Compose 可设 `APPBOX_BIND=127.0.0.1`。SQLite 可通过 `database.sqlite.path` 自定义数据库文件位置（相对路径以配置文件目录为基准，留空使用 `storage.dataDir/auth.sqlite`）。MySQL 仅用于新实例，设置 `database.driver: mysql` 并填写 `database.mysql` 各分项，由驱动生成内部 DSN；不再支持旧的 `mysqlDSN` 字段与 `APPBOX_MYSQL_DSN` 环境变量，未启用的数据库配置可保留。`auth.sessionHours` 控制登录会话空闲有效期（默认 168 小时 / 7 天，通过会话与 CSRF 校验的操作滑动续期，版本和商店定时轮询不续期，空闲超时后需重新登录），`limits` 统一约束应用包上传/单文件/解压总大小（默认 64/32/128 MiB），`log.level` 支持 `debug`/`info`/`warn`/`error`（默认 `info`）。应用商店后台保存的设置仍优先于启动默认值。完整字段说明见官网文档「高级 → 配置文件」（本仓库 `docs/zh_cn/advanced/config.md` 对应外部文档站同名页面）。

### 发行 ZIP

```sh
./scripts/package.sh v1.2.3
cd dist-release
shasum -a 256 -c SHA256SUMS-v1.2.3.txt
```

打包需要 Bash、`zip` 和 `sha256sum` 或 `shasum`。输出 Linux、Windows、macOS 各 amd64 与 arm64 的 `SunAppBox-vX.Y.Z-系统-架构.zip`。桌面安装包命名为 `SunAppBox-Desktop-壳版本-server-主程序版本-系统-架构.扩展名`。所有后端均以 `CGO_ENABLED=0` 编译，ZIP 自带 `web/dist/`、`conf/config.yaml`、`conf/config.example.yaml` 和启动脚本。解压后在 Linux/macOS 执行 `./start.sh`，Windows 执行 `start.cmd`，或直接运行对应二进制，然后打开 `http://127.0.0.1:8300`。启动脚本只切换程序目录并透传命令行参数，不再写死覆盖配置的环境变量；用户仍可用环境变量覆盖 YAML。升级时保留原 `conf/config.yaml` 和 `data/`，替换程序、静态资源和默认配置模板（不覆盖已存在的 `config.yaml`）。若新版有数据库迁移，回退时使用旧版程序与匹配备份。

### Docker Compose

正式镜像通过 GHCR 分发（Linux amd64 / arm64）：

```sh
docker run -d --name sunappbox --restart unless-stopped -p 8300:8300 -v sunappbox-data:/data ghcr.io/hslr-s/sunappbox:v0.1.1
```

也可从源码构建：

```sh
docker compose up -d --build
docker compose ps
```

默认发布到宿主机 `0.0.0.0:8300`，局域网可通过宿主机 IP 访问。已有服务占用时可执行 `APPBOX_PORT=18300 docker compose up -d --build`。容器内使用非 root 用户 `10001:10001`，数据保存在 Compose 命名卷 `appbox-data` 对应的 `/data`，静态资源在 `/app/web/dist`。入口默认使用 `--config-dir /data`，首次启动若 `/data/config.yaml` 缺失，会从同一嵌入模板按容器路径生成 `config.yaml` 与 `config.example.yaml`（不覆盖已有文件）；修改 `/data/config.yaml` 后重启容器生效，也可通过 `APPBOX_CONFIG` 或 `APPBOX_CONFIG_DIR` 指向挂载的 YAML。帮助、版本、`config check` 等只读命令不会生成或覆盖文件。镜像不再预设会覆盖 YAML 的 `APPBOX_ADDR` / `APPBOX_WEB_DIR` / `APPBOX_DATA` 环境变量；容器内监听 `0.0.0.0:8300`，Compose 映射需与 `server.address` 保持同步。用 `docker compose down` 停止服务，`down -v` 会删除数据卷。使用绑定目录时，需先给该 UID/GID 写权限。迁移或更换镜像前，停服务并备份整个数据卷，包含 `config.yaml`、SQLite WAL/SHM、应用文件和图标，不会偷偷迁移数据库。需要通过其他 Host 访问时须独立配置网络入口、HTTPS 和 `server.allowedHosts`。

### CI 与发布

- 桌面壳由 [SunAppBox Desktop](https://github.com/SunAppBox/sunappbox-desktop) 独立发布。主项目打包生成发行草稿后，自动复用最新稳定桌面壳，组装 Windows EXE、macOS DMG、Linux DEB/AppImage（各 amd64、arm64）并追加到同一草稿。所有平台完成后合并为一份 `SHA256SUMS.txt`，移除中间校验清单；审核 14 个发行包和统一校验清单后再发布。
- `ci.yml` 在 main 推送、面向 main 的拉取请求和手动运行时检查 Go、前端和 Docker 构建。
- 推送合法版本标签（如 `v1.2.3` 或 `v1.2.3-rc.1`）后，`release.yml` 在同一个 job 打包并将 ZIP 与 SHA-256 校验文件上传到 GitHub Release 草稿。流程不占用 Actions 构建产物存储，草稿由维护者审核发布。
- 发布该 GitHub Release 后，`docker-release.yml` 构建 Linux amd64/arm64 并推送同名版本标签到 `ghcr.io/<owner>/<repo>`。仓库须允许 Actions 写入 Releases 和 GHCR，现有同名 Package 须允许该仓库写入。使用 GitHub 自带的 `GITHUB_TOKEN`，镜像可见性由仓库或组织的 GHCR 设置决定。流程只推送版本标签。

## 回归测试

构建后运行以下命令，需要本机 Chrome 和 zip 命令。脚本创建临时目录及独立无头浏览器，结束后关闭服务并清理数据。

```sh
cd web
node tests/columns.mjs
node tests/smoke.mjs
node tests/embed.mjs
TEST_VITE=1 node tests/smoke.mjs
```

## 结构

- cmd/sun-appbox 通过 internal/cli 解析选项与子命令，internal/config 管理 `conf/` 目录、模板与环境变量覆盖，internal/admin 提供离线管理员密码重置，internal/server 统一接收已解析配置并负责 HTTP、会话和沙箱资源，internal/library 负责校验导入与持久化。
- web/src/api 管理请求，views 管理卡片和工作台。感谢 [Naive UI](https://www.naiveui.com/)（Vue 3 UI 组件库）提供菜单、按钮、表单、弹窗与提示。为支持触摸拖动并保留 iframe 状态，分屏使用 CSS Grid 和 Pointer Events 实现。新增顶级路由需同步注册 Go 静态入口。

## 许可与源码

SPDX-License-Identifier: AGPL-3.0-only

Sun-AppBox 的原创软件采用 [GNU Affero General Public License 第 3 版](LICENSE)，仅适用第 3 版。协议末尾的示例不改变本项目的版本选择。另请阅读[来源署名、修改标记和品牌权利声明](TRADEMARKS.md)。

- 可以商业使用、修改、收费提供副本或服务。软件按协议在适用法律允许的范围内不提供担保。
- 对外分发受协议覆盖的修改版时，须按 AGPL 授权整个受覆盖作品，保留适用的声明，标明修改及日期。分发二进制或其他非源码形式时，须依第 6 条向接收者提供完整对应源码或符合该条的获取方式。
- 依第 13 条，若修改后的程序支持通过网络远程交互，必须向所有远程交互用户显著提供免费获取该运行版本对应源码的机会。可在服务页面提供直达该版本源码包的链接，包含修改及必要的构建、安装脚本。仅链接上游未修改版本不足以履行该义务。
- 第一版对应源码在 [GitHub 公开仓库](https://github.com/hslr-s/SunAppBox)，发行版本使用同名 Git 标签获取完整源码。
- 依赖及第三方材料保留各自许可、版权和通知要求。独立、非衍生的网页应用不会仅因被光匣导入或运行而需要按 AGPL 公开源码。深度集成、权属和具体发行合规性请另行审查。

### GitHub 社区应用商店

登录后打开「应用商店」即可加载[官方公共索引](https://sunappbox.github.io/store/catalog.json)，无需 Token。官方目录为空时显示「暂无应用」。可在「设置 → 应用商店」切换至自定义索引、设置可选下载加速地址或恢复官方默认。服务器每小时按需刷新，商店打开期间也会每小时检查一次。手动刷新走同一条件请求，至少间隔 30 秒。失败时保留当前来源在进程内的上次有效结果，换源立即清除旧缓存。

自定义索引和加速地址必须是公开 HTTPS（443），不得携带凭据、查询参数或片段。设置存于 APPBOX_DATA 的 community-settings.json，适用于 SQLite 和 MySQL，无数据库迁移。管理员已保存的设置优先；尚未保存时依次读取有效的 APPBOX_STORE_CATALOG / APPBOX_STORE_ACCELERATOR 和内置默认。恢复默认会保存官方源并关闭加速，包括服务器仍设置环境变量时。

默认直连 GitHub Release。配置可信加速地址后，光匣将固定 Release URL 作为 url 查询参数传入。该端点应直接返回 ZIP，或在相同来源内跳转。加速服务可见下载目标，校验仍以索引 SHA256 为准。

社区包未经审核。仅安装你信任的应用，因为目前同源应用可使用管理员登录会话。安装和升级均需手动确认，不会自动运行。索引记录的 AppID、作者及版本必须与包内 manifest 一致；安装后的升级保留安装 ID、应用图标和工作台引用。SHA256 检查与索引记录的一致性，不能证明出版者身份或包的安全性。

商店卡片展示应用 ID 和作者。只有固定官方索引中由 SunAppBox 组织仓库发布、作者为 sunappbox 的条目才显示「官方」。自定义索引不产生官方标识。此标识说明来源，安装前仍需确认信任。

## 系统版本与更新检查

「关于」显示运行中的构建版本和官方正式版。桌面侧栏底部显示当前版本，正式新版高于当前版本时显示红点，点击进入项目主页。手机可从设置进入关于页。更新检查只提醒，升级仍需手动部署。

Git 标签的二进制发布与 Docker 发布会写入同一版本号。`scripts/build.sh` 在干净且恰好位于唯一版本标签的工作树上使用该标签，未标记或开发中的构建显示 `devel`。用 `sun-appbox -version` 查看版本。手工构建 Docker 镜像默认是 `devel`，可用 `--build-arg APPBOX_VERSION=v1.2.3` 为对应源码标记版本。

服务端从[官方静态版本索引](https://sunappbox.github.io/store/version.json)按需读取，正常缓存一小时，手动检查至少间隔一分钟。检查失败时可保留上次已知版本并隐藏更新提醒；需要时可手动重查。开发构建不参与版本比较。


### 通过可信反向代理提供 HTTPS

默认不信任代理协议头。若代理终止 TLS，在 `server.trustedProxies` 中填写**直接连接光匣**的代理 IP 或最窄可信网段，例如 `["127.0.0.1"]`（仅适用于同机、后端端口仅代理可访问的部署）。只接受 IP 字面量或规范 CIDR，禁止默认路由 `/0`。限制后端入口，避免其他客户端从可信地址或网段直接访问。

代理须保留浏览器原始 `Host`，覆盖客户端的 `X-Forwarded-Proto`，只发送一项 `http` 或 `https`，并移除 `Forwarded` 等其他表示协议的头。域名仍须列入 `server.allowedHosts`。光匣使用有效 HTTPS 协议做同源检查并设置 Secure 会话 Cookie。该配置独立于 OpenAPI 的 `openapi.gatewayTLS`，不会开启外部 OpenAPI。

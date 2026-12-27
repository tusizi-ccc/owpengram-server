# OG Server 中文部署与使用指南 · O11.1 私人聊天版

适用范围：基于 OwpenGram Server **O11.1（基线 `8ff3d5a8`）** 的修改版。下文路径相对服务端仓库根目录（有 `go.mod`、`cmd/telesrv`）。基线提交本身不等于含修改的发布提交；请检出 fork 的修改分支或发布标签，记录实际提交。不要直接把基线当成私有版部署。

**先看账户状态，再决定启动哪个程序。** `owneronly` 只允许一个已有的人类身份，不会创建管理员，也没有“第一个注册的人自动成为主人”这一步。即使空库能完成迁移、返回发现信息，也不能靠这个版本完成注册。`OG_OWNER_ID` 指数据库中已核实的用户 ID，是正整数，不是手机号、用户名、聊天 ID、Bot ID 或密码。

| 现状 | 应走的路径 |
| --- | --- |
| 新机器、新库 | 先读第 1–3 节，在隔离环境用不含 `owneronly` 的服务端和支持注册的客户端初始化；再按第 4 节切换。 |
| 已有自己的服务器和登录设备 | 先按第 7 节做可恢复备份，确认旧会话和主人 ID，再走第 4 节。不要用新空卷替换原库。 |
| 已有私有版、密码和别名都可用 | 保留原库、整个数据目录和同一 ID；按第 5 节连接、第 7 节升级。 |
| 既没有有效会话，也没有可用密码 | 停止切换，按第 8 节处理。没有邮件重置后门。 |

## 1. 这个 fork 提供什么

- `aichat`：编译期裁剪 RPC 注册及部分后台任务。保留私聊、历史、收发媒体、更新、机器人回调等；不注册的例子包括发动态、发起通话、提交支付表单、创建频道。它不代表所有相关代码、表或依赖都已删除，也不是 AI 模型服务。
- `owneronly`：人类登录走“邮箱格式的别名 + 云密码”；同时检查已登录请求的身份，拒绝其他普通用户。保留机器人令牌授权和必要的授权转移。**不是**“只有某一个指定机器人能访问”的白名单，也不会自动删除其他人的数据或销毁旧会话。
- 两个标签相互独立。目标组合是 `aichat,owneronly`。只用 `aichat` 不会封闭注册，只用 `owneronly` 不会启用聊天裁剪。不加标签是更宽的服务面，不等于回到原版网页或撤销所有源码改动。
- 仓库含 Go 服务、迁移代码、`data/system-pack` 等种子资源和 `internal/webclient/dist` 中随服务编译的网页产物。网页产物不是完整的前端开发仓库；重编前端要另备匹配的源码和工具。Android 客户端和签名、机器人程序、模型及其凭据、域名证书、反向代理、动态 DNS、IPv6 启动器、验证码接收器、数据库实例和生产数据均需自行准备。
- 参考部署将 PostgreSQL 17、验证码接收器、服务端分开运行，使用 IPv6 网络和额外的启动程序，原生端口对外，Bot API 映射到宿主回环。接收器依赖是那套 Compose 的启动条件，不是私有密码登录的必要协议。个人目录的 `build.sh` 构建 Android，`goenv.sh` 只准备构建环境；实验、换版和验证脚本依赖特定机器，**不要**当作 fork 的安装脚本。下面直接编译并运行 `cmd/telesrv`，不依赖这些脚本或管理面板。

## 2. 从源码构建

示例为 Linux、Bash、Go 模块、Docker Compose v2 风格命令。`go.mod` 声明 Go `1.25.0`，`github.com/owpengram/owpengram-td` 版本以该文件为准。使用满足模块和依赖要求的工具链。首次构建需访问模块源或已有完整缓存。先确认下列文件和变量确实存在；没有命中 `OG_OWNER_ID` 时不要继续部署旧变体。

```bash
set -eu
git rev-parse HEAD
git status --short
test -f internal/rpc/owner_enabled.go
test -f internal/webclient/dist/index.html
test -d data/system-pack
git grep -n OG_OWNER_ID -- cmd/ogownerbots
git grep -n OG_OWNER_ID -- internal/rpc
git grep -n ValidateOwnerConfig -- cmd/telesrv
go version
go mod verify
export CGO_ENABLED=0
mkdir -p ../og-out
go build -trimpath -tags aichat -ldflags='-s -w' -o ../og-out/bootstrap ./cmd/telesrv
go build -trimpath -tags aichat,owneronly -ldflags='-s -w' -o ../og-out/owner ./cmd/telesrv
go build -trimpath -o ../og-out/ogownerbots ./cmd/ogownerbots
go version -m ../og-out/owner
sha256sum ../og-out/{bootstrap,owner,ogownerbots}
```

检查输出中的 `-tags=aichat,owneronly`、`CGO_ENABLED=0`、目标架构。上例为本机架构；跨平台时在构建命令前指定 `GOOS=linux GOARCH=arm64` 或 `GOOS=linux GOARCH=amd64`，测试仍用本机架构。内存不足可设置 `GOMAXPROCS=2` 并给 `go build` 加 `-p 1`，不要同时冷编多个版本。`go mod verify` 不能代替从干净检出构建。

针对性检查（只在隔离的源码副本运行，不加载生产配置；命令中的 123 仅为内存单测的虚构 ID，不能沿用到部署）：

```bash
OG_OWNER_ID=123 CGO_ENABLED=0 go test -tags aichat,owneronly -count=1 -v \
  -run '^Test(AIChatSurface|AIChatNativeRetry|OwnerIDParsing|OwnerPolicy|OwnerPasswordGate|PasswordSRPRoundTrip)$' \
  ./internal/rpc ./internal/app/account
```

确认每个预期测试都有 `RUN` 和 `PASS`，不要把 `no tests to run` 当成功。执行服务前另做未设置、空值、零和非数字 ID 的反向检查：私有版与机器人工具均不应在缺失有效 ID 的情况下继续正常工作。不要拿生产库测试。

## 3. 单机 Compose：先只允许本机访问

以下文件放在**源码树外**的独立部署目录，目录名和 Compose 项目名固定不变。示例假定运行服务的非 root UID/GID 为 `1000:1000`，先用 `id` 核对并按实际调整；`data` 必须对容器用户可写。镜像标签用于说明环境，长期部署请记录并固定已验证的镜像摘要。已有实例不要执行新建目录、生成密码或覆盖种子的步骤。

```bash
# 从源码根目录执行，仅用于全新部署
set -eu
umask 077
mkdir -m 700 ../og-run
mkdir -m 700 ../og-run/data
cp -a data/system-pack data/langpack data/premium-promo ../og-run/data/
install -m 0755 ../og-out/bootstrap ../og-run/server
cd ../og-run
printf 'OG_DB_PASSWORD=%s\n' "$(openssl rand -hex 32)" > .env
chmod 600 .env
```

把下面内容保存为 `compose.yaml`。这是**最终私有版**模板。仅在空库引导阶段，复制为 `bootstrap.yaml`，在副本中删除整行 `OG_OWNER_ID:`，且只运行 `bootstrap` 二进制。不要为占位而填一个猜测的用户 ID。保留 `compose.yaml` 中的必填保护。使用同一目录、相同的 `-p og` 和同一卷。

```yaml
services:
  db:
    image: postgres:17-alpine
    environment:
      POSTGRES_DB: og
      POSTGRES_USER: og
      POSTGRES_PASSWORD: ${OG_DB_PASSWORD:?set OG_DB_PASSWORD}
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "og", "-d", "og"]
      interval: 3s
      timeout: 3s
      retries: 30
  server:
    image: alpine:latest
    user: "1000:1000"
    working_dir: /app
    command: ["/app/server"]
    stop_grace_period: 60s
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    depends_on:
      db:
        condition: service_healthy
    volumes:
      - ./server:/app/server:ro
      - ./data:/app/data
    ports:
      - "127.0.0.1:24005:24005/tcp"
    environment:
      OG_OWNER_ID: "${OG_OWNER_ID:?set OG_OWNER_ID before running owneronly}"
      TELESRV_POSTGRES_MODE: external
      TELESRV_POSTGRES_DSN: postgres://og:${OG_DB_PASSWORD:?set OG_DB_PASSWORD}@db:5432/og?sslmode=disable
      TELESRV_POSTGRES_MIN_CONNS: "2"
      TELESRV_LISTEN: "0.0.0.0:24005"
      TELESRV_ADVERTISE_IP: "127.0.0.1"
      TELESRV_RSA_KEY: data/server_rsa.pem
      TELESRV_BLOB_DIR: data/blobs
      TELESRV_SYSTEM_PACK_DIR: data/system-pack
      TELESRV_BOT_API_ADDR: ""
      TELESRV_ADMIN_API_ADDR: ""
      TELESRV_DEBUG_ADDR: ""
      TELESRV_PHONE_CODE_DELIVERY_PROVIDER: webhook
      TELESRV_OTP_WEBHOOK_URL: http://127.0.0.1:1/disabled
      TELESRV_LOGIN_EMAIL_ENABLE: "false"
      TELESRV_EMAIL_SIGNUP_ENABLE: "false"
      TELESRV_WEB_CLIENT_ENABLE: "true"
      TELESRV_WEBSOCKET_ENABLE: "true"
      TELESRV_WEBSOCKET_ALLOWED_ORIGINS: https://chat.example.org
      TELESRV_PUBLIC_WEB_BASE_URL: https://chat.example.org
      TELESRV_PUBLIC_BASE_URL: https://chat.example.org
      TELESRV_TURN_ENABLE: "false"
      TELESRV_SFU_ENABLE: "false"
      TELESRV_LIVESTREAM_ENABLE: "false"
      TELESRV_LIVESTREAM_RTMP_ADDR: "127.0.0.1:2400"
      TELESRV_SPEECH_MODELS_FETCH: "false"
      TELESRV_MAP_TILES_ENABLED: "false"
      TELESRV_WEBPAGE_PREVIEW_ENABLE: "false"
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:24005/owpengram/server-info"]
      interval: 10s
      timeout: 4s
      retries: 12
volumes:
  pgdata:
```

这里 `og` 是示例库名和角色名，密码随机生成，部署前可统一替换。容器间明文数据库连接仅适用于受控的本机专网；跨主机使用经过证书验证的 TLS。示例没有发布数据库或 Bot API。不要把 `0.0.0.0` 的容器监听直接照抄到无防火墙的裸机。

### 3.1 空库引导（已有账户跳过）

1. 使用只允许自己访问的隔离环境；不要启用公网代理或路由。模板中的 `webhook` 指向关闭的端口，是为了避免意外投递，**不能**收验证码。仅在 `bootstrap.yaml` 中改成自己的可用接收器并配置 `TELESRV_OTP_WEBHOOK_SECRET`，或者在完全隔离的临时环境改为 `development`，同时把 `TELESRV_DEV_AUTH_CODE` 设为临时随机数字串。后者是固定验证码，绝不可暴露给其他人；不要依赖源码默认值。不要把临时码写入版本库。
2. 检查 `server` 确为 `bootstrap`，而非私有版。启动后检查数据库迁移、系统资源导入、RSA 文件和发现接口。首次导入可能较慢，先查日志，不要连续重启。

```bash
set -eu
cmp server ../og-out/bootstrap
docker compose -p og -f bootstrap.yaml config -q
docker compose -p og -f bootstrap.yaml up -d --wait
docker compose -p og -f bootstrap.yaml ps
curl -fsS http://127.0.0.1:24005/owpengram/server-info | python3 -c 'import json,sys; x=json.load(sys.stdin); assert x["dc_id"] and x["rsa_public_key_pem"]; print("discovery OK")'
test -s data/server_rsa.pem
```

3. 用支持这个私服、能核验其公钥并支持普通注册的客户端或 SDK 在本机连接。**私有登录页可能没有注册界面**，不要指望仅切换服务端标签就能找回注册按钮。普通流程是 `auth.sendCode` → 输入引导验证码 → `auth.signIn` → 仅在 `auth.authorizationSignUpRequired` 时 `auth.signUp`。使用自己控制的测试身份，确认返回自己的用户资料，保存有效授权会话。不要将会话字符串发给他人。
4. 从已认证客户端 `getMe()` 或 `users.getUsers(inputUserSelf)` 返回值读取本人数字 ID，交叉核对账户资料与数据库。不要按行序、最小 ID 或第一条非机器人记录猜测。保留旧会话，继续第 4 节。

## 4. 从普通登录迁移到私人登录

### 4.1 先保护最后一个会话

- 保留已登录的设备或 SDK 会话，确认它能读本人资料、对话和历史。先验证该客户端能设置云密码、把登录别名写入密码提示字段，并且不会自动提交恢复邮箱。若不能，先准备支持这些操作的客户端。**不要先退出账户、清除应用数据、终止所有会话或换服务器密钥。**
- 已有可用云密码时，变更需要当前密码。若还没有云密码，可先在引导环境用支持设置提示的客户端设置云密码和别名，再切换；也可在切换后通过保留的主人授权会话设置。没有验证过的会话或密码不要贸然切换。
- 对现有实例做第 7 节备份。新建实例也要先保存引导完成时的库、`data` 和旧程序。下面的命令仅对应本文新建的目录，不能用来直接接管其他 Compose 项目。

### 4.2 注入 ID、切换程序

编辑 `og-run/.env`，保留原密码，增加一行 `OG_OWNER_ID=` 并在等号后填入上一步核实的十进制正整数（不加空格、引号或其他符号，须在有符号 64 位范围内）。**这是进程环境变量**：Compose 借助 `environment:` 传入，裸机运行则须在进程启动前 `export OG_OWNER_ID` 或由服务管理器注入。仅在程序读取的配置文件里写同名键不够。进程启动时读取一次，改值后要重新创建容器或重启裸机进程。正数校验不证明该 ID 存在，更不证明它属于你。

```bash
# 在 og-run 中；仅从本文 bootstrap.yaml 过渡时执行
set -eu
unset OG_OWNER_ID OG_DB_PASSWORD  # 避免 shell 覆盖项目 .env
docker compose -p og config -q
docker compose -p og -f bootstrap.yaml stop server
install -m 0755 ../og-out/owner ./server.new
mv -f ./server.new ./server
docker compose -p og up -d --force-recreate --no-deps server
docker compose -p og ps
docker compose -p og logs --tail=100 server
```

上述 `--no-deps` 要求原数据库仍在运行并健康。若已停库，先 `docker compose -p og up -d --wait db`。不要使用 `down -v`。确认是私有版后移除临时验证码配置并将引导程序收至离线备份，避免日后误启。日志只在本机查看，分享前须脱敏。

### 4.3 设置密码、在新设备验证

1. 在**已有主人会话**的云密码/两步验证设置中，提交强随机新密码，把邮箱形式的登录名（示例 `alias@example.org`）填到修改版的登录名栏，或兼容客户端的**密码提示**栏，不要填到恢复邮箱栏。别名会去掉首尾空白并转小写；请用简短 ASCII 地址。别名不是秘密，也不是经过验证、能收找回邮件的邮箱。
2. 协议要求：`account.updatePasswordSettings` 要带非空新密码校验数据和 `hint`，不带 `email`；已设置密码时按客户端正常流程验证旧密码。不要直接在数据库写明文密码或编辑密码字段。某些通用客户端会强制设置恢复邮箱，需更换兼容客户端。
3. 在另一台设备或全新浏览器配置中，输入相同别名，接着输入密码。**不会有短信或邮箱验证码。** 客户端将别名按 `internal/domain/emailphone.go` 的 `EncodeEmailPhone` 编码后发送 `auth.sendCode`，收到 `401 SESSION_PASSWORD_NEEDED` 表示正常进入密码阶段；随后在同一个授权密钥上执行 `account.getPassword` → `auth.checkPassword`。应由客户端 SDK 完成 SRP 证明，不是把明文密码送给 Bot API。
4. 在新会话核对 `getMe()` 的用户 ID、`messages.getDialogs`、旧消息、图片收发和机器人回调。重连后再读一次。确认原设备仍能访问，再决定是否撤销不需要的会话。测试错误别名、错误密码、手机号和注册均不能取得身份；不要在生产反复试错触发限流。

私有登录在单个路由实例上只保存一份内存挑战，有效期 3 分钟。新的有效尝试会取代前一次；进程重启、切换连接密钥或多个标签页并行登录都可能导致校验失败。源码按分钟窗口限制发起、读取挑战和密码校验（分别 12、12、6 次），不是每个来源独立一份。单机先保持单实例；不要直接轮询到多个后端。

## 5. 网络与配置速查

服务端默认读取工作目录 `.env`，可用 `TELESRV_CONFIG` 指定其他路径，显式空字符串跳过文件；进程环境优先。项目目录的 Compose `.env` 用于变量替换，**不会自动整体进入容器**。示例只挂载二进制和数据，容器工作目录是 `/app`。改 Compose 环境后用 `up -d --force-recreate server`，单纯 `restart` 不会更新环境。`config -q` 只检查 Compose 展开与语法；服务端有些错误配置会记录 `invalid setting ignored` 并回退到默认值，须再查启动日志和实际监听。

| 参数 | 作用与注意事项 |
| --- | --- |
| `TELESRV_POSTGRES_MODE` / `TELESRV_POSTGRES_DSN` | 示例显式使用 `external`。容器通过服务名 `db` 连接，不是容器自己的 `localhost`。无模式且无 DSN 时可能选嵌入式 PostgreSQL；不要把错连的新空库当成迁移成功。修改初始化密码变量不会修改旧卷内的角色密码。 |
| `TELESRV_LISTEN` / `TELESRV_ADVERTISE_IP` | 前者是本地绑定地址和端口，后者是返回客户端的单播 IP 字面量，不接受域名、端口、通配地址或带区域标识的地址。公告端口取自监听端口，原生映射应内外一致。 |
| `TELESRV_WEB_CLIENT_ENABLE` / `TELESRV_WEBSOCKET_ENABLE` | 内嵌网页需要二者同时开启并且编译时存在真实的 `dist/index.html`。只用原生客户端可关闭二者。 |
| `TELESRV_WEBSOCKET_ALLOWED_ORIGINS` | 填浏览器实际访问的源，含协议及非默认端口，多个用逗号分隔；不要填路径、WebSocket URL 或放开所有来源。 |
| `TELESRV_PUBLIC_WEB_BASE_URL` / `TELESRV_PUBLIC_BASE_URL` | 分别用于网页入口和公开链接；按实际域名替换，不会自动申请证书、创建 DNS 或开放监听。另检查下载地址、品牌链接等上游默认值。 |
| `TELESRV_RSA_KEY` / `TELESRV_BLOB_DIR` / `TELESRV_SYSTEM_PACK_DIR` | 默认分别为 `data/server_rsa.pem`、`data/blobs`、`data/system-pack`。密钥不存在时会生成；升级中意外生成新密钥应立即停查。使用 S3 时另备份桶和访问配置。 |
| `TELESRV_BOT_API_ADDR` / `TELESRV_ADMIN_API_ADDR` / `TELESRV_DEBUG_ADDR` | 示例显式置空。调试监听默认并非空；未使用时关闭。管理面板是另一个程序，本文不启动。 |
| `TELESRV_PHONE_CODE_DELIVERY_PROVIDER` | 普通手机号流程支持 `development` 或 `webhook`。选择 webhook 后仍要提供合法绝对 URL。私有版的别名流程不调用投递服务；不要为它启用邮箱注册、SMTP 或接收器。 |
| `TELESRV_TURN_ENABLE` / `TELESRV_SFU_ENABLE` / `TELESRV_LIVESTREAM_ENABLE` | 在精简部署中显式关闭；编译标签并不等同于网络隔离。地图、语音模型抓取、链接预览等也按需关闭。 |

**原生客户端。** 示例只适合同机测试。需要外部访问时，优先绑定受信 VPN 接口，限制来源，再修改公告地址。例如容器内监听 `[::]:24005`，对外公告示例 `2001:db8::10`（仅作格式示范，不可路由），客户端连接 `chat.example.org:24005`。需先为容器网络启用 IPv6、配置地址和路由，并检查主机防火墙与客户端的 IPv6 可达性。动态地址变更要同时核对 AAAA、公告 IP、容器环境和客户端缓存；仅更新 DNS 不会改服务端配置。不要把 Android 固定端点、DC 或公钥当作可由服务端自动改写的参数。

**网页客户端。** 将 `https://chat.example.org` 通过可信 TLS 反代转发到宿主 `127.0.0.1:24005`，保持 `Host`、`Origin` 和 WebSocket 升级，转发根路径、静态资源、`/owpengram/server-info` 及 `/apiws`、`/apiws_premium` 等同端口路径，不要缓存发现信息。若代理不在宿主机，回环地址指向代理本身，须改用专用内网地址。直接访问 HTTP 回环测试页时也要匹配允许的 Origin。普通 HTTP 反向代理不能代理原生 MTProto TCP；不要让原生客户端误连 HTTPS 端口。

发现接口返回 `dc_id` 和 `rsa_public_key_pem` 等公开信息。首次通过可信渠道核对公钥并在自有客户端配置正确的 DC、地址和公钥。不要从不受信的明文网络自动信任新公钥。发现成功、网页能打开、WebSocket 握手和已认证读写是四个不同的检查。

## 6. 机器人

私有模式允许 `auth.importBotAuthorization`，HTTP Bot API 则要另外配置。若机器人进程在宿主机，可把 `TELESRV_BOT_API_ADDR` 改为 `0.0.0.0:2402`，在 `server.ports` 增加 `"127.0.0.1:12405:2402/tcp"`，重新创建服务。这样同一容器网络也能访问，勿混入不可信服务。机器人 SDK 应指向自己的 API 基址，例如 `http://127.0.0.1:12405`，不要把私服令牌发到第三方。先验证 `getMe`，再测试消息、文件、按钮和重连。没有部署机器人业务进程时，创建机器人并不会自动回复。

`cmd/ogownerbots` 是直接访问数据库的管理工具，不是 HTTP 客户端。它需要在**该工具进程**中同时设置 `OG_OWNER_ID` 和 `OGDSN`（不是自动继承服务端 `TELESRV_POSTGRES_DSN`）。从机密管理设施注入可达的数据库连接串，确认是正确实例和主人。示例数据库没有发布宿主端口，可在同一受控容器网络运行工具；不要为了方便将 PostgreSQL 暴露到公网。

```bash
# 在已配置两个环境变量、能访问数据库的管理环境中
set -eu
umask 077
: "${OG_OWNER_ID:?missing OG_OWNER_ID}" "${OGDSN:?missing OGDSN}"
./ogownerbots
# 如确需创建，先设置显示名称、合法机器人用户名和安全的新文件路径
./ogownerbots "${BOT_NAME:?}" "${BOT_USERNAME:?}" "${TOKEN_FILE:?}"
```

无参数列出现有机器人；恰好三个位置参数才会创建。令牌输出文件必须不存在，程序以 `0600` 独占创建。写入失败时先重新列出确认是否已创建，勿盲目重试。请限制文件和日志访问；Bot API 请求路径可能含令牌，不要记录完整 URL。令牌泄漏时应撤销并更新使用方。

## 7. 备份、升级与恢复

**一致性优先。** 停止写入端（包括机器人、管理工具和后台任务），再停止服务端，数据库保持运行。以下脚本适用于已切到 `compose.yaml` 的示例；若仍在引导阶段，改用 `-f bootstrap.yaml`，并将对应配置一并保存。备份根目录须在受保护、最好加密的磁盘上，不在仓库或网页根目录内。

```bash
set -eu
umask 077
backup="../og-backup-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -m 700 "$backup"
docker compose -p og stop server
docker compose -p og exec -T db pg_dump -U og -d og -Fc > "$backup/db.dump"
test -s "$backup/db.dump"
docker compose -p og exec -T db pg_restore -l < "$backup/db.dump" > /dev/null
tar -czf "$backup/files.tar.gz" data server compose.yaml .env
(cd "$backup" && sha256sum db.dump files.tar.gz > SHA256SUMS && sha256sum -c SHA256SUMS)
```

脚本结束时服务仍停止。仅做例行备份时，确认成功后执行 `docker compose -p og start server`；失败先查空间和权限，勿继续升级。另存真实发布提交、构建命令、镜像摘要、代理配置、外部对象存储、角色权限和机密恢复材料。只备份数据库会遗漏媒体和服务器身份；只复制 `data` 则没有外部 PostgreSQL 中的消息、授权和密码状态。不要在运行中直接复制 PostgreSQL 数据卷。备份含私钥、会话及数据库口令，按生产机密加密、限权、异地保留并定期演练。

**恢复演练：** 在无公网出口、无生产挂载、无端口冲突的新项目中校验 `sha256sum -c SHA256SUMS`，检查归档清单后解包至空目录，保持文件权限。移除对外端口并隔离外部回调；确保项目名、卷、数据库和对象存储均与生产分离。先仅启动同主版本数据库，再将归档还原到新空库：

```bash
# 只在独立恢复目录中执行；预先指定 DB_DUMP 为已核验的备份路径
set -eu
docker compose -p og-restore up -d --wait db
docker compose -p og-restore exec -T db pg_restore -U og -d og \
  --no-owner --no-privileges --exit-on-error < "${DB_DUMP:?}"
docker compose -p og-restore up -d --wait server
```

演练环境先用原二进制验证公钥、会话、历史和附件，再换候选版。`pg_restore -l` 只检查目录，不能替代实际恢复。严禁把恢复副本的会话、令牌或流量发回线上。

**升级：** 读取迁移变更，先在副本试跑；正式停写备份后，用第 4 节的 `install`、`mv` 和强制重建步骤替换服务，不要覆盖正在执行的文件。启动会自动运行数据库迁移。核对 `sha256sum server` 与容器内 `docker compose -p og exec -T server sha256sum /proc/1/exe`（仅适用于本文直接运行服务的 PID 1），复测主人和机器人。验证通过再恢复对外写入。

**回滚：** 若数据库兼容且未发生不兼容迁移，可换回原二进制和配置并强制重建；否则在独立新卷恢复同一时间点的数据库、数据、密钥和旧程序，验证后切换。先保留故障现场及升级后新消息，不要将旧备份直接覆盖正在写入的库。若回退到非 `owneronly`，先撤下公网入口，避免重开普通注册。

## 8. 排错与安全检查

| 现象 | 优先检查 |
| --- | --- |
| `owneronly requires a positive OG_OWNER_ID` / `set a positive OG_OWNER_ID` | 值是否为已核实的正整数，是否真正传给了对应进程，修改后是否重建容器。不要把完整 `docker inspect` 或展开的 Compose 配置贴到工单。 |
| 启动成功但任何人都不能登录 | 空库、错库、新卷、主人 ID 填错、未设置密码或提示仍是普通文字。恢复原会话核对；启动时的 ID 校验不查询账户归属。 |
| `PHONE_NUMBER_INVALID` | 私有版不接受普通手机号；检查别名规范化、客户端编码、是否已登记密码和提示。错误别名和部分后端读取失败也可能返回同样错误。 |
| `SESSION_PASSWORD_NEEDED` 后卡住 | 客户端把正常的密码分支当作异常，或仍在等待 OTP；换支持该流程的版本。 |
| `PASSWORD_HASH_INVALID` / `FLOOD_WAIT_60` | 核对当前密码、挑战是否过期、是否切换授权密钥或并行操作。停止反复提交，按提示等待后从别名重新开始。 |
| `AUTH_KEY_UNREGISTERED` / `METHOD_INVALID` | 核实当前身份；非主人普通会话、注册、扫码、找回、删号及部分被裁剪调用会被拒绝。并非所有未实现 RPC 都返回同一种错误；不要无限重试。 |
| 发现接口可用但原生端一直连接 | 分别确认实际 TCP 入站、DNS 和 IPv6、公告 IP 与端口、DC、公钥以及客户端内置路由。HTTP 200 不是 MTProto 登录验证。 |
| 网页白屏、还是旧登录页 | 核对编译时的 `dist`、反代静态文件与缓存、WebSocket 路径和 Origin。先用新浏览器配置验证，切勿清掉唯一有效会话。 |
| 服务启动即退出、资源缺失 | 查工作目录、数据卷属主、镜像架构、数据库连通性、迁移和 `system-pack` 版本。即使关闭付费功能仍保留系统资源，不要复制其他实例的整个 `data`。 |
| 忘记密码或丢失最后设备 | 别名不能作为所有权证明。已有会话可用于核实身份，但修改已有密码仍可能要求旧密码。无可用凭据时先隔离并保全数据，从受信备份或受控恢复流程处理；不要开放固定码注册、删除授权表或伪造用户记录。 |

上线前逐项确认：只开放必要端口；替换所有示例地址；固定可信客户端和镜像；限制外部入口与登录频率；确认旧身份被拒、错误密码不能登录、机器人可独立授权；验证备份能恢复。私有登录限制的是访问者，不等于服务器无法读取云聊天；服务器、数据库、备份和运维人员均在信任边界内。

### 源码核对入口

- `cmd/telesrv/main.go`、`internal/config/config.go`：进程启动、配置回退、密钥、迁移、种子和后台任务。
- `internal/rpc/build_true.go`、`owner_enabled.go`、`owner_login.go`、`frozen_gate.go`、`layer_dispatch.go`（后四者同目录）：构建开关、身份与 RPC 准入。
- `internal/rpc/auth.go`、`internal/rpc/account.go`、`internal/domain/emailphone.go`：别名、密码设置与登录分支。
- `internal/mtprotoedge/same_port_mux.go`、`internal/mtprotoedge/server_info_http.go`、`internal/webclient/webclient.go`：同端口路由、发现和网页缓存。
- `cmd/ogownerbots/main.go`、`internal/rpc/owner_test.go`、`internal/rpc/aichat_test.go`、`internal/rpc/native_retry_test.go`：管理工具和行为回归测试。

# 运行与维护

[返回首页](../README.md) · [配置样例](../examples/config.example.yml) · [Compose 环境变量样例](../.env.example)

## Windows 单文件版

- 数据保存在 EXE 所在目录。同一目录只运行一份桌面版。请勿将程序放在只读目录，也不要直接在压缩包内启动。
- 端口冲突时，在 EXE 所在目录打开 PowerShell，按下面的方式临时更换端口。若已配置 `server.addr`，请先调整该配置。
- 双击后出现错误时，窗口会保留错误信息，按回车退出。自动化测试中设置 `WZJ_NO_BROWSER=1` 可同时关闭自动打开浏览器和出错等待。
- 从源码版迁移时，先停止原程序。把原来的 `data/` 和 `local/` 一起复制到新目录，再启动 EXE。选择旧版使用的浏览器和地址可保留对应站点的历史。

```powershell
$env:PORT = "18081"
.\wzj-signin-local.exe
```

## 启停与排查

以下命令都在项目根目录执行。源码版和容器版各自保存数据，平时选一种使用即可。

| 操作 | Docker Compose | Go 源码 |
| --- | --- | --- |
| 首次运行或更新代码后启动 | `docker compose up -d --build` | `go run .` |
| 停止 | `docker compose stop` | 原终端按 `Ctrl+C` |
| 再次启动 | `docker compose start` | `go run .` |
| 查看输出 | `docker compose logs --tail=80 app` | 查看启动终端 |
| 确认服务响应 | [18080/serverinfo](http://localhost:18080/serverinfo) | [8080/serverinfo](http://localhost:8080/serverinfo) |

`/serverinfo` 返回查询间隔、并发数和延迟。它能确认本地服务有响应。微助教或 SMTP 是否可用，还要看实际请求结果。

## 端口被占用

**Compose**　将 [`.env.example`](../.env.example) 复制为根目录下的 `.env`，把 `HOST_PORT` 调成未占用的端口，例如 `18081`，再执行 `docker compose up -d`。打开 <http://localhost:18081/home>。容器内部仍使用 8080。

**Windows PowerShell**　使用仓库里的启动脚本。

```powershell
.\scripts\run-local.ps1 -Port 18081
```

**macOS / Linux**　只为这次进程指定端口。

```sh
PORT=18081 SERVER_ADDRESS=http://localhost:18081 go run .
```

若配置文件里已经设置 `server.addr`，程序优先使用该完整监听地址。修改端口后，浏览器会把新地址视作另一个站点，旧地址下的历史不会自动迁移。

## 远程访问

管理接口没有登录保护。能访问页面的人也能读取监控列表、位置标签和邮箱，或更改设置。请勿直接向公网开放端口。

- **个人服务器**　推荐保留默认绑定。在自己电脑上运行下方命令，把 `user@server` 换成自己的 SSH 登录地址，保持连接并访问 <http://localhost:18080/home>。
- **带身份验证的反向代理或云预览**　先确认访问控制覆盖所有页面和 API。平台需要监听全部网卡时，源码版设置 `LISTEN_HOST=0.0.0.0`，Compose 设置 `BIND_IP=0.0.0.0`。同时限制来源，确保没人能绕过代理直连服务。

```sh
ssh -N -L 18080:127.0.0.1:18080 user@server
```

以上命令适用于远端用 Compose 启动的默认配置。远端用 Go 启动时，可将两个端口都改为 `8080`。

## 配置与通知

首次启动会创建本地配置和设置文件，无需手工复制 JSON。常用设置直接在网页修改。

| 位置 | 内容 | 生效方式 |
| --- | --- | --- |
| 设置 → 默认邮箱、GPS 标签 | 提交页使用的收件地址与位置 | 保存后供同一服务的各浏览器使用 |
| 设置 → 服务端配置 | 发信开关、SMTP 和普通/GPS 签到延迟 | 保存后用于后续任务，延迟为 0 到 600 秒 |
| `local/config.yml` | `app.interval` 默认 8 秒，`app.poll_concurrency` 默认 8 | 修改后重启 |
| `SERVER_ADDRESS` | 邮件中链接的访问地址，优先于 `app.url` | 启动时指定，末尾不加斜杠 |

要收邮件，请填写 SMTP 服务器、端口、用户名、发件地址和授权码，开启发信并保存。密码框留空会保留旧值。若要在手机打开邮件里的链接，请填写手机可以访问的受保护地址。手机上的 `localhost` 指向手机自身。

源码版从 `local/`、项目根目录、`config/` 依次查找配置，使用 UTF-8 编码。网页保存的延迟、发信开关等会覆盖 YAML 对应项。Compose 默认使用容器内的配置卷，修改宿主机的 `local/config.yml` 不会自动同步。如需自己维护 YAML，可在 Compose 的 `app.volumes` 中额外挂载一个可读的配置文件，例如 `./local/config.yml:/app/local/config.yml:ro`。先确保宿主机上的文件存在且容器用户能读取，再执行 `docker compose up -d`。

## 备份、升级与恢复

每份数据只运行一个实例。监控登记有时限，位置记录和设置可能保留更久。备份可能包含 OpenID、邮箱、坐标和明文 SMTP 授权码，请妥善保管。

| 数据 | 源码版 | Compose |
| --- | --- | --- |
| 运行状态、事件队列与二维码缓存 | `data/store.json`，写入时生成 | `app-data` 卷的 `/app/data/` |
| 发信设置、前端设置、密码 | `data/appconfig.json`、`data/frontend_settings.json`、`data/secrets.json` | 同一 `app-data` 卷 |
| 本地 YAML 配置 | `local/config.yml` | `app-local` 卷的 `/app/local/` |
| 提交历史、提醒记录 | 当前浏览器的站点数据 | 同左 |

**源码版**　停服后整份复制 `data/` 和 `local/`。如果用 `STORE_PATH` 指定了其他状态文件，或使用根目录的配置，也要单独备份。升级后在原目录启动。恢复前先停服并另存当前文件，再放回备份。

**Compose**　下面的命令适用于已经创建过容器的实例。每次选一个新的私有备份目录，放在仓库外。停止后仍可复制容器内的数据。

```sh
docker compose stop
mkdir ../wzj-backup
docker compose cp app:/app/data ../wzj-backup/data
docker compose cp app:/app/local ../wzj-backup/local
```

有 `.env` 时另外保存一份。确认备份完整后，在同一目录更新代码，执行 `docker compose up -d --build`。保留原 Compose 项目名，否则可能挂载新的空卷。新版不再固定容器名为 `wzj_app`，脚本中可用 `docker compose ps -q app` 获取当前容器 ID。**不要用 `docker compose down -v` 升级，它会删除数据卷。**

恢复前先备份当前数据。在一个空白实例上完成首次启动并停服，将备份的两个目录内容分别恢复到对应卷，确认容器用户（UID 65532）有读写权限，再执行 `docker compose start` 并核对设置。服务端备份不包括浏览器历史。

## 没收到二维码时

- **OpenID 登录已失效**　服务已停止该账号的监控。按提醒中的账号首尾字符核对身份，点“重新登记”，从微助教重新登录后获取新的 OpenID。提醒关闭后不会自动恢复监控。
- **监控登记已到期**　该账号的本地登记已满 4 小时。即使登录仍有效，也需要重新登记。
- **正在等待二维码**　等码超过 15 秒会提示检查监控状态和网络。多个账号共用服务时，请先确认提醒对应的账号。图片加载失败可点“手动刷新”，二维码只由本地服务生成。
- **暂时无法验证**　超时、限流或网关错误不会被当作登录失效。已登记的账号会在下一轮重试。

账号提醒由服务端保存，多个页面共享。关闭一条提醒后，其他页面会在下次检查时同步。开启失效邮件后，通知发往该账号登记时填写的邮箱，邮件只展示部分 OpenID。普通到期、手动移除和网络异常不会触发这封邮件。

## 常见问题

| 现象 | 先检查什么 |
| --- | --- |
| 页面能打开，但监控数量是 0 | 首次使用、所有账号暂停、登记过期或登录失效都可能出现 0。登记成功后再确认数量。 |
| 首页显示 “—” | 浏览器无法读到服务端列表。检查服务是否仍在运行、预览是否要求重新登录。 |
| 没有弹窗 | 先确认账号在主页显示为“监控中”。保持一个页面打开，在历史页开启提醒。多个页面同时接收时，事件可能已由其他页面取走。 |
| 设置无法保存 | 检查可写权限和剩余空间。使用目录挂载时确认容器用户有写权限。 |
| 升级后看不到旧设置 | 先确认启动方式、工作目录、Compose 项目名和挂载卷。不要急于删除卷或覆盖文件。 |

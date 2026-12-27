# 开发与反馈

[使用说明](README.md) · [部署与排错](docs/operations.md)

## 反馈问题

先说明启动方式、系统、浏览器和版本号或提交号，再给出最短复现步骤、预期结果和实际结果。可以附上脱敏后的错误提示。

**不要上传真实 OpenID、完整登录链接、二维码、坐标、邮箱、授权码或数据文件。** 日志和截图也请逐行检查。

## 从哪里开始改

| 目标 | 入口 |
| --- | --- |
| 程序启动、查询周期与并发 | [main.go](main.go) |
| 配置初始化、设置页读写 | [config/](config/) |
| 页面路由、HTTP 请求和响应 | [server/](server/) |
| 业务处理、邮件与二维码 | [service/](service/)、[mail/](mail/)、[qr/](qr/) |
| 状态文件与过期时间 | [db/store.go](db/store.go) |
| 页面、样式和交互 | [static/](static/)，无需前端打包 |

## 构建 Windows 单文件版

在 Windows 的 PowerShell 中执行以下命令，生成 x64 桌面版。构建环境需要 Go，运行环境无需 Go。前端资源与默认配置在编译时嵌入，修改后需要重新构建。

```powershell
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -tags desktop -trimpath -ldflags="-s -w" -o dist/wzj-signin-local.exe .
```

桌面版从 EXE 所在目录读取数据并自动打开浏览器。常规 `go run .` 使用当前目录，不会自动打开浏览器。见 [Windows 构建与启动测试](.github/workflows/windows.yml)。

## 本地检查

使用 Go 1.25，从项目根目录执行。测试用临时目录和模拟结果，避免读写真实账号数据。竞态检查需要支持 cgo 的环境。

```sh
go vet ./...
go test ./...
go test -race ./...
```

改了前端时，用 Node.js 运行 `node --check static/app.js && node --check static/monitors.js && node --check static/alerts.js && node --check static/notifications.js`。用 `node --test tests/notifications.test.js` 检查浏览器提醒逻辑，测试会模拟通知权限和计时器。改了 Compose 配置时执行 `docker compose config --quiet`。完整检查见 [Checks](.github/workflows/checks.yml)。

## 提交前检查

- 改了默认配置、端口或挂载路径时，同步更新示例和文档，并说明旧版如何升级。
- 改了存储时，用测试数据验证重启后能恢复，过期记录不会重新生效。
- 改了页面时，检查空数据、网络中断、保存失败和重试。提交失败时，历史里不应新增成功记录。
- 改了提醒时，模拟登录失效和登记到期，确认“稍后处理”后刷新只保留横幅，“重新登记”指向对应账号。再让二维码和失效提醒同时到达，确认能优先打开二维码，扫码页的图片不会被遮挡。
- 在提交说明中列出用户能感知的变化、验证方法和仍未覆盖的场景。保留上游署名。

# l2tp-server

工作原理仍是 **IKEv1 / PSK → NAT-T ESP → L2TP → PPP / MS-CHAPv2 → 每会话 gVisor → sing-box 路由**。继续使用原来的地址池、源地址校验、用户路由标识、TCP/UDP/DNS 和有条件的 ICMP 转发；没有改用系统 TUN 或主机 NAT。

## 编译与使用

Linux、Go 1.27.3 或更新版本。在项目根目录直接执行 `go build`：

```sh
tags='with_quic,with_grpc,with_utls,with_acme,with_gvisor,with_tailscale,with_openconnect,with_openvpn,badlinkname,tfogo_checklinkname0'
GOWORK=off go build -mod=readonly -tags "$tags" -ldflags '-checklinkname=0' -o bin/l2tp ./cmd/l2tp
./bin/l2tp -h
```

`with_gvisor` 启用实际的 L2TP 入站；`-checklinkname=0` 与上面的 `badlinkname`、`tfogo_checklinkname0` 配套。

填写[示例配置](doc/usage/config.example.json)中的服务器地址、PSK 和用户，保存为权限为 `0600` 的 `config.json`，再运行：

```sh
./l2tp -config config.json
```

如果使用 Linux amd64 二进制，则在它所在的目录运行 `./l2tp-linux-amd64 -config config.json`。

[配置与运行说明](doc/usage/l2tp.md) · [凭据及权限](doc/security.md) · [来源与兼容补丁](doc/compatibility.md)

## 代码位置

| 目录 | 内容 |
| --- | --- |
| `cmd/l2tp/` | 服务入口、配置文件和进程信号 |
| `l2tp/` | VPN 服务接口、sing-box 入站、每会话内存设备、IPv4/ICMP 接入 |
| `dataplane/` | UDP 收发、地址池及协议库共用设备接口 |
| `internal/ikev1/`、`internal/esp/` | IKEv1 协商和 ESP；保留 s-ui-MG 的爱快兼容补丁 |
| `internal/l2tp/`、`internal/ppp/` | L2TP 控制、会话管理、PPP 认证与 IPCP |
| `internal/runtime/`、`internal/manager/` | sing-box 启停、DNS 和路由策略切换；不启动面板或 Web 服务 |
| `doc/` | 运行、配置和来源说明 |

## 测试

在项目根目录沿用上面的 `tags`，直接执行 Go 检查和测试：

```sh
skip='^(TestL2TPFullPipeline|TestSessionStackICMPRealPingPort|TestCloseUnblocksARealTUNRead)$'
GOWORK=off go vet -mod=readonly -tags "$tags" ./...
GOWORK=off go test -mod=readonly -tags "$tags" -ldflags '-checklinkname=0' -skip "$skip" ./...
GOWORK=off go test -mod=readonly -race -tags "$tags" -ldflags '-checklinkname=0' -skip "$skip" ./...
```

这些命令不需要真实 TUN。[完整拨号和 ICMP 测试](doc/testing.md)在一次性 Linux 网络命名空间中运行。实机兼容性仍需用目标系统或路由器验收。

许可证 部分见 [LICENSE]。

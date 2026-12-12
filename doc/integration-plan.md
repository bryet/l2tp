# s-ui 接入 L2TP/IPsec：实施与升级维护计划

> 状态：接入方案，尚未实施。本文不表示功能已接入或已通过实机验收。
>
> 编写日期：2026-12-12。
>
> 当前目标：`/root/projects/s-ui/s-ui-v1.6.10`。
>
> 参考实现：`/root/projects/s-ui/l2tp-server`。该目录会继续变化，实施前须固定源码快照，不能把路径本身当作版本。

## 1. 目标、范围与不可变约束

### 1.1 交付目标

在原版 s-ui 面板中新增 `l2tp` 入站，由同一个 s-ui 进程承载 L2TP/IPsec 服务，并支持：

- 面板配置监听 IPv4、IKE 端口、公网 IPv4、PSK、IPv4 地址池。
- 通过现有客户端系统分配 PPP 用户名和密码、绑定入站。
- 每个认证 PPP 会话独立分配 IP、网络栈和路由身份。
- TCP/UDP/DNS 经现有 sing-box 路由；ICMP 按出站能力和策略转发。
- 用户新增、停用、删除、改密、改名、流量耗尽、到期及手动断开。
- 同一爱快设备/公网 IP 的多个账号同时拨号，以及 SA 更新、删除、重拨。
- 面板启停、入站异常健康检查、资源回收和日志。
- 不支持的平台或构建方式明确报错，而不是假装监听成功。

### 1.2 架构与安全约束

协议链保留为：

`IKEv1/PSK → UDP/4500 上的 ESP → L2TP → PPP/MS-CHAPv2 → 每会话 gVisor → s-ui 路由与统计`

不得改成以下方案：

- 启动独立 l2tp-server 子进程绕过面板用户、路由和统计。
- 为服务端建立系统 TUN、主机 NAT，或自动修改防火墙。
- 按设备、公网 IP、NAT 端口将多个账号合并成一个用户。
- 仅因共享 PSK、IKE ID 或 Tunnel ID 相同，就允许继承已有 PPP 身份。
- 将 L2TP 伪装为 sing-box/Clash 标准出站，输出不能使用的订阅配置。
- 为兼容参考代码而降级目标项目 sing-box、sing-tun 等依赖。

第一阶段以 Linux + `with_gvisor` 为实际服务端支持范围，不承载 IPv6。默认 NAT-T 端口固定为 4500，裸 UDP/1701 不对公网监听。

## 2. 当前基线与已知差异

| 项目 | s-ui v1.6.10 | 参考 l2tp-server |
| --- | --- | --- |
| Go 模块 | `github.com/alireza0/s-ui` | `example.com/l2tp-server` |
| go.mod 的 Go 版本 | 1.27.4 | 1.27.3 |
| sing-box | 1.14.7 | 1.14.4 |
| sing / sing-tun | 2026-11-30 对应伪版本 | 2026-10-23 对应伪版本 |
| 运行对象 | 面板 + 数据库 + sing-box | 独立配置文件 + 协议服务 |
| 用户变化 | 支持协议级 UpdateUsers/断开 | 参考 Options 不足以直接覆盖面板热更新 |

以上是当前文件的记录，不是未来版本的固定要求。每次升级都重新核对实际 go.mod 和依赖 API。

### 2.1 参考实现可复用的部分

- IKE、ESP、L2TP、PPP、MS-CHAPv2、密码学与 UDP 数据面。
- 入站 Options、协议日志桥接、内存设备、每会话网络栈、ICMP 接入。
- 准入控制、队列上限、关闭隔离期和地址池。
- 爱快兼容补丁、SA 交接以及对应测试场景。

### 2.2 不应直接搬入的部分

- `cmd/l2tp` 独立入口和配置文件/SIGHUP 循环。
- `internal/runtime`、`internal/manager`：目标 s-ui 已有自己的 Core、Box、manager 和生命周期。
- 独立程序的构建/发布脚本、二进制文件及本地配置。
- 未被服务端依赖的客户端路由、DNS 修改、kill-switch、系统 TUN 功能。

### 2.3 参考代码仍需复核的事项

参考目录不是可不加审查地整体发布的 SDK：

- `l2tp/limits.go` 已有预算模型，但实际接入是否覆盖栈/连接全生命周期必须确认，不能仅凭配置类型宣称限制生效。
- 用户热更新、改密及已有 SA/PPP 协商竞态需要补齐。
- 历史统计 tag 清理不能假定已完成。
- 爱快 SA 交接需复核授权范围。若证明按 peer 保存，新 call 或同一 peer 的新 SA 不应自动继承旧证明；应与具体隧道、账号快照、SA/代际及有效期绑定。
- 本地协议回归和实际爱快固件验收是两件事，前者通过不等于后者通过。

## 3. 推荐目录结构与升级边界

```text
core/protocol/l2tp/
  options.go                 面板可序列化配置
  inbound.go                 sing-box Adapter 和生命周期
  inbound_stub.go            不支持平台/标签的明确错误
  users.go                   UpdateUsers、CloseUserSessions、KickUserSessions
  device.go / icmp.go         每会话设备及转发
  limits.go                  入站级资源预算
  server.go                  协议服务构造与接口
  dataplane/                 仅服务端依赖的数据面
  internal/
    ikev1/ esp/ l2tp/ ppp/
    cryptoutil/ mschap/ payload/ transform/ vlog/
    ...                      只保留经依赖闭包确认需要的包
  *_test.go
  UPSTREAM.md                来源、快照、许可与本地补丁说明

doc/l2tp/
  integration-plan.md         本计划
  usage.md                   面板/客户端配置及端口权限说明
  upgrade-checklist.md        发布前核对清单
```

原则：协议主体集中在一个目录，原版 s-ui 的改动集中为少量适配点。不要在 sing-box 模块缓存中打补丁。

移植时将参考包导入改为目标模块下的真实路径，保留合法的 Go `internal` 可见性。先确定服务端依赖闭包，再删除不需要的客户端面；不能只改包名而漏掉隐含的 init 注册或依赖。

记录源码文件清单、校验和/提交号、相关测试和许可头；后续以差异对比更新协议目录，不覆盖整个 core。

## 4. 后端接入点

下表是当前版本的定位点。未来升级按符号和职责搜索，不按行号套补丁。

| 文件/符号 | 接入工作 |
| --- | --- |
| `core/register.go: InboundRegistry` | 调用自定义 L2TP 注册方法 |
| `core/register_test.go: TestInboundRegistry` | 断言 l2tp Options 类型已注册 |
| `core/inbound_users.go: UpdateInboundUsers` | 识别 `*l2tp.Options` 并调用 UpdateUsers |
| `core/usersession/registry.go: Closer` | L2TP 实现协议级用户断开接口 |
| `core/main.go: IsRunning/running/Start` | 纳入监听异常健康检查，不误报核心正常 |
| `service/config.go: StartCore` | 核对与健康判断配合，异常不重复启动遗留监听 |
| `cronjob/checkCoreJob.go` | 验证现有看门狗能处理 L2TP 监听退出 |
| `service/inbounds.go: hasUser/fetchUsers/addUsers/initUsers` | 从 clients.config.l2tp 提取启用账号并注入入站 |
| `service/inbounds.go: UpdateInboundsUsers` | 用户变化尽量原地更新，不重启无关拨号 |
| `service/client.go: setConfigIdentity` | PPP 路由身份严格跟随 clients.name |
| `database/model/inbounds.go` | 复用 Options JSON，users 仍由账号系统生成 |
| `core/tracker_session.go` | 验证 TCP/UDP metadata.User 统计和连接断开 |
| `cronjob/depleteJob.go` | 验证到期/耗尽后断开 PPP，不能只关闭业务连接 |
| `util/outJson.go`、`sub/jsonService.go` 等 | 显式排除无效标准出站/订阅 |

### 4.1 注册、Options 与入站启停

推荐配置契约：

```json
{
  "type": "l2tp",
  "tag": "l2tp-ipsec",
  "listen": "0.0.0.0",
  "listen_port": 500,
  "public_ip": "192.0.2.10",
  "psk": "<随机高熵PSK>",
  "pool": "10.20.0.0/24",
  "users": [{"name": "<clients.name>", "password": "<独立PPP密码>"}]
}
```

- 面板存储基础配置与客户端凭据；运行配置的 users 由启用且绑定的客户端生成。
- 后端校验具体 IPv4、公网身份地址、规范私有地址池（参考 /16～/29）、非空 PSK、非空/唯一用户名与密码。
- IKE 端口不能与 4500 冲突。不同 L2TP 入站的实际 UDP 绑定必须不冲突，不能用 SO_REUSEPORT 掩盖调度问题。
- 明确拒绝不支持的 TLS、transport、multiplex、detour 等字段，不能静默忽略。
- 无用户时可保持入站对象但不监听；首次增加用户应启动监听，最后一个用户删除应关闭协议会话和监听。恢复用户后可重新监听。
- Close 幂等，确保 UDP reader、定时器、队列、设备、栈和连接可回收。热编辑 PSK/监听/池属于入站重建，不伪装成原地更新。

### 4.2 用户热更新的正确语义

`UpdateUsers([]User)` 必须满足：

1. 先校验完整新用户表，再一次性发布，不产生半更新状态。
2. 协议 Auth 查询使用受保护的不可变快照或锁，禁止外部直接修改 map。
3. 删除、停用、改密、改名的用户必须断开旧 PPP 会话及业务连接；未变化的用户保留。
4. 清理 SA 交接中的凭据快照/证明，防止被删除用户通过旧挑战重新绑定。
5. 处理用户变更与 CHAP 成功之间的竞态；认证成功/NetworkUp 发布前再次核对账号版本，旧凭据不能在更新后创建可用会话。
6. 不持有面板/入站全局锁调用可能阻塞的设备 Close 或协议回调。
7. 添加用户不会重复 bind；禁用入站后用户刷新不能将其重新启用。
8. 单用户断开不移除共享 IPsec SA 或其他账号的 call。

现有 clients 不一定有 config.l2tp：实现显式的、可重复执行的凭据补齐流程。绑定 L2TP 时保留已有密码，缺失时生成独立高熵密码并持久化；不要在每次导出配置时临时生成，更不要默认复用其他代理密码。后端 API 与前端新增/批量新增/导入都应覆盖。

### 4.3 流量、配额与健康

- 所有业务路由携带 Inbound、InboundType、User、Source、Destination，User 必须为数据库统一用户名。
- TCP/UDP 不通过包级 bypass 跳过现有 tracker。DNS/ICMP 的统计边界应明确，不虚称所有控制或 IPsec 字节都计入用户流量。
- 每会话验证源 IPv4 等于分配地址；地址复用不能继承前用户网络连接。
- 到期/流量耗尽须撤销账号并关闭 PPP；只关闭 TCP/UDP 后，客户端不能继续新建业务。
- HealthError 报告监听 worker 的意外退出。核心看门狗应先完整关闭失败实例再重建，避免端口与设备泄漏。
- 控制协议日志不记录 PSK/PPP 密码；拒绝和错误日志聚合限速。

## 5. 爱快多拨专项设计与验收

必须覆盖三个不同模型，不能只用多个独立测试客户端代替：

1. 多个独立 IKE peer/SA，各自拥有独立 L2TP 隧道。
2. 一个 SA 承载多个 L2TP 隧道或一个控制隧道中的多个 PPP call。
3. 爱快先使用旧 SA 新建拨号，再建立新 SA，切换已有流量并删除旧 SA。

实现要求：

- 新 SA 建立不自动将所有同 IP 用户流量导向它。
- 已认证隧道切换前，在目标 SA 上完成新随机挑战，确认原 PPP 账号；共享控制隧道应覆盖所有当前认证 call。
- 未认证 call 重新协商，不继承用户身份。验证与账号快照发布必须防止竞态。
- 已验证授权只覆盖其证明的隧道、账号集合、目标 SA/受控续期代际；新增用户、改密或无关联新 SA 要重新证明。
- 删除旧 SA 只撤销相应密码状态；在有界交接期内允许已证明的新 carrier 维持原 IP、设备和用户名。
- 交接失败有明确超时与关闭；不会无限保留丢失 carrier 的隧道。
- 限制候选数、挑战速率、保留包数/字节和等待时间。未验证候选只收到挑战，不收到已有业务数据。
- 不因晚到旧包把首选 carrier 切回旧 SA。

实机验收：两账号、至少三账号；同设备同公网 IP；先后拨号/同时拨号；每条独立收发；单线断开、重拨、改密、到期；Quick Mode/Main Mode 更新；旧 SA 删除；持续经过多个续期周期。记录固件版本、配置、脱敏日志和结果，不存真实密码。

如目标固件不支持网络阶段 CHAP 重挑战，不允许直接放松所有权验证来换取“多拨成功”；另行设计可验证的完整 PPP 重认证流程并验收。

## 6. 前端接入点

| 当前文件 | 工作 |
| --- | --- |
| `frontend/src/types/inbounds.ts` | InTypes.L2TP、Options 类型、默认 IPv4/500/池、自动生成 PSK |
| `frontend/src/components/protocols/L2tp.vue`（新增） | 专用表单、端口提示、PSK 隐藏/重置、公网 IPv4与池校验、连接说明 |
| `frontend/src/layouts/modals/Inbound.vue` | 注册组件、纳入用户绑定、类型切换和保存校验 |
| `frontend/src/types/clients.ts` | 生成/补齐 config.l2tp 的 name/password，支持单协议重置 |
| `frontend/src/layouts/modals/Client.vue` | 验证密码编辑和协议展示，旧客户端字段补齐 |
| `frontend/src/locales/*.ts` | 新字段的所有语言键；至少中英文准确，不依赖缺键显示 |
| `frontend/src/plugins/docs.ts` | 指向本地功能说明，不生成不存在的官方 L2TP 文档链接 |
| 前端 factories/model-contract 测试 | 默认值、模型绑定、类型切换、提交及既有配置保留 |

重要细节：

- 通用 Listen 当前可能携带 IPv6 `::` 及 TCP 字段，L2TP 使用专用监听表单或明确过滤。
- 切换到 L2TP 时默认恢复 `0.0.0.0:500`，不继承代理的随机 TCP 端口、TLS、transport 等字段。
- 入站编辑不能把现有 PSK/密码重新随机化；只有明确重置才变化。
- 面板不接受手工 users 绕开账号系统，用户名跟随 clients.name。
- 给授权操作者展示服务地址、IKE/4500 端口、PSK 和单用户凭据；不自动写入公共订阅或日志。
- `L2tp.vue` 采用 defineModel 与当前组件模式一致，提交时避免 Vue Proxy/共享默认对象串改。

## 7. 订阅与连接信息边界

第一阶段明确不新增伪造的 `l2tp://` URI，也不声称 sing-box 或 Clash 支持对应出站。

- `util.FillOutJson` 对 L2TP 不生成标准 out_json；旧残留 out_json 应清理。
- JSON/Clash/链接订阅生成器显式过滤 L2TP，不能仅依赖 out_json 的长度判断。
- 客户端仍能正常获得其他已绑定协议的订阅。
- L2TP 原生客户端连接信息通过受认证面板展示，按账号生成；如以后需要专用导出，先确定真实客户端格式与凭据访问控制，再单独实施。

## 8. 构建、部署与许可

- 原版 s-ui 的 `build-tags.sh` 已包含 `with_gvisor`；保持标签与 `-checklinkname=0` 成对。
- 不支持平台使用 stub，类型仍可解析，但启动给出明确错误。前端与 API 应避免承诺该平台可运行。
- 不复制参考 go.mod 覆盖目标文件；只添加实际缺失的直接依赖并审查版本变化。
- 目标完整构建含 SQLite、可选 Cronet/Naive 等，不能照搬独立 l2tp-server 的 `CGO_ENABLED=0` 命令。
- 精简发布保持 `-s -w -trimpath`；具体 CGO、交叉编译器及链接参数跟随目标原版流水线。
- 前端编译产物必须进入 `web/html` 等实际 embed 位置；只更新 Vue 源码不等于面板发布已更新。
- 当前目录快照未提供 `.github/workflows`，未来仓库若有则逐一核对 release、Docker、Windows、开发与测试配置。
- 运行仅授权需要的权限。UDP/500 通常涉及低端口绑定权限；ICMP 权限另行确认。不要默认增加 CAP_NET_ADMIN。
- 核对 Docker/服务文件的 UDP/500、UDP/4500 暴露、非 root 绑定和优雅退出。不要开放公网 UDP/1701。
- 保留参考与第三方文件许可头、来源及修改记录，按适用许可证履行分发义务。

## 9. 分阶段实施顺序与验收门槛

### 阶段 A：固定来源和最小协议接入

- 固定参考源码快照/清单/校验和，记录原版 s-ui 基线。
- 建立隔离协议目录，迁移服务端依赖闭包和关键回归测试。
- 适配目标 sing-box/sing-tun API；注册 Options、平台 stub、日志和启停。
- 门槛：注册/解析测试、默认参数、非法配置、启动失败回收、关闭幂等。

### 阶段 B：面板用户与生命周期

- 接入 clients.config.l2tp、存储补齐、启用用户注入、用户热更新及协议级踢人。
- 纳入健康检查和看门狗；接入源地址校验、路由 metadata 和现有统计。
- 门槛：两用户独立地址/身份；单用户变化不伤及另一用户；改密/停用竞态不放行旧凭据。

### 阶段 C：前端与订阅边界

- 完成专用表单、用户绑定、密码生成/编辑、多语言和原生连接信息。
- 显式过滤不支持的订阅格式。
- 门槛：创建/编辑/切换协议/批量客户端/旧客户端补齐；不丢 PSK、不遗留 TLS，不生成无效出站。

### 阶段 D：资源与多拨验收

- 接入真实的栈、连接、每用户、UDP NAT 和内存预留预算；释放覆盖失败、超时、改密、关闭。
- 验证有界握手队列、控制队列、地址池和 SA 交接。
- 门槛：协议回归、-race、关闭/续期循环；实际爱快多拨与原生客户端兼容。
- 说明：预留预算不是 RSS 硬上限，生产另用 cgroup/容器内存限制，不能声称彻底杜绝 OOM。

### 阶段 E：发布

- 使用目标版本完整标签运行 Go 检查/测试及前端类型检查、测试、构建。
- 项目规定的真实网络/TUN 测试若跳过，逐项记录，不能写“所有测试通过”。
- 构建所需平台产物，核验架构、符号裁剪、校验和和嵌入前端版本。
- 门槛：普通代理功能未回归；实机日志与结果存档；备份和回滚路径可用。

## 10. 每次原版 s-ui 升级的重接入流程

1. **备份与基线**：备份数据库、配置、旧产物和源码；记录新原版版本与协议快照。不要覆盖正在运行的文件后再测试。
2. **检查原生支持**：新版本若已有 L2TP/IPsec，先评估是否替代自定义实现；避免重复注册同一 type。
3. **按职责定位适配点**：搜索 InboundRegistry、UpdateInboundUsers、hasUser、addUsers、setConfigIdentity、IsRunning、用户断开接口及订阅过滤，不依赖本计划行号。
4. **重新检查依赖 API**：重点 adapter.Scope/StartStage、Router.Route*Ex、PreMatch、metadata.User、sing-tun StackOptions/Handler/Port/Return、gVisor PacketBuffer 引用及 endpoint 行为。
5. **合并隔离协议目录**：比较参考与已维护补丁，只带入需要的差异；不替换原版整个 core/runtime/manager。
6. **合并用户适配**：校验新增/禁用/改密、账号补齐、旧用户不会重新获得会话、并发快照生效。
7. **合并前端与订阅规则**：核对类型表/默认值/defineModel/语言键/连接说明；旧配置兼容与无效订阅过滤。
8. **核对构建部署**：平台 stub、完整标签、CGO、端口、权限、前端 embed、许可、服务退出。
9. **回归与实机**：运行阶段 A～D 验收；再次验证爱快多拨，特别是固件与 sing-tun/gVisor 同时升级时。
10. **发布或回滚**：记录通过/失败/跳过项目。未通过门槛不替换生产；回滚时同时考虑数据库是否发生了不可逆变化。

### 最小重接入清单

- [ ] 协议来源固定，许可和补丁清单完整。
- [ ] Options/type/stub 注册一致。
- [ ] 用户生成、绑定、更新、停用、改密和踢人有效。
- [ ] 监听健康异常能被面板发现并完整恢复。
- [ ] TCP/UDP 路由和统计携带正确统一用户名。
- [ ] DNS/ICMP 统计与能力边界说明准确。
- [ ] 不生成伪标准 L2TP 订阅。
- [ ] 双账号/共享 SA/换 SA/删旧 SA/重拨/续期通过。
- [ ] 未验证 peer 不能继承已有用户流量。
- [ ] 有界资源限制实际生效，关闭后可回收。
- [ ] 前端产物已嵌入，目标架构/精简参数已核验。
- [ ] 无关原版功能未回归，实机结果和回滚备份齐全。

## 11. 本文完成时的实际状态

已完成目标项目和参考项目接入点的只读核对，并写入本计划。

尚未迁移协议源码，尚未修改 s-ui 的注册、数据库、后端或前端，尚未为本次接入执行构建、测试、安装依赖或启动服务。后续按本计划分阶段实施。

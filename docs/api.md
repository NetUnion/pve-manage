# API 参考

本文档描述 Cloud Manage 当前对外提供的 HTTP 接口。除登录跳转外，所有接口均返回 JSON。

## 通用约定

- 所有业务接口都要求先登录。
- 普通接口返回 `200/201` 和 JSON body。
- 出错时返回 JSON：

```json
{ "error": "reason" }
```

- 前端使用 `/api/config/options` 作为选项源，不在前端硬编码 cluster / cpu / storage。

### 请求保护与重试

- 管理接口对缺失、过期、无效或已禁用的会话返回 401，普通已登录用户访问管理接口返回 403。
- 浏览器对 `/api/*` 和 `/auth/logout` 的写请求必须同源。跨站、跨子域或 Origin 不匹配返回 403。无 Origin 时检查 Referer。非浏览器调用可省略两者。携带请求体的 API 写操作要求 `Content-Type: application/json`，否则返回 415。
- 创建、通用 PATCH、删除、恢复、立即删除、电源、管理员改 IP 和接管接口可传 `Idempotency-Key`，最长 128 字节。每个用户在所有这些接口间共用键空间。成功提交后的 24 小时内重用该键会返回 409，应刷新资源确认结果。失败回滚不占用键。连续相同的待执行或执行中电源任务合并，重启仅执行一次性指令。

Vue 和 legacy 在同一标签页内对相同账号、路径、方法和请求内容的重复操作沿用原请求键，仅在收到 2xx 响应或提交不同内容时换键。失败回滚后可安全复用原键；服务端已提交、重复键返回 409 时也保留原键和请求摘要，使后续相同重试继续复用同一键，避免生成新键导致重复创建或重复提交任务。HTTPS 下通过 sessionStorage 保存请求摘要与键。浏览器禁用存储或缺少安全上下文时仅在当前页面内保留。不同标签页独立发起的操作不会自动共享请求键。

创建、改 IP 和接管按集群检查主机地址。同一 IP 配不同前缀长度也会返回 409。创建、接管、编辑安全组绑定时要求目标组仍然存在。仍被活动 VM 引用的安全组无法删除。

### `PATCH /api/admin/vms/{id}/quota-exempt`

管理员发送 `{"quota_exempt": false}` 可关闭豁免。对于已接管 VM，服务端在同一事务中复核集群配置限制及所有者配额。超限返回 400，保留豁免且不入队。重复设置相同值不新增任务。

## 认证与会话

### `GET /auth/login`

发起 OIDC 登录，通常会重定向到 OIDC Provider。

### `GET /auth/oidc/callback`

OIDC 回调入口。登录完成后写入会话并返回前端。

### `GET /auth/callback`

`/auth/oidc/callback` 的兼容别名。

### `POST /auth/logout`

清理当前会话。

## 健康检查

### `GET /healthz`

检查数据库连通性。

返回：

```json
{ "ok": true }
```

失败时：

```json
{ "ok": false, "error": "..." }
```

## 配置与用户信息

### `GET /api/config/options`

返回前端可选配置列表。

返回结构：

```json
{
  "clusters": [
    {
      "key": "cnss_sg2",
      "name": "CNSS Server Group 2",
      "limit": 1000,
      "start_vmid": 1000,
      "cpu": [...],
      "storage": [...],
      "network": [...]
    }
  ]
}
```

字段含义：

- `clusters[].cpu[]`：CPU 类型、核数上限、内存上限、可用节点。
- `clusters[].storage[]`：存储类型与磁盘上限。
- `clusters[].network[]`：bridge、UESTC、IPv4/IPv6、ipfilter 等信息。

### `GET /api/cluster-overview`

返回所有配置集群的节点、存储和所选时间窗口的趋势。响应没有额外的 `data` 或 `items` 包裹层，未采样集群也保留空数组。所有时间均为 RFC3339；最后成功采样时间未知时为 `null`。容量字段单位均为 bytes，ratio 为 0 到 1。离线或上游缺失的数值为 `null`，不会用零值代替。

可选查询参数 `range` 控制历史窗口与 `date_bin` 桶粒度；省略或传空字符串时使用默认 `24h`：

| `range` | 历史窗口 | 桶粒度 |
| --- | --- | --- |
| `1h` | 1 小时 | 1 分钟 |
| `6h` | 6 小时 | 5 分钟 |
| `24h`（默认） | 24 小时 | 5 分钟 |
| `7d` | 7 天 | 30 分钟 |

其他值返回 `400 Bad Request` 和 `{"error":"invalid range"}`。

```json
{
  "clusters": [
    {
      "key": "netunion_sg2",
      "name": "NetUnion Server Group 2",
      "nodes_at": "2026-12-16T01:02:03Z",
      "storage_at": "2026-12-16T01:02:03Z",
      "nodes": [
        {
          "name": "pve11",
          "status": "online",
          "cpu_model": "Intel Xeon",
          "cpus": 32,
          "cpu_ratio": 0.1,
          "mem_used": 100,
          "mem_total": 200,
          "vm_count": 12,
          "allocated_cpu": 48,
          "allocated_mem": 322122547200,
          "history": [{"at": "2026-12-16T01:00:00Z", "cpu_ratio": 0.1, "mem_ratio": 0.5}]
        }
      ],
      "storages": [
        {
          "key": "nas-zfs",
          "name": "远程高容量",
          "type": "zfs",
          "shared": true,
          "configured": true,
          "nodes": ["pve11", "pve12"],
          "available_nodes": ["pve11"],
          "used": 100,
          "total": 200,
          "history": [{"at": "2026-12-16T01:00:00Z", "used_ratio": 0.5}]
        }
      ]
    }
  ]
}
```

- `nodes_at`、`storage_at` 分别是对应集群最后一次成功采样时间；前端可分别按 90 秒、180 秒判定过期。
- `allocated_cpu`、`allocated_mem` 与创建 VM 的静态分配口径一致，只计活动受管 VM；`allocated_mem` 由 GiB 配置换算成 bytes。`vm_count` 是 PVE 返回的 QEMU 总数（含非平台接管对象），与平台 VM 列表权限无关，但不返回任何 VM 身份或归属。只有节点计数与集群最新 `vms_at` 对齐，且该时间距今不超过 3 分钟时才返回 `vm_count`；单节点计数缺失或集群 VM 采样过期时为 `null`，不会以零值代替。
- `clusters[].nodes` 包含对应配置集群最新成功 `nodes_at` 快照中的全部 PVE 节点，并保留此次缺报的配置节点（`status: "unknown"`）。未配置到任何 CPU 类型的 PVE 节点仅用于概览，不代表可以创建 VM；创建节点选择仍受 CPU 配置约束。`nodes` 是存储受配置约束的可见节点范围，`available_nodes` 是其中当前可用的子集。共享存储每集群一条，本地存储每节点一条，同 key 可由 `nodes` 区分。
- 普通用户只收到配置内存储；管理员还会收到 `configured: false` 的未配置存储。
- `history` 仅含 `range` 指定时间窗口内的数据，按对应桶粒度取每桶最新样本；默认最近 24 小时、5 分钟桶，无历史返回 `[]`。
- 接口只读 PostgreSQL 中的采集结果，不会请求 PVE，也不会返回 PVE 地址、token、VM 明细、owner 或上游错误。

### `GET /api/me`

返回当前登录用户的信息、配额和已用资源。

返回体大致为：

```json
{
  "username": "xeam",
  "email": "...",
  "name": "XeAm",
  "groups": ["..."],
  "is_admin": false,
  "quota": {...},
  "usage": {...}
}
```

其中 `quota` 来自配置文件里的用户组配额，`usage` 来自数据库里当前用户拥有的受管 VM。

## VM 接口

### `GET /api/vms`

返回当前用户可见的 VM 列表。

可见性规则：

- owner 可见
- shared user 可见
- admin 也遵循同样的 owner/shared 规则；全量清单使用 `GET /api/admin/vms`

返回：

```json
{ "items": [VM, ...] }
```

列表项保留编辑和监控摘要所需的 `config`、`sshkeys`、`shared_usernames`、`real_status` 与 `metrics` 等字段，但不包含完整 `metrics_history`。无历史采样时不返回 `metrics`。完整历史仅由详情接口按需返回。

### `POST /api/vms`

创建新 VM。

核心请求字段：

- `cluster_key`
- `vmname`
- `cpu_key`
- `cpu_cores`
- `memory_gb`
- `storage_key`
- `disk_gb`
- `bridge_key`
- `boot_order`
- `template_vmid`
- `sshkeys` 或 `ssh_key_ids`
- `shared_usernames`
- `security_group_name`
- `uestc_restricted`
- `power`

规则：

- `vmname` 存库时保持原名，PVE 侧实际创建时再拼 owner 前缀。
- 创建、编辑和接管都会校验最终的 `owner-vmname`；仅允许字母、数字、连字符和点，点分隔的每一段必须以字母或数字开头和结尾。
- `disk_gb` 至少 20。
- 所有配置都必须在 `config/config.yaml` 中合法。
- 普通创建不能设置 `quota_exempt`；配额和选项上限总是生效。
- `security_group_name` 和 `ssh_key_ids` 只能引用当前登录用户自己的资源，即使管理员创建 VM 也不例外。
- 创建后会入 `provision` 任务。

返回：

- `201 Created`
- VM 记录
- 以及创建时生成的 `password`

### `GET /api/vms/{id}`

返回单台 VM 的完整详情和任务列表。

返回结构：

```json
{
  ...VM,
  "password": "...",
  "metrics_history": [ ... ],
  "tasks": [ ... ]
}
```

`metrics_history` 包含完整的 CPU、内存、磁盘读写和网络采样。只有详情鉴权通过后才读取；`password` 和 `console_url` 仍仅返回给 owner。

### `PATCH /api/vms/{id}`

编辑 VM。

允许修改的内容取决于身份：

- owner / admin：可修改大部分业务字段。
- shared user：只能改 power。

后端会做这些约束：

- `cluster_key / storage_key / bridge_key / template_vmid` 创建后不可改。
- `disk_gb` 只能增大，不能缩小。
- `cpu_cores / memory_gb` 改动会进入任务队列。
- `quota_exempt` 只有管理员可改，且只在 All VMs 管理场景暴露；关闭超限时会重新按目标 owner 校验配额。
- `power` 通过专用 power 任务处理。
- `security_group_name` 必须属于目标 owner。普通用户编辑时目标 owner 就是自己；管理员从 All VMs 编辑时，前端会按 VM 当前 owner 或修改后的 owner 过滤 security group，后端也按目标 owner 校验。
- `ssh_key_ids` 必须属于目标 owner。普通用户编辑时目标 owner 就是自己；管理员从 All VMs 编辑时，前端会按 VM 当前 owner 或修改后的 owner 过滤 SSH Key，后端也按目标 owner 校验。

### `DELETE /api/vms/{id}`

请求删除 VM。

行为：

- 不立即物理删除。
- 先进入等待删除窗口。
- worker 到期后再执行实际删除。

### `POST /api/vms/{id}/restore`

把等待删除中的 VM 恢复回正常状态。

### `POST /api/vms/{id}/delete-now`

跳过等待窗口，立即进入删除执行流程。

### `POST /api/vms/{id}/power`

提交电源任务。

请求体：

```json
{ "power": "running" | "stopped" | "reboot" }
```

说明：

- `running`：开机。
- `stopped`：关机。
- `reboot`：重启。

### `POST /api/vms/{id}/tasks/pause`

暂停该 VM 的任务队列。

### `POST /api/vms/{id}/tasks/resume`

恢复该 VM 的任务队列。

### `POST /api/vms/{id}/tasks/{task_id}/retry`

重试失败任务。

仅失败任务可重试。

worker 对任务初次失败最多自动重试 5 次，重试间隔依次为 1、2、4、8、16 分钟。达到上限后保持失败状态，仍可通过本接口人工重试。

## SSH Key 接口

### `GET /api/ssh-keys`

返回当前用户自己的 SSH Keys。

### `POST /api/ssh-keys`

新增 SSH Key。

请求体：

```json
{
  "name": "laptop",
  "public_key": "ssh-ed25519 AAAA..."
}
```

### `DELETE /api/ssh-keys/{id}`

删除当前用户自己的 SSH Key。

## Security Group 接口

### `GET /api/security-groups`

返回当前用户自己的 security groups。

### `POST /api/security-groups`

新增 security group。

请求体：

```json
{
  "name": "main",
  "policy_in": "accept",
  "policy_out": "drop",
  "rules": [
    {
      "direction": "in",
      "action": "accept",
      "ethertype": "ipv4",
      "protocol": "tcp",
      "cidr": "0.0.0.0/0",
      "port_start": 22,
      "port_end": 22
    }
  ]
}
```

### `GET /api/security-groups/{name}`

查看单个 security group。

### `PATCH /api/security-groups/{name}`

更新 security group。

行为：

- 更新组本身。
- 重新标记引用该组的受管 VM 为待同步。

### `DELETE /api/security-groups/{name}`

删除 security group。

前置条件：

- 该组不能仍被任何受管 VM 使用。

## Templates 接口

### `GET /api/templates`

返回 worker 从 PVE 扫描到的模板列表。

可按 `cluster_key` 过滤：

```text
/api/templates?cluster_key=cnss_sg2
```

## 管理员接口

以下接口仅管理员可用。

### `GET /api/admin/vms`

返回全量未删除 VM，包括 unmanaged inventory。每项的 `metrics` 为全部历史采样的算术平均值，包含 `window_seconds`（30 天）、`samples`、`cpu`、`memory`、`disk_io` 和 `network`；无采样时省略。列表不返回完整 `metrics_history`。

### `PATCH /api/admin/vms/{id}`

管理员修改 VM IP 的兼容接口。新的 All VMs 编辑流程主要调用 `PATCH /api/vms/{id}`，在管理员身份下可额外修改 owner 和 `quota_exempt`。

请求体：

```json
{ "ip": "10.12.65.3/18" }
```

行为：

- 只允许受管 VM。
- 修改后入队，必要时触发重启。

### `POST /api/admin/vms/{id}/adopt`

管理员把 unmanaged VM 接管成受管 VM。

请求体包含：

- `owner_username`
- `vmname`
- `ip`
- `cpu_key`
- `cpu_cores`
- `memory_gb`
- `storage_key`
- `disk_gb`
- `bridge_key`
- `boot_order`
- `sshkeys` / `ssh_key_ids`
- `shared_usernames`
- `security_group_owner`
- `security_group_name`
- `uestc_restricted`
- `quota_exempt`
- `power`
- `password`（可选）

行为：

- 先把 VM 变成受管。
- 写入配置快照。
- `security_group_name` 必须属于 `security_group_owner` 指定的用户；管理员前端按 owner 过滤可选 security group。
- `ssh_key_ids` 必须属于 `owner_username` 指定的用户。管理员前端按 owner 过滤可选 key，避免接管时误选其他用户的 key。
- `quota_exempt=true` 时允许接管配置超过 CPU、内存、磁盘选项限制，并且不计入 owner 总额度；否则接管会和创建一样校验配额。
- 入队 `apply`。
- 如果需要，再入队 `reboot`。

### `GET /api/admin/users`

返回全量用户。

### `GET /api/admin/security-groups`

返回全量 security groups。

说明：

- VM 创建和普通用户编辑不会使用这里返回的全量 security group。
- 管理员从 `Admin / All VMs` 编辑或接管 VM 时，会使用这里的全量结果，但前端按目标 owner 过滤展示，后端也按目标 owner 校验。

### `GET /api/admin/ssh-keys`

返回全量 SSH Keys。

说明：

- 该接口用于管理员审计和排查。
- VM 创建和普通用户编辑不会使用这里返回的全量 key。
- 管理员从 `Admin / All VMs` 编辑或接管 VM 时，会使用这里的全量结果，但前端按目标 owner 过滤展示，后端也按目标 owner 校验 `ssh_key_ids`。

### `GET /api/admin/vm-tasks`

管理员查看全局 VM 任务。默认返回等待、执行中及失败的任务。传入 `include_completed=1` 时还会返回已完成的任务，两个视图均排除已取消任务。控制台默认使用包含已完成任务的视图。具有结束时间的历史任务通常保留 24 小时。

### `GET /api/admin/maintenance-tasks`

`items` 按 ID 倒序返回最近 50 条维护任务。`inventory.succeeded` 和 `inventory.failed` 统计过去 24 小时内结束的巡检尝试，统计范围覆盖完整保留期。`inventory.next_at` 为预计下次自动巡检或重试的时间，等待执行、执行中或尚无记录时为空。

### `POST /api/admin/maintenance-tasks/inventory-scan`

管理员可提交一次 PVE 资源巡检。无需请求体。新任务返回 HTTP 202 和 `{"id":123,"created":true}`。若已有巡检排队、运行或刚刚结束不足一分钟，返回 HTTP 200、已有记录 ID 及 `created=false`。请求成功仅表示已受理，执行结果请查看维护任务列表。

## 任务与状态说明

### VM 任务状态

- `pending`
- `running`
- `done`
- `failed`
- `canceled`

### VM 同步状态

`sync_state` 是 VM 总览状态，前端会展示为：

- `pending`
- `syncing`
- `synced`
- `failed`
- `deleting`
- `unmanaged`

### 维护任务状态

维护任务复用类似的状态语义，前端通过 Admin 页查看。

### 永久删除边界（v17）

`delete_requested_at` 表示已申请删除。`delete_started_at` 非空表示已进入不可撤销阶段，包括部分清理失败、等待重试的情况。清理前恢复与 Worker 通过同一 VM 记录竞争。恢复先提交会使旧任务失效，永久删除先提交则恢复及再次立即删除均返回 409。客户端收到冲突应刷新。管理员和所有者受相同约束。

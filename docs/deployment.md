# PostgreSQL 与 OIDC 部署配置

Compose 的 server 和 worker 都从只读挂载的 `./config` 加载配置。两端都需要更新 `oidc.yaml`。保留现有的 issuer、client_id、redirect_url、claims、scopes 和非空 client_secret。在现有 session 块中加入独立的 session_secret。用 `openssl rand -base64 48` 在安全环境中生成一次，将结果作为字符串保存到密钥管理系统并分发到所有实例。不要将实际密钥写入 Git 或日志。

以下为 HTTPS 部署片段。空值必须替换，原有 Cookie 名称与有效期可保留。

```yaml
session:
  session_secret: ""
  cookie_name: cloud_manage
  cookie_secure: true
  cookie_same_site: lax
  max_age_seconds: 28800
```

启动时拒绝空 client_secret、少于 32 字节的会话密钥、单字符重复的会话密钥或两者复用。长度校验无法证明随机性。切换签名密钥会使旧会话失效，用户需要重新登录。SameSite=None 要求 Secure。登录回调使用 GET，临时 state Cookie 固定 Lax，会话 Cookie 仍遵循配置的 Strict、Lax 或 None。反向代理应保留公开 Host、Origin 和 Fetch Metadata，redirect_url 应指向公开的同源回调地址。

## 升级与回滚

- 使用 PostgreSQL 16。先备份数据库和配置并验证可恢复性。暂停写入，停止旧 Worker，核对 PVE 中仍在执行的删除、备份、快照和重启任务。确认外部操作结果后再启动新版本。v17 无法推断旧版本是否已开始物理删除。
- 先启动新 server，确认迁移到 v19 和 `/healthz` 正常，再启动一个新 Worker。迁移在 PostgreSQL 事务锁内检查版本并执行。禁止混跑旧版 API 或 Worker。
- Worker 使用专用 PostgreSQL 会话锁保持单活，需要直连或会话池模式。第二个实例取锁失败会退出。丢失连接时取消本地工作，已发给 PVE 的操作仍可能完成。重启任务中断后先核对 PVE，再决定是否手动重试。
- 删除开始后即使清理失败也不能恢复。排查失败原因后重试删除，禁止手工清除 `delete_started_at`。回滚前先停写并停止 Worker，核对外部操作和数据库状态。旧代码不识别不可恢复标记，不可直接用旧版本接管正在删除的记录。数据库回滚无法恢复已经物理删除的资源。

## v19 升级前核查

停止旧写入后，在 PostgreSQL 16 上检查同集群活动 VM 的主机地址。以下查询包含未接管及待删除的记录，忽略空值和 DHCP 等非地址内容。

```sql
WITH addresses AS (
  SELECT cluster_key, vmid,
         CASE WHEN pg_input_is_valid(btrim(ip), 'inet')
              THEN host(btrim(ip)::inet) END AS address
  FROM vms WHERE deleted_at IS NULL
)
SELECT cluster_key, address, array_agg(vmid ORDER BY vmid) AS vmids
FROM addresses WHERE address IS NOT NULL
GROUP BY cluster_key, address HAVING count(*) > 1;
```

如果有重复，请核对 PVE 实际地址、网桥和归属后处理。此规则按集群划分，即使两个网桥使用隔离网络，相同主机地址也会冲突。v19 遇到重复地址会停止并回滚该版本，不自动重新分配地址。处理后重新启动 server。

核对活动 VM 引用的安全组。管理员接管时选用的组可能属于另一用户。缺失的组需先恢复或重新绑定。

```sql
SELECT v.cluster_key, v.vmid, v.security_group_name
FROM vms v LEFT JOIN security_groups g
  ON g.owner_username = COALESCE(NULLIF(v.config_json::jsonb->>'security_group_owner',''), v.owner_username)
 AND g.name = v.security_group_name
WHERE v.deleted_at IS NULL AND v.managed = 1 AND g.id IS NULL;
```

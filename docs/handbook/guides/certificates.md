# HTTPS 证书

组件入口使用网关默认 TLS 策略；自定义 HTTP 路由直接在创建或编辑路由表单内选择证书方式。

## 网关 ACME 能力

| Profile | 能力 | 配置 |
| --- | --- | --- |
| 未启用 | 无 Let's Encrypt resolver | 无 |
| `http` | HTTP-01 | ACME 邮箱 |
| `dns` | Cloudflare DNS-01 | 邮箱和 DNS API Token |
| `http-dns` | 两种挑战 | 邮箱和 DNS API Token |

组件默认 TLS 模式 `letsencrypt` 需要 `http` 或 `http-dns`。仅启用 `dns` 不满足该模式。更改能力后重新部署网关，组件入口策略更改后重新部署相关服务。

## 自定义 HTTP 路由

在创建或编辑 HTTP 路由表单的“HTTPS / 证书”区域选择模式：

| 方式 | 前提与行为 |
| --- | --- |
| `HTTP` | 使用 `web`，清空该路由的 HTTPS 与证书配置 |
| `HTTPS · PEM` | 粘贴或读取包含证书与私钥的 PEM，保存时校验证书与私钥配对；编辑非证书字段时默认保留已存证书，无需重传 |
| `HTTPS · mkcert` | 后端具备 `mkcert` 与本地 CA 时自动生成并保存证书；客户端需自行信任 CA。编辑其他字段时保留已有证书，修改域名或显式勾选重签时重新签发 |
| `Let's Encrypt · HTTP-01` | 公开注册域名，网关已启用 `http` 或 `http-dns`，挑战入口可达 |
| `Let's Encrypt · DNS-01` | 公开注册域名，网关已启用 `dns` 或 `http-dns` 且已配置 Cloudflare DNS API Token |

HTTPS 路由使用 `websecure`。保存配置后不会触发远端网关或 TLS 握手；需按[自定义路由](./routes.md)执行同步使规则与证书在 Traefik 生效。

对已保存 `PEM` 或 `mkcert` 证书的路由，详情页会通过纯本地 X.509 解析展示主体、SAN 域名、颁发者、有效期以及与当前路由域名的匹配状态（不含远端握手探测）；修改域名后应核对证书匹配状态并按需重签或替换。

配置 ACME 只声明申请方式，证书的签发与续期由实际挑战结果决定，可结合网关容器日志与客户端实测排查。mkcert 适合已配置客户端信任的环境，CA 私钥应单独保护。

## Token 与私钥

切换到不含 DNS 的网关 profile 会清空 Token，同时影响[DNS 管理](./dns.md)。PEM 私钥、mkcert CA 材料及 Cloudflare Token 都按秘密保管，不放入公开配置或截图。

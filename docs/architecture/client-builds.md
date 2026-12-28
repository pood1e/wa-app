# 客户端协议基线

## 登录载荷线格式

2026-12-28 使用 Frida 读取 iOS 商业版 `26.49.75 / 1141576839` 的生成 Protobuf 描述符，共 12 个消息、92 个字段和 91 个枚举值，与服务内使用的 Proto 定义逐项匹配。`whatsapp.ClientPayload.sessionId` 的字段号为 `9`，类型为 `sfixed32`，采用固定 32 位线格式。

登录载荷、User-Agent 和 AppVersion 统一使用共享 `waWa6` 生成类型序列化，保留主设备平台、个人版或商业版身份及账号已保存的客户端元数据。会话 ID 使用正的 `int32`；版本范围及字符串编码在建立连接前校验。回归覆盖会话 ID 的零值、正负边界、字段线格式、四种移动平台身份和错误输入。

本项验证覆盖描述符一致性、合成载荷解码和连接侧回归；历史消息收发问题的账号端到端结果另行验收。

## 随包构建材料

本轮核验日期为 2026-12-02，覆盖构建材料、注册续接、Noise 初始化及主设备授权结构。新添加流程使用随包版本，已有账号沿用保存的客户端元数据、凭证和恢复状态。

| 平台 | 账号类型 | 版本 / build |
| --- | --- | --- |
| Android | 个人版 | `2.26.47.78 / 264707849` |
| Android | 商业版 | `2.26.47.76 / 264707603` |
| iOS | 个人版 | `26.47.73 / 1127928927` |
| iOS | 商业版 | `26.47.73 / 1127927856` |

Android 构建材料绑定同版 APK 的证书、DEX、资源和权限摘要。iOS 材料按应用身份校验版本与构建 hash，个人版和商业版分别使用对应 token 常量与平台标识。

Android 个人版取自官方 APK 下载地址，商业版使用经官方签名轮换链校验的 APKPure split APK。iOS 两版取自 App Store，均完成真机解密；合成号码调用原生 token 工厂、构建 hash、User-Agent 和查询编码函数，与本仓库 Go 实现比对通过。

## 注册与通信

Android `next_method_required` / `sms_required` 按原生通道顺序续接，保留原协议实例、账号密钥及流程来源。页面遵守冷却，由用户显式请求指定通道的新验证码；续接结果通过现有 Proto 枚举表达。

新版增加可选 `age_source` 和同意流程的 `jurisdiction` 响应元数据。注册 token 派生、两版各 90 项权限摘要、Noise 套件初始化、配对节点字段及链接码派生参数与前版一致；本轮更新版本和构建材料，并扩展注册续接夹具验证可选元数据下的完整流程。

iOS 按 `26.47.73` 原生调用链补齐 `/register` 的 reCAPTCHA 续接：`code` 使用 SDK payload，`method=recaptcha`、`context=challenge`、`entered=2`。两版合成 URL builder 调用确认字段，商业版构建同步补齐原生 site key。明确的挑战保留状态与冷却，SDK 恢复后的显式重试从 proof 阶段继续；每次操作最多取得两个新 proof，传输结果未知时交由恢复流程处理。个人版新版 SDK login action 已取得有效格式的 token，完整注册仍按下方验收范围记录。

原生通信复用 whatsmeow 的官方 Proto、节点编解码和 JID 类型，Signal 使用 libsignal `0.2.3`。配对签名、Canonical 授权、AppState 初始化与撤销索引发布由主设备模块编排。

| 代码 | 职责 |
| --- | --- |
| `internal/waapp/protocol/onboarding/android_build.go`、`android_business.go` | Android 构建材料 |
| `internal/waapp/protocol/onboarding/ios/profile.go` | iOS 平台材料与校验 |
| `internal/waapp/protocol/onboarding/ios/recaptcha.go` | 发码与验证码提交后的 SDK 挑战续接 |
| `internal/waapp/protocol/onboarding/registration_continuation.go` | 必选验证动作 |
| `internal/waapp/app/onboarding/verification_continuation.go` | 流程续接与冷却 |
| `webui/src/dashboard/wa-account-add-state.ts` | 页面验证状态 |

## 验证范围

[对等实现的构建记录](https://github.com/pood1e/wa-app-v2/blob/main/docs/architecture/client-builds.md)保留安装包摘要、原生定位与分版本验收。2026-12-02，新版 Android 个人版、iOS 个人版和 iOS 商业版均通过保存凭证的被动 chatd 认证；只读检查前后账号数据库 SHA-256 一致。

本仓库通过 `scripts/lint-go.sh`、`go test -race ./cmd/... ./internal/...`、前端 test / lint / build，以及两服务的 `linux/amd64`、`linux/arm64` 构建；前端 84 项测试通过。真实后端集成由 `WA_TEST_PG_DSN`、`WA_TEST_VALKEY_URL` 指定，CI 提供独立 PostgreSQL 与 Valkey 实例。

新版真实发码、完整注册、转移、消息收发及 Web 配对端到端测试列为待验收项；历史结果按各次实测版本记录。

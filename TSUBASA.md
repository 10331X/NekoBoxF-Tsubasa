# NekoBoxF Plus · Android arm64

本分支基于 starifly/NekoBoxForAndroid 的 1.4.2-rev-24，包名为 `com.nb4a.tsubasa`，供个人非商业测试。应用使用独立的数据目录和签名。安装时可保留原版，两者的节点和订阅不会自动同步。切换客户端时先断开原有 VPN。

## 导入和使用

在配置页从剪贴板导入、扫描二维码，或手动选择 Tsubasa。也可在原始链接订阅中按行提供节点。以下示例使用保留域名和虚构密码。

```text
tsubasa://example%2Bdemo@node.example:15300?ip=10.9.0.0%2F24&obfs=tls#Sample
```

支持 UDP、IPv4 隧道地址、FEC、TLS 前缀和 1–16 条路径。分享时可用 `paths` 和 `fec` 保留设置。网段形式的地址每次会随机选取一个主机地址，避免与网关冲突。多设备需要固定不同地址时，可在各自的配置里填写具体主机 CIDR。使用 URL 连接测试检查可用性。首次握手需要系统时间准确。

本版本只解析上面这种官方格式，不支持其他分支的 `import/v1` 链接、FakeTCP、中继、额外入口和 Look。测试范围包括链接、配置和独立引擎，Android VPN、分应用规则、扫码和后台恢复仍需实机验证。

## 接入方式

保留 NekoBoxF 的 VPN 服务、数据库表和 sing-box 分流。Tsubasa 配置存入 ConfigBean 的专用类型 2。每个启用的外部实例通过本机 SOCKS5 接入，UDP 通过 sing-box 的本地映射发往服务器。进程退出由原进程管理器处理。密钥经子进程环境传入，分享链接与备份含有敏感信息。

## 构建

沿用上游 Android 构建流程，准备 JDK 17、SDK 35、Build Tools 36.0.0、原项目所需的 NDK、libcore、HEV 和规则资源。另需 Python 3 和支持 Go 1.27.5 的工具链。运行 `./gradlew :app:assembleOssRelease` 时，`buildTsubasa` 自动下载并校验 Yamabiko v312.25 源码，使用其 go.mod 与 go.sum 构建独立的 arm64 引擎。也可用环境变量 `YAMABIKO_SOURCE_ZIP` 指定同一份源码压缩包。构建脚本位于 `buildScript/tsubasa`。自行编译请使用自己的签名，并妥善保存以便升级。

本次 Windows 测试版复用上游同版 arm64 APK 中的 libgojni、HEV 和规则资源。对应 APK 的 SHA-256 为 `339275abdffcdbd677867b8b7d3149881b204b3f9af67beb2d2dac854d4324bf`。Java 绑定按上游 libcore 的源码和依赖版本通过 MatsuriDayo/gomobile 的 gobind 生成。Gradle 构建使用 `nkmr_minify=0`，签名由本机单独完成。测试程序 ProfileCheck.java 需要编译后的 Kotlin 类、Kotlin stdlib 与 Gson。

## 许可

NekoBoxF 代码遵循上游 GPL 许可。独立引擎使用 [Yamabiko](https://github.com/AFK-in-RL/yamabiko/tree/v312.25) 和 [Tsubasa](https://github.com/AFK-in-RL/tsubasa/tree/v312.25)，二者采用 PolyForm Noncommercial 1.0.0，许可及声明随包放在 `assets/licenses` 中。此仓库不包含已签名的 APK、个人节点或签名密钥。

Required Notice: Copyright 2026 AFK-in-RL (https://github.com/AFK-in-RL)

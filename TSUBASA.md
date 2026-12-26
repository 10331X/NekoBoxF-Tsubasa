# NekoBoxF Plus · Tsubasa 原生出站 · Android arm64

本分支基于 starifly/NekoBoxForAndroid 的 1.4.2-rev-24，包名为 `com.nb4a.tsubasa`，供个人非商业测试。应用使用独立的数据目录和签名。安装时可保留原版，两者的节点和订阅不会自动同步。切换客户端时先断开原有 VPN。

原生测试版为 `1.4.2-rev-24-tsubasa.native.4`，与第一版 Plus 使用同一包名。使用相同签名时可直接升级。升级前建议备份配置，保管好备份中的密码。第一版保留在 `feature/tsubasa` 分支。

## 导入和使用

在配置页从剪贴板导入、扫描二维码，或手动选择 Tsubasa。也可在原始链接订阅中按行提供节点。以下示例使用保留域名和虚构密码。

```text
tsubasa://example%2Bdemo@node.example:15300?ip=10.9.0.0%2F24&obfs=tls#Sample
```

支持 UDP、IPv4 隧道地址、FEC、TLS 前缀和 1–16 条路径。分享时可用 `paths` 和 `fec` 保留设置。网段形式的地址每次会随机选取一个主机地址，避免与网关冲突。多设备需要固定不同地址时，可在各自的配置里填写具体主机 CIDR。使用 URL 连接测试检查可用性。首次握手需要系统时间准确。

当前支持上述链接格式和 IPv4 隧道。尚未实现其他分支的 `import/v1`、FakeTCP、中继、额外入口或 Look。Tsubasa 需要直接连接服务器的 UDP 端口，不能把它的外层传输再交给其他节点（`detour`）。不支持的链式配置会报错，避免绕过指定代理。

## 接入方式

- `ConfigBuilder.kt` 将原有类型 2 的节点转换为 `type=tsubasa` 出站。网段只在生成运行配置时转换为主机地址，不改变用户保存的链接。其他节点继续使用原有构建逻辑。
- `libcore/box_include.go` 将 Tsubasa 与 Hysteria2 等协议注册在同一个出站注册表。`libcore/protocol/tsubasa` 直接使用 Tsubasa 的 relay 和 gVisor。没有独立子进程、本地 SOCKS5 中转或 UDP 端口映射。
- 首次使用时才启动会话。客户端通过 sing-box 的 DNS 路由解析服务器地址，UDP 套接字调用平台保护接口。初始连接限时 20 秒，网络接口变化后由下次请求重建连接。
- 支持流的服务端优先使用 TCP 流。其他 TCP 连接及 UDP 数据报通过虚拟 IPv4 网络栈传输。包模式下需要解析目标域名时，使用隧道内的 1.1.1.1。
- 日志跳过含 Tsubasa 的整份运行配置。分享链接、配置导出和备份中可能有明文密码。

## 构建与测试

保留上游构建流程，使用 Python 3.9+、JDK 17、Android SDK 35、Build Tools 36.0.0、NDK r28c 与 Go 1.27.5。先按 `buildScript/lib/core/get_source_env.sh` 准备同级目录的 sing-box 和 libneko 源码。需重新构建 libcore，旧版预编译内核不含该出站。使用上游脚本时按以下顺序执行。

```sh
./run lib core
(cd libcore && go test -mod=readonly ./protocol/tsubasa)
nkmr_minify=0 ./gradlew :app:assembleOssRelease
```

本次 Windows ARM64 目标构建使用 MatsuriDayo/gomobile 的 gobind 生成 Java 和 Go 绑定。Go 以 Android arm64、API 21、CGO、`-buildmode=c-shared` 和 `libcore/build.sh` 的七个标签构建 libgojni.so。HEV 和规则资源沿用上游同版 arm64 APK，原 APK 的 SHA-256 为 `339275abdffcdbd677867b8b7d3149881b204b3f9af67beb2d2dac854d4324bf`。Gradle 以 `nkmr_minify=0` 构建，签名在本机单独完成。

`outbound_test.go` 通过本机回环上的 Tsubasa 服务测试配置解码、握手、平台保护回调、TCP 和 UDP 收发、切换网络后的会话重建与取消连接。`buildScript/tsubasa/ProfileCheck.java` 检查导入、分享、运行配置及地址选择。实际 Android VPN、切网、分应用规则、扫码和后台恢复仍需实机验证。

### Android ARM64 兼容性

在 Android 15 官方 x86_64 镜像上，旧版在 golang.org/x/sys/cpu.getisar0 处触发 SIGILL。当读取 /proc/self/auxv 失败时，x/sys v0.50.0 仅按内核版本决定是否直接读取 ARM 寄存器，转译层可能不支持这些指令。native.4 对 Android ARM64 的这条备用路径使用 x/sys 自带的 /proc/cpuinfo 解析。能正常读取硬件能力的路径保持原样。

libcore/build.sh 调用 buildScript/tsubasa/android_build.py，在临时目录中复制并调整锁定版本的 x/sys，结束后清理。Go 安装目录和模块缓存中的源码保持原样。自行使用 gobind 时，在 libcore 目录运行以下命令。先生成 .build/native 中的绑定，并将输出写到临时目录以外。

~~~sh
python3 ../buildScript/tsubasa/android_build.py go build -mod=readonly -buildmode=c-shared -trimpath -ldflags='-s -w -extldflags=-Wl,--no-undefined' -tags='with_conntrack,with_gvisor,with_quic,with_wireguard,with_utls,with_clash_api,http2legacy' -o "$PWD/libgojni.so" ./.build/native
~~~

使用 Android 15 和 16 官方 Google APIs x86_64 镜像的 ARM64 转译功能验证了主界面连续冷启动、测试链接导入和系统 VPN。通过仅监听宿主机回环地址的测试服务，分别验证了 HTTP 响应和 UDP 回显。Android 16 上原版与 Plus 同时安装成功。以上测试未连接公网节点。Android 11 的旧版转译层运行原版和 Plus 时均在读取 MIDR_EL1 时退出，不能据此推断 ARM64 真机结果。

### 启动检查

Go 1.27 与当前锁定的 sing-box 搭配构建时需要 `http2legacy`，否则 V2Ray HTTP 和 XHTTP 使用的连接池函数可能无法解析，致使 Android 在启动时加载 libgojni.so 失败。构建时加入链接器参数 `-Wl,--no-undefined`，并对最终签名 APK 运行以下检查。

```sh
python buildScript/tsubasa/check_native.py --nm /path/to/llvm-nm /path/to/plus.apk
python buildScript/tsubasa/smoke_android.py --serial emulator-5584 --rounds 3 /path/to/plus.apk
```

第二项需要提前启动支持 arm64-v8a 的专用 Android 模拟器并指定其序列号。它会在模拟器上覆盖安装 Plus，Android 13 及以上会授予 Plus 通知权限，避免系统权限框遮挡主界面。每轮冷启动会检查 10 秒后应用进程和前台界面是否保持正常。此测试不连接 VPN，不读取手机数据。

## 许可

NekoBoxF 代码遵循上游 GPL 许可。原生版使用 [Tsubasa](https://github.com/AFK-in-RL/tsubasa/tree/v312.25)，其 PolyForm Noncommercial 1.0.0 许可和声明位于 `assets/licenses/tsubasa`。此版本仅供个人非商业测试。公开分发合并后的二进制前需核实许可兼容性。仓库不包含已签名的 APK、个人节点或个人签名密钥。

Required Notice: Copyright 2026 AFK-in-RL (https://github.com/AFK-in-RL)

# 开发与构建

## 获取源码

需要 **Go 1.27.5 或更高版本**。NSGo 通过 Go Modules 获取，版本固定为 [go.mod](../go.mod) 中的 **v0.6.0**，无需单独克隆框架。

macOS、Windows 和安卓共用 PCM 解码、混音和均衡器，通过 NSGo 的 `audio.NewOutput` 播放。共享解码器未覆盖的格式交给 NSGo `audio.Player`。安卓前台服务管理后台播放、音频焦点和系统媒体控制。木听风共用队列、歌词、下载缓存和会话恢复逻辑，通过本机范围读取把插件音频交给平台播放器。系统媒体控制和桌面歌词透明浮窗使用 NSGo 接口，Windows 托盘由项目维护。

```sh
git clone https://github.com/HengWh/woodwind-music.git
cd woodwind-music
go mod download
```

在项目根目录执行：

```sh
go run scripts/test-quiet.go  # 无窗口、无声音、隔离数据的检查与测试
go tool nsgo check           # 仅静态检查
go tool nsgo dev             # 开发运行，会打开应用窗口并支持热重载
```

需要联调相邻目录中的 NSGo 时，可执行 `go work init . ../nsgo`。`go.work` 和 `go.work.sum` 已忽略；设置 `GOWORK=off` 可恢复使用远程依赖。

## macOS 桌面构建

```sh
go tool nsgo build -target macos_arm64
```

应用与 DMG 产物分别位于 `dist/` 和 `dist/releases/`。发布命名由下文的 `scripts/prepare-release.py` 统一处理。图标使用 Apple Icon Composer 矢量包 `icon/AppIcon.icon`（通过 Xcode `actool` 编译为 `Assets.car` 与 `AppIcon.icns`，旧版 Xcode 回退到同目录 `icon/AppIcon.icns`）。

## Windows 桌面构建

```sh
go tool nsgo build -target windows_x64
go run scripts/package-windows.go
```

生成安装程序需要 **NSIS 3**，并确保 `makensis` 位于 PATH 中；便携版由第二条命令生成。发布文件位于 `dist/releases/`。

[Windows 工作流](../.github/workflows/windows.yml) 在 Windows runner 上执行测试、检查和打包，上传安装版与便携版产物，不会自动发布 GitHub Release。环境准备与验收清单见 [Windows 使用与验证](WINDOWS.md)。

## Android 移动端构建

Android 直接使用 NSGo 标准独立打包（通过 `nsgo.yaml` 开启 `android.media_playback` 与 `android.loopback_cleartext`，不再维护自有 Java 宿主和重打包脚本）：

```sh
go tool nsgo build -target android_arm64
```

详细说明见 [Android](../android/README.md)。

## 准备三平台发布

在具备上述平台构建工具的主机上执行：

```sh
go run scripts/test-quiet.go
go tool nsgo check -target macos_arm64,windows_x64,android_arm64
go tool nsgo build -target macos_arm64,windows_x64,android_arm64
go run scripts/package-windows.go
python3 scripts/prepare-release.py
```

最后一步统一下载文件名，校验 macOS 应用、Windows 便携包和 APK 的文件清单，确认只带入批准的资源和 NSGo 生成的第三方声明、macOS 隐私清单，并重新生成校验文件。发布时只上传 `dist/releases/` 中最终的四个安装/便携包及校验文件，可附带两个安装脚本；不要上传本机应用数据、插件目录、构建日志或签名私钥。

## 应用配置与数据

应用名称、ID、版本、图标和构建目标统一配置在 [nsgo.yaml](../nsgo.yaml)。当前目标为 `macos_arm64`、`windows_x64` 和 `android_arm64`，产品英文名称为 **Wood & Wind Music**，稳定应用 ID 为 `dev.oneo.nsgo.music`。

曲库、歌单、收藏、设置和播放会话保存在本机。macOS 默认目录为 `~/Library/Application Support/dev.oneo.nsgo.music`，Windows 为 `%APPDATA%\dev.oneo.nsgo.music`，安卓使用应用私有存储。桌面开发可通过 `WOOD_WIND_MUSIC_DATA_DIR` 指定独立目录。插件代码位于 `plugins/`，插件配置与登录存储位于 `plugin-data/<ID>/`。已存音乐和下载任务位于 `media/`，也能读取旧版 `songs/` 中的缓存。

<details>
<summary>更新应用与菜单栏图标</summary>

```sh
go run ./icon       # 从 icon/AppIcon.icon 与 AppIcon-dev.icon 导出 PNG、macOS 回退 ICNS 及 Android 自适应分层图标
go run ./icon/tray  # 生成菜单栏模板图标
```

正式矢量图标包位于 `icon/AppIcon.icon`（同步到 `assets/AppIcon.icon`），开发区分版位于 `icon/AppIcon-dev.icon`，均采用 4 层矢量 SVG 与 macOS Liquid Glass 分层材质，支持深浅外观、Clear 与 Tinted 模式；Android 自适应分层图标位于 `icon/android/`；早期确认的 PNG 原稿保留在 `assets/app-icon/source.png`，四季配色备选保存在 `assets/woodwind-icon-seasons/`。

</details>

## 测试与验证

日常回归统一使用以下入口，macOS 与 Windows 均可运行：

```sh
go run scripts/test-quiet.go
# 仅检查和测试相关目录；选项放在目录前
go run scripts/test-quiet.go -run 'TestPause|TestSeek' ./internal/player
```

入口先运行 `go tool nsgo check`，再运行无窗口的 NSGo 测试；使用 `woodwind_quiet` 构建标签，将系统音频输出替换为空输出，并关闭系统“正在播放”接入。每次创建独立的临时应用数据目录，结束后清理；构建缓存保存在当前 checkout 的 `.nsgo/quiet-go-cache/`。不使用本机 `go.work`，并移除继承的原生测试、截图及个人数据目录开关。它不接受平台目标、设备或其他透传参数。原始 `go tool nsgo test` 只保证默认无窗口，不能代替这个无声音、隔离数据的入口。Windows CI 使用同一入口。

Windows CI 并行执行 Windows x64 静态检查和静音测试。全量测试通过后，测试任务会再运行三轮异步回归，覆盖封面与主题文件、插件设置、导航与封面墙、首页缓存、私人 FM 和连续播放。每轮使用独立进程和临时数据目录，任一轮失败即停止。可在仓库根目录使用 Bash 或 Git Bash 复现这三轮检查。

```sh
bash scripts/test-stability.sh
```

两个任务都通过后才开始打包。测试失败时，在该次 Actions 运行的 Artifacts 中下载 `windows-test-logs`，其中包含已运行的全量和回归测试日志，保留七天。

功能开发和修复在各自的任务 worktree 进行，`main` 用于集成。开发助手的授权、静默验证和串行集成流程见 [AGENTS.md](../AGENTS.md)。

现有测试覆盖本地导入、格式与播放、队列和会话恢复、歌词、桌面与手机布局、设置、插件宿主，以及安卓媒体协议和构建逻辑。

真实系统集成与设备行为需要另行验收，自动化测试通过不等于所有平台均已完成真机验证。

## 更新文档截图

从项目根目录手动运行以下可选截图测试。测试使用临时本地曲库、静音 WAV、自制封面和示例歌词，输出位于 `.nsgo/test/screenshots/<平台>/`。Android 截图需要已解锁并启用 ADB 的手机。

```sh
GOFLAGS=-tags=woodwind_quiet go tool nsgo test -target macos -env WOOD_WIND_SHOTS=1 -run '^TestShots$/^desktop$'
GOFLAGS=-tags=woodwind_quiet go tool nsgo test -target android -env WOOD_WIND_SHOTS=1 -run '^TestShots$/^phone$'
```

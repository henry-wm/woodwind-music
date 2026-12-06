# 当前应用图标

正式 macOS 应用图标为 4 层纯矢量 Apple Icon Composer 包 [`../../icon/AppIcon.icon`](../../icon/AppIcon.icon)（`headphones.svg`、`cushions.svg`、`pine.svg`、`leaves.svg` 与 `icon.json`），采用木听风朱砂枫红渐变与分级 Liquid Glass 材质，完整支持 macOS 浅色、深色、Clear 及 Tinted 模式；`nsgo dev` 使用独立的暖象牙底区分版 [`../../icon/AppIcon-dev.icon`](../../icon/AppIcon-dev.icon)。

Android 端使用 [`../../icon/android/`](../../icon/android/) 下的 432×432 xxxhdpi 自适应图标三层（`background.png`、`foreground.png`、`monochrome.png`），支持各种启动器裁切形状与 Material You 单色主题图标。

`source.png` 为此前用户确认的红色渐变、纯白耳机、松树及两片飘叶参考稿，原样保留自 `../woodwind-icon-red-silhouette-approved/woodwind-red-silhouette-approved.png`。

在项目根目录执行 `go run ./icon`，会通过 Xcode Icon Composer 的 `ictool` 从矢量 `.icon` 包导出 1024px PNG（`resources/icon.png`、`resources/icon-dev.png`、`assets/Icon.png`）、macOS HIG 824×824 安全网格回退 ICNS（`resources/icon.icns`、`icon/AppIcon.icns`、`icon/AppIcon-dev.icns`）以及 Android 自适应分层图标；执行 `go run ./icon/tray` 更新与主图标曲线统一的 macOS 菜单栏模板图标。

四季配色素材完整保留在 `../woodwind-icon-seasons/`，目前不参与正式图标打包。

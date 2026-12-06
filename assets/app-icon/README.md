# 当前应用图标

正式 macOS 应用图标已升级为纯矢量 Apple Icon Composer 包 [`../../icon/AppIcon.icon`](../../icon/AppIcon.icon)（包含分层 `headphones.svg`、`pine.svg`、`leaves.svg` 与 `icon.json`，支持 macOS Liquid Glass 材质、深浅外观、Clear 及 Tinted 模式）。

`source.png` 为此前用户确认的红色渐变、纯白耳机、松树及两片飘叶参考稿，原样保留自 `../woodwind-icon-red-silhouette-approved/woodwind-red-silhouette-approved.png`。

在项目根目录执行 `go run ./icon`，会通过 Xcode Icon Composer 的 `ictool` 从 `icon/AppIcon.icon` 导出 1024px PNG（`resources/icon.png`、`resources/icon-dev.png`、`assets/Icon.png`），并按 macOS HIG 824×824 安全网格与柔和投影生成回退 ICNS（`resources/icon.icns`、`icon/AppIcon.icns`）。

四季配色素材完整保留在 `../woodwind-icon-seasons/`，目前不参与正式图标打包。

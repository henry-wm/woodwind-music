# 四季主题背景图资源说明

本目录包含木听风音乐内置的 16 张四季皮肤背景图，通过 `go:embed` 打包进应用，桌面端与移动端共用同一套资源。

## 文件命名与尺寸规范

格式：`<season>_<mode>_<orientation>.jpg`

- `season`：`spring`（春） / `summer`（夏） / `autumn`（秋） / `winter`（冬）
- `mode`：`light`（浅色昼景） / `dark`（深色夜景）
- `orientation`：
  - `wide`：桌面横屏构图（`1536×1024`，比例 `3:2`）
  - `tall`：移动竖屏构图（`899×1750`，比例约 `9:17.5`）

## 源素材与替换

高清 PNG 源图存放在仓库 `assets/woodwind-season-backgrounds/`（按 `desktop-light/`、`desktop-dark/`、`mobile-light/`、`mobile-dark/` 分类）。本目录中的 `.jpg` 为对应的 Q88 嵌入版本（16 张合计约 1 MB），以平衡画质与安装包体积。

如需替换背景图，直接替换对应文件名的 `.jpg` 并重新构建即可。

# 四季主题背景图资源说明

本目录包含木听风音乐内置的 16 张四季皮肤背景图，通过 `go:embed` 打包进应用，桌面端与移动端共用同一套资源。

## 文件命名与尺寸规范

格式：`<season>_<mode>_<orientation>.jpg`

- `season`：`spring`（春） / `summer`（夏） / `autumn`（秋） / `winter`（冬）
- `mode`：`light`（浅色昼景） / `dark`（深色夜景）
- `orientation`：
  - `wide`：桌面横屏构图（比例 `3:2`，秋季浅色为 `3840×2560`，其余为 `1536×1024`）
  - `tall`：移动竖屏构图（`899×1750`，比例约 `9:17.5`）

## 源素材与替换

高清 PNG 源图存放在仓库 `assets/woodwind-season-backgrounds/`（按 `desktop-light/`、`desktop-dark/`、`mobile-light/`、`mobile-dark/` 分类）。本目录中的 `.jpg` 为对应的压缩嵌入版本。秋季浅色横图使用 Real-ESRGAN 的 `realesr-animevideov3-x3` 模型从原始 PNG 超分，再以 Lanczos 缩至 `3840×2560` 并压缩为 Q92 JPEG。其余图片为 Q88 JPEG。

如需替换背景图，直接替换对应文件名的 `.jpg` 并重新构建即可。

## 桌面秋季图层

`autumn/` 中的 JPG 只保留天空和远山。macOS 和 Windows 按窗口方向选择横图或竖图并等比铺满，再在右上角绘制同一明暗模式的透明 PNG 枝叶。枝叶用 ImageGen 参照原构图制作，素材宽 704 像素，显示宽 176 点。Android 使用本目录中带枝叶的完整背景。

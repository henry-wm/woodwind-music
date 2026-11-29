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

## 桌面四季背景

桌面版使用各季子目录中的横图。春、夏、冬的明暗横图和秋季浅色横图为 `3840×2560`，从原始 PNG 用 Real-ESRGAN 超分后压缩为 JPEG。

- `spring/` 和 `autumn/` 中的 JPG 保留天空和远山。两季各用一张由 ImageGen 参照原图生成的透明 PNG 枝叶，明暗模式共用。素材宽 704 像素，以 176 点的宽度固定在窗口右上角。
- 夏季右上角用同一轮廓的白金色日轮和暖橘色日轮，对应浅色和深色模式。冬季右上角用明暗共用的透明冰晶 PNG，由 ImageGen 生成。
- 夏季的云保留在海平线附近，冬季的松树保留在雪坡上。桌面横图裁切时对齐右下角，竖图裁切时优先保留右侧。

浅色冬季会提亮冰晶并减弱蓝色。设置页使用各季的 `preview_*.jpg` 缩略图，并叠加对应的前景。

Android 按窗口方向选择本目录中的完整背景。

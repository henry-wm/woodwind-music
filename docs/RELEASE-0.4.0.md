# 木听风音乐 0.4.0

0.4.0 更新了手机发现页和底部播放器，并改进曲库排序和连续播放。

## 这一版的变化

- 手机「发现」重新组织了推荐、最近播放和专辑。轻点底部播放圆盘可打开全屏播放页，长按可播放或暂停。
- 歌曲列表可以独立选择排序。已有手动排序的歌单保留原顺序，播放按当前列表顺序进行。拼音索引可用于较长的歌曲列表。
- 三平台的 10 段均衡器现在使用同一份设置。升级时优先保留旧版默认配置，旧设备使用同一配置时沿用该配置，存在不同配置时恢复为平直。
- 修复部分歌曲在末尾停住、音频请求取消后未恢复，以及播放页封面闪烁的问题。
- 更新 macOS 分层图标和 Android 自适应图标。应用框架升级到 NSGo v0.5.0。

## 下载与升级

| 平台 | 文件 |
| --- | --- |
| macOS Apple Silicon | wood-wind-music-0.4.0-macos-arm64.dmg |
| Windows 10 / 11 x64 安装版 | wood-wind-music-0.4.0-windows-x64-setup.exe |
| Windows 10 / 11 x64 便携版 | wood-wind-music-0.4.0-windows-x64-portable.zip |
| Android 9+ arm64 | wood-wind-music-0.4.0-android-arm64.apk |

每个包都附带 SHA-256 校验文件。桌面升级前请退出应用。Android 保持原应用 ID 和签名，版本码升至 400，直接覆盖安装可保留本机数据。Windows 继续标为实验性支持。macOS 采用临时签名，Windows 程序未做代码签名。

本轮安静回归 364 项通过，三平台静态检查及安装包审计通过。Android 已在荣耀 GT 上从 0.3.0 覆盖升级并冷启动。Windows 完整真机验证仍待完成。

[GitHub Releases](https://github.com/HengWh/woodwind-music/releases) · [源码构建和验证](DEVELOPMENT.md)

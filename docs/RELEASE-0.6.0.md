# 木听风音乐 0.6.0

0.6.0 新增变速不变调的倍速播放、统一歌曲列表排序与拼音倒序、重构手机播放页工具菜单与轻点切换歌词交互，并提升离线缓存、插件卸载与异步回归稳定性。

## 这一版的变化

- 倍速播放改为基于 WSOLA 的变速不变调处理，并将倍速作用域限定在当前曲目，切歌后自动恢复常速。
- 统一桌面与手机歌曲列表的排序选项，新增拼音倒序排序，并修复排序菜单选中高亮与触发位置问题。
- 手机正在播放页将倍速、均衡器、定时停止等工具操作收拢到统一菜单，支持轻点歌词区域切换封面与同步歌词显示。
- 桌面正在播放页的歌词和队列面板移除底部冗余音量滑块，界面更简洁。
- 串行化封面文件清理并在 Windows CI 增加多轮异步稳定性回归门禁；修复预取缓存落盘时无标题曲目丢失曲目标识的问题，以及卸载插件时跨线程访问界面状态与系统废纸篓接口的竞态问题。

## 下载与升级

| 平台 | 文件 |
| --- | --- |
| macOS Apple Silicon | wood-wind-music-0.6.0-macos-arm64.dmg |
| Windows 10 / 11 x64 安装版 | wood-wind-music-0.6.0-windows-x64-setup.exe |
| Windows 10 / 11 x64 便携版 | wood-wind-music-0.6.0-windows-x64-portable.zip |
| Android 9+ arm64 | wood-wind-music-0.6.0-android-arm64.apk |

每个包都附带 SHA-256 校验文件。桌面升级前请退出应用。Android 保持原应用 ID 和签名，版本码升至 600，直接覆盖安装可保留本机数据。Windows 继续标为实验性支持。macOS 采用临时签名，Windows 程序未做代码签名。

本轮安静回归 412 项通过，3 轮异步稳定性回归、三平台静态检查、Windows CI 及安装包审计通过。macOS 与移动端已真机验证，Windows 完整真机验证仍待人工验收。

[GitHub Releases](https://github.com/HengWh/woodwind-music/releases) · [源码构建和验证](DEVELOPMENT.md)

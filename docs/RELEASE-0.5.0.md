# 木听风音乐 0.5.0

0.5.0 新增可编辑播放队列与智能随机、扩展均衡器预设和跨音源本机播放历史，同时精简了手机界面并升级到 NSGo v0.6.0。

## 这一版的变化

- 播放队列支持拖动排序、移除、清空以及保存为本地歌单，并加入尽量避开同歌手和同专辑连续播放的智能随机。
- 10 段均衡器改为带图标卡片的扩展预设选择，桌面与手机界面同步更新；下拉菜单改为不透明表面并在触发按钮下方展开。
- 本机记录各音乐源的最近播放，并在桌面和手机的「最近播放」中合并展示在线音源的账号播放历史。
- 精简手机「发现」「音乐库」与底部导航交互，优化缓冲和暂停恢复时的封面挂载稳定性；桌面侧栏移除每日推荐，macOS 音源选择器对齐窗口控制按钮。
- 插件设置改为提供插件市场链接，不再预置推荐插件列表；移除酷狗音乐云音源；修复设置输入框在异步保存和状态刷新时的输入稳定性问题。
- 应用框架升级到 NSGo v0.6.0，保留木听风自有的压缩音频解码与 PCM 音效链路，并修复 Android PCM 输出死锁、本地入口显示及封面/列表闪烁问题。

## 下载与升级

| 平台 | 文件 |
| --- | --- |
| macOS Apple Silicon | wood-wind-music-0.5.0-macos-arm64.dmg |
| Windows 10 / 11 x64 安装版 | wood-wind-music-0.5.0-windows-x64-setup.exe |
| Windows 10 / 11 x64 便携版 | wood-wind-music-0.5.0-windows-x64-portable.zip |
| Android 9+ arm64 | wood-wind-music-0.5.0-android-arm64.apk |

每个包都附带 SHA-256 校验文件。桌面升级前请退出应用。Android 保持原应用 ID 和签名，版本码升至 500，直接覆盖安装可保留本机数据。Windows 继续标为实验性支持。macOS 采用临时签名，Windows 程序未做代码签名。

本轮安静回归 399 项通过，三平台静态检查、Windows CI 及安装包审计通过。macOS、Android 覆盖升级与 Windows 完整真机验证仍待人工验收。

[GitHub Releases](https://github.com/HengWh/woodwind-music/releases) · [源码构建和验证](DEVELOPMENT.md)

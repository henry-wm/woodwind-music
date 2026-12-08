<p align="center">
  <img src="resources/icon.png" alt="木听风音乐图标" width="112" />
</p>

<h1 align="center">木听风音乐 · Wood &amp; Wind Music</h1>

木听风音乐是一款面向 macOS、Windows 和 Android 的本地音乐播放器。选一个文件夹，就能浏览专辑和歌手、整理歌单，在播放时看封面和同步歌词。曲库、歌单和播放记录保存在本机。

[下载安装](#下载安装) · [界面预览](#界面预览) · [0.4.0 更新说明](docs/RELEASE-0.4.0.md) · [从源码构建](docs/DEVELOPMENT.md)

## 下载安装

到 [GitHub Releases](https://github.com/HengWh/woodwind-music/releases/latest) 选择对应平台的安装包。每个包都附带 SHA-256 校验文件。

| 平台 | 安装方式 |
| --- | --- |
| macOS Apple Silicon | 打开 DMG，将「木听风音乐」拖入「应用程序」 |
| Windows 10 / 11 x64 | 运行安装程序，或解压便携版后启动。Windows 支持仍处于实验阶段 |
| Android 9+ arm64 | 打开 APK 按系统提示安装。已有用户直接覆盖安装可保留本机数据 |

## 界面预览

macOS 和 Android 真机截图均使用本地示例曲库，封面和歌词为本项目制作。

![macOS 本地音乐首页](docs/home.png)

<table>
  <tr><th>发现</th><th>正在播放</th><th>同步歌词</th></tr>
  <tr>
    <td><img src="docs/android-home.png" width="235" alt="手机发现页，显示本地封面和底部播放圆盘" /></td>
    <td><img src="docs/android-player.png" width="235" alt="手机正在播放页，显示封面和播放控制" /></td>
    <td><img src="docs/android-lyrics.png" width="235" alt="手机歌词页，突出显示当前歌词" /></td>
  </tr>
</table>

## 开始使用

1. 桌面点击「添加文件夹」，手机切到本地音源，在「发现」页点击右上角的文件夹图标，选择已有音乐目录。Android 使用系统目录授权，直接读取原文件。
2. 从歌曲、专辑或歌手页开始播放。可以用拼音搜索中文歌曲，也可以为歌单选择排序。
3. 手机轻点底部播放圆盘打开封面和歌词，长按可播放或暂停。桌面点击播放条封面展开播放页。

「播放选项」提供队列、倍速、定时停止、10 段均衡器和交叉淡入淡出。Android 支持后台和锁屏播放，桌面端支持系统媒体控制和桌面歌词。

想接入更多音乐源，可在「设置 → 插件」自行安装兼容插件，并把支持下载的歌曲保留离线。[插件说明](docs/PLUGINS.md) · [已存音乐](docs/OFFLINE-MUSIC.md)

## 更多资料

[Android 使用说明](docs/ANDROID-MOBILE-UI.md) · [Windows 使用说明](docs/WINDOWS.md) · [构建与测试](docs/DEVELOPMENT.md) · [历史版本](https://github.com/HengWh/woodwind-music/releases)

木听风音乐基于 [MyGo Music](https://github.com/egoist/mygo-music) 的界面与核心实现，使用 [NSGo](https://github.com/nsgo-dev/nsgo) 构建。项目以 [AGPL-3.0](LICENSE) 发布，第三方署名见 [NOTICE](NOTICE)。

# 0.3.0 发布验证

验证日期为 2026-12-01。发布包在 macOS Apple Silicon 上使用 Go 1.27.3 和 `go.mod` 固定的 NSGo v0.3.0 构建。三端显示版本均为 `0.3.0`，Android 版本码和 macOS 构建号为 `300`。

| 项目 | 结果 |
| --- | --- |
| 安静回归 | 完整复跑 349 项通过、0 项失败、10 项跳过 |
| macOS、Windows、Android 静态检查 | 全部通过 |
| macOS arm64 DMG | 镜像校验、镜像内应用签名、应用 ID 和版本核验通过。本轮本机运行验收由维护者确认通过 |
| Windows x64 安装版与便携版 | 交叉构建、NSIS 打包、便携 ZIP 完整性及内容白名单检查通过。继续标为实验性支持，真机测试本轮跳过 |
| Android arm64 APK | v3 签名、16 KiB 对齐、应用 ID、版本码以及签名与 0.2.0 一致性校验通过 |
| 发布包内容 | APK、macOS 应用、Windows 便携包通过 `scripts/prepare-release.py` 白名单检查。四包 SHA-256 校验通过 |

## Android 真机播放验证

荣耀 GT（Android 16）使用功能提交 `06645c7` 构建的测试 APK（版本号 `0.2.0`、版本码 `200`），验证同签名覆盖安装、冷启动、系统文件夹授权和中文文件名 WAV 直读。实际播放、拖动进度与自动切歌通过，连续切歌复用同一条 Android 音轨。

回到桌面与熄屏后，系统诊断确认音频轨道保持活跃。熄屏期间的两次采样间推进 305,280 帧，约 6.4 秒。系统媒体命令可在熄屏时暂停和恢复，暂停后释放播放唤醒锁。蓝牙切换、来电中断与实际听感仍待人工验收。

## 发布包 SHA-256

| 文件 | SHA-256 |
| --- | --- |
| `wood-wind-music-0.3.0-macos-arm64.dmg` | `5ee5d3f0073a39125b38cf3dcf9d7f15e77e764fad37bd31d9dcebc1694865db` |
| `wood-wind-music-0.3.0-windows-x64-setup.exe` | `567092fc208e0827984871e031d7ca14a26556912ce2932f762448dfa07d0178` |
| `wood-wind-music-0.3.0-windows-x64-portable.zip` | `62a6719249011e7caec709ed66ed7490f2e783a520dbddf1386607221ee570e0` |
| `wood-wind-music-0.3.0-android-arm64.apk` | `08ad3cce4e6f79beaf3b0f83466025f8eab72b5218576b349d03f5e25e44fc20` |

<p align="center">
  <img src="assets/icon.png" width="96" height="96" alt="NeatMedia Icon" />
</p>

<h1 align="center">NeatMedia</h1>

<p align="center">
  轻量、顺手的电影与剧集刮削整理工具 —— 献给觉得 tinyMediaManager 太复杂的你
</p>

---

## 为什么做 NeatMedia？

如果你只需要把下载好的电影和剧集**刮削出海报与简介、按习惯重命名、整洁地移进媒体库**，交给 Jellyfin / Emby / Kodi / Infuse 播放，那么传统媒体管理工具上百个配置项和繁杂菜单往往让人望而却步。

**NeatMedia 只保留你每天真正会用到的核心流程**，开箱即用、界面清爽，同时支持 **Windows 桌面端、macOS 桌面端** 和 **NAS (Docker) 网页端**。

---

## 核心功能

- **电影与剧集分开整理**
  各自独立的源目录、目标媒体目录和命名规则，识别更准，界面更清爽。
- **清晰可控的三步工作流**
  1. **匹配刮削**：自动识别片名与季/集号，生成兼容 Jellyfin / Emby / Kodi / Infuse 的 `.nfo` 文件，并下载海报、背景图、剧集季海报与单集剧照（缺少单集图时自动用背景图兜底）。
  2. **重命名**：按你的自定义模板规范重命名视频和文件夹，并同步重命名伴随的 `.nfo` 与图片。
  3. **移动入库**：整包移入目标媒体库，支持跨盘安全移动；目标已有同名文件默认**跳过并提示**，移动后自动清理源目录遗留的空文件夹。
- **优先读取本地 NFO**
  目录里已有 `.nfo` 和图片时直接读取展示，无需重复联网；重新刮削后可一键覆盖更新。
- **TMDB 主力 + 豆瓣兜底**
  默认使用 TMDB 获取高清海报与完整分集信息；遇到国产老片或冷门剧集，可在手动搜索窗口一键切换到**豆瓣**补全中文资料。
- **所见即所得的细节微调**
  支持手动重新匹配、在线更换海报/背景图、直接编辑影片元数据与分集标题，改动前可直观对比旧路径与新路径。
- **灵活的自定义命名模板**
  支持片名、原标题、年份、季/集号、单集标题、分辨率、视频编码、音频编码、HDR、片源等变量，设置页提供实时预览。
- **内置网络代理 & 三套主题**
  支持 HTTP / SOCKS5 代理配置与一键测速；内置**暗夜、浅色、石板**三套主题自由切换。

---

## 快速开始

### 方式一：NAS / Docker 部署（推荐）

只需挂载一个**下载总目录**和一个**媒体总目录**，电影和剧集的子目录直接在网页界面里选择即可：

```yaml
services:
  neatmedia:
    image: ghcr.io/ncare/neatmedia:latest
    container_name: neatmedia
    restart: unless-stopped
    ports:
      - "8090:8090"
    environment:
      - TZ=Asia/Shanghai
      - NEATMEDIA_CONFIG_DIR=/config
    volumes:
      - ./config:/config
      - /volume1/Download:/downloads
      - /volume1/Media:/media
```

启动容器后，浏览器打开 `http://<你的NAS地址>:8090` 即可使用。

### 方式二：Windows / macOS 桌面客户端

前往仓库的 **Actions** 或 **Releases** 页面下载对应系统的客户端（仅约 10MB，无需安装任何运行环境），双击打开即可使用。

---

## 初次使用 3 步配置

1. 打开左侧 **「设置与模板」**，填入你的 **TMDB API Key**（如网络需要，可顺手配置代理并点击「测试连接」）。
2. 选择好电影/剧集的**源目录**和**目标媒体目录**，按需微调命名模板并保存。
3. 回到 **「电影整理」** 或 **「剧集整理」** → 点击 **「扫描目录」** → 依次点击 **`1. 匹配刮削` → `2. 重命名` → `3. 移动入库`** 即可完成整理。

---

## 常用命名模板示例

- **电影默认**：`{title} ({year})/{title} ({year}).{ext}`
  > 示例：`星际穿越 (2014)/星际穿越 (2014).mkv`
- **电影带规格**：`{title} ({year})/{title} - {original_title} [{resolution}] [{video_codec}] [{audio_codec}].{ext}`
  > 示例：`星际穿越 (2014)/星际穿越 - Interstellar [2160p] [HEVC] [TrueHD Atmos].mkv`
- **剧集默认**：`{title} ({year})/Season {season:02d}/{title} S{season:02d}E{episode:02d} - {episode_title}.{ext}`
  > 示例：`人生切割术 (2022)/Season 01/人生切割术 S01E01 - 关于地狱的好消息.mkv`

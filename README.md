# NeatMedia

轻量、简洁、开箱即用的电影与剧集刮削整理工作台（tinyMediaManager 的极简替代方案）。

## 核心特性

- **电影与剧集分离工作台**：独立的电影源/目标目录、剧集源/目标目录，大幅提高识别准确率。
- **清晰三步工作流**：
  1. **匹配刮削**：自动/手动匹配 TMDB，写入兼容 Jellyfin / Emby / Kodi / Infuse 的 `.nfo`，并下载海报（`poster.jpg`）、背景图（`fanart.jpg`）、剧集季海报（`seasonXX-poster.jpg`）与单集剧照（`-thumb.jpg`）。
  2. **重命名**：按自定义命名模板规范命名视频及目录，并自动同步重命名伴随的 `.nfo` 和图片。
  3. **移动入库**：整包移动到目标媒体目录（跨盘符安全移动、目标冲突默认跳过并提示、自动清理源目录遗留空文件夹）。
- **内置网络代理**：支持 HTTP / SOCKS5 代理配置与一键连通性测试，海报/演员头像/单集剧照均自动走后端代理加载。
- **一套代码，三端原生体验**：
  - **Windows / macOS 原生客户端**：基于纯 Go `mygo`（无 CGO），调用系统 WebView2 / WKWebView 与原生文件夹选择框。
  - **NAS / Docker Web 版**：单二进制内嵌前端，Alpine 镜像约 ~25MB，支持 `amd64` + `arm64`，内置服务器目录浏览器。

---

## 通过 GitHub Actions 自动构建镜像并部署到 NAS

1. **推送代码到 GitHub**（默认分支为 `main`）：
   ```powershell
   git init
   git branch -M main
   git add .
   git commit -m "init neatmedia"
   git remote add origin https://github.com/<你的GitHub用户名>/<仓库名>.git
   git push -u origin main
   ```
2. **等待 Actions 完成**：
   - 打开 GitHub 仓库的 **Actions** 页面，等待 `Build & Publish` 中的 **Build & Push Docker Image (GHCR)** 运行完成（通常 1 分钟左右）。
   - 镜像会自动推送到：`ghcr.io/<你的GitHub用户名>/<仓库名>:latest`（同时支持 `linux/amd64` 和 `linux/arm64`）。
   - *(提示：如果仓库是 Private 私有仓库，NAS 拉取前可在 GitHub 右上角 Packages 里把该镜像设为 Public，或者在 NAS 上 `docker login ghcr.io` 登录一次即可。)*
3. **在 NAS 上部署**：
   - 复制 [docker-compose.yml](docker-compose.yml)，把 `image:` 里的用户名和仓库名改成你的（**注意必须全小写**），并把左侧挂载路径改成你的 NAS 实际路径。
   - 运行 `docker compose up -d`（或在群晖 Container Manager / 飞牛 / Unraid / 极空间里导入该 compose）。
   - 浏览器打开 `http://<NAS-IP>:8090` 即可使用。

---

## 本地编译桌面客户端

### Windows 原生桌面客户端
```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o NeatMedia.exe ./cmd/desktop
```

### macOS 原生桌面客户端（支持跨平台交叉编译）
```powershell
$env:CGO_ENABLED = "0"
$env:GOOS = "darwin"
$env:GOARCH = "arm64" # Apple Silicon；Intel Mac 用 amd64
go build -trimpath -ldflags="-s -w" -o NeatMedia-mac-arm64 ./cmd/desktop
```

## 命名模板变量

- **电影模板默认**：`{title} ({year})/{title} ({year}).{ext}`
- **剧集模板默认**：`{title} ({year})/Season {season:02d}/{title} S{season:02d}E{episode:02d} - {episode_title}.{ext}`
- 支持变量：`{title}`、`{original_title}`、`{year}`、`{tmdb_id}`、`{season}`、`{season:02d}`、`{episode}`、`{episode:02d}`、`{episode_title}`、`{ext}`

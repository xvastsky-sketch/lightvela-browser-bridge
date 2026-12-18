# LightVela Browser Bridge

让 LightVela 的 Bot 像 Muse 插件一样操作你的 Chrome。
无需域名、无需服务器：一个 exe + 一个 Chrome 插件，最少设置。

结构：LightVela Bot（技能）-> Cloudflare 免费隧道 -> 本地 exe 中转 -> Chrome 插件 -> 浏览器

## 快速开始（3 步）
1. 双击 `LightVelaBridge.exe`
   - 首次运行自动生成强 Token（存 bridge-config.json），自动下载 cloudflared 并开免费隧道
   - 隧道通后自动生成 `lightvela-skill-ready.md`（地址+Token 已填好）
2. Chrome 打开 chrome://extensions -> 开发者模式 -> 加载已解压的扩展程序 -> 选 `extension` 文件夹
   - 点插件图标，侧边栏「设置」里填 exe 窗口显示的 Token，保存并连接
   - 侧边栏「对话」页可直接和 Bot 聊天
3. 把 `lightvela-skill-ready.md` 内容发给你的 LightVela Bot，让它创建技能
   - 然后对它说：「用 browser-bridge 看看我打开了哪些标签页」

## 说明
- 免费隧道地址每次重启 exe 会变，技能文件会重新生成，重新发给 Bot 更新即可。
  有自己域名可改用 Cloudflare 命名隧道固定地址。
- Token 等于浏览器遥控器，不要外泄；技能文件含 Token，不要公开分享。
- 插件侧边栏可设域名黑名单（默认 bank/pay/alipay/wechat/wallet），命中拒绝操作。
- 插件用 debugger 权限，只能开发者模式自装，上不了 Chrome 商店。

## 工具接口
POST {隧道地址}/cmd，Header X-Token，Body {"action":"...","params":{}}
动作：tabs.list/open/close/activate、navigate、snapshot、click、type、scroll、screenshot、wait

## 从源码构建 exe
cd exe && GOOS=windows GOARCH=amd64 go build -o ../LightVelaBridge.exe .

## License
MIT

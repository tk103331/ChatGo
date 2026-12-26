# ChatGo Browser Relay 扩展

让 ChatGo 通过本机中继在**自己的 tab 组**里操作你已登录的 Chrome/Edge/Brave。

## 使用步骤

1. 在 `~/.chatgo/config.yaml` 启用中继：

   ```yaml
   browser_relay:
     enabled: true
     listen: "127.0.0.1:8423"
     token: ""            # 留空则每次启动随机生成
   ```

   重启 ChatGo。启动日志会打印 relay 地址和 token，也会写入
   `~/.chatgo/browser-relay.json`。

2. Chrome 打开 `chrome://extensions`，开启「开发者模式」，点击「加载已解压的扩展程序」，
   选择本目录 `browser-extension/`。
3. 打开扩展的「选项」，填入 `ws://127.0.0.1:8423/browser/ws` 和对应 token，保存。
4. 在 ChatGo 中启用内置工具「浏览器扩展（browser）」，或使用命令行：

   ```bash
   chatgo browser status
   chatgo browser open https://github.com/notifications
   chatgo browser snapshot
   chatgo browser click e12
   chatgo browser type e14 "hello" --enter
   chatgo browser screenshot
   ```

安全说明：扩展只在 ChatGo 专属 tab 组内创建标签页；token 只保存在本机扩展存储和
`~/.chatgo/browser-relay.json`。中继默认只监听 `127.0.0.1`。

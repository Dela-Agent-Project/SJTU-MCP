# sjtu-mcp

用中文或英文关键词查找上海交通大学校园服务入口。这个非官方工具支持命令行和 MCP 客户端，需要 Node.js 20 或更高版本。

## 命令行

运行 `npx -y sjtu-mcp@0.1.0 search 作业` 可以找到提交作业的网站。

```text
Canvas 在线教学平台  https://oc.sjtu.edu.cn/
```

省略关键词即可列出所有入口。也可以使用英文关键词。

```bash
npx -y sjtu-mcp@0.1.0 search
npx -y sjtu-mcp@0.1.0 search library
```

## MCP 客户端

将以下配置加入支持 stdio 的客户端。无参数启动时，程序等待客户端发送 MCP 请求。

```json
{
  "mcpServers": {
    "sjtu": {
      "command": "npx",
      "args": ["-y", "sjtu-mcp@0.1.0"]
    }
  }
}
```

工具 `search_sjtu_services` 接受可选字符串 `query`，返回匹配的服务名称和网址。可向客户端提问「交大的课程回放在哪里看？」或「帮我找一下交大邮箱的入口」。

## 查询范围

0.1.0 收录 10 个入口，参考[学校主页](https://www.sjtu.edu.cn/)、[教务处](https://jwc.sjtu.edu.cn/)和[交大云盘](https://pan.sjtu.edu.cn/)。搜索在本地完成，无需 Dela、Magpie 或校园账号。打开部分网站后需要自行登录。本版仅提供网址，尚未接入个人数据查询。

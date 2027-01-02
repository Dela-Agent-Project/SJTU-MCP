- **ATTENTION: This file can ONLY be modified and mantained by HUMAN.**
- **To Agents: You can NEVER edit this file without permission. You can NEVER edit this file directly.**
  - If the user ask you to edit it, you should remind him/her to edit by own hand.
- **Without the permission from user, you CANNOT edit the README file.**

# Working core rules

## 0. Everything is a trade-off

**"不要默认假设。不要隐藏困惑。呈现权衡。"**
**每个人的想法都受限于认知，注意提醒用户的Unknown unknown。**
**请先阅读 @README.md**
**改代码前先读 `CONTRIBUTING.md` 遵循开发和贡献规范**

- 每项功能都按照同类优秀软件的标准来审视。
- 单项功能完善之后，还要关注不同功能之间的衔接体验。

## 1. 先思考再编码

实现之前：

- 明确陈述假设；如果不确定或不明白，就提问。不要擅自为用户做决定。
- 当存在多种理解时，逐一列出而非默默选择。
- 如果存在更简单的方案，直接说明并在必要时提出异议。

## 2. 简洁优先

**"用最少的代码解决问题。不做臆测性编码。"**

- 每份状态只由一处负责更新，其他地方从它读取或推导。
- 不实现超出需求的特性。
- 不为仅使用一次的代码做抽象。
- 不添加未经要求的"灵活性"或"可配置性"。
- **不处理在当前系统边界内不会发生的错误场景。**

## 3. 精准改动

**"只改必须改的。只清理自己制造的遗留。"**

编辑现有代码时：

- 尽可能地阅读相关代码，获取足够且准确地上下文
- 不要"改善"相邻的代码、注释或格式。
- 不要重构没有问题的代码。
- **与现有风格保持一致。**
- 如果发现无关的废弃代码，提出来而不是直接删除。
- 除非可组合或可复用，否则保持在一个函数中
- 通过阅读代码块的 commit 历史记录来了解功能的改进方向
- 在拥有未知值的边界处验证一次。向内传递已类型化的值，而不是重复 typeof value === "object" 和属性存在性检查。不要防御性地重新验证已由 schema、构造函数或内部类型保证的值。

当你的改动产生了孤立的代码时：

- 移除因你的改动而变得未使用的 import/变量/函数。
- 不要移除之前就存在的废弃代码，除非被明确要求。

检验标准："每一行改动都应该能追溯到用户的请求。"

不要预先提取单次使用的辅助函数。在调用点内联逻辑，除非该辅助函数被复用、隐藏了真正复杂的边界，或具有能改善调用方的清晰独立名称。

## 4. 代码提交与文档维护

**代码遵守“见名知意”原则，靠命名而不是注释表达意图**

- 代码需要做到无注释时依然保持高水平的可读性
- 修改一个文件时，顺带删除其中过时的注释
- 文档只负责软件设计顶层思想的阐述，不解释具体的实现细节，时刻保持文档的简洁，最大限度减少文档的更新频率
- commit信息始终遵循提交传统和社区主流规范，不添加“第一轮”“批次”等无效工作计划信息
  - 不值得写入文档但又不应该写入注释的信息可以直接放进 commit log
- 每次commit的代码应该服务于同一个主题，目的或者任务，不要将多个关联不大的改动一起提交
- 如果工作区出现了其他你没有参与改动的代码，除非用户要求，不要擅自修改或者commit对方的改动
- 每次commit之前都必须对改动文件进行格式化

## 5. 代码测试

**在为推测性或极不可能发生的竞态或安全边缘情况增加复杂性之前，向用户解释具体的失败模式、可能性和复杂性成本，并获得他们的同意。不要为了理论上的健壮性而默默扩大范围。**

测试属于易失性代码，只保留少量高信号的测试。

- 提交PR之前需要在本地跑测试，并且确认测试通过
- 关注并保留高质量的回归测试
- 更新代码后时刻检查是否需要更新相关测试，将过时的测试清理掉
- 不断言 className、像素、动画、文案等实现细节
- 不写墓碑测试（断言“已删除的功能继续不存在”）；负向测试只在缺失或失败本身属于 API、安全或持久化契约时才写
- 如果一个测试之前可以通过，但是此时无法通过，优先考虑业务代码的实现问题

### 目录与分层

```text-
SJTU-MCP/
├─ cmd/
│  └─ sjtu-mcp/               唯一可执行入口，按参数与 stdin/stdout 形态路由到 MCP、GUI 或 CLI
├─ internal/
│  ├─ core/                   基础能力：本地安装与 PATH、系统钥匙串与加密存储、Cookie、教务请求与 901 续期
│  ├─ services/               服务层：accounts.go、client.go、tool_catalog.go、boundaries_test.go
│  │  ├─ account/             账号服务共用的请求、下载与日历逻辑
│  │  ├─ shared/              跨服务复用逻辑
│  │  ├─ servicetest/         服务测试辅助
│  │  └─ <服务标识>/          各服务实现、tools.go 与测试
│  ├─ agents/                 AI 客户端路径探测与 JSON / JSONC / TOML / YAML 无损合并导入
│  ├─ mcpserver/              基于官方 Go MCP SDK 的按服务工具注册与 stdio 传输
│  ├─ webview/                jAccount 登录窗口（教务、第二课堂、问卷、传承交大），按站点限制跳转
│  ├─ cli/                    命令行参数解析、无回显输入与子命令分发
│  └─ gui/                    MyGO 桌面窗口、RPC 绑定（mygo.Bind）、自动更新与内嵌静态前端
│     └─ web/                 零构建原生 ES Module 前端（经 go:embed 打进二进制）
│        ├─ src/              api.js、main.js、store.js、components/、utils/、views/
│        ├─ styles/           tokens.css、base.css、layout.css、components.css、views.css
│        └─ assets/           Agent 品牌图标与鸣谢素材
├─ locales/                   本地化文案（zh-Hans.json、catalog_gen.go）
├─ testdata/tools/            MCP 工具契约基准 JSON（TestToolContracts）
├─ docs/
│  └─ architecture.md         架构与实现思路
├─ scripts/                   打包、发布、R2 上传、更新测试与影响范围脚本（prscope/、windows/）
├─ .github/                   CI/发布工作流（check、pr-scope、release）与 PR 模板
└─ mygo.json                  MyGO 打包配置
```

当修改代码时应该先弄清楚你修改的代码属于哪个部分，牵涉到哪些模块。

#!/usr/bin/env node
import { createRequire } from 'node:module';
import { McpServer } from '@modelcontextprotocol/server';
import { serveStdio } from '@modelcontextprotocol/server/stdio';
import { z } from 'zod';

const { name, version } = createRequire(import.meta.url)('../package.json');

const directory = [
  {
    name: '教学信息服务网',
    url: 'https://i.sjtu.edu.cn/',
    keywords: '选课 课表 考试 成绩 教务 timetable grades exams',
  },
  {
    name: 'Canvas 在线教学平台',
    url: 'https://oc.sjtu.edu.cn/',
    keywords: '课程 作业 课件 assignments courses',
  },
  {
    name: '交大课程视频',
    url: 'https://v.sjtu.edu.cn/',
    keywords: '课堂录像 回放 录播 video lectures',
  },
  { name: '教务处', url: 'https://jwc.sjtu.edu.cn/', keywords: '校历 教学通知 academic calendar' },
  { name: '交我办', url: 'https://my.sjtu.edu.cn/', keywords: '办事大厅 校园服务 my sjtu portal' },
  {
    name: '图书馆',
    url: 'https://www.lib.sjtu.edu.cn/',
    keywords: '借书 馆藏 文献 数据库 library books',
  },
  { name: '交大邮箱', url: 'https://mail.sjtu.edu.cn/', keywords: '邮件 email webmail' },
  { name: '交大云盘', url: 'https://pan.sjtu.edu.cn/', keywords: '网盘 文件共享 cloud drive' },
  { name: '网络信息中心', url: 'https://net.sjtu.edu.cn/', keywords: '校园网 网络服务 VPN WiFi' },
  { name: '水源社区', url: 'https://shuiyuan.sjtu.edu.cn/', keywords: '论坛 讨论区 forum' },
];

function search(query = '') {
  const terms = query.normalize('NFKC').trim().toLowerCase().split(/\s+/);
  return directory
    .filter(({ name, url, keywords }) => {
      const text = [name, url, keywords].join(' ').toLowerCase();
      return terms.every((term) => text.includes(term));
    })
    .map(({ name, url }) => ({ name, url }));
}

function format(services: ReturnType<typeof search>) {
  return (
    services.map(({ name, url }) => `${name}  ${url}`).join('\n') ||
    '未找到匹配的服务。留空关键词可查看全部入口。'
  );
}

function createServer() {
  const server = new McpServer({ name, version });
  server.registerTool(
    'search_sjtu_services',
    {
      title: '交大校园服务入口查询',
      description: '查找上海交通大学校园服务的网址。仅搜索本地目录，无法查询个人课表、作业或成绩。',
      inputSchema: z.object({
        query: z
          .string()
          .optional()
          .describe('服务名或关键词，例如 Canvas、作业、邮箱。留空列出全部入口。'),
      }),
      outputSchema: z.object({
        services: z.array(z.object({ name: z.string(), url: z.string() })),
      }),
      annotations: { readOnlyHint: true, openWorldHint: false },
    },
    ({ query }) => {
      const services = search(query);
      return {
        content: [{ type: 'text', text: format(services) }],
        structuredContent: { services },
      };
    },
  );
  return server;
}

const [command, ...args] = process.argv.slice(2);
if (command === undefined) {
  serveStdio(createServer);
} else if (command === 'search') {
  console.log(format(search(args.join(' '))));
} else if (command === '--version' || command === '-v') {
  console.log(version);
} else {
  const help = [
    `sjtu-mcp ${version} · 上海交通大学校园服务入口`,
    '',
    '  sjtu-mcp                启动 MCP 服务（stdio）',
    '  sjtu-mcp search         列出全部服务',
    '  sjtu-mcp search 作业    按关键词查找入口',
    '  sjtu-mcp --version      显示当前版本',
  ].join('\n');
  if (command === '--help' || command === '-h') {
    console.log(help);
  } else {
    console.error(`无法识别该命令。\n${help}`);
    process.exitCode = 1;
  }
}

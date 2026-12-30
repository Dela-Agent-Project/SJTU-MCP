import { McpServer } from '@modelcontextprotocol/server';
import { serveStdio } from '@modelcontextprotocol/server/stdio';
import { z } from 'zod';
import { name, safeFailure, version } from './common.js';
import { formatServices, search } from './directory.js';
import { withSession } from './session.js';
import { fetchTimetable, formatTimetable, timetableInput, timetableOutput } from './timetable.js';

function createServer() {
  const server = new McpServer({ name, version });
  server.registerTool(
    'search_sjtu_services',
    {
      title: '交大校园服务入口查询',
      description: '查找上海交通大学校园服务的网址。仅搜索本地目录，无法查询个人课表、作业或成绩。',
      inputSchema: z.strictObject({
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
        content: [{ type: 'text', text: formatServices(services) }],
        structuredContent: { services },
      };
    },
  );
  server.registerTool(
    'get_sjtu_timetable',
    {
      title: '交大本科课表',
      description:
        '仅在用户希望查询本人本科课表时调用。向教学信息服务网实时查询，返回课程、教师、时间和地点。可按学期、周次、星期或上海日期筛选。需要先在本机终端运行 login。请勿要求用户在对话中提供密码或 Cookie。',
      inputSchema: timetableInput,
      outputSchema: timetableOutput,
      annotations: { readOnlyHint: true, openWorldHint: true },
    },
    async (input, ctx) => {
      try {
        const data = await withSession((jar) => fetchTimetable(jar, input, ctx.mcpReq.signal));
        return {
          content: [{ type: 'text', text: formatTimetable(data) }],
          structuredContent: data,
        };
      } catch (error) {
        return { isError: true, content: [{ type: 'text', text: safeFailure(error).message }] };
      }
    },
  );
  return server;
}

export function serve() {
  serveStdio(createServer);
}

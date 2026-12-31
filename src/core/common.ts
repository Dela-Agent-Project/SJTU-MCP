import { existsSync } from 'node:fs';
import { createRequire } from 'node:module';

export const { name, version }: { name: string; version: string } = createRequire(import.meta.url)(
  '../../package.json',
);
export const serverCommand = { command: 'npx', args: ['-y', `${name}@${version}`] };
// 本地开发版可能先于 npm 上线。提示中不暴露项目的绝对路径。
export const run = existsSync(new URL('../../src/index.ts', import.meta.url))
  ? 'node dist/index.js'
  : `npx -y ${name}@${version}`;

export const services = {
  teaching: '教学信息服务网',
  canvas: 'Canvas',
  jcourse: '选课社区',
  shuiyuan: '水源社区',
  mail: '交大邮箱',
};
export type Service = keyof typeof services;
export type ExtraService = Exclude<Service, 'teaching'>;
export const serviceIds = Object.keys(services) as Service[];

const messages = {
  signed_out: `尚未登录。请在终端运行 ${run} login。`,
  expired: `需要重新登录。请在终端运行 ${run} login。`,
  changed: '登录账号已切换或已退出。本次结果已丢弃，请重新查询。',
  network: '连接失败或学校服务异常。请检查网络，稍后重试。',
  invalid_data: '教务网返回的内容无法识别。请稍后重试，或到 https://i.sjtu.edu.cn/ 核对课表。',
  wrong_week: '教务网没有返回指定的教学周，请核对学期和周次。',
  wrong_date: '教务网校历无法确认这一天。请用 --semester 指定学期，或改按教学周查询。',
  browser: `无法启动浏览器。请安装或更新 Chrome 或 Edge，再运行 ${run} doctor 检查。`,
  cancelled: '已取消登录。需要时请重新运行 login。',
  timeout: '登录超时。请重新运行 login，在 5 分钟内完成学校认证。',
  keychain:
    process.platform === 'linux'
      ? '系统钥匙串不可用。请在桌面会话中启动并解锁提供 Secret Service 的钥匙串，例如 GNOME Keyring。'
      : `系统钥匙串不可用。请解锁钥匙串，确认已安装 npm 的平台依赖，再运行 ${run} doctor。`,
  unreadable: '无法解密本地会话。请先解锁原系统钥匙串，仍失败时请重新运行 login。',
  storage:
    '无法安全读写本地会话。请检查 ~/.sjtu-mcp 或 SJTU_MCP_HOME 的路径和权限，运行 doctor 后重试。',
  busy: '其他进程正在更新会话，请稍后重试。',
  terminal: '请在本机交互式终端输入凭据。不要将密码或密钥放入命令参数或对话。',
  invalid_credential: '凭据格式不正确，请确认输入的内容完整后重新登录。',
  mail_credential: '请使用完整的 @sjtu.edu.cn 邮箱地址和非空的邮箱密码。',
  authorization: '水源授权密文不完整或与本次登录不匹配。请从本次授权页面复制完整密文。',
  revoke: '水源未确认撤销。已保留本地凭据，请稍后重新运行 logout shuiyuan --revoke。',
  denied: '当前账号没有这个资源的访问权限，请核对资源和课程权限。',
  not_found: '找不到指定资源，请重新查询列表。',
  rate_limit: '请求过于频繁，请稍后再试。',
  pagination: '服务返回了重复或过多的分页，请缩小查询范围或到原网站核对。',
  response: '服务返回了无法识别的数据，请稍后重试或到原网站核对。',
  mail_search: '邮箱未能执行搜索。请缩短日期范围，或改按主题、发件人查询。',
  mail_id: '邮件编号已失效或文件夹不符，请重新搜索并使用结果中的编号。',
  attachment: '找不到此附件。请使用这封邮件列出的附件 part 编号。',
  too_large: '附件超过单次下载上限 50 MiB，请在网页版邮箱下载。',
  download: '无法安全保存附件。请检查本地下载目录的权限、空间和文件名。',
  interrupted: '查询已取消。',
  cleanup: '本地会话文件已清除，但钥匙串清理失败。请解锁后再运行 logout。',
  usage: `命令或参数无效。运行 ${run} --help 查看示例。`,
  unexpected: `操作未完成。请运行 ${run} doctor 检查环境后重试。`,
};

export class Failure extends Error {
  constructor(
    readonly code: keyof typeof messages,
    service?: Service,
  ) {
    super(
      service && service !== 'teaching' && (code === 'signed_out' || code === 'expired')
        ? `${services[service]} ${code === 'expired' ? '凭据无效或已过期' : '尚未登录'}。请在本机终端运行 ${run} login ${service}。`
        : messages[code],
    );
  }
}

// 仅展示本地文案。第三方异常可能包含完整请求、Cookie 或登录回跳地址。
export function safeFailure(error: unknown) {
  return error instanceof Failure ? error : new Failure('unexpected');
}

export async function readBody(
  response: Response,
  maxBytes: number,
  code: 'invalid_data' | 'response',
) {
  if (!response.body) throw new Failure(code);
  const reader = response.body.getReader();
  const parts: Uint8Array[] = [];
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return Buffer.concat(parts).toString('utf8');
    size += value.byteLength;
    if (size > maxBytes) {
      await reader.cancel();
      throw new Failure(code);
    }
    parts.push(value);
  }
}

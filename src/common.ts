import { createRequire } from 'node:module';

export const { name, version }: { name: string; version: string } = createRequire(import.meta.url)(
  '../package.json',
);
export const run = `npx -y ${name}@${version}`;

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
  cleanup: '本地会话文件已清除，但钥匙串清理失败。请解锁后再运行 logout。',
  usage: `命令或参数无效。运行 ${run} --help 查看示例。`,
  unexpected: `操作未完成。请运行 ${run} doctor 检查环境后重试。`,
};

export class Failure extends Error {
  constructor(readonly code: keyof typeof messages) {
    super(messages[code]);
  }
}

// 仅展示本地文案。第三方异常可能包含完整请求、Cookie 或登录回跳地址。
export function safeFailure(error: unknown) {
  return error instanceof Failure ? error : new Failure('unexpected');
}

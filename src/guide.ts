import type { Service } from './common.js';

export const instructions = {
  teaching: {
    start: '打开浏览器登录',
    steps: [
      ['打开教学信息服务网', '将打开独立的 Chrome 或 Edge 窗口。'],
      ['用 jAccount 登录', '只在学校网页上输入账号并完成验证，请保留窗口。'],
      ['检查课表权限', '验证成功后窗口会自动关闭，回到这里即可。'],
    ],
  },
  canvas: {
    url: 'https://oc.sjtu.edu.cn/profile/settings',
    start: '打开 Canvas 设置页',
    skip: '我已有令牌，直接粘贴',
    steps: [
      ['进入 Canvas 设置', '用 jAccount 登录。若回到首页，点击头像 →「设置」。'],
      [
        '创建访问令牌，回到这里粘贴',
        '在「允许融入使用的外部软件」下点「+ 创建新的访问许可证」。',
        '用途填 sjtu-mcp，按需设置有效期。请在关窗前复制完整令牌。',
      ],
      ['验证并保存', '检查能否访问课程，成功后将令牌加密保存在本机。'],
    ],
  },
  jcourse: {
    url: 'https://course.sjtu.plus/api-key',
    start: '打开选课社区密钥页',
    skip: '我已有 API Key，直接粘贴',
    steps: [
      ['创建个人 API Key', '登录选课社区，点击「新建 API Key」，名称可填 sjtu-mcp。'],
      ['复制密钥，回到终端粘贴', '完整密钥只显示一次，请在关闭窗口前复制。'],
      ['验证并保存', '检查能否访问选课社区，成功后将密钥加密保存在本机。'],
    ],
  },
  shuiyuan: {
    start: '已获许可，打开授权页',
    steps: [
      ['确认已取得水源社区书面许可', '使用非官方客户端前请先阅读 https://shuiyuan.sjtu.edu.cn/tos'],
      ['授权只读访问，复制密文', '核对应用为 sjtu-mcp 且仅申请读取权限，授权后回到这里粘贴密文。'],
      ['验证并保存', '本次授权链接仅用于本次登录。撤销授权可运行 logout shuiyuan --revoke。'],
    ],
  },
  mail: {
    start: '开始输入邮箱地址',
    steps: [
      ['输入完整邮箱地址', '使用以 @sjtu.edu.cn 结尾的交大邮箱地址。'],
      ['输入邮箱密码', '若邮箱要求客户端专用密码，请使用专用密码或授权码。'],
      ['检查收信权限', '通过加密连接验证账号。仅保存登录凭据，邮件在线读取。'],
    ],
  },
} as const;

export type Guide = {
  stage: 'start' | 'opening' | 'input' | 'checking' | 'done' | 'error';
  cursor: number;
  message?: string;
  step?: 0 | 1 | 2;
  filled?: boolean;
};

export function guideChoices(id: Service, guide: Guide, direct: boolean) {
  const info = instructions[id];
  const back = direct ? '退出登录向导' : '返回服务菜单';
  if (guide.stage === 'done') return [direct ? '完成' : '返回服务列表'];
  if (guide.stage === 'error') return ['重新尝试', back];
  if (guide.stage !== 'start') return [];
  return 'skip' in info ? [info.start, info.skip, back] : [info.start, back];
}

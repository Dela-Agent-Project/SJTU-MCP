import type { Service } from '../core/common.js';
import type { Guide } from './state.js';
import type { Theme } from './theme.js';

const logoRows = [
  ['▄█████      ██  ██████  ██  ██', '      ', '██▄ ▄██  ▄█████  █████▄'],
  ['██          ██    ██    ██  ██', '      ', '███████  ██      ██  ██'],
  ['▀████▄      ██    ██    ██  ██', ' ──── ', '██ ▀ ██  ██      █████▀'],
  ['    ██  ██  ██    ██    ██  ██', '      ', '██   ██  ██      ██'],
  ['█████▀  ▀████▀    ██    ▀████▀', '      ', '██   ██  ▀█████  ██'],
] as const;

export function renderLogo(theme: Theme) {
  return logoRows.map(
    ([sjtu, dash, mcp], i) =>
      theme.color(sjtu, 31, 203 + i * 6) + theme.muted(dash) + theme.color(mcp, 36, 87 - i * 6),
  );
}

export const serviceMeta: Record<
  Service,
  {
    short: string;
    tags: string;
    summary: string;
    exampleTip: string;
    examples: readonly (readonly [label: string, command: string])[];
  }
> = {
  teaching: {
    short: '教务网',
    tags: '本科课表',
    summary: '读取个人本科课表，在独立窗口登录，凭据加密保存在本机',
    exampleTip: '按上海时间查询，日期（--today / --date）与周次任选一种',
    examples: [
      ['今日课表', 'timetable --today'],
      ['明日课表', 'timetable --tomorrow'],
      ['本周课表', 'timetable --week current'],
      ['下周课表', 'timetable --week next'],
    ],
  },
  canvas: {
    short: 'Canvas',
    tags: '课程 · 作业 · 公告 · 文件',
    summary: '查看课程、作业截止时间、公告与课件，令牌加密保存在本机',
    exampleTip: '先运行 canvas courses 获取课程 id，再替换示例中的 123',
    examples: [
      ['课程列表', 'canvas courses'],
      ['作业清单', 'canvas assignments --course 123'],
      ['课程公告', 'canvas announcements --course 123'],
      ['课件文件', 'canvas files --course 123'],
    ],
  },
  jcourse: {
    short: '选课社区',
    tags: '评分 · 点评 · 教师',
    summary: '查询课程评分、任课教师和同学点评，API Key 加密保存在本机',
    exampleTip: '选课社区的课程 id 与 Canvas 相互独立，请先搜索获取',
    examples: [
      ['搜索课程', 'jcourse courses --query 数学'],
      ['课程详情', 'jcourse course --course 123'],
      ['同学点评', 'jcourse reviews --course 123'],
      ['搜索教师', 'jcourse teachers --query 张'],
    ],
  },
  shuiyuan: {
    short: '水源社区',
    tags: '分类 · 主题 · 搜索',
    summary: '按分类浏览或搜索水源帖子，仅申请只读权限，凭据加密保存在本机',
    exampleTip: '搜索结果中的主题 id 可直接用于分页阅读楼层',
    examples: [
      ['社区分类', 'shuiyuan categories'],
      ['最新主题', 'shuiyuan topics'],
      ['搜索帖子', 'shuiyuan search --query 图书馆'],
      ['阅读楼层', 'shuiyuan topic --topic 123'],
    ],
  },
  mail: {
    short: '交大邮箱',
    tags: '查信 · 阅读 · 下载附件',
    summary: '在线搜索邮件、阅读正文和下载附件，不改变已读状态，不缓存邮件库',
    exampleTip: '先用 mail search 取得邮件 id 与附件 part，再执行阅读或下载',
    examples: [
      ['文件夹', 'mail folders'],
      ['未读邮件', 'mail search --unread'],
      ['阅读正文', 'mail read --id 123-0123456789abcdef'],
      ['下载附件', 'mail download --id 123-0123456789abcdef --part 2'],
    ],
  },
};

// 参考 Dela onboarding 文案风格：先说明用途和隐私边界，再给清晰的操作步骤。
export const instructions = {
  teaching: {
    subtitle: '登录在独立窗口完成，只读取你的个人本科课表，不触碰日常浏览器会话。',
    start: '打开浏览器登录',
    steps: [
      ['打开教学信息服务网', '将启动独立的 Chrome 或 Edge 窗口并前往学校登录页。'],
      ['用 jAccount 完成认证', '仅在学校官方网页上扫码或登录，完成前请不要关闭窗口。'],
      ['验证课表权限并保存', '读取到有效课表后窗口会自动关闭，会话加密保存在本机钥匙串。'],
    ],
  },
  canvas: {
    subtitle: '同步课程、作业、公告与课件，Access Token 加密保存在本机。',
    url: 'https://oc.sjtu.edu.cn/profile/settings',
    start: '打开 Canvas 设置页',
    skip: '我已有令牌，直接粘贴',
    steps: [
      ['打开 Canvas 个人设置', '用 jAccount 登录；若停在首页，点击头像进入「设置」。'],
      [
        '创建并复制访问令牌',
        '在「允许融入使用的外部软件」下点「+ 创建新的访问许可证」。',
        '用途填 sjtu-mcp，过期时间按需设置，关窗前复制完整令牌并粘贴回这里。',
      ],
      ['验证并加密保存', '在线检查课程访问权限，通过后将令牌加密保存在本机钥匙串。'],
    ],
  },
  jcourse: {
    subtitle: '让 AI 助手查询课程评分、教师和同学点评，API Key 加密保存在本机。',
    url: 'https://course.sjtu.plus/api-key',
    start: '打开选课社区密钥页',
    skip: '我已有 API Key，直接粘贴',
    steps: [
      ['前往选课社区密钥页', '登录选课社区，点击「新建 API Key」，名称可填 sjtu-mcp。'],
      ['复制密钥并粘贴回终端', '完整密钥只显示一次，请立即复制并粘贴到这里。'],
      ['验证并加密保存', '验证有效后加密保存在本机，可随时在选课社区网站管理或撤销。'],
    ],
  },
  shuiyuan: {
    subtitle: '仅申请只读访问权限，便于 AI 助手检索与阅读公开主题，凭据加密保存在本机。',
    start: '已获许可，打开授权页',
    steps: [
      ['确认已取得水源社区书面许可', '使用非官方客户端前请先阅读 https://shuiyuan.sjtu.edu.cn/tos'],
      [
        '授权只读访问并复制密文',
        '核对申请方为 sjtu-mcp 且仅含读取权限，点击「授权」后复制整段密文并粘贴回这里。',
      ],
      [
        '解密验证并保存',
        '本次授权链接仅对当前终端有效。如需撤销远端授权，运行 logout shuiyuan --revoke。',
      ],
    ],
  },
  mail: {
    subtitle: '通过加密连接在线查信、读信与下载附件，本机只保存凭据，不建本地邮件库。',
    start: '开始输入邮箱地址',
    steps: [
      ['输入交大邮箱地址', '填写完整的 @sjtu.edu.cn 邮箱地址（终端输入自动隐藏以防旁窥）。'],
      ['输入邮箱密码', '通常为 jAccount 密码；若启用了客户端专用密码，请使用专用密码。'],
      ['检查收信权限并保存', '通过 SSL/TLS 加密连接验证收信权限，通过后加密保存在本机。'],
    ],
  },
} as const;

export function guideChoices(id: Service, guide: Guide, direct: boolean) {
  const info = instructions[id];
  const back = direct ? '退出登录向导' : '返回服务菜单';
  if (guide.stage === 'done') return [direct ? '完成' : '返回服务列表'];
  if (guide.stage === 'error') return ['重新尝试', back];
  if (guide.stage !== 'start') return [];
  return 'skip' in info ? [info.start, info.skip, back] : [info.start, back];
}

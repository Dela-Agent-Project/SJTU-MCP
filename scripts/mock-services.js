import assert from 'node:assert/strict';
import { Readable } from 'node:stream';

const marker = 'fixture-private-';
const profile = { id: 2, username: 'fake-user', email: `${marker}email` };
const course = {
  id: 8,
  name: '软件工程',
  code: 'SE001',
  main_teacher: { id: 6, name: '测试教师' },
  rating: { count: 3, avg: 4, distribution: [0, 0, 1, 1, 1] },
};
const topic = { id: 5, title: '校历', tags: [{ name: '校园' }] };
const first = { id: 9, post_number: 1, username: 'op', cooked: '<p>第一楼</p>' };
const second = { id: 11, post_number: 3, username: 'test', cooked: '<div>第二条回复</div>' };
const html = `<head><title>${marker}title</title></head><p>正文 &amp; 内容</p><img src="https://example.org/${marker}image"><script>${marker}script</script>`;

export async function webResponse(target, options) {
  const { origin, pathname, searchParams } = new URL(target);
  const headers = new Headers(options.headers);
  const json = (data) => Response.json(data);
  if (origin === 'https://shuiyuan.sjtu.edu.cn') {
    assert.equal(headers.get('user-api-key'), `${marker}water`);
    assert.ok(headers.get('user-api-client-id'));
    assert.equal(headers.has('authorization'), false);
    if (pathname === '/user-api-key/revoke') {
      assert.equal(options.method, 'POST');
      return json({ success: true });
    }
    assert.equal(options.redirect, 'manual');
    switch (pathname) {
      case '/session/current.json':
        return json({ current_user: profile });
      case '/site.json':
        return json({ categories: [{ id: 2, slug: 'news', name: '校内' }] });
      case '/c/news/2.json':
      case '/latest.json':
        return json({ topic_list: { topics: [topic], more_topics_url: '/latest?page=1' } });
      case '/search.json':
        return json({
          topics: [topic],
          posts: [{ topic_id: 5, blurb: html }],
          grouped_search_result: { more_full_page_results: true },
        });
      case '/t/5.json':
        return json({ ...topic, post_stream: { stream: [9, 11], posts: [first] } });
      case '/t/5/posts.json':
        assert.deepEqual(searchParams.getAll('post_ids[]'), ['11']);
        return json({ post_stream: { posts: [second] } });
    }
  }
  assert.equal(options.redirect, 'manual');
  assert.equal(headers.has('user-api-key'), false);
  if (origin === 'https://oc.sjtu.edu.cn') {
    if (headers.get('Authorization') !== `Bearer ${marker}canvas`)
      return new Response(null, { status: 401 });
    switch (pathname) {
      case '/api/v1/users/self/profile':
        return json(profile);
      case '/api/v1/courses': {
        if (searchParams.get('page') === 'two') return json([{ id: 3, name: '操作系统' }]);
        assert.equal(searchParams.get('include[]'), 'term');
        return Response.json(
          [{ ...course, term: { name: '秋季' }, calendar: { ics: `${marker}feed` } }],
          {
            headers: { link: `<${origin}/api/v1/courses?page=two>; rel="next"` },
          },
        );
      }
      case '/api/v1/courses/8/assignments':
        assert.equal(searchParams.get('include[]'), 'submission');
        return json([
          {
            id: 42,
            name: '小组报告',
            description: html,
            submission: { workflow_state: 'graded', missing: true },
          },
          { id: 43, name: '展示', submission_types: ['on_paper'] },
        ]);
      case '/api/v1/courses/8/files':
        return json([
          { id: 9, display_name: '课件.pdf', url: `/download?verifier=${marker}signed` },
        ]);
      case '/api/v1/courses/8/discussion_topics':
        assert.equal(searchParams.get('only_announcements'), 'true');
        return json([{ id: 12, title: '考试通知', message: html }]);
      case '/api/v1/courses/999/files':
        return new Response(null, { status: 401 });
    }
  }
  if (origin === 'https://course.sjtu.plus') {
    if (headers.get('Authorization') !== `Bearer ${marker}jcourse`)
      return new Response(null, { status: 401 });
    const page = (items) =>
      json({
        items,
        total: 3,
        page: Number(searchParams.get('page')),
        page_size: Number(searchParams.get('page_size')),
      });
    switch (pathname) {
      case '/api/auth/me':
        return json(profile);
      case '/api/course/':
      case '/api/teacher/6/course':
        return page([course]);
      case '/api/teacher/':
        return page([course.main_teacher]);
      case '/api/course/8':
        return json({ ...course, offered_courses: [{ semester: '2026-2027-1' }] });
      case '/api/course/8/review':
        return page([
          { id: 33, course_id: 8, content: '课程点评', rating: 5, vote: { private: marker } },
        ]);
    }
  }
  throw new Error('Unexpected fixture request');
}

export const fileBytes = Buffer.from([0, 255, 33, 66, 88, 9, 8, 0]);

export function mockImap(ImapFlow) {
  // 只替换网络边界，消息解析、身份校验、流式写文件均使用实际程序。
  Object.assign(ImapFlow.prototype, {
    async connect() {
      assert.equal(this.options.host, 'mail.sjtu.edu.cn');
      assert.equal(this.options.port, 993);
      assert.equal(this.options.secure, true);
      assert.equal(this.options.tls.rejectUnauthorized, true);
      assert.equal(this.options.logger, false);
      if (this.options.auth.pass !== `${marker}password`)
        throw Object.assign(new Error(marker), { authenticationFailed: true });
    },
    async list() {
      return [
        { path: 'INBOX', flags: new Set(), status: { messages: 2, unseen: 1 } },
        { path: 'Archive', flags: new Set(['\\Noselect']) },
      ];
    },
    async mailboxOpen(path, options) {
      assert.equal(options.readOnly, true);
      return { path, readOnly: true, exists: 2, uidValidity: 101n };
    },
    async search(query, options) {
      assert.equal(options.uid, true);
      assert.equal(query.deleted, false);
      return query.subject === '无记录' ? [] : [11, 35];
    },
    async fetchAll(uids, fields, options) {
      assert.deepEqual(options, { uid: true });
      assert.equal(fields.bodyStructure, true);
      assert.equal(fields.source, undefined);
      return uids.map((uid) => ({
        uid,
        envelope: {
          subject: `通知 ${uid}`,
          from: [{ name: '测试', address: 'sender@example.org' }],
        },
        flags: new Set(),
        bodyStructure: {
          type: 'multipart/mixed',
          childNodes: [
            { type: 'text/html', part: '1' },
            {
              type: 'application/pdf',
              part: '2',
              disposition: 'attachment',
              dispositionParameters: { filename: '../../测试报告.pdf' },
            },
            {
              type: 'text/plain',
              part: '3',
              disposition: 'attachment',
              parameters: { name: 'C:\\folder\\hello.cmd' },
            },
          ],
        },
      }));
    },
    async fetchOne(uid, fields, options) {
      return (await this.fetchAll([Number(uid)], fields, options))[0];
    },
    async download(uid, part, options) {
      assert.equal(options.uid, true);
      assert.match(String(uid), /^(11|35)$/);
      if (part === '1') return { content: Readable.from([Buffer.from(html)]) };
      assert.equal(options.decodeText, false);
      return { content: Readable.from([fileBytes.subarray(0, 4), fileBytes.subarray(4)]) };
    },
    close() {},
  });
}

import React from 'react';
import {render} from '@testing-library/react';
import {afterEach,expect,test} from 'vitest';
import {ReplyTimeline} from '../src/ActivityTrace.jsx';

afterEach(()=>window.localStorage.setItem('loopforge.lang','zh'));

const locales=[
  ['vi','Chờ phê duyệt: ','Thao tác ghi bên ngoài',' và 1 mục khác',' và 2 mục khác'],
  ['en','Awaiting approval: ','External write',' and 1 more item',' and 2 more items'],
  ['zh','待审批：','外部写入',' 等 2 项',' 等 3 项'],
];

test.each(locales)('pending external-write fallback in %s preserves opaque summary while translating only platform copy', (lang,prefix,defaultKind,two,three)=>{
  window.localStorage.setItem('loopforge.lang',lang);
  const input='provider stderr: 需求/路径 <script>alert(1)</script>';
  const approval={id:'a1',tool:'unknown-provider',summary:input,createdAt:'2026-01-01T00:00:00Z'};
  const {container,rerender}=render(<ReplyTimeline steps={[]} live approvals={[approval]} />);
  const visible=container.querySelector('.execution-current-text');
  expect(visible?.textContent).toBe(prefix+input);
  expect(container.querySelector('script')).toBeNull();
  // A missing server summary uses a platform-owned fallback, not raw Chinese.
  rerender(<ReplyTimeline steps={[]} live approvals={[{...approval,summary:''}]} />);
  expect(container.querySelector('.execution-current-text')?.textContent).toBe(prefix+defaultKind);
  rerender(<ReplyTimeline steps={[]} live approvals={[approval,{id:'a2',tool:'provider',summary:'second'}]} />);
  expect(container.querySelector('.execution-current-text')?.textContent).toBe(prefix+input+two);
  rerender(<ReplyTimeline steps={[]} live approvals={[approval,{id:'a2',tool:'provider',summary:'second'},{id:'a3',tool:'provider',summary:'third'}]} />);
  expect(container.querySelector('.execution-current-text')?.textContent).toBe(prefix+input+three);
});

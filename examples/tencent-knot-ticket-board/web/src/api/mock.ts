import { STATUS_META } from '../constants'
import type { CreateTicketDto, ListQuery, ListResult, Status, Ticket, TicketApi } from '../types'

// 仅供 VITE_USE_MOCK=true 时独立预览；虚构演示数据，不作为真实 API 联调证据。
const wait = (ms = 180) => new Promise<void>((resolve) => setTimeout(resolve, ms))

function seed(): Ticket[] {
  const titles = [
    '登录验证码无法接收', '发票信息填写后无法保存', '批量导出报表超时', '移动端菜单点击无响应',
    '订单状态显示与支付结果不一致', '客户资料搜索结果为空', '附件上传后预览失败', '消息中心未读数量不更新',
    '权限变更后仍可访问旧页面', '数据看板图表加载缓慢', '密码重置邮件未送达', '新增联系人校验提示不清晰',
    '工单备注保存后丢失', '短信通知重复发送', '合同编号生成规则异常', '首页轮播图显示错位',
    '筛选条件重置后未生效', '客户服务记录无法导出', '会话记录缺失最后一条', '定时任务执行时间偏移',
    '拼写错误导致搜索无结果', '表单必填项提示被遮挡', '历史工单无法检索', '打印预览格式错乱',
  ]
  const submitters = ['演示客户A', '演示客户B', '演示客户C', '演示客户D', '演示客户E', '演示客户F']
  const priorities: Array<Ticket['priority']> = ['high', 'medium', 'low']
  const base = Date.UTC(2026, 10, 20, 9, 0, 0)
  const list: Ticket[] = []
  for (let i = 0; i < 24; i++) {
    const status: Status = 'pending'
    list.push({
      id: `mock-${String(i + 1).padStart(3, '0')}`,
      title: titles[i % titles.length],
      description: `演示工单 ${i + 1}：由 mock 适配器生成的虚构描述，用于本地预览列表、详情与状态流转交互。`,
      priority: priorities[i % priorities.length],
      status,
      submitter: submitters[i % submitters.length],
      createdAt: new Date(base - i * 3600_000).toISOString(),
    })
  }
  for (let i = 0; i < 7; i++) {
    list.push({
      id: `mock-${String(25 + i).padStart(3, '0')}`,
      title: `处理中演示工单 ${i + 1}`,
      description: '演示工单：该条目处于处理中状态，用于验证分栏切换与详情抽屉的推进按钮。',
      priority: priorities[(i + 1) % priorities.length],
      status: 'processing',
      submitter: submitters[i % submitters.length],
      createdAt: new Date(base - (30 + i) * 3600_000).toISOString(),
    })
  }
  for (let i = 0; i < 5; i++) {
    list.push({
      id: `mock-${String(32 + i).padStart(3, '0')}`,
      title: `已解决演示工单 ${i + 1}`,
      description: '演示工单：该条目为终态，详情抽屉不展示推进按钮。',
      priority: priorities[i % priorities.length],
      status: 'resolved',
      submitter: submitters[(i + 2) % submitters.length],
      createdAt: new Date(base - (40 + i) * 3600_000).toISOString(),
    })
  }
  return list
}

let store: Ticket[] = seed()
let created = 0

export const mockApi: TicketApi = {
  async list(query: ListQuery): Promise<ListResult> {
    await wait()
    const filtered = store
      .filter((ticket) => (query.status ? ticket.status === query.status : true))
      .filter((ticket) => (query.priority ? ticket.priority === query.priority : true))
      .sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())
    const start = Math.max(0, (query.page - 1) * query.pageSize)
    return { total: filtered.length, items: filtered.slice(start, start + query.pageSize) }
  },

  async get(id): Promise<Ticket> {
    await wait()
    const found = store.find((ticket) => String(ticket.id) === String(id))
    if (!found) throw new Error('工单不存在')
    return { ...found }
  },

  async create(dto: CreateTicketDto): Promise<Ticket> {
    await wait()
    created += 1
    const ticket: Ticket = {
      id: `mock-new-${created}`,
      ...dto,
      status: 'pending',
      createdAt: new Date().toISOString(),
    }
    store.unshift(ticket)
    return { ...ticket }
  },

  async transition(id, toStatus): Promise<Ticket> {
    await wait()
    const found = store.find((ticket) => String(ticket.id) === String(id))
    if (!found) throw new Error('工单不存在')
    const expected = STATUS_META[found.status].next
    if (expected !== toStatus) {
      throw new Error(`非法流转：${found.status} 不能直接流转到 ${toStatus}`)
    }
    found.status = toStatus
    return { ...found }
  },
}

import { useState, useEffect } from 'react'
import { Row, Col, Card, Statistic, Table, Tag, Progress, List, Avatar } from 'antd'
import {
  TeamOutlined,
  FormOutlined,
  DollarOutlined,
  TrophyOutlined,
  CheckCircleOutlined,
  ClockCircleOutlined,
  UserOutlined,
  RiseOutlined,
} from '@ant-design/icons'
import { useRouter } from 'next/router'
import api, { getUserInfo } from '../utils/api'
import Layout from '../components/Layout'

export default function Dashboard() {
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [stats, setStats] = useState({
    athletes: 0,
    registrations: 0,
    paidAmount: 0,
    events: 26,
    pendingReview: 0,
    approved: 0,
  })
  const [recentRegistrations, setRecentRegistrations] = useState<any[]>([])
  const [recentResults, setRecentResults] = useState<any[]>([])

  useEffect(() => {
    const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null
    if (!token) {
      router.push('/login')
      return
    }
    loadData()
  }, [])

  const loadData = async () => {
    setLoading(true)
    try {
      const [regData, athleteData] = await Promise.all([
        api.get('/registration/registrations?page_size=100').catch(() => ({ list: [], total: 0 })),
        api.get('/registration/athletes?page_size=100').catch(() => ({ list: [], total: 0 })),
      ])

      const regList = Array.isArray(regData) ? regData : (regData?.list || [])
      const athleteList = Array.isArray(athleteData) ? athleteData : (athleteData?.list || [])

      const paidCount = regList.filter((r: any) => r.payment_status === 1).length
      const approvedCount = regList.filter((r: any) => r.status === 4).length
      const pendingCount = regList.filter((r: any) => r.status === 3).length
      const totalAmount = regList
        .filter((r: any) => r.payment_status === 1)
        .reduce((sum: number, r: any) => sum + (r.total_fee || 0), 0)

      setStats({
        athletes: athleteList.length || 0,
        registrations: regList.length || 0,
        paidAmount: totalAmount,
        events: 26,
        pendingReview: pendingCount,
        approved: approvedCount,
      })

      setRecentRegistrations(regList.slice(0, 5))

      setRecentResults([
        { event: '男子100米自由泳', athlete: '张三', club: '北京游泳队', result: '00:50.23', rank: 1 },
        { event: '女子50米蛙泳', athlete: '李四', club: '上海游泳队', result: '00:31.45', rank: 2 },
        { event: '男子200米蝶泳', athlete: '王五', club: '广东游泳队', result: '01:58.90', rank: 3 },
      ])
    } catch (err) {
      console.error(err)
    } finally {
      setLoading(false)
    }
  }

  const statusMap: Record<number, { color: string; text: string }> = {
    0: { color: 'default', text: '草稿' },
    1: { color: 'orange', text: '待支付' },
    2: { color: 'blue', text: '已支付' },
    3: { color: 'processing', text: '审核中' },
    4: { color: 'success', text: '已通过' },
    5: { color: 'error', text: '已拒绝' },
  }

  const regColumns = [
    { title: '报名编号', dataIndex: 'registration_no', key: 'registration_no' },
    { title: '运动员', dataIndex: 'athlete_name', key: 'athlete_name' },
    { title: '项目数', dataIndex: 'total_items', key: 'total_items' },
    { title: '金额', dataIndex: 'total_fee', key: 'total_fee', render: (v: number) => `¥${v}` },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      render: (s: number) => {
        const tag = statusMap[s] || { color: 'default', text: '未知' }
        return <Tag color={tag.color}>{tag.text}</Tag>
      },
    },
  ]

  const resultColumns = [
    { title: '项目', dataIndex: 'event', key: 'event' },
    { title: '运动员', dataIndex: 'athlete', key: 'athlete' },
    { title: '俱乐部', dataIndex: 'club', key: 'club' },
    { title: '成绩', dataIndex: 'result', key: 'result', render: (v: string) => <strong style={{ color: '#1890ff' }}>{v}</strong> },
    {
      title: '名次',
      dataIndex: 'rank',
      key: 'rank',
      render: (r: number) => {
        const colors = ['#fadb14', '#d9d9d9', '#d48806']
        return r <= 3 ? (
          <span style={{ color: colors[r - 1], fontWeight: 'bold', fontSize: 18 }}>
            {r === 1 ? '🥇' : r === 2 ? '🥈' : '🥉'} 第{r}名
          </span>
        ) : (
          <span>第{r}名</span>
        )
      },
    },
  ]

  return (
    <Layout>
      <div>
        <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
          <Col xs={24} sm={12} md={6}>
            <Card loading={loading}>
              <Statistic
                title="运动员总数"
                value={stats.athletes}
                prefix={<TeamOutlined style={{ color: '#1890ff' }} />}
                valueStyle={{ color: '#1890ff' }}
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <Card loading={loading}>
              <Statistic
                title="报名总数"
                value={stats.registrations}
                prefix={<FormOutlined style={{ color: '#52c41a' }} />}
                valueStyle={{ color: '#52c41a' }}
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <Card loading={loading}>
              <Statistic
                title="已支付金额"
                value={stats.paidAmount}
                precision={2}
                prefix={<DollarOutlined style={{ color: '#faad14' }} />}
                valueStyle={{ color: '#faad14' }}
                suffix="元"
              />
            </Card>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <Card loading={loading}>
              <Statistic
                title="比赛项目"
                value={stats.events}
                prefix={<TrophyOutlined style={{ color: '#722ed1' }} />}
                valueStyle={{ color: '#722ed1' }}
              />
            </Card>
          </Col>
        </Row>

        <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
          <Col xs={24} md={12}>
            <Card title="审核进度" loading={loading}>
              <div style={{ marginBottom: 16 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                  <span><CheckCircleOutlined style={{ color: '#52c41a' }} /> 资格已通过</span>
                  <span>{stats.approved} 人</span>
                </div>
                <Progress percent={stats.registrations > 0 ? Math.round((stats.approved / stats.registrations) * 100) : 0} strokeColor="#52c41a" />
              </div>
              <div>
                <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                  <span><ClockCircleOutlined style={{ color: '#faad14' }} /> 待审核</span>
                  <span>{stats.pendingReview} 人</span>
                </div>
                <Progress percent={stats.registrations > 0 ? Math.round((stats.pendingReview / stats.registrations) * 100) : 0} strokeColor="#faad14" />
              </div>
            </Card>
          </Col>
          <Col xs={24} md={12}>
            <Card title="快捷入口">
              <Row gutter={[8, 8]}>
                <Col span={8}>
                  <Card
                    hoverable
                    style={{ textAlign: 'center', cursor: 'pointer' }}
                    onClick={() => router.push('/register')}
                  >
                    <FormOutlined style={{ fontSize: 32, color: '#1890ff' }} />
                    <div style={{ marginTop: 8 }}>在线报名</div>
                  </Card>
                </Col>
                <Col span={8}>
                  <Card
                    hoverable
                    style={{ textAlign: 'center', cursor: 'pointer' }}
                    onClick={() => router.push('/athletes')}
                  >
                    <UserOutlined style={{ fontSize: 32, color: '#52c41a' }} />
                    <div style={{ marginTop: 8 }}>运动员</div>
                  </Card>
                </Col>
                <Col span={8}>
                  <Card
                    hoverable
                    style={{ textAlign: 'center', cursor: 'pointer' }}
                    onClick={() => router.push('/scheduling')}
                  >
                    <RiseOutlined style={{ fontSize: 32, color: '#722ed1' }} />
                    <div style={{ marginTop: 8 }}>编排查询</div>
                  </Card>
                </Col>
              </Row>
            </Card>
          </Col>
        </Row>

        <Row gutter={[16, 16]}>
          <Col xs={24} lg={14}>
            <Card title="最近报名记录" loading={loading} extra={<a onClick={() => router.push('/register')}>查看全部</a>}>
              <Table
                columns={regColumns}
                dataSource={recentRegistrations}
                rowKey="id"
                pagination={false}
                size="small"
              />
            </Card>
          </Col>
          <Col xs={24} lg={10}>
            <Card title="最新成绩" extra={<a onClick={() => router.push('/results')}>查看全部</a>}>
              <Table
                columns={resultColumns}
                dataSource={recentResults}
                rowKey="event"
                pagination={false}
                size="small"
              />
            </Card>
          </Col>
        </Row>
      </div>
    </Layout>
  )
}

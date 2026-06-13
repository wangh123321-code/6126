import { useState, useEffect } from 'react'
import { Table, Card, Button, Select, Space, Tag, Row, Col, Tabs, message } from 'antd'
import { TrophyOutlined, RiseOutlined, CrownOutlined, TeamOutlined } from '@ant-design/icons'
import { useRouter } from 'next/router'
import api from '../utils/api'
import Layout from '../components/Layout'

const { Option } = Select

export default function Results() {
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<any[]>([])
  const [ranking, setRanking] = useState<any[]>([])
  const [events, setEvents] = useState<any[]>([])
  const [selectedEvent, setSelectedEvent] = useState<number | null>(null)
  const [status, setStatus] = useState<string>('2')

  useEffect(() => {
    const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null
    if (!token) {
      router.push('/login')
      return
    }
    loadEvents()
    loadPublicResults()
    loadRanking()
  }, [])

  const loadEvents = async () => {
    try {
      const res: any = await api.get('/registration/events')
      setEvents(Array.isArray(res) ? res : (res?.list || []))
    } catch (err) {
      console.error(err)
    }
  }

  const loadPublicResults = async () => {
    setLoading(true)
    try {
      let url = `/result/public?status=${status}`
      if (selectedEvent) url += `&event_id=${selectedEvent}`
      const res: any = await api.get(url)
      if (res?.list) {
        setData(res.list)
      } else if (Array.isArray(res)) {
        setData(res)
      }
    } catch (err: any) {
      message.error(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  const loadRanking = async () => {
    try {
      let url = '/result/public/ranking?status=2'
      if (selectedEvent) url += `&event_id=${selectedEvent}`
      const res: any = await api.get(url)
      setRanking(Array.isArray(res) ? res : (res?.list || []))
    } catch (err) {
      console.error(err)
    }
  }

  const getRankBadge = (rank: number) => {
    if (rank === 1) return <span style={{ fontSize: 24 }}>🥇</span>
    if (rank === 2) return <span style={{ fontSize: 24 }}>🥈</span>
    if (rank === 3) return <span style={{ fontSize: 24 }}>🥉</span>
    return <span style={{
      display: 'inline-block',
      width: 28,
      height: 28,
      lineHeight: '28px',
      textAlign: 'center',
      borderRadius: '50%',
      background: '#f0f0f0',
      fontWeight: 'bold',
    }}>{rank}</span>
  }

  const columns = [
    {
      title: '名次',
      dataIndex: 'rank',
      key: 'rank',
      width: 80,
      render: (r: number) => r ? getRankBadge(r) : '-',
    },
    { title: '项目', dataIndex: 'event_name', key: 'event_name' },
    { title: '运动员', dataIndex: 'athlete_name', key: 'athlete_name', render: (v: string) => <strong>{v}</strong> },
    { title: '俱乐部', dataIndex: 'club_name', key: 'club_name' },
    {
      title: '比赛成绩',
      dataIndex: 'result_time',
      key: 'result_time',
      render: (v: string) => v ? <span style={{
        fontFamily: 'monospace',
        fontSize: 18,
        color: '#1890ff',
        fontWeight: 'bold',
      }}>{v}</span> : '-',
    },
    {
      title: '组别',
      dataIndex: 'status',
      key: 'status',
      render: (s: number) => {
        const map: Record<number, { color: string; text: string }> = {
          0: { color: 'blue', text: '预赛' },
          1: { color: 'orange', text: '半决赛' },
          2: { color: 'gold', text: '决赛' },
        }
        const info = map[s] || { color: 'default', text: '未知' }
        return <Tag color={info.color}>{info.text}</Tag>
      },
    },
  ]

  const rankColumns = [
    {
      title: '名次',
      dataIndex: 'rank',
      key: 'rank',
      width: 80,
      render: (r: number) => getRankBadge(r),
    },
    { title: '项目', dataIndex: 'event_name', key: 'event_name' },
    { title: '运动员', dataIndex: 'athlete_name', key: 'athlete_name', render: (v: string) => <strong>{v}</strong> },
    { title: '俱乐部', dataIndex: 'club_name', key: 'club_name' },
    {
      title: '成绩',
      dataIndex: 'result_time',
      key: 'result_time',
      render: (v: string) => <span style={{ fontFamily: 'monospace', fontSize: 16, color: '#52c41a', fontWeight: 'bold' }}>{v}</span>,
    },
  ]

  return (
    <Layout>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic
              title="已发布成绩项目"
              value={new Set(ranking.map((r: any) => r.event_id)).size}
              prefix={<TrophyOutlined style={{ color: '#faad14' }} />}
              valueStyle={{ color: '#faad14' }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic
              title="成绩记录总数"
              value={data.length}
              prefix={<RiseOutlined style={{ color: '#1890ff' }} />}
              valueStyle={{ color: '#1890ff' }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic
              title="获奖运动员"
              value={ranking.filter((r: any) => r.rank && r.rank <= 3).length}
              prefix={<CrownOutlined style={{ color: '#722ed1' }} />}
              valueStyle={{ color: '#722ed1' }}
            />
          </Card>
        </Col>
      </Row>

      <Card
        title="成绩查询"
        extra={
          <Space>
            <Select
              placeholder="选择项目"
              style={{ width: 240 }}
              allowClear
              showSearch
              value={selectedEvent || undefined}
              onChange={(v) => {
                setSelectedEvent(v)
                setTimeout(() => {
                  loadPublicResults()
                  loadRanking()
                }, 0)
              }}
            >
              {events.map(e => <Option key={e.id} value={e.id}>{e.name}</Option>)}
            </Select>
            <Select
              value={status}
              onChange={(v) => {
                setStatus(v)
                setTimeout(loadPublicResults, 0)
              }}
              style={{ width: 140 }}
            >
              <Option value="0">预赛</Option>
              <Option value="1">半决赛</Option>
              <Option value="2">决赛</Option>
            </Select>
          </Space>
        }
      >
        <Tabs
          items={[
            {
              key: 'all',
              label: (
                <span>
                  <TeamOutlined /> 全部成绩
                </span>
              ),
              children: (
                <Table
                  columns={columns}
                  dataSource={data}
                  rowKey="id"
                  loading={loading}
                  pagination={{
                    pageSize: 20,
                    showSizeChanger: true,
                    showQuickJumper: true,
                    showTotal: (t) => `共 ${t} 条记录`,
                  }}
                />
              ),
            },
            {
              key: 'ranking',
              label: (
                <span>
                  <CrownOutlined /> 奖牌榜 / 排名
                </span>
              ),
              children: (
                <Table
                  columns={rankColumns}
                  dataSource={ranking}
                  rowKey={(r: any, i: number) => `${r.event_id}_${r.athlete_id}_${i}`}
                  pagination={false}
                  size="middle"
                />
              ),
            },
          ]}
        />
      </Card>
    </Layout>
  )
}

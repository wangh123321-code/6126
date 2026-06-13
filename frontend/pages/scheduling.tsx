import { useState, useEffect } from 'react'
import { Table, Card, Button, Select, Space, Modal, message, Form, Row, Col, Statistic, Tag } from 'antd'
import { CalendarOutlined, ThunderboltOutlined, FileTextOutlined } from '@ant-design/icons'
import { useRouter } from 'next/router'
import api from '../utils/api'
import Layout from '../components/Layout'

const { Option } = Select

export default function Scheduling() {
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<any[]>([])
  const [events, setEvents] = useState<any[]>([])
  const [heats, setHeats] = useState<any[]>([])
  const [selectedEvent, setSelectedEvent] = useState<number | null>(null)
  const [generateModal, setGenerateModal] = useState(false)
  const [generateForm] = Form.useForm()

  useEffect(() => {
    const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null
    if (!token) {
      router.push('/login')
      return
    }
    loadEvents()
    loadHeats()
  }, [])

  const loadEvents = async () => {
    try {
      const res: any = await api.get('/registration/events')
      setEvents(Array.isArray(res) ? res : (res?.list || []))
    } catch (err) {
      console.error(err)
    }
  }

  const loadHeats = async () => {
    try {
      const res: any = await api.get('/scheduling/heats')
      setHeats(Array.isArray(res) ? res : (res?.list || []))
    } catch (err) {
      console.error(err)
    }
  }

  const loadSchedules = async (eventId?: number) => {
    if (!eventId && !selectedEvent) return
    setLoading(true)
    try {
      const eid = eventId || selectedEvent
      const url = eid ? `/scheduling/event/${eid}` : '/scheduling'
      const res: any = await api.get(url)
      setData(Array.isArray(res) ? res : (res?.list || []))
    } catch (err: any) {
      message.error(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  const handleGenerate = async () => {
    try {
      const values = await generateForm.validateFields()
      setLoading(true)
      await api.post('/scheduling/generate', { event_id: values.event_id })
      message.success('编排生成成功')
      setGenerateModal(false)
      loadSchedules(values.event_id)
      loadHeats()
    } catch (err: any) {
      message.error(err.message || '生成失败')
    } finally {
      setLoading(false)
    }
  }

  const groupedData = data.reduce((acc: Record<string, any[]>, item: any) => {
    const key = `第${item.heat_no}组`
    if (!acc[key]) acc[key] = []
    acc[key].push(item)
    return acc
  }, {})

  const laneColors = ['#f5222d', '#fa8c16', '#faad14', '#a0d911', '#52c41a', '#13c2c2', '#1890ff', '#722ed1']

  const columns = [
    {
      title: '组号',
      dataIndex: 'heat_no',
      key: 'heat_no',
      width: 100,
      render: (h: number) => <Tag color="blue" style={{ fontSize: 14, padding: '4px 12px' }}>第{h}组</Tag>,
    },
    {
      title: '道号',
      dataIndex: 'lane_no',
      key: 'lane_no',
      width: 80,
      render: (l: number) => (
        <span style={{
          display: 'inline-block',
          width: 32,
          height: 32,
          lineHeight: '32px',
          textAlign: 'center',
          borderRadius: '50%',
          background: laneColors[(l - 1) % laneColors.length],
          color: '#fff',
          fontWeight: 'bold',
        }}>
          {l}
        </span>
      ),
    },
    { title: '运动员', dataIndex: 'athlete_name', key: 'athlete_name', render: (v: string) => <strong>{v}</strong> },
    { title: '俱乐部', dataIndex: 'club_name', key: 'club_name' },
    {
      title: '报名成绩',
      dataIndex: 'seed_time',
      key: 'seed_time',
      render: (v: string) => <span style={{ fontFamily: 'monospace', color: '#1890ff', fontSize: 16 }}>{v || '-'}</span>,
    },
    {
      title: '项目类型',
      dataIndex: 'is_relay',
      key: 'is_relay',
      render: (r: number) => r === 1 ? <Tag color="purple">接力</Tag> : <Tag color="blue">个人</Tag>,
    },
  ]

  return (
    <Layout>
      <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic title="比赛项目" value={events.length} prefix={<FileTextOutlined />} />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic title="已编排组数" value={heats.length} prefix={<CalendarOutlined />} valueStyle={{ color: '#52c41a' }} />
          </Card>
        </Col>
        <Col xs={24} sm={8}>
          <Card>
            <Statistic title="已编排泳道" value={data.length} prefix={<ThunderboltOutlined />} valueStyle={{ color: '#1890ff' }} />
          </Card>
        </Col>
      </Row>

      <Card
        title="编排管理"
        extra={
          <Space>
            <Select
              placeholder="选择项目查看"
              style={{ width: 240 }}
              allowClear
              showSearch
              value={selectedEvent || undefined}
              onChange={(v) => {
                setSelectedEvent(v)
                if (v) loadSchedules(v)
                else setData([])
              }}
            >
              {events.map(e => <Option key={e.id} value={e.id}>{e.name}</Option>)}
            </Select>
            <Button type="primary" icon={<CalendarOutlined />} onClick={() => setGenerateModal(true)}>
              生成编排
            </Button>
          </Space>
        }
      >
        {Object.keys(groupedData).length > 0 ? (
          Object.entries(groupedData).map(([heat, items]) => (
            <div key={heat} style={{ marginBottom: 24 }}>
              <div style={{
                fontSize: 18,
                fontWeight: 'bold',
                marginBottom: 12,
                padding: '8px 16px',
                background: 'linear-gradient(90deg, #e6f7ff, transparent)',
                borderLeft: '4px solid #1890ff',
              }}>
                {heat} - {items[0]?.event_name}
              </div>
              <Table
                columns={columns}
                dataSource={items}
                rowKey="id"
                pagination={false}
                size="middle"
              />
            </div>
          ))
        ) : (
          <div style={{ textAlign: 'center', padding: 60, color: '#999' }}>
            <CalendarOutlined style={{ fontSize: 64, marginBottom: 16 }} />
            <div>请选择项目查看编排，或点击"生成编排"创建</div>
          </div>
        )}
      </Card>

      <Modal
        title="自动生成编排"
        open={generateModal}
        onOk={handleGenerate}
        onCancel={() => setGenerateModal(false)}
        confirmLoading={loading}
        width={500}
      >
        <Form form={generateForm} layout="vertical">
          <Form.Item name="event_id" label="选择比赛项目" rules={[{ required: true, message: '请选择项目' }]}>
            <Select placeholder="请选择要生成编排的项目" showSearch>
              {events.map(e => <Option key={e.id} value={e.id}>{e.name}</Option>)}
            </Select>
          </Form.Item>
          <div style={{
            padding: 12,
            background: '#f6ffed',
            border: '1px solid #b7eb8f',
            borderRadius: 4,
            color: '#389e0d',
          }}>
            系统将根据报名成绩自动分组分道，成绩相同随机抽签。编排生成后不可直接修改，需走仲裁审批流程。
          </div>
        </Form>
      </Modal>
    </Layout>
  )
}

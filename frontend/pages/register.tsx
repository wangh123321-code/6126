import { useState, useEffect } from 'react'
import { Steps, Form, Input, Select, Button, Table, Modal, message, Card, Spin, Tag, Space } from 'antd'
import { PlusOutlined, DeleteOutlined, EditOutlined } from '@ant-design/icons'
import { useRouter } from 'next/router'
import api from '../utils/api'
import Layout from '../components/Layout'

const { Option } = Select

const PROVINCES = ['北京', '上海', '广东', '浙江', '江苏', '四川', '湖北', '山东', '福建', '辽宁']
const CLUB_TYPES = ['俱乐部', '体校', '学校', '协会', '其他']

interface Athlete {
  id?: number
  name: string
  gender: string
  birth_date: string
  id_card: string
  phone: string
  stroke?: string
}

interface EventItem {
  id: number
  name: string
  fee: number
  type: string
}

export default function Register() {
  const router = useRouter()
  const [current, setCurrent] = useState(0)
  const [loading, setLoading] = useState(false)
  const [clubForm] = Form.useForm()
  const [athleteForm] = Form.useForm()

  const [athletes, setAthletes] = useState<Athlete[]>([])
  const [athleteModalOpen, setAthleteModalOpen] = useState(false)
  const [editingAthlete, setEditingAthlete] = useState<Athlete | null>(null)
  const [selectedEvents, setSelectedEvents] = useState<number[]>([])
  const [events, setEvents] = useState<EventItem[]>([])
  const [payMethod, setPayMethod] = useState<string>('')
  const [registrations, setRegistrations] = useState<any[]>([])
  const [finalList, setFinalList] = useState<any[]>([])
  const [clubId, setClubId] = useState<number | null>(null)

  useEffect(() => {
    const token = localStorage.getItem('token')
    if (!token) {
      router.push('/login')
      return
    }
    loadEvents()
    loadAthletes()
  }, [])

  const loadEvents = async () => {
    try {
      const data: any = await api.get('/registration/events')
      setEvents(Array.isArray(data) ? data : data?.list || [])
    } catch {}
  }

  const loadAthletes = async () => {
    try {
      const data: any = await api.get('/registration/athletes')
      setAthletes(Array.isArray(data) ? data : data?.list || [])
    } catch {}
  }

  const loadRegistrations = async () => {
    try {
      const data: any = await api.get('/registration/registrations')
      setRegistrations(Array.isArray(data) ? data : data?.list || [])
    } catch {}
  }

  const loadFinalList = async () => {
    try {
      const data: any = await api.get('/registration/public/final-list')
      setFinalList(Array.isArray(data) ? data : data?.list || [])
    } catch {}
  }

  const handleClubSubmit = async () => {
    try {
      const values = await clubForm.validateFields()
      setLoading(true)
      const data: any = await api.post('/user/register', values)
      setClubId(data?.id || data?.club_id)
      message.success('俱乐部注册成功')
      setCurrent(1)
    } catch (err: any) {
      if (err.message) message.error(err.message)
    } finally {
      setLoading(false)
    }
  }

  const handleAddAthlete = () => {
    setEditingAthlete(null)
    athleteForm.resetFields()
    setAthleteModalOpen(true)
  }

  const handleEditAthlete = (record: Athlete) => {
    setEditingAthlete(record)
    athleteForm.setFieldsValue(record)
    setAthleteModalOpen(true)
  }

  const handleDeleteAthlete = async (id: number) => {
    try {
      await api.delete(`/registration/athletes/${id}`)
      message.success('删除成功')
      loadAthletes()
    } catch (err: any) {
      message.error(err.message || '删除失败')
    }
  }

  const handleAthleteSubmit = async () => {
    try {
      const values = await athleteForm.validateFields()
      if (editingAthlete?.id) {
        await api.put(`/registration/athletes/${editingAthlete.id}`, values)
        message.success('修改成功')
      } else {
        await api.post('/registration/athletes', values)
        message.success('添加成功')
      }
      setAthleteModalOpen(false)
      loadAthletes()
    } catch (err: any) {
      if (err.message) message.error(err.message)
    }
  }

  const handleEventSelect = (eventId: number) => {
    setSelectedEvents(prev =>
      prev.includes(eventId) ? prev.filter(id => id !== eventId) : [...prev, eventId]
    )
  }

  const handleRegistration = async () => {
    if (selectedEvents.length === 0) {
      message.warning('请至少选择一个项目')
      return
    }
    if (!payMethod) {
      message.warning('请选择支付方式')
      return
    }
    setLoading(true)
    try {
      await api.post('/registration/registrations', {
        event_ids: selectedEvents,
        pay_method: payMethod,
      })
      const totalFee = events
        .filter(e => selectedEvents.includes(e.id))
        .reduce((sum, e) => sum + e.fee, 0)
      await api.post('/payment/create', {
        amount: totalFee,
        method: payMethod,
      })
      message.success('报名及支付创建成功')
      loadRegistrations()
      setCurrent(3)
    } catch (err: any) {
      message.error(err.message || '操作失败')
    } finally {
      setLoading(false)
    }
  }

  const athleteColumns = [
    { title: '姓名', dataIndex: 'name', key: 'name' },
    { title: '性别', dataIndex: 'gender', key: 'gender' },
    { title: '出生日期', dataIndex: 'birth_date', key: 'birth_date' },
    { title: '身份证号', dataIndex: 'id_card', key: 'id_card' },
    { title: '联系电话', dataIndex: 'phone', key: 'phone' },
    {
      title: '操作',
      key: 'action',
      render: (_: any, record: Athlete) => (
        <Space>
          <Button type="link" icon={<EditOutlined />} onClick={() => handleEditAthlete(record)}>编辑</Button>
          <Button type="link" danger icon={<DeleteOutlined />} onClick={() => handleDeleteAthlete(record.id!)}>删除</Button>
        </Space>
      ),
    },
  ]

  const regColumns = [
    { title: '项目', dataIndex: 'event_name', key: 'event_name' },
    { title: '运动员', dataIndex: 'athlete_name', key: 'athlete_name' },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      render: (status: string) => {
        const map: Record<string, { color: string; text: string }> = {
          pending: { color: 'blue', text: '待审核' },
          reviewing: { color: 'orange', text: '审核中' },
          approved: { color: 'green', text: '已通过' },
          rejected: { color: 'red', text: '已拒绝' },
        }
        const s = map[status] || { color: 'default', text: status }
        return <Tag color={s.color}>{s.text}</Tag>
      },
    },
    { title: '备注', dataIndex: 'remark', key: 'remark' },
  ]

  const finalColumns = [
    { title: '姓名', dataIndex: 'athlete_name', key: 'athlete_name' },
    { title: '俱乐部', dataIndex: 'club_name', key: 'club_name' },
    { title: '项目', dataIndex: 'event_name', key: 'event_name' },
    { title: '组别', dataIndex: 'group_name', key: 'group_name' },
  ]

  const totalFee = events.filter(e => selectedEvents.includes(e.id)).reduce((sum, e) => sum + e.fee, 0)

  const renderStepContent = () => {
    switch (current) {
      case 0:
        return (
          <div className="card-shadow">
            <div className="form-section">
              <div className="form-section-title">俱乐部信息</div>
              <Form form={clubForm} layout="vertical" style={{ maxWidth: 600 }}>
                <Form.Item name="name" label="俱乐部名称" rules={[{ required: true, message: '请输入俱乐部名称' }]}>
                  <Input placeholder="请输入俱乐部名称" />
                </Form.Item>
                <Form.Item name="type" label="俱乐部类型" rules={[{ required: true, message: '请选择类型' }]}>
                  <Select placeholder="请选择类型">
                    {CLUB_TYPES.map(t => <Option key={t} value={t}>{t}</Option>)}
                  </Select>
                </Form.Item>
                <Form.Item name="province" label="省份" rules={[{ required: true, message: '请选择省份' }]}>
                  <Select placeholder="请选择省份">
                    {PROVINCES.map(p => <Option key={p} value={p}>{p}</Option>)}
                  </Select>
                </Form.Item>
                <Form.Item name="city" label="城市" rules={[{ required: true, message: '请输入城市' }]}>
                  <Input placeholder="请输入城市" />
                </Form.Item>
                <Form.Item name="contact" label="联系人" rules={[{ required: true, message: '请输入联系人' }]}>
                  <Input placeholder="请输入联系人" />
                </Form.Item>
                <Form.Item name="phone" label="联系电话" rules={[{ required: true, message: '请输入联系电话' }]}>
                  <Input placeholder="请输入联系电话" />
                </Form.Item>
                <Form.Item name="email" label="邮箱">
                  <Input placeholder="请输入邮箱" />
                </Form.Item>
              </Form>
            </div>
            <div style={{ textAlign: 'right' }}>
              <Button type="primary" loading={loading} onClick={handleClubSubmit}>下一步</Button>
            </div>
          </div>
        )

      case 1:
        return (
          <div className="card-shadow">
            <div className="form-section">
              <div className="form-section-title">运动员信息</div>
              <Button type="primary" icon={<PlusOutlined />} onClick={handleAddAthlete} style={{ marginBottom: 16 }}>
                添加运动员
              </Button>
              <Table columns={athleteColumns} dataSource={athletes} rowKey="id" size="middle" />
            </div>
            <div style={{ textAlign: 'right', marginTop: 16 }}>
              <Button style={{ marginRight: 8 }} onClick={() => setCurrent(0)}>上一步</Button>
              <Button type="primary" onClick={() => setCurrent(2)}>下一步</Button>
            </div>

            <Modal
              title={editingAthlete ? '编辑运动员' : '添加运动员'}
              open={athleteModalOpen}
              onOk={handleAthleteSubmit}
              onCancel={() => setAthleteModalOpen(false)}
            >
              <Form form={athleteForm} layout="vertical">
                <Form.Item name="name" label="姓名" rules={[{ required: true, message: '请输入姓名' }]}>
                  <Input />
                </Form.Item>
                <Form.Item name="gender" label="性别" rules={[{ required: true, message: '请选择性别' }]}>
                  <Select>
                    <Option value="male">男</Option>
                    <Option value="female">女</Option>
                  </Select>
                </Form.Item>
                <Form.Item name="birth_date" label="出生日期" rules={[{ required: true, message: '请输入出生日期' }]}>
                  <Input placeholder="YYYY-MM-DD" />
                </Form.Item>
                <Form.Item name="id_card" label="身份证号" rules={[{ required: true, message: '请输入身份证号' }]}>
                  <Input />
                </Form.Item>
                <Form.Item name="phone" label="联系电话" rules={[{ required: true, message: '请输入联系电话' }]}>
                  <Input />
                </Form.Item>
                <Form.Item name="stroke" label="主项">
                  <Select placeholder="请选择主项" allowClear>
                    <Option value="freestyle">自由泳</Option>
                    <Option value="backstroke">仰泳</Option>
                    <Option value="breaststroke">蛙泳</Option>
                    <Option value="butterfly">蝶泳</Option>
                    <Option value="medley">混合泳</Option>
                  </Select>
                </Form.Item>
              </Form>
            </Modal>
          </div>
        )

      case 2:
        return (
          <div className="card-shadow">
            <div className="form-section">
              <div className="form-section-title">选择参赛项目</div>
              <div className="event-grid">
                {events.map(event => {
                  const selected = selectedEvents.includes(event.id)
                  return (
                    <div
                      key={event.id}
                      className={`event-card ${selected ? 'selected' : ''}`}
                      onClick={() => handleEventSelect(event.id)}
                    >
                      <div className="event-name">{event.name}</div>
                      <div className="event-fee">¥{event.fee}</div>
                      <div className="event-type">{event.type}</div>
                    </div>
                  )
                })}
              </div>
            </div>

            <div className="summary-card" style={{ marginTop: 24 }}>
              <div className="summary-item">
                <span className="summary-label">已选项目</span>
                <span className="summary-value">{selectedEvents.length} 项</span>
              </div>
              <div className="summary-item">
                <span className="summary-label">合计金额</span>
                <span className="total-amount">¥{totalFee}</span>
              </div>
            </div>

            <div className="form-section">
              <div className="form-section-title">选择支付方式</div>
              <div className="pay-methods">
                <div
                  className={`pay-method ${payMethod === 'wechat' ? 'selected' : ''}`}
                  onClick={() => setPayMethod('wechat')}
                >
                  <div className="pay-icon pay-wechat">¥</div>
                  <div>微信支付</div>
                </div>
                <div
                  className={`pay-method ${payMethod === 'alipay' ? 'selected' : ''}`}
                  onClick={() => setPayMethod('alipay')}
                >
                  <div className="pay-icon pay-alipay">¥</div>
                  <div>支付宝</div>
                </div>
              </div>
            </div>

            <div style={{ textAlign: 'right', marginTop: 16 }}>
              <Button style={{ marginRight: 8 }} onClick={() => setCurrent(1)}>上一步</Button>
              <Button type="primary" loading={loading} onClick={handleRegistration}>确认报名并支付</Button>
            </div>
          </div>
        )

      case 3:
        return (
          <div className="card-shadow">
            <div className="form-section">
              <div className="form-section-title">资格审核状态</div>
              <Table columns={regColumns} dataSource={registrations} rowKey="id" />
            </div>
            <div style={{ textAlign: 'right', marginTop: 16 }}>
              <Button type="primary" onClick={() => { loadFinalList(); setCurrent(4) }}>查看最终名单</Button>
            </div>
          </div>
        )

      case 4:
        return (
          <div className="card-shadow">
            <div className="form-section">
              <div className="form-section-title">最终参赛名单</div>
              <Table columns={finalColumns} dataSource={finalList} rowKey="id" />
            </div>
            <div style={{ textAlign: 'right', marginTop: 16 }}>
              <Button style={{ marginRight: 8 }} onClick={() => setCurrent(3)}>返回审核状态</Button>
              <Button type="primary" onClick={() => router.push('/dashboard')}>返回仪表盘</Button>
            </div>
          </div>
        )
    }
  }

  return (
    <Layout>
      <div className="steps-container">
        <Steps current={current} items={[
          { title: '俱乐部信息' },
          { title: '运动员信息' },
          { title: '项目选择与支付' },
          { title: '资格审核' },
          { title: '最终名单' },
        ]} />
        <div className="step-content">
          {renderStepContent()}
        </div>
      </div>
    </Layout>
  )
}

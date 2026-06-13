import { useState, useEffect } from 'react'
import { Table, Button, Modal, Form, Input, Select, message, Space, Popconfirm, Card } from 'antd'
import { PlusOutlined, EditOutlined, DeleteOutlined, SearchOutlined } from '@ant-design/icons'
import { useRouter } from 'next/router'
import api from '../utils/api'
import Layout from '../components/Layout'

const { Option } = Select

const PROVINCES = ['北京', '上海', '广东', '浙江', '江苏', '四川', '湖北', '山东', '福建', '辽宁', '湖南', '河南', '河北', '安徽', '江西']

export default function Athletes() {
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<any[]>([])
  const [total, setTotal] = useState(0)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [keyword, setKeyword] = useState('')
  const [modalOpen, setModalOpen] = useState(false)
  const [editing, setEditing] = useState<any>(null)
  const [form] = Form.useForm()

  useEffect(() => {
    const token = typeof window !== 'undefined' ? localStorage.getItem('token') : null
    if (!token) {
      router.push('/login')
      return
    }
    loadData()
  }, [page, pageSize])

  const loadData = async () => {
    setLoading(true)
    try {
      let url = `/registration/athletes?page=${page}&page_size=${pageSize}`
      if (keyword) url += `&keyword=${encodeURIComponent(keyword)}`
      const res: any = await api.get(url)
      if (res?.list) {
        setData(res.list)
        setTotal(res.total || 0)
      } else if (Array.isArray(res)) {
        setData(res)
        setTotal(res.length)
      }
    } catch (err: any) {
      message.error(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  const handleAdd = () => {
    setEditing(null)
    form.resetFields()
    setModalOpen(true)
  }

  const handleEdit = (record: any) => {
    setEditing(record)
    form.setFieldsValue(record)
    setModalOpen(true)
  }

  const handleDelete = async (id: number) => {
    try {
      await api.delete(`/registration/athletes/${id}`)
      message.success('删除成功')
      loadData()
    } catch (err: any) {
      message.error(err.message || '删除失败')
    }
  }

  const handleSubmit = async () => {
    try {
      const values = await form.validateFields()
      values.gender = values.gender === 'male' ? 1 : 2
      if (editing?.id) {
        await api.put(`/registration/athletes/${editing.id}`, values)
        message.success('修改成功')
      } else {
        await api.post('/registration/athletes', values)
        message.success('添加成功')
      }
      setModalOpen(false)
      loadData()
    } catch (err: any) {
      message.error(err.message || '操作失败')
    }
  }

  const columns = [
    { title: '姓名', dataIndex: 'name', key: 'name' },
    {
      title: '性别',
      dataIndex: 'gender',
      key: 'gender',
      render: (g: number) => g === 1 ? '男' : g === 2 ? '女' : '未知',
    },
    { title: '身份证号', dataIndex: 'id_card', key: 'id_card' },
    { title: '年龄', dataIndex: 'age', key: 'age' },
    { title: '省份', dataIndex: 'province', key: 'province' },
    { title: '城市', dataIndex: 'city', key: 'city' },
    { title: '联系电话', dataIndex: 'phone', key: 'phone' },
    {
      title: '操作',
      key: 'action',
      render: (_: any, record: any) => (
        <Space>
          <Button type="link" icon={<EditOutlined />} onClick={() => handleEdit(record)}>编辑</Button>
          <Popconfirm title="确定删除该运动员？" onConfirm={() => handleDelete(record.id)}>
            <Button type="link" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ]

  return (
    <Layout>
      <Card
        title="运动员管理"
        extra={
          <Space>
            <Input
              placeholder="搜索姓名/身份证号"
              prefix={<SearchOutlined />}
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onPressEnter={loadData}
              style={{ width: 200 }}
              allowClear
            />
            <Button type="primary" icon={<PlusOutlined />} onClick={handleAdd}>添加运动员</Button>
          </Space>
        }
      >
        <Table
          columns={columns}
          dataSource={data}
          rowKey="id"
          loading={loading}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (t) => `共 ${t} 条`,
            onChange: (p, ps) => {
              setPage(p)
              setPageSize(ps)
            },
          }}
        />
      </Card>

      <Modal
        title={editing ? '编辑运动员' : '添加运动员'}
        open={modalOpen}
        onOk={handleSubmit}
        onCancel={() => setModalOpen(false)}
        destroyOnClose
        width={600}
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="姓名" rules={[{ required: true, message: '请输入姓名' }]}>
            <Input placeholder="请输入姓名" />
          </Form.Item>
          <Form.Item name="gender" label="性别" rules={[{ required: true, message: '请选择性别' }]}>
            <Select placeholder="请选择性别">
              <Option value="male">男</Option>
              <Option value="female">女</Option>
            </Select>
          </Form.Item>
          <Form.Item name="id_card" label="身份证号" rules={[{ required: true, message: '请输入身份证号' }, { len: 18, message: '身份证号必须18位' }]}>
            <Input placeholder="请输入18位身份证号" />
          </Form.Item>
          <Form.Item name="birthday" label="出生日期">
            <Input placeholder="YYYY-MM-DD" />
          </Form.Item>
          <Form.Item name="province" label="省份">
            <Select placeholder="请选择省份" showSearch allowClear>
              {PROVINCES.map(p => <Option key={p} value={p}>{p}</Option>)}
            </Select>
          </Form.Item>
          <Form.Item name="city" label="城市">
            <Input placeholder="请输入城市" />
          </Form.Item>
          <Form.Item name="phone" label="联系电话" rules={[{ required: true, message: '请输入联系电话' }]}>
            <Input placeholder="请输入手机号" />
          </Form.Item>
        </Form>
      </Modal>
    </Layout>
  )
}

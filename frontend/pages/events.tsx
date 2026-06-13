import { useState, useEffect } from 'react'
import { Table, Card, Tag, Button, Space, message } from 'antd'
import { TrophyOutlined, ReloadOutlined } from '@ant-design/icons'
import { useRouter } from 'next/router'
import api from '../utils/api'
import Layout from '../components/Layout'

export default function Events() {
  const router = useRouter()
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<any[]>([])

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
      const res: any = await api.get('/registration/events')
      if (Array.isArray(res)) {
        setData(res)
      } else if (res?.list) {
        setData(res.list)
      }
    } catch (err: any) {
      message.error(err.message || '加载失败')
    } finally {
      setLoading(false)
    }
  }

  const strokeMap: Record<number, string> = {
    1: '自由泳',
    2: '蛙泳',
    3: '仰泳',
    4: '蝶泳',
    5: '混合泳',
  }

  const columns = [
    { title: '序号', dataIndex: 'sort_order', key: 'sort_order', width: 80 },
    { title: '项目名称', dataIndex: 'name', key: 'name', render: (v: string) => <strong>{v}</strong> },
    {
      title: '项目类型',
      dataIndex: 'type',
      key: 'type',
      render: (t: number) => t === 1 ? <Tag color="blue">个人赛</Tag> : <Tag color="purple">接力赛</Tag>,
    },
    {
      title: '性别',
      dataIndex: 'gender',
      key: 'gender',
      render: (g: number) => {
        const map: Record<number, { color: string; text: string }> = {
          1: { color: 'blue', text: '男子' },
          2: { color: 'magenta', text: '女子' },
          3: { color: 'cyan', text: '混合' },
        }
        const info = map[g] || { color: 'default', text: '未知' }
        return <Tag color={info.color}>{info.text}</Tag>
      },
    },
    {
      title: '泳姿',
      dataIndex: 'stroke',
      key: 'stroke',
      render: (s: number) => strokeMap[s] || '-',
    },
    { title: '距离', dataIndex: 'distance', key: 'distance', render: (d: number) => d ? `${d}米` : '-' },
    {
      title: '接力人数',
      dataIndex: 'relay_count',
      key: 'relay_count',
      render: (c: number) => c > 1 ? `${c}人` : '-',
    },
    { title: '报名费', dataIndex: 'fee', key: 'fee', render: (f: number) => <span style={{ color: '#ff4d4f', fontWeight: 600 }}>¥{f}</span> },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      render: (s: number) => s === 1 ? <Tag color="green">开放报名</Tag> : <Tag color="default">已关闭</Tag>,
    },
  ]

  return (
    <Layout>
      <Card
        title={
          <Space>
            <TrophyOutlined style={{ color: '#1890ff' }} />
            比赛项目列表
          </Space>
        }
        extra={
          <Button icon={<ReloadOutlined />} onClick={loadData}>刷新</Button>
        }
      >
        <Table
          columns={columns}
          dataSource={data}
          rowKey="id"
          loading={loading}
          pagination={{
            pageSize: 20,
            showSizeChanger: true,
            showQuickJumper: true,
            showTotal: (t) => `共 ${t} 个项目`,
          }}
        />
      </Card>
    </Layout>
  )
}

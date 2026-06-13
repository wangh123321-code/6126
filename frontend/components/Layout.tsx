import { useState, useEffect } from 'react'
import { Layout, Menu, Avatar, Dropdown, Button, message } from 'antd'
import {
  DashboardOutlined,
  FormOutlined,
  UserOutlined,
  TrophyOutlined,
  CalendarOutlined,
  SettingOutlined,
  LogoutOutlined,
  TeamOutlined,
  FileTextOutlined,
} from '@ant-design/icons'
import { useRouter } from 'next/router'
import Link from 'next/link'
import { getUserInfo, removeToken } from '../utils/api'

const { Header, Sider, Content } = Layout

export default function AppLayout({ children }: { children: React.ReactNode }) {
  const router = useRouter()
  const [collapsed, setCollapsed] = useState(false)
  const [user, setUser] = useState<any>(null)

  useEffect(() => {
    const userInfo = getUserInfo()
    setUser(userInfo)
  }, [])

  const handleLogout = () => {
    removeToken()
    message.success('已退出登录')
    router.push('/login')
  }

  const userMenu = {
    items: [
      {
        key: 'profile',
        icon: <UserOutlined />,
        label: '个人中心',
      },
      {
        key: 'settings',
        icon: <SettingOutlined />,
        label: '设置',
      },
      {
        type: 'divider' as const,
      },
      {
        key: 'logout',
        icon: <LogoutOutlined />,
        label: '退出登录',
        onClick: handleLogout,
      },
    ],
  }

  const menuItems = [
    {
      key: '/dashboard',
      icon: <DashboardOutlined />,
      label: <Link href="/dashboard">工作台</Link>,
    },
    {
      key: '/register',
      icon: <FormOutlined />,
      label: <Link href="/register">报名管理</Link>,
    },
    {
      key: '/athletes',
      icon: <TeamOutlined />,
      label: <Link href="/athletes">运动员管理</Link>,
    },
    {
      key: '/events',
      icon: <TrophyOutlined />,
      label: <Link href="/events">比赛项目</Link>,
    },
    {
      key: '/scheduling',
      icon: <CalendarOutlined />,
      label: <Link href="/scheduling">编排管理</Link>,
    },
    {
      key: '/results',
      icon: <FileTextOutlined />,
      label: <Link href="/results">成绩管理</Link>,
    },
  ]

  const getSelectedKey = () => {
    const path = router.pathname
    if (path.startsWith('/register')) return '/register'
    if (path.startsWith('/athletes')) return '/athletes'
    if (path.startsWith('/events')) return '/events'
    if (path.startsWith('/scheduling')) return '/scheduling'
    if (path.startsWith('/results')) return '/results'
    return '/dashboard'
  }

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider
        trigger={null}
        collapsible
        collapsed={collapsed}
        theme="dark"
        width={220}
      >
        <div style={{
          height: 64,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          color: '#fff',
          fontSize: collapsed ? 16 : 18,
          fontWeight: 'bold',
          background: '#002140',
          borderBottom: '1px solid #003366',
        }}>
          {collapsed ? '游泳' : '游泳锦标赛报名'}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[getSelectedKey()]}
          items={menuItems}
        />
      </Sider>
      <Layout>
        <Header style={{
          padding: '0 24px',
          background: '#fff',
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          boxShadow: '0 1px 4px rgba(0,21,41,.08)',
        }}>
          <Button
            type="text"
            icon={collapsed ? <SettingOutlined rotate={90} /> : <SettingOutlined />}
            onClick={() => setCollapsed(!collapsed)}
            style={{ fontSize: '16px', width: 64, height: 64 }}
          />
          <div style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
            <span style={{ color: '#666' }}>
              {user?.real_name || user?.username || '用户'}
            </span>
            <Dropdown menu={userMenu} placement="bottomRight">
              <Avatar style={{ backgroundColor: '#1890ff', cursor: 'pointer' }}>
                {(user?.real_name || user?.username || 'U').charAt(0).toUpperCase()}
              </Avatar>
            </Dropdown>
          </div>
        </Header>
        <Content style={{ margin: '24px', padding: 24, background: '#f0f2f5', minHeight: 280 }}>
          {children}
        </Content>
      </Layout>
    </Layout>
  )
}

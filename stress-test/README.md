# 全国游泳冠军赛报名系统 - JMeter压测说明

## 测试目标

- **并发用户数**：5000
- **持续时间**：10分钟
- **接口成功率**：≥ 99.9%
- **P99响应时间**：< 500ms
- **峰值QPS**：≥ 10000

## 环境要求

- Apache JMeter 5.6+
- JDK 11+
- 测试机配置：16核CPU / 32GB内存以上（建议多台压力机分布式压测）
- 系统已通过 docker-compose up 完整启动

## 快速开始

### 1. 启动被测系统

```bash
cd ../
docker-compose up -d
```

等待所有服务健康检查通过（约2-3分钟）。

### 2. 非GUI模式执行压测（推荐）

```bash
cd stress-test
mkdir -p results

jmeter -n -t swimming-championship.jmx \
  -JBASE_URL=http://localhost:8000 \
  -JTHREAD_COUNT=5000 \
  -JDURATION=600 \
  -JRAMP_UP=60 \
  -l results/results.jtl \
  -e -o results/report
```

### 3. GUI模式调试脚本

```bash
jmeter -t swimming-championship.jmx
```

## 压测场景说明

| 线程组 | 并发数 | 持续 | 说明 |
|--------|--------|------|------|
| 用户登录预热 | 100 | 1次/用户 | 提前生成Token，避免登录接口成为瓶颈 |
| 报名高峰期主压测 | 5000 | 10分钟 | 混合场景：查询运动员(30%)/查询项目(20%)/提交报名(25%)/创建订单(15%)/查状态(10%) |
| 公共接口压测 | 500 | 10分钟 | 成绩公开查询接口（比赛现场大屏/官网高并发访问） |

## 关键指标采集

- **成功率（Success Rate）**：要求 ≥ 99.9%
- **响应时间（Response Time）**：
  - Average < 100ms
  - P90 < 200ms
  - P95 < 300ms
  - **P99 < 500ms**（核心指标）
  - P99.9 < 1000ms
- **吞吐量（Throughput）**：要求峰值 ≥ 10000 QPS
- **CPU/内存使用率**：服务端 < 80%
- **数据库连接池**：活跃连接 < 80%
- **Redis命中率**：≥ 95%

## 注意事项

1. 压测前确认数据库已有足量模拟数据（至少1万运动员、10万报名记录）
2. 报名提交会真实写入数据，建议使用独立测试库或压测后清理
3. 限流阈值默认10000 QPS，如需压测极限可临时调整 api-gateway 的 RATE_LIMIT_QPS
4. 分布式压测：在多台机器启动 `jmeter-server`，主控机加 `-R server1,server2`
5. 压测过程中通过 Prometheus (http://localhost:9090) 和 Grafana (http://localhost:3002) 实时监控

const express = require('express');
const http = require('http');
const { WebSocketServer } = require('ws');
const axios = require('axios');
const path = require('path');

const app = express();
const server = http.createServer(app);
const wss = new WebSocketServer({ server });

const API_URL = process.env.API_URL || 'http://api-gateway:8080/api/result/public';
const POLL_INTERVAL = 3000;
const MOCK_INTERVAL = 5000;
const PORT = process.env.PORT || 3000;

app.use(express.static(path.join(__dirname, 'public')));

let lastResultHash = '';
let mockMode = false;

const ATHLETE_NAMES = [
  '张雨霏', '李冰洁', '杨浚瑄', '余依婷', '覃海洋',
  '汪顺', '徐嘉余', '闫子贝', '潘展乐', '费立纬',
  '王浩宇', '季新杰', '何峻毅', '孙佳俊', '陈俊儿',
  '唐钱婷', '叶诗文', '刘湘', '张一璠', '朱梦惠'
];

const CLUBS = [
  '浙江队', '广东队', '北京队', '上海队', '山东队',
  '江苏队', '湖北队', '四川队', '辽宁队', '福建队'
];

const EVENTS = [
  '男子50米自由泳', '男子100米自由泳', '男子200米自由泳',
  '男子100米蝶泳', '男子200米蝶泳', '男子100米仰泳',
  '男子200米仰泳', '男子100米蛙泳', '男子200米蛙泳',
  '男子200米个人混合泳', '男子400米个人混合泳',
  '女子50米自由泳', '女子100米自由泳', '女子200米自由泳',
  '女子100米蝶泳', '女子200米蝶泳', '女子100米仰泳',
  '女子200米仰泳', '女子100米蛙泳', '女子200米蛙泳',
  '女子200米个人混合泳', '女子400米个人混合泳'
];

let mockEventIndex = 0;
let mockHeatIndex = 1;

function generateMockResult() {
  const eventName = EVENTS[mockEventIndex % EVENTS.length];
  const heat = mockHeatIndex;
  mockEventIndex++;
  if (mockEventIndex % 3 === 0) mockHeatIndex++;
  if (mockHeatIndex > 4) mockHeatIndex = 1;

  const lanes = [];
  const usedNames = new Set();
  const usedClubs = new Set();

  for (let i = 1; i <= 8; i++) {
    let name;
    do {
      name = ATHLETE_NAMES[Math.floor(Math.random() * ATHLETE_NAMES.length)];
    } while (usedNames.has(name));
    usedNames.add(name);

    let club;
    do {
      club = CLUBS[Math.floor(Math.random() * CLUBS.length)];
    } while (usedClubs.size < CLUBS.length && usedClubs.has(club) && usedClubs.size < 8);
    usedClubs.add(club);

    const baseSeconds = 45 + Math.random() * 30;
    const minutes = Math.floor(baseSeconds / 60);
    const seconds = (baseSeconds % 60).toFixed(2);

    lanes.push({
      lane: i,
      name,
      club,
      result: minutes > 0 ? `${minutes}:${seconds.padStart(5, '0')}` : seconds,
      resultSeconds: baseSeconds
    });
  }

  lanes.sort((a, b) => a.resultSeconds - b.resultSeconds);
  lanes.forEach((lane, idx) => {
    lane.rank = idx + 1;
    delete lane.resultSeconds;
  });

  return {
    type: 'result',
    eventName,
    heat,
    timestamp: new Date().toISOString(),
    lanes
  };
}

function hashResults(data) {
  return JSON.stringify(data);
}

async function pollApiForResults() {
  try {
    const response = await axios.get(API_URL, { timeout: 5000 });
    if (response.data) {
      const hash = hashResults(response.data);
      if (hash !== lastResultHash) {
        lastResultHash = hash;
        const message = JSON.stringify({
          type: 'result',
          data: response.data,
          timestamp: new Date().toISOString()
        });
        broadcast(message);
        if (mockMode) {
          console.log('[API] 恢复API连接，退出模拟模式');
          mockMode = false;
        }
      }
    }
  } catch (err) {
    if (!mockMode) {
      console.log('[API] 无法连接API，启用模拟模式');
      mockMode = true;
    }
  }
}

function startMockDataGenerator() {
  setInterval(() => {
    if (!mockMode) return;
    const result = generateMockResult();
    const message = JSON.stringify(result);
    broadcast(message);
    console.log(`[MOCK] 生成模拟数据: ${result.eventName} 第${result.heat}组`);
  }, MOCK_INTERVAL);
}

function broadcast(message) {
  let clientCount = 0;
  wss.clients.forEach((client) => {
    if (client.readyState === 1) {
      client.send(message);
      clientCount++;
    }
  });
  console.log(`[WS] 广播给 ${clientCount} 个客户端`);
}

wss.on('connection', (ws) => {
  console.log('[WS] 新客户端连接');
  ws.send(JSON.stringify({
    type: 'connected',
    message: '全国游泳冠军赛大屏系统已连接',
    mockMode,
    timestamp: new Date().toISOString()
  }));

  ws.on('close', () => {
    console.log('[WS] 客户端断开');
  });

  ws.on('error', (err) => {
    console.error('[WS] 连接错误:', err.message);
  });
});

function startRocketMQConsumer() {
  console.log('[RocketMQ] 生产环境RocketMQ消费者占位 - 需配置ROCKETMQ_TOPIC和ROCKETMQ_NAMESERVER');
}

setInterval(pollApiForResults, POLL_INTERVAL);
startMockDataGenerator();

if (process.env.ROCKETMQ_NAMESERVER) {
  startRocketMQConsumer();
}

server.listen(PORT, () => {
  console.log(`[SERVER] 大屏系统运行在 http://0.0.0.0:${PORT}`);
  console.log(`[SERVER] API地址: ${API_URL}`);
  console.log(`[SERVER] 模拟模式: API不可用时自动启用`);
});

-- ============================================
-- 全国游泳冠军赛报名系统 - 分片0
-- 分片规则：按 org_id % 4 = 0
-- ============================================

CREATE DATABASE IF NOT EXISTS swimming_shard_0 DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE swimming_shard_0;

-- 俱乐部/体育局表
CREATE TABLE IF NOT EXISTS clubs (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '报名单位ID，分片键',
    name VARCHAR(200) NOT NULL COMMENT '俱乐部/体育局名称',
    type TINYINT NOT NULL DEFAULT 1 COMMENT '类型：1-俱乐部 2-体育局',
    province VARCHAR(50) NOT NULL COMMENT '省份',
    city VARCHAR(50) COMMENT '城市',
    contact_name VARCHAR(50) COMMENT '联系人',
    contact_phone VARCHAR(20) COMMENT '联系电话',
    contact_email VARCHAR(100) COMMENT '联系邮箱',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-待审核 1-已通过 2-已拒绝',
    reject_reason VARCHAR(500) COMMENT '拒绝原因',
    review_time DATETIME COMMENT '审核时间',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='俱乐部/体育局表';

-- 用户表
CREATE TABLE IF NOT EXISTS users (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '所属单位ID，分片键',
    username VARCHAR(50) NOT NULL COMMENT '用户名',
    password VARCHAR(255) NOT NULL COMMENT '密码',
    real_name VARCHAR(50) COMMENT '真实姓名',
    phone VARCHAR(20) COMMENT '手机号',
    role TINYINT NOT NULL DEFAULT 1 COMMENT '角色：1-俱乐部管理员 2-系统管理员 3-裁判 4-仲裁委员',
    club_id BIGINT COMMENT '所属俱乐部ID',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：0-禁用 1-启用',
    last_login_time DATETIME COMMENT '最后登录时间',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_username (username),
    INDEX idx_org_id (org_id),
    INDEX idx_club_id (club_id),
    INDEX idx_phone (phone)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='用户表';

-- 运动员表
CREATE TABLE IF NOT EXISTS athletes (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '所属单位ID，分片键',
    club_id BIGINT NOT NULL COMMENT '所属俱乐部ID',
    name VARCHAR(50) NOT NULL COMMENT '姓名',
    id_card VARCHAR(18) NOT NULL COMMENT '身份证号',
    gender TINYINT NOT NULL COMMENT '性别：1-男 2-女',
    birthday DATE COMMENT '出生日期',
    age INT COMMENT '年龄',
    province VARCHAR(50) COMMENT '省份',
    city VARCHAR(50) COMMENT '城市',
    phone VARCHAR(20) COMMENT '联系电话',
    avatar VARCHAR(255) COMMENT '头像URL',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：0-禁用 1-正常',
    id_card_front VARCHAR(255) COMMENT '身份证正面照',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_club_id (club_id),
    INDEX idx_name_idcard (id_card),
    INDEX idx_name (name),
    UNIQUE KEY uk_org_idcard (org_id, id_card)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='运动员表';

-- 比赛项目表（全局表，每个分片都有完整数据）
CREATE TABLE IF NOT EXISTS events (
    id BIGINT PRIMARY KEY,
    name VARCHAR(100) NOT NULL COMMENT '项目名称',
    type TINYINT NOT NULL COMMENT '类型：1-个人赛 2-接力赛',
    gender TINYINT NOT NULL COMMENT '性别：1-男子 2-女子 3-混合',
    stroke TINYINT COMMENT '泳姿：1-自由泳 2-蛙泳 3-仰泳 4-蝶泳 5-混合泳',
    distance INT COMMENT '距离（米）',
    relay_count INT DEFAULT 1 COMMENT '接力人数',
    fee DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '报名费',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：0-关闭 1-开放报名',
    sort_order INT DEFAULT 0 COMMENT '排序',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_type (type),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='比赛项目表';

-- 报名表
CREATE TABLE IF NOT EXISTS registrations (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '报名单位ID，分片键',
    registration_no VARCHAR(32) NOT NULL COMMENT '报名编号',
    club_id BIGINT NOT NULL COMMENT '俱乐部ID',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    id_card VARCHAR(18) NOT NULL COMMENT '身份证号',
    total_items INT NOT NULL DEFAULT 0 COMMENT '报名项目数',
    total_fee DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '总费用',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-草稿 1-待支付 2-已支付 3-资格审查中 4-资格通过 5-资格拒绝',
    payment_status TINYINT NOT NULL DEFAULT 0 COMMENT '支付状态：0-未支付 1-已支付 2-已退款',
    qualification_review_by BIGINT COMMENT '资格审核人',
    qualification_review_time DATETIME COMMENT '资格审核时间',
    qualification_reject_reason VARCHAR(500) COMMENT '资格拒绝原因',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_registration_no (registration_no),
    INDEX idx_org_id (org_id),
    INDEX idx_club_id (club_id),
    INDEX idx_athlete_id (athlete_id),
    INDEX idx_status (status),
    INDEX idx_payment_status (payment_status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='报名表';

-- 报名项目表
CREATE TABLE IF NOT EXISTS registration_items (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '报名单位ID，分片键',
    registration_id BIGINT NOT NULL COMMENT '报名ID',
    event_id BIGINT NOT NULL COMMENT '项目ID',
    event_name VARCHAR(100) NOT NULL COMMENT '项目名称',
    is_relay TINYINT NOT NULL DEFAULT 0 COMMENT '是否接力：0-个人 1-接力',
    best_result VARCHAR(20) COMMENT '最好成绩',
    fee DECIMAL(10,2) NOT NULL DEFAULT 0.00 COMMENT '报名费',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：1-正常 0-取消',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_registration_id (registration_id),
    INDEX idx_event_id (event_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='报名项目表';

-- 接力队表
CREATE TABLE IF NOT EXISTS relay_teams (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '报名单位ID，分片键',
    team_name VARCHAR(100) NOT NULL COMMENT '接力队名称',
    event_id BIGINT NOT NULL COMMENT '项目ID',
    club_id BIGINT NOT NULL COMMENT '俱乐部ID',
    athlete_count INT NOT NULL DEFAULT 0 COMMENT '队员人数',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：1-正常 0-取消',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_event_id (event_id),
    INDEX idx_club_id (club_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='接力队表';

-- 接力队员表
CREATE TABLE IF NOT EXISTS relay_team_members (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '报名单位ID，分片键',
    relay_team_id BIGINT NOT NULL COMMENT '接力队ID',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    stroke_order INT COMMENT '棒次',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_relay_team_id (relay_team_id),
    INDEX idx_athlete_id (athlete_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='接力队员表';

-- 支付订单表
CREATE TABLE IF NOT EXISTS payments (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '报名单位ID，分片键',
    order_no VARCHAR(64) NOT NULL COMMENT '订单号',
    registration_id BIGINT NOT NULL COMMENT '报名ID',
    pay_type TINYINT NOT NULL COMMENT '支付方式：1-微信 2-支付宝',
    amount DECIMAL(10,2) NOT NULL COMMENT '支付金额',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-待支付 1-支付成功 2-支付失败 3-已退款',
    third_party_no VARCHAR(128) COMMENT '第三方支付单号',
    paid_at DATETIME COMMENT '支付时间',
    callback_count INT NOT NULL DEFAULT 0 COMMENT '回调次数',
    callback_data TEXT COMMENT '回调原始数据',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_order_no (order_no),
    INDEX idx_org_id (org_id),
    INDEX idx_registration_id (registration_id),
    INDEX idx_status (status),
    INDEX idx_pay_type (pay_type),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='支付订单表';

-- 编排表
CREATE TABLE IF NOT EXISTS schedules (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    event_id BIGINT NOT NULL COMMENT '项目ID',
    event_name VARCHAR(100) NOT NULL COMMENT '项目名称',
    heat_no INT NOT NULL COMMENT '组号',
    lane_no INT NOT NULL COMMENT '道号',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    club_name VARCHAR(200) COMMENT '俱乐部名称',
    seed_time VARCHAR(20) COMMENT '报名成绩',
    is_relay TINYINT NOT NULL DEFAULT 0 COMMENT '是否接力',
    relay_team_id BIGINT COMMENT '接力队ID',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：1-正常 2-弃权',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_event_id (event_id),
    INDEX idx_heat_no (heat_no),
    INDEX idx_athlete_id (athlete_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='编排表';

-- 成绩表
CREATE TABLE IF NOT EXISTS results (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    event_id BIGINT NOT NULL COMMENT '项目ID',
    event_name VARCHAR(100) NOT NULL COMMENT '项目名称',
    heat_no INT NOT NULL COMMENT '组号',
    lane_no INT NOT NULL COMMENT '道号',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    club_name VARCHAR(200) COMMENT '俱乐部名称',
    result_time VARCHAR(20) COMMENT '比赛成绩',
    `rank` INT COMMENT '排名',
    is_dq TINYINT NOT NULL DEFAULT 0 COMMENT '是否犯规：0-否 1-是',
    dq_reason VARCHAR(200) COMMENT '犯规原因',
    is_relay TINYINT NOT NULL DEFAULT 0 COMMENT '是否接力',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-预赛 1-半决赛 2-决赛',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_event_id (event_id),
    INDEX idx_athlete_id (athlete_id),
    INDEX idx_rank (`rank`),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='成绩表';

-- 仲裁审批表
CREATE TABLE IF NOT EXISTS arbitrations (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '相关单位ID',
    type TINYINT NOT NULL COMMENT '类型：1-编排修改 2-成绩修改 3-报名修改',
    related_id BIGINT NOT NULL COMMENT '关联数据ID',
    title VARCHAR(200) NOT NULL COMMENT '申请标题',
    reason TEXT NOT NULL COMMENT '申请原因',
    applicant_id BIGINT NOT NULL COMMENT '申请人ID',
    applicant_name VARCHAR(50) NOT NULL COMMENT '申请人姓名',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-待审批 1-审批通过 2-审批拒绝',
    approver_id BIGINT COMMENT '审批人ID',
    approver_name VARCHAR(50) COMMENT '审批人姓名',
    approve_time DATETIME COMMENT '审批时间',
    approve_opinion TEXT COMMENT '审批意见',
    before_data TEXT COMMENT '修改前数据',
    after_data TEXT COMMENT '修改后数据',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_type (type),
    INDEX idx_status (status),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='仲裁审批表';

-- 对账记录表
CREATE TABLE IF NOT EXISTS reconciliation_records (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    reconciliation_date DATE NOT NULL COMMENT '对账日期',
    org_id BIGINT COMMENT '单位ID',
    total_orders INT NOT NULL DEFAULT 0 COMMENT '订单总数',
    total_amount DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '总金额',
    pay_orders INT NOT NULL DEFAULT 0 COMMENT '支付订单数',
    pay_amount DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '支付金额',
    diff_orders INT NOT NULL DEFAULT 0 COMMENT '差异订单数',
    diff_amount DECIMAL(12,2) NOT NULL DEFAULT 0.00 COMMENT '差异金额',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-进行中 1-完成 2-有差异',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_date (reconciliation_date),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='对账记录表';

-- 对账差异表
CREATE TABLE IF NOT EXISTS reconciliation_diffs (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    reconciliation_id BIGINT NOT NULL COMMENT '对账记录ID',
    org_id BIGINT NOT NULL COMMENT '单位ID',
    order_no VARCHAR(64) NOT NULL COMMENT '订单号',
    diff_type TINYINT NOT NULL COMMENT '差异类型：1-金额不一致 2-状态不一致 3-有支付无报名 4-有报名无支付',
    registration_amount DECIMAL(10,2) COMMENT '报名金额',
    payment_amount DECIMAL(10,2) COMMENT '支付金额',
    registration_status TINYINT COMMENT '报名状态',
    payment_status TINYINT COMMENT '支付状态',
    handler_id BIGINT COMMENT '处理人ID',
    handle_status TINYINT NOT NULL DEFAULT 0 COMMENT '处理状态：0-待处理 1-已处理',
    handle_remark VARCHAR(500) COMMENT '处理备注',
    handle_time DATETIME COMMENT '处理时间',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_reconciliation_id (reconciliation_id),
    INDEX idx_org_id (org_id),
    INDEX idx_order_no (order_no),
    INDEX idx_handle_status (handle_status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='对账差异表';

-- 操作日志表
CREATE TABLE IF NOT EXISTS operation_logs (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT COMMENT '单位ID',
    user_id BIGINT COMMENT '操作用户ID',
    user_name VARCHAR(50) COMMENT '操作用户名',
    module VARCHAR(50) NOT NULL COMMENT '模块',
    action VARCHAR(50) NOT NULL COMMENT '操作',
    content TEXT COMMENT '操作内容',
    ip VARCHAR(50) COMMENT 'IP地址',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_user_id (user_id),
    INDEX idx_module (module),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='操作日志表';

-- ============================================
-- 初始化数据
-- ============================================

-- 初始化比赛项目
INSERT INTO events (id, name, type, gender, stroke, distance, relay_count, fee, status, sort_order) VALUES
(1, '男子50米自由泳', 1, 1, 1, 50, 1, 50.00, 1, 1),
(2, '男子100米自由泳', 1, 1, 1, 100, 1, 80.00, 1, 2),
(3, '男子200米自由泳', 1, 1, 1, 200, 1, 100.00, 1, 3),
(4, '男子400米自由泳', 1, 1, 1, 400, 1, 120.00, 1, 4),
(5, '男子50米蛙泳', 1, 1, 2, 50, 1, 50.00, 1, 5),
(6, '男子100米蛙泳', 1, 1, 2, 100, 1, 80.00, 1, 6),
(7, '男子50米仰泳', 1, 1, 3, 50, 1, 50.00, 1, 7),
(8, '男子100米仰泳', 1, 1, 3, 100, 1, 80.00, 1, 8),
(9, '男子50米蝶泳', 1, 1, 4, 50, 1, 50.00, 1, 9),
(10, '男子100米蝶泳', 1, 1, 4, 100, 1, 80.00, 1, 10),
(11, '男子200米个人混合泳', 1, 1, 5, 200, 1, 100.00, 1, 11),
(12, '男子4x100米自由泳接力', 2, 1, 1, 400, 4, 300.00, 1, 12),
(13, '男子4x100米混合泳接力', 2, 1, 5, 400, 4, 300.00, 1, 13),
(14, '女子50米自由泳', 1, 2, 1, 50, 1, 50.00, 1, 14),
(15, '女子100米自由泳', 1, 2, 1, 100, 1, 80.00, 1, 15),
(16, '女子200米自由泳', 1, 2, 1, 200, 1, 100.00, 1, 16),
(17, '女子400米自由泳', 1, 2, 1, 400, 1, 120.00, 1, 17),
(18, '女子50米蛙泳', 1, 2, 2, 50, 1, 50.00, 1, 18),
(19, '女子100米蛙泳', 1, 2, 2, 100, 1, 80.00, 1, 19),
(20, '女子50米仰泳', 1, 2, 3, 50, 1, 50.00, 1, 20),
(21, '女子100米仰泳', 1, 2, 3, 100, 1, 80.00, 1, 21),
(22, '女子50米蝶泳', 1, 2, 4, 50, 1, 50.00, 1, 22),
(23, '女子100米蝶泳', 1, 2, 4, 100, 1, 80.00, 1, 23),
(24, '女子200米个人混合泳', 1, 2, 5, 200, 1, 100.00, 1, 24),
(25, '女子4x100米自由泳接力', 2, 2, 1, 400, 4, 300.00, 1, 25),
(26, '女子4x100米混合泳接力', 2, 2, 5, 400, 4, 300.00, 1, 26);

-- 初始化管理员用户（密码：admin123，使用bcrypt加密）
INSERT INTO users (org_id, username, password, real_name, role, status) VALUES
(0, 'admin', '$2a$10$N9qo8uLO/rJnLpWbXzKzq1rGzKzq1rGzKzq1rGzKzq1rGzKzq1rG', '系统管理员', 2, 1);

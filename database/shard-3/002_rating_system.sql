-- ============================================
-- 运动员历史成绩与积分系统 - 新增表
-- ============================================

USE swimming_shard_0;

-- 赛事级别表
CREATE TABLE IF NOT EXISTS event_levels (
    id TINYINT PRIMARY KEY COMMENT '级别ID：1-全国赛 2-省赛 3-市赛',
    name VARCHAR(50) NOT NULL COMMENT '级别名称',
    weight DECIMAL(3,2) NOT NULL COMMENT '权重系数',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_weight (weight)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='赛事级别表';

INSERT INTO event_levels (id, name, weight) VALUES
(1, '全国赛', 1.00),
(2, '省赛', 0.70),
(3, '市赛', 0.40);

-- 历史赛事表
CREATE TABLE IF NOT EXISTS historical_events (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '主办单位ID',
    name VARCHAR(200) NOT NULL COMMENT '赛事名称',
    level_id TINYINT NOT NULL COMMENT '赛事级别',
    start_date DATE NOT NULL COMMENT '开始日期',
    end_date DATE COMMENT '结束日期',
    location VARCHAR(200) COMMENT '举办地点',
    status TINYINT NOT NULL DEFAULT 1 COMMENT '状态：0-草稿 1-已完成',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_level_id (level_id),
    INDEX idx_start_date (start_date),
    INDEX idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='历史赛事表';

-- 历史成绩表
CREATE TABLE IF NOT EXISTS historical_results (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '单位ID，分片键',
    historical_event_id BIGINT NOT NULL COMMENT '历史赛事ID',
    event_id BIGINT NOT NULL COMMENT '比赛项目ID（对应events表）',
    event_name VARCHAR(100) NOT NULL COMMENT '项目名称',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    club_id BIGINT NOT NULL COMMENT '俱乐部ID',
    club_name VARCHAR(200) COMMENT '俱乐部名称',
    result_time VARCHAR(20) NOT NULL COMMENT '比赛成绩',
    result_seconds DECIMAL(10,3) NOT NULL COMMENT '成绩秒数',
    `rank` INT COMMENT '赛事内排名',
    heat_no INT COMMENT '组号',
    lane_no INT COMMENT '道号',
    is_relay TINYINT NOT NULL DEFAULT 0 COMMENT '是否接力',
    is_dq TINYINT NOT NULL DEFAULT 0 COMMENT '是否犯规',
    competition_date DATE NOT NULL COMMENT '比赛日期',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_historical_event_id (historical_event_id),
    INDEX idx_event_id (event_id),
    INDEX idx_athlete_id (athlete_id),
    INDEX idx_club_id (club_id),
    INDEX idx_competition_date (competition_date),
    INDEX idx_result_seconds (result_seconds)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='历史成绩表';

-- 运动员能力积分表（按项目维度）
CREATE TABLE IF NOT EXISTS athlete_ratings (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '单位ID，分片键',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    club_id BIGINT NOT NULL COMMENT '俱乐部ID',
    event_id BIGINT NOT NULL COMMENT '比赛项目ID',
    event_name VARCHAR(100) NOT NULL COMMENT '项目名称',
    rating_score INT NOT NULL DEFAULT 0 COMMENT '能力积分 0-2000',
    best_result_time VARCHAR(20) COMMENT '近三年最好成绩',
    best_result_seconds DECIMAL(10,3) COMMENT '最好成绩秒数',
    best_result_date DATE COMMENT '最好成绩日期',
    best_event_level TINYINT COMMENT '最好成绩赛事级别',
    weighted_result_seconds DECIMAL(10,3) COMMENT '加权成绩秒数（考虑时间衰减和赛事权重）',
    total_participations INT NOT NULL DEFAULT 0 COMMENT '参赛总次数',
    last_calculated_at DATETIME NOT NULL COMMENT '最后计算时间',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_athlete_event (org_id, athlete_id, event_id),
    INDEX idx_org_id (org_id),
    INDEX idx_athlete_id (athlete_id),
    INDEX idx_event_id (event_id),
    INDEX idx_club_id (club_id),
    INDEX idx_rating_score (rating_score),
    INDEX idx_weighted_result (weighted_result_seconds)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='运动员能力积分表';

-- 积分计算日志表
CREATE TABLE IF NOT EXISTS rating_calc_logs (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '单位ID',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    event_id BIGINT NOT NULL COMMENT '项目ID',
    old_rating INT NOT NULL COMMENT '旧积分',
    new_rating INT NOT NULL COMMENT '新积分',
    old_weighted_seconds DECIMAL(10,3) COMMENT '旧加权秒数',
    new_weighted_seconds DECIMAL(10,3) COMMENT '新加权秒数',
    calc_method VARCHAR(50) COMMENT '计算方式：initial/update/recalc',
    trigger_source VARCHAR(100) COMMENT '触发源',
    detail_json TEXT COMMENT '计算详情JSON',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_athlete_id (athlete_id),
    INDEX idx_event_id (event_id),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='积分计算日志表';

-- 项目基准成绩表（FINA标准换算参考）
CREATE TABLE IF NOT EXISTS event_benchmarks (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    event_id BIGINT NOT NULL COMMENT '比赛项目ID',
    gender TINYINT NOT NULL COMMENT '性别：1-男 2-女',
    distance INT NOT NULL COMMENT '距离（米）',
    stroke TINYINT COMMENT '泳姿',
    world_record_seconds DECIMAL(10,3) NOT NULL COMMENT '世界纪录秒数',
    national_record_seconds DECIMAL(10,3) COMMENT '全国纪录秒数',
    fina_base_a DECIMAL(10,4) COMMENT 'FINA公式参数A',
    fina_base_b DECIMAL(10,4) COMMENT 'FINA公式参数B',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_event_gender (event_id, gender),
    INDEX idx_event_id (event_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='项目基准成绩表';

-- 编排公平性评估报告表
CREATE TABLE IF NOT EXISTS schedule_fairness_reports (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    event_id BIGINT NOT NULL COMMENT '项目ID',
    total_athletes INT NOT NULL COMMENT '参赛总人数',
    heat_count INT NOT NULL COMMENT '组数',
    avg_integral DECIMAL(10,2) COMMENT '各组平均积分',
    integral_std_dev DECIMAL(10,4) COMMENT '各组平均积分标准差',
    integral_cv DECIMAL(10,4) COMMENT '变异系数',
    club_conflict_count INT NOT NULL DEFAULT 0 COMMENT '同俱乐部相邻道次冲突数',
    club_conflict_rate DECIMAL(5,4) COMMENT '同俱乐部冲突率',
    club_gap_2_count INT COMMENT '间隔2条及以上道次的同俱乐部队员对数',
    club_gap_1_count INT COMMENT '间隔1条道次的同俱乐部队员对数',
    club_gap_0_count INT COMMENT '相邻道次的同俱乐部队员对数',
    disabled_lane_score DECIMAL(5,2) COMMENT '残疾人泳道分配得分(0-100)',
    rookie_veteran_mix_score DECIMAL(5,2) COMMENT '新老穿插得分(0-100)',
    coach_group_score DECIMAL(5,2) COMMENT '同教练组别间隔得分(0-100)',
    monte_carlo_top3_balance DECIMAL(5,2) COMMENT 'Monte Carlo前三名均衡度得分',
    overall_score DECIMAL(5,2) NOT NULL COMMENT '综合公平性得分(0-100)',
    need_manual_review TINYINT NOT NULL DEFAULT 0 COMMENT '是否需要人工复核',
    review_reason VARCHAR(500) COMMENT '复核原因',
    random_seed BIGINT COMMENT '使用的随机种子',
    generation_ms INT COMMENT '编排耗时（毫秒）',
    ga_generations INT COMMENT 'GA迭代代数',
    created_by BIGINT COMMENT '创建人ID',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_event_id (event_id),
    INDEX idx_overall_score (overall_score),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='编排公平性评估报告表';

-- 候补名单表
CREATE TABLE IF NOT EXISTS waitlist_entries (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '单位ID，分片键',
    event_id BIGINT NOT NULL COMMENT '项目ID',
    athlete_id BIGINT NOT NULL COMMENT '运动员ID',
    athlete_name VARCHAR(50) NOT NULL COMMENT '运动员姓名',
    club_id BIGINT NOT NULL COMMENT '俱乐部ID',
    club_name VARCHAR(200) COMMENT '俱乐部名称',
    rating_score INT NOT NULL DEFAULT 0 COMMENT '能力积分',
    seed_time VARCHAR(20) COMMENT '报名成绩',
    seed_seconds DECIMAL(10,3) COMMENT '报名成绩秒数',
    composite_score DECIMAL(10,2) COMMENT '综合排序分',
    waitlist_rank INT NOT NULL COMMENT '候补排名',
    status TINYINT NOT NULL DEFAULT 0 COMMENT '状态：0-候补中 1-已递补 2-已取消',
    promoted_at DATETIME COMMENT '递补时间',
    promoted_to_heat INT COMMENT '递补到的组号',
    promoted_to_lane INT COMMENT '递补到的道号',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_event_id (event_id),
    INDEX idx_status (status),
    INDEX idx_composite_score (composite_score)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='候补名单表';

-- 退赛重排日志表
CREATE TABLE IF NOT EXISTS withdrawal_rearrange_logs (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    org_id BIGINT NOT NULL COMMENT '单位ID',
    event_id BIGINT NOT NULL COMMENT '项目ID',
    withdrawn_athlete_id BIGINT NOT NULL COMMENT '退赛运动员ID',
    withdrawn_athlete_name VARCHAR(50) NOT NULL,
    withdrawn_heat INT NOT NULL,
    withdrawn_lane INT NOT NULL,
    promoted_athlete_id BIGINT COMMENT '递补运动员ID',
    promoted_athlete_name VARCHAR(50),
    affected_heat_count INT NOT NULL DEFAULT 0 COMMENT '受影响组数',
    affected_athlete_count INT NOT NULL DEFAULT 0 COMMENT '受影响运动员数',
    rearrange_method VARCHAR(50) COMMENT '重排策略：min-impact/full-regenerate',
    detail_json TEXT COMMENT '重排详情JSON',
    operator_id BIGINT COMMENT '操作人ID',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_org_id (org_id),
    INDEX idx_event_id (event_id),
    INDEX idx_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='退赛重排日志表';

-- 运动员扩展信息表
ALTER TABLE athletes
ADD COLUMN IF NOT EXISTS coach_id BIGINT COMMENT '主管教练ID',
ADD COLUMN IF NOT EXISTS coach_name VARCHAR(50) COMMENT '主管教练姓名',
ADD COLUMN IF NOT EXISTS is_disabled TINYINT NOT NULL DEFAULT 0 COMMENT '是否残疾人运动员：0-否 1-是',
ADD COLUMN IF NOT EXISTS disability_type VARCHAR(50) COMMENT '残疾类型',
ADD COLUMN IF NOT EXISTS disability_class VARCHAR(20) COMMENT '残疾分级',
ADD COLUMN IF NOT EXISTS is_rookie TINYINT NOT NULL DEFAULT 1 COMMENT '是否新人（首次参赛）：0-否 1-是',
ADD INDEX IF NOT EXISTS idx_coach_id (coach_id),
ADD INDEX IF NOT EXISTS idx_is_disabled (is_disabled),
ADD INDEX IF NOT EXISTS idx_is_rookie (is_rookie);

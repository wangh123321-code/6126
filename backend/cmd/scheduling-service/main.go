package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"sort"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/middleware"
	"swimming-championship/internal/mq"
	"swimming-championship/internal/rating"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/response"
	sched "swimming-championship/internal/scheduling"
	"swimming-championship/internal/utils"
	"time"

	"github.com/gin-gonic/gin"
)

type Schedule struct {
	ID           int64   `json:"id"`
	EventID      int64   `json:"event_id"`
	EventName    string  `json:"event_name"`
	HeatNo       int     `json:"heat_no"`
	LaneNo       int     `json:"lane_no"`
	AthleteID    int64   `json:"athlete_id"`
	AthleteName  string  `json:"athlete_name"`
	ClubName     string  `json:"club_name"`
	SeedTime     string  `json:"seed_time"`
	RatingScore  int     `json:"rating_score"`
	IsRelay      int     `json:"is_relay"`
	RelayTeamID  int64   `json:"relay_team_id,omitempty"`
	Status       int     `json:"status"`
	CreatedAt    string  `json:"created_at"`
}

type Arbitration struct {
	ID             int64  `json:"id"`
	OrgID          int64  `json:"org_id"`
	Type           int    `json:"type"`
	RelatedID      int64  `json:"related_id"`
	Title          string `json:"title"`
	Reason         string `json:"reason"`
	ApplicantID    int64  `json:"applicant_id"`
	ApplicantName  string `json:"applicant_name"`
	Status         int    `json:"status"`
	ApproverID     int64  `json:"approver_id,omitempty"`
	ApproverName   string `json:"approver_name,omitempty"`
	ApproveTime    string `json:"approve_time,omitempty"`
	ApproveOpinion string `json:"approve_opinion,omitempty"`
	BeforeData     string `json:"before_data,omitempty"`
	AfterData      string `json:"after_data,omitempty"`
	CreatedAt      string `json:"created_at"`
}

const (
	LanesPerHeat = 8
	ArbTypeSchedule     = 1
	ArbTypeResult       = 2
	ArbTypeRegistration = 3
	ArbStatusPending    = 0
	ArbStatusApproved   = 1
	ArbStatusRejected   = 2
)

var (
	schedHandler *sched.Handler
	ratingSvc    *rating.RatingService
)

func main() {
	config.LoadConfig()
	database.InitDB()
	redis.InitRedis()
	mq.InitMQ()

	schedHandler = sched.NewHandler()
	ratingSvc = rating.NewRatingService()

	defer database.CloseDB()
	defer redis.CloseRedis()
	defer mq.CloseMQ()

	r := gin.Default()
	r.Use(middleware.CORSMiddleware())

	r.GET("/health", healthCheck)

	schedGroup := r.Group("/scheduling")
	{
		schedGroup.GET("", listSchedules)
		schedGroup.GET("/event/:event_id", getSchedulesByEvent)
		schedGroup.POST("/generate", middleware.JWTAuth(), middleware.RoleAuth(2, 3), generateSchedules)
		schedGroup.POST("/regenerate", middleware.JWTAuth(), middleware.RoleAuth(2, 3), regenerateSchedules)
		schedGroup.POST("/smart-regenerate", middleware.JWTAuth(), middleware.RoleAuth(2, 3), smartRegenerateSchedules)
		schedGroup.GET("/heats", getHeatList)

		schedGroup.GET("/fairness-report/:event_id", getFairnessReport)
		schedGroup.POST("/recalc-ratings/:event_id", middleware.JWTAuth(), middleware.RoleAuth(2, 3), recalcEventRatings)
		schedGroup.GET("/athlete-rating/:athlete_id/:event_id", getAthleteRating)
		schedGroup.POST("/withdraw", middleware.JWTAuth(), middleware.RoleAuth(2, 3), handleWithdrawal)
		schedGroup.GET("/waitlist/:event_id", getWaitlist)
		schedGroup.POST("/waitlist/generate", middleware.JWTAuth(), middleware.RoleAuth(2, 3), generateWaitlist)

		arb := schedGroup.Group("/arbitration")
		arb.Use(middleware.JWTAuth())
		{
			arb.GET("", listArbitrations)
			arb.POST("", createArbitration)
			arb.GET("/:id", getArbitration)
			arb.POST("/:id/approve", middleware.RoleAuth(4), approveArbitration)
			arb.POST("/:id/reject", middleware.RoleAuth(4), rejectArbitration)
		}
	}

	log.Printf("Scheduling service starting on port %s", config.AppConfig.ServicePort)
	r.Run(":" + config.AppConfig.ServicePort)
}

func healthCheck(c *gin.Context) {
	response.Success(c, gin.H{"status": "ok"})
}

func listSchedules(c *gin.Context) {
	eventID := c.Query("event_id")
	heatNo := c.Query("heat_no")
	var schedules []Schedule

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		query := `SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
			club_name, seed_time, is_relay, relay_team_id, status, created_at
			FROM schedules WHERE 1=1`
		var args []interface{}
		if eventID != "" {
			query += " AND event_id = ?"
			args = append(args, eventID)
		}
		if heatNo != "" {
			query += " AND heat_no = ?"
			args = append(args, heatNo)
		}
		query += " ORDER BY event_id, heat_no, lane_no"
		rows, err := db.Query(query, args...)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var s Schedule
			rows.Scan(&s.ID, &s.EventID, &s.EventName, &s.HeatNo, &s.LaneNo,
				&s.AthleteID, &s.AthleteName, &s.ClubName, &s.SeedTime,
				&s.IsRelay, &s.RelayTeamID, &s.Status, &s.CreatedAt)
			schedules = append(schedules, s)
		}
	}
	response.Success(c, schedules)
}

func getSchedulesByEvent(c *gin.Context) {
	eventID := utils.StringToInt64(c.Param("event_id"))
	var schedules []Schedule
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		rows, err := db.Query(`SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
			club_name, seed_time, is_relay, relay_team_id, status
			FROM schedules WHERE event_id = ? ORDER BY heat_no, lane_no`, eventID)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var s Schedule
			rows.Scan(&s.ID, &s.EventID, &s.EventName, &s.HeatNo, &s.LaneNo,
				&s.AthleteID, &s.AthleteName, &s.ClubName, &s.SeedTime,
				&s.IsRelay, &s.RelayTeamID, &s.Status)
			schedules = append(schedules, s)
		}
	}
	response.Success(c, schedules)
}

func generateSchedules(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)

	var req struct {
		EventID    int64 `json:"event_id" binding:"required"`
		RandomSeed int64 `json:"random_seed"`
		CustomLanes  int   `json:"lanes_per_heat"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	lockKey := "sched:lock:" + utils.Int64ToString(req.EventID)
	locked, _ := redis.SetNX(lockKey, "1", 5*time.Minute)
	if !locked {
		response.BusinessError(c, "正在生成编排，请稍后")
		return
	}
	defer redis.Del(lockKey)

	startTime := time.Now()
	eventName, isRelay, gender := schedHandler.GetEventInfo(req.EventID)
	if eventName == "" {
		response.BusinessError(c, "项目不存在")
		return
	}

	entries, err := schedHandler.LoadEventEntries(req.EventID, eventName, isRelay)
	if err != nil {
		response.ServerError(c, "加载参赛数据失败")
		return
	}
	if len(entries) == 0 {
		response.BusinessError(c, "没有符合条件的参赛选手")
		return
	}

	schedHandler.CalcAllMissingRatings(req.EventID, entries, gender)
	athletes := schedHandler.BuildSchedulingAthletes(entries, gender, req.EventID)

	gaConfig := sched.DefaultGAConfig()
	if req.RandomSeed != 0 {
		gaConfig.RandomSeed = req.RandomSeed
	}
	if req.CustomLanes > 0 {
		gaConfig.LanesPerHeat = req.CustomLanes
	}
	if len(athletes) >= 500 {
		gaConfig.PopulationSize = 300
		gaConfig.MaxGenerations = 400
	}
	if len(athletes) >= 1000 {
		gaConfig.PopulationSize = 250
		gaConfig.MaxGenerations = 350
	}

	gaEngine := sched.NewGAEngine(athletes, gaConfig)
	scheduleResult := gaEngine.Run()
	elapsedMs := time.Since(startTime).Milliseconds()

	evaluator := sched.NewFairnessEvaluator(scheduleResult.Assignments, scheduleResult.HeatCount, gaConfig.LanesPerHeat)
	fairnessReport := evaluator.Evaluate(scheduleResult.GenerationUsed, elapsedMs, gaConfig.RandomSeed, 0)
	fairnessReport.EventID = req.EventID

	schedHandler.SaveAssignmentsToDB(req.EventID, eventName, scheduleResult.Assignments, isRelay)
	schedHandler.SaveFairnessReport(req.EventID, len(athletes), fairnessReport, userID)
	_ = schedHandler.GenerateWaitlistToDB(req.EventID, entries, athletes, gaConfig.LanesPerHeat)

	schedHandler.SendGenerationMQ(req.EventID, eventName, scheduleResult.HeatCount, len(entries),
		userID, username, fairnessReport, elapsedMs, scheduleResult.GenerationUsed, scheduleResult.ClubConflictRate)

	response.Success(c, gin.H{
		"event_id":           req.EventID,
		"event_name":         eventName,
		"heat_count":         scheduleResult.HeatCount,
		"total_count":        len(entries),
		"fairness_report":    fairnessReport,
		"generation_ms":      elapsedMs,
		"ga_generations":     scheduleResult.GenerationUsed,
		"club_conflict_rate": scheduleResult.ClubConflictRate,
		"fitness":            scheduleResult.Fitness,
	})
}

func regenerateSchedules(c *gin.Context) {
	var req struct {
		EventID int64  `json:"event_id" binding:"required"`
		Reason  string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)
	orgID := middleware.GetOrgID(c)

	var beforeData []Schedule
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		rows, _ := db.Query(`SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name, club_name
			FROM schedules WHERE event_id = ?`, req.EventID)
		if rows != nil {
			for rows.Next() {
				var s Schedule
				rows.Scan(&s.ID, &s.EventID, &s.HeatNo, &s.LaneNo, &s.AthleteID, &s.AthleteName, &s.ClubName)
				beforeData = append(beforeData, s)
			}
			rows.Close()
		}
	}
	beforeJSON, _ := json.Marshal(beforeData)
	afterJSON, _ := json.Marshal([]Schedule{})

	shardIndex := 0
	if orgID > 0 {
		shardIndex = config.GetShardIndex(orgID)
	}
	db := database.GetDBByShard(shardIndex)
	result, err := db.Exec(`INSERT INTO arbitrations (org_id, type, related_id, title, reason, applicant_id, applicant_name,
		status, before_data, after_data) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		orgID, ArbTypeSchedule, req.EventID, "重新生成编排申请", req.Reason,
		userID, username, ArbStatusPending, string(beforeJSON), string(afterJSON))
	if err != nil {
		response.ServerError(c, "提交仲裁申请失败")
		return
	}
	arbID, _ := result.LastInsertId()

	mq.SendMessage(mq.TopicScheduling, "arbitration_created", utils.Int64ToString(arbID), gin.H{
		"arbitration_id": arbID, "type": ArbTypeSchedule, "related_id": req.EventID,
		"title": "重新生成编排申请", "applicant": username, "reason": req.Reason, "status": ArbStatusPending,
	})
	response.Success(c, gin.H{"event_id": req.EventID, "arbitration_id": arbID, "status": "pending",
		"message": "已提交仲裁审批，待仲裁委员审核通过后才会重新生成编排"})
}

func smartRegenerateSchedules(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)

	var req struct {
		EventID    int64 `json:"event_id" binding:"required"`
		RandomSeed int64 `json:"random_seed"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	lockKey := "sched:lock:" + utils.Int64ToString(req.EventID)
	locked, _ := redis.SetNX(lockKey, "1", 5*time.Minute)
	if !locked {
		response.BusinessError(c, "正在生成编排，请稍后")
		return
	}
	defer redis.Del(lockKey)

	startTime := time.Now()
	eventName, isRelay, gender := schedHandler.GetEventInfo(req.EventID)
	if eventName == "" {
		response.BusinessError(c, "项目不存在")
		return
	}

	entries, err := schedHandler.LoadEventEntries(req.EventID, eventName, isRelay)
	if err != nil || len(entries) == 0 {
		response.BusinessError(c, "没有符合条件的参赛选手")
		return
	}

	schedHandler.CalcAllMissingRatings(req.EventID, entries, gender)
	athletes := schedHandler.BuildSchedulingAthletes(entries, gender, req.EventID)

	gaConfig := sched.DefaultGAConfig()
	if req.RandomSeed != 0 {
		gaConfig.RandomSeed = req.RandomSeed
	} else {
		gaConfig.RandomSeed = time.Now().UnixNano()
	}

	gaEngine := sched.NewGAEngine(athletes, gaConfig)
	scheduleResult := gaEngine.Run()
	elapsedMs := time.Since(startTime).Milliseconds()

	evaluator := sched.NewFairnessEvaluator(scheduleResult.Assignments, scheduleResult.HeatCount, gaConfig.LanesPerHeat)
	fairnessReport := evaluator.Evaluate(scheduleResult.GenerationUsed, elapsedMs, gaConfig.RandomSeed, 0)
	fairnessReport.EventID = req.EventID

	schedHandler.SaveAssignmentsToDB(req.EventID, eventName, scheduleResult.Assignments, isRelay)
	schedHandler.SaveFairnessReport(req.EventID, len(athletes), fairnessReport, userID)

	schedHandler.SendGenerationMQ(req.EventID, eventName, scheduleResult.HeatCount, len(entries),
		userID, username, fairnessReport, elapsedMs, scheduleResult.GenerationUsed, scheduleResult.ClubConflictRate)

	response.Success(c, gin.H{
		"event_id":           req.EventID,
		"event_name":         eventName,
		"heat_count":         scheduleResult.HeatCount,
		"total_count":        len(entries),
		"fairness_report":    fairnessReport,
		"generation_ms":      elapsedMs,
		"ga_generations":     scheduleResult.GenerationUsed,
		"random_seed":        gaConfig.RandomSeed,
		"club_conflict_rate": scheduleResult.ClubConflictRate,
		"fitness":            scheduleResult.Fitness,
	})
}

func getFairnessReport(c *gin.Context) {
	eventID := utils.StringToInt64(c.Param("event_id"))
	type ReportData struct {
		EventID               int64                  `json:"event_id"`
		TotalAthletes         int                    `json:"total_athletes"`
		HeatCount             int                    `json:"heat_count"`
		AvgIntegral           float64                `json:"avg_integral"`
		IntegralStdDev        float64                `json:"integral_std_dev"`
		IntegralCV            float64                `json:"integral_cv"`
		ClubConflictCount     int                    `json:"club_conflict_count"`
		ClubConflictRate      float64                `json:"club_conflict_rate"`
		ClubGapStats          map[string]int         `json:"club_gap_stats"`
		DisabledLaneScore     float64                `json:"disabled_lane_score"`
		RookieVeteranMixScore float64                `json:"rookie_veteran_mix_score"`
		CoachGroupScore       float64                `json:"coach_group_score"`
		MonteCarloTop3Balance float64                `json:"monte_carlo_top3_balance"`
		OverallScore          float64                `json:"overall_score"`
		NeedManualReview      bool                   `json:"need_manual_review"`
		ReviewReason          string                 `json:"review_reason"`
		GenerationMs          int64                  `json:"generation_ms"`
		GAGenerations         int                    `json:"ga_generations"`
		RandomSeed            int64                  `json:"random_seed"`
		CreatedAt             string                 `json:"created_at"`
	}

	var report ReportData
	found := false
	var needReview int
	var created sql.NullString
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var gap0, gap1, gap2 sql.NullInt64
		err := db.QueryRow(`SELECT event_id, total_athletes, heat_count, avg_integral, integral_std_dev, integral_cv,
			club_conflict_count, club_conflict_rate, club_gap_2_count, club_gap_1_count, club_gap_0_count,
			disabled_lane_score, rookie_veteran_mix_score, coach_group_score,
			monte_carlo_top3_balance, overall_score, need_manual_review,
			review_reason, generation_ms, ga_generations, random_seed, created_at
			FROM schedule_fairness_reports WHERE event_id = ? ORDER BY id DESC LIMIT 1`, eventID).Scan(
			&report.EventID, &report.TotalAthletes, &report.HeatCount,
			&report.AvgIntegral, &report.IntegralStdDev, &report.IntegralCV,
			&report.ClubConflictCount, &report.ClubConflictRate, &gap2, &gap1, &gap0,
			&report.DisabledLaneScore, &report.RookieVeteranMixScore, &report.CoachGroupScore,
			&report.MonteCarloTop3Balance, &report.OverallScore, &needReview,
			&report.ReviewReason, &report.GenerationMs, &report.GAGenerations, &report.RandomSeed, &created)
		if err == nil {
			report.NeedManualReview = needReview == 1
			report.ClubGapStats = map[string]int{"gap_0": 0, "gap_1": 0, "gap_2_plus": 0}
			if gap0.Valid {
				report.ClubGapStats["gap_0"] = int(gap0.Int64)
			}
			if gap1.Valid {
				report.ClubGapStats["gap_1"] = int(gap1.Int64)
			}
			if gap2.Valid {
				report.ClubGapStats["gap_2_plus"] = int(gap2.Int64)
			}
			if created.Valid {
				report.CreatedAt = created.String
			}
			found = true
			break
		}
	}
	if !found {
		response.BusinessError(c, "未找到公平性评估报告，请先生成编排")
		return
	}
	response.Success(c, report)
}

func recalcEventRatings(c *gin.Context) {
	eventID := utils.StringToInt64(c.Param("event_id"))
	count, err := ratingSvc.RecalcAllRatingsForEvent(eventID)
	if err != nil {
		response.ServerError(c, "重新计算积分失败")
		return
	}
	response.Success(c, gin.H{"event_id": eventID, "recalc_count": count,
		"message": "成功重新计算了 " + utils.IntToString(count) + " 名运动员积分"})
}

func getAthleteRating(c *gin.Context) {
	athleteID := utils.StringToInt64(c.Param("athlete_id"))
	eventID := utils.StringToInt64(c.Param("event_id"))

	var ratingData interface{}
	found := false
	for shard := 0; shard < database.GetShardCount(); shard++ {
		db := database.GetDBByShard(shard)
		var orgID int64
		row := db.QueryRow(`SELECT org_id FROM athletes WHERE id = ?`, athleteID)
		if err := row.Scan(&orgID); err == nil {
			rt, rErr := ratingSvc.GetAthleteRating(orgID, athleteID, eventID)
			if rErr == nil && rt != nil {
				ratingData = gin.H{
					"athlete_id":             rt.AthleteID,
					"athlete_name":           rt.AthleteName,
					"event_id":               rt.EventID,
					"event_name":             rt.EventName,
					"rating_score":           rt.RatingScore,
					"best_result_time":       rt.BestResultTime,
					"best_result_seconds":    rt.BestResultSeconds,
					"weighted_result_seconds": rt.WeightedResultSeconds,
					"total_participations":   rt.TotalParticipations,
					"last_calculated_at":     rt.LastCalculatedAt.Format("2006-01-02 15:04:05"),
				}
				found = true
			}
			break
		}
	}
	if !found {
		response.BusinessError(c, "未找到该运动员的积分数据")
		return
	}
	response.Success(c, ratingData)
}

func handleWithdrawal(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)
	orgID := middleware.GetOrgID(c)

	var req struct {
		EventID         int64  `json:"event_id" binding:"required"`
		AthleteID       int64  `json:"athlete_id" binding:"required"`
		RearrangeMethod string `json:"rearrange_method"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	method := req.RearrangeMethod
	if method == "" {
		method = "min-impact"
	}

	var heatNo, laneNo int
	var withdrawnName, eventName string
	found := false
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		row := db.QueryRow(`SELECT heat_no, lane_no, athlete_name, event_name
			FROM schedules WHERE event_id = ? AND athlete_id = ? AND status = 1`, req.EventID, req.AthleteID)
		var wn, en string
		if err := row.Scan(&heatNo, &laneNo, &wn, &en); err == nil {
			withdrawnName = wn
			eventName = en
			found = true
			break
		}
	}
	if !found {
		response.BusinessError(c, "未找到该运动员的编排记录")
		return
	}

	assignments, en := schedHandler.LoadAssignmentsFromDB(req.EventID)
	if en != "" {
		eventName = en
	}
	waitlist := schedHandler.LoadWaitlistFromDB(req.EventID)
	rearrangeResult, _ := schedHandler.RearrangeService.HandleWithdrawal(
		assignments, heatNo, laneNo, waitlist, method)

	schedHandler.ApplyRearrangeResultToDB(req.EventID, req.AthleteID, eventName, rearrangeResult)
	schedHandler.UpdateWaitlistPromoted(req.EventID, rearrangeResult.PromotedAthlete,
		rearrangeResult.PromotedToHeat, rearrangeResult.PromotedToLane)
	schedHandler.SaveWithdrawLog(orgID, req.EventID, req.AthleteID, withdrawnName, heatNo, laneNo,
		rearrangeResult, userID)

	mq.SendMessage(mq.TopicScheduling, "athlete_withdrawal", utils.Int64ToString(req.EventID), gin.H{
		"event_id": req.EventID, "athlete_id": req.AthleteID, "athlete_name": withdrawnName,
		"heat_no": heatNo, "method": method, "operator": username,
	})

	promotedInfo := interface{}(nil)
	if rearrangeResult.PromotedAthlete != nil {
		promotedInfo = gin.H{
			"id":   rearrangeResult.PromotedAthlete.ID,
			"name": rearrangeResult.PromotedAthlete.Name,
			"heat": rearrangeResult.PromotedToHeat,
			"lane": rearrangeResult.PromotedToLane,
		}
	}

	response.Success(c, gin.H{
		"event_id":             req.EventID,
		"withdrawn_athlete":    withdrawnName,
		"method":               rearrangeResult.Method,
		"promoted_athlete":     promotedInfo,
		"affected_heat_count":  rearrangeResult.AffectedHeatCount,
		"affected_athlete_count": rearrangeResult.AffectedAthleteCount,
		"rearranged_count":     rearrangeResult.RearrangedCount,
	})
}

func getWaitlist(c *gin.Context) {
	eventID := utils.StringToInt64(c.Param("event_id"))
	type WaitlistItem struct {
		ID             int64   `json:"id"`
		Name           string  `json:"name"`
		ClubName       string  `json:"club_name"`
		RatingScore    int     `json:"rating_score"`
		SeedTime       string  `json:"seed_time"`
		CompositeScore float64 `json:"composite_score"`
		WaitlistRank   int     `json:"waitlist_rank"`
		Status         int     `json:"status"`
		PromotedAt     string  `json:"promoted_at,omitempty"`
		PromotedToHeat int     `json:"promoted_to_heat,omitempty"`
		PromotedToLane int     `json:"promoted_to_lane,omitempty"`
	}
	waitlist := make([]WaitlistItem, 0)
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		rows, err := db.Query(`SELECT id, athlete_id, athlete_name, club_name, rating_score, seed_time,
			composite_score, waitlist_rank, status, promoted_at, promoted_to_heat, promoted_to_lane
			FROM waitlist_entries WHERE event_id = ? ORDER BY waitlist_rank`, eventID)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var id, aid int64
			var name, cname, seed string
			var rating, rank, status int
			var comp float64
			var promotedAt sql.NullString
			var pH, pL sql.NullInt64
			rows.Scan(&id, &aid, &name, &cname, &rating, &seed, &comp, &rank, &status, &promotedAt, &pH, &pL)
			item := WaitlistItem{ID: aid, Name: name, ClubName: cname, RatingScore: rating,
				SeedTime: seed, CompositeScore: comp, WaitlistRank: rank, Status: status}
			if promotedAt.Valid {
				item.PromotedAt = promotedAt.String
			}
			if pH.Valid {
				item.PromotedToHeat = int(pH.Int64)
			}
			if pL.Valid {
				item.PromotedToLane = int(pL.Int64)
			}
			waitlist = append(waitlist, item)
		}
	}
	response.Success(c, waitlist)
}

func generateWaitlist(c *gin.Context) {
	var req struct {
		EventID int64 `json:"event_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	eventName, isRelay, gender := schedHandler.GetEventInfo(req.EventID)
	if eventName == "" {
		response.BusinessError(c, "项目不存在")
		return
	}
	entries, err := schedHandler.LoadEventEntries(req.EventID, eventName, isRelay)
	if err != nil {
		response.ServerError(c, "加载参赛数据失败")
		return
	}
	athletes := schedHandler.BuildSchedulingAthletes(entries, gender, req.EventID)
	count := schedHandler.GenerateWaitlistToDB(req.EventID, entries, athletes, LanesPerHeat)

	response.Success(c, gin.H{"event_id": req.EventID, "waitlist_count": count})
}

func getHeatList(c *gin.Context) {
	eventID := c.Query("event_id")
	type HeatInfo struct {
		EventID      int64  `json:"event_id"`
		EventName    string `json:"event_name"`
		HeatNo       int    `json:"heat_no"`
		SwimmerCount int    `json:"swimmer_count"`
	}
	var heats []HeatInfo
	heatMap := make(map[string]*HeatInfo)
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		query := `SELECT event_id, event_name, heat_no, COUNT(*) as count FROM schedules WHERE status = 1`
		var args []interface{}
		if eventID != "" {
			query += " AND event_id = ?"
			args = append(args, eventID)
		}
		query += " GROUP BY event_id, heat_no ORDER BY event_id, heat_no"
		rows, err := db.Query(query, args...)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var h HeatInfo
			rows.Scan(&h.EventID, &h.EventName, &h.HeatNo, &h.SwimmerCount)
			key := utils.Int64ToString(h.EventID) + "_" + utils.IntToString(h.HeatNo)
			heatMap[key] = &h
		}
	}
	for _, h := range heatMap {
		heats = append(heats, *h)
	}
	sort.Slice(heats, func(i, j int) bool {
		if heats[i].EventID != heats[j].EventID {
			return heats[i].EventID < heats[j].EventID
		}
		return heats[i].HeatNo < heats[j].HeatNo
	})
	response.Success(c, heats)
}

func listArbitrations(c *gin.Context) {
	role := middleware.GetRole(c)
	orgID := middleware.GetOrgID(c)
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))
	status := c.Query("status")
	arbType := c.Query("type")
	offset, pageSize := utils.Paginate(page, pageSize)

	var arbitrations []Arbitration
	var total int64
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		query := `SELECT id, org_id, type, related_id, title, reason, applicant_id, applicant_name,
			status, approver_id, approver_name, approve_time, approve_opinion, created_at
			FROM arbitrations WHERE 1=1`
		countQuery := "SELECT COUNT(*) FROM arbitrations WHERE 1=1"
		var args []interface{}
		if role != 2 && role != 4 {
			query += " AND org_id = ?"
			countQuery += " AND org_id = ?"
			args = append(args, orgID)
		}
		if status != "" {
			query += " AND status = ?"
			countQuery += " AND status = ?"
			args = append(args, status)
		}
		if arbType != "" {
			query += " AND type = ?"
			countQuery += " AND type = ?"
			args = append(args, arbType)
		}
		var shardTotal int64
		db.QueryRow(countQuery, args...).Scan(&shardTotal)
		total += shardTotal
		rows, _ := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if rows != nil {
			for rows.Next() {
				var a Arbitration
				var approveTime, approverName, approveOpinion sql.NullString
				var approverID sql.NullInt64
				rows.Scan(&a.ID, &a.OrgID, &a.Type, &a.RelatedID, &a.Title, &a.Reason,
					&a.ApplicantID, &a.ApplicantName, &a.Status, &approverID, &approverName,
					&approveTime, &approveOpinion, &a.CreatedAt)
				if approverID.Valid {
					a.ApproverID = approverID.Int64
				}
				if approverName.Valid {
					a.ApproverName = approverName.String
				}
				if approveTime.Valid {
					a.ApproveTime = approveTime.String
				}
				if approveOpinion.Valid {
					a.ApproveOpinion = approveOpinion.String
				}
				arbitrations = append(arbitrations, a)
			}
			rows.Close()
		}
	}
	response.Page(c, arbitrations, total, page, pageSize)
}

func createArbitration(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)
	orgID := middleware.GetOrgID(c)
	var req struct {
		Type       int    `json:"type" binding:"required"`
		RelatedID   int64  `json:"related_id" binding:"required"`
		Title      string `json:"title" binding:"required"`
		Reason     string `json:"reason" binding:"required"`
		BeforeData  string `json:"before_data"`
		AfterData   string `json:"after_data"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}
	db := database.GetDBByOrgID(orgID)
	result, err := db.Exec(`INSERT INTO arbitrations (org_id, type, related_id, title, reason, applicant_id, applicant_name,
		status, before_data, after_data) VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		orgID, req.Type, req.RelatedID, req.Title, req.Reason, userID, username, req.BeforeData, req.AfterData)
	if err != nil {
		response.ServerError(c, "提交失败")
		return
	}
	id, _ := result.LastInsertId()
	mq.SendMessage(mq.TopicScheduling, "arbitration_created", utils.Int64ToString(id), gin.H{
		"arbitration_id": id, "type": req.Type, "related_id": req.RelatedID,
		"title": req.Title, "applicant": username,
	})
	response.Success(c, gin.H{"id": id})
}

func getArbitration(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))
	var arb Arbitration
	found := false
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var approveTime, approverName, approveOpinion, beforeData, afterData sql.NullString
		var approverID sql.NullInt64
		err := db.QueryRow(`SELECT id, org_id, type, related_id, title, reason, applicant_id, applicant_name,
			status, approver_id, approver_name, approve_time, approve_opinion, before_data, after_data, created_at
			FROM arbitrations WHERE id = ?`, id).Scan(&arb.ID, &arb.OrgID, &arb.Type, &arb.RelatedID,
			&arb.Title, &arb.Reason, &arb.ApplicantID, &arb.ApplicantName, &arb.Status,
			&approverID, &approverName, &approveTime, &approveOpinion, &beforeData, &afterData, &arb.CreatedAt)
		if err == nil {
			if approverID.Valid {
				arb.ApproverID = approverID.Int64
			}
			if approverName.Valid {
				arb.ApproverName = approverName.String
			}
			if approveTime.Valid {
				arb.ApproveTime = approveTime.String
			}
			if approveOpinion.Valid {
				arb.ApproveOpinion = approveOpinion.String
			}
			if beforeData.Valid {
				arb.BeforeData = beforeData.String
			}
			if afterData.Valid {
				arb.AfterData = afterData.String
			}
			found = true
			break
		}
	}
	if !found {
		response.BusinessError(c, "审批记录不存在")
		return
	}
	response.Success(c, arb)
}

func approveArbitration(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)
	id := utils.StringToInt64(c.Param("id"))
	var req struct {
		Opinion string `json:"opinion"`
	}
	c.ShouldBindJSON(&req)

	var orgID, arbType, relatedID int64
	shardIndex := -1
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempOrg, tempType, tempRel int64
		err := db.QueryRow("SELECT org_id, type, related_id FROM arbitrations WHERE id = ? AND status = ?",
			id, ArbStatusPending).Scan(&tempOrg, &tempType, &tempRel)
		if err == nil {
			orgID = tempOrg
			arbType = tempType
			relatedID = tempRel
			shardIndex = i
			break
		}
	}
	if shardIndex < 0 {
		response.BusinessError(c, "审批记录不存在或已处理")
		return
	}
	db := database.GetDBByShard(shardIndex)
	tx, _ := db.Begin()
	nowStr := utils.FormatTime(time.Now())

	if arbType == ArbTypeSchedule {
		eventName, isRelay, gender := schedHandler.GetEventInfo(relatedID)
		entries, err := schedHandler.LoadEventEntries(relatedID, eventName, isRelay)
		if err == nil && len(entries) > 0 && eventName != "" {
			schedHandler.CalcAllMissingRatings(relatedID, entries, gender)
			athletes := schedHandler.BuildSchedulingAthletes(entries, gender, relatedID)
			gaConfig := sched.DefaultGAConfig()
			gaConfig.RandomSeed = time.Now().UnixNano()
			gaEngine := sched.NewGAEngine(athletes, gaConfig)
			scheduleResult := gaEngine.Run()
			schedHandler.SaveAssignmentsToDB(relatedID, eventName, scheduleResult.Assignments, isRelay)
		}

		var afterData []Schedule
		for i := 0; i < database.GetShardCount(); i++ {
			sdb := database.GetDBByShard(i)
			rows, _ := sdb.Query(`SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name, club_name
				FROM schedules WHERE event_id = ?`, relatedID)
			if rows != nil {
				for rows.Next() {
					var s Schedule
					rows.Scan(&s.ID, &s.EventID, &s.EventName, &s.HeatNo, &s.LaneNo,
						&s.AthleteID, &s.AthleteName, &s.ClubName)
					afterData = append(afterData, s)
				}
				rows.Close()
			}
		}
		afterJSON, _ := json.Marshal(afterData)
		_, _ = tx.Exec(`UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?,
			approve_opinion = ?, after_data = ? WHERE id = ? AND status = ?`,
			ArbStatusApproved, userID, username, nowStr, req.Opinion, string(afterJSON), id, ArbStatusPending)
	} else {
		_, _ = tx.Exec(`UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?,
			approve_opinion = ? WHERE id = ? AND status = ?`,
			ArbStatusApproved, userID, username, nowStr, req.Opinion, id, ArbStatusPending)
	}

	if err := tx.Commit(); err != nil {
		response.ServerError(c, "审批提交失败")
		return
	}
	mq.SendMessage(mq.TopicScheduling, "arbitration_approved", utils.Int64ToString(id), gin.H{
		"arbitration_id": id, "type": arbType, "related_id": relatedID,
		"approver": username, "org_id": orgID, "status": ArbStatusApproved,
	})
	response.Success(c, gin.H{"arbitration_id": id, "status": "approved",
		"related_id": relatedID, "type": arbType, "message": "仲裁审批通过，变更已生效"})
}

func rejectArbitration(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)
	id := utils.StringToInt64(c.Param("id"))
	var req struct {
		Opinion string `json:"opinion" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "请填写审批意见")
		return
	}
	shardIndex := -1
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var status int
		err := db.QueryRow("SELECT status FROM arbitrations WHERE id = ?", id).Scan(&status)
		if err == nil && status == ArbStatusPending {
			shardIndex = i
			break
		}
	}
	if shardIndex < 0 {
		response.BusinessError(c, "审批记录不存在或已处理")
		return
	}
	nowStr := utils.FormatTime(time.Now())
	db := database.GetDBByShard(shardIndex)
	_, err := db.Exec(`UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?,
		approve_opinion = ? WHERE id = ? AND status = ?`,
		ArbStatusRejected, userID, username, nowStr, req.Opinion, id, ArbStatusPending)
	if err != nil {
		response.ServerError(c, "审批失败")
		return
	}
	mq.SendMessage(mq.TopicScheduling, "arbitration_rejected", utils.Int64ToString(id), gin.H{
		"arbitration_id": id, "approver": username,
		"reject_reason": req.Opinion, "status": ArbStatusRejected,
	})
	response.Success(c, gin.H{"arbitration_id": id, "status": "rejected", "message": "仲裁已拒绝"})
}

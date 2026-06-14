package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/middleware"
	"swimming-championship/internal/mq"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/response"
	"swimming-championship/internal/utils"
	"time"

	"github.com/gin-gonic/gin"
)

type Schedule struct {
	ID          int64  `json:"id"`
	EventID     int64  `json:"event_id"`
	EventName   string `json:"event_name"`
	HeatNo      int    `json:"heat_no"`
	LaneNo      int    `json:"lane_no"`
	AthleteID   int64  `json:"athlete_id"`
	AthleteName string `json:"athlete_name"`
	ClubName    string `json:"club_name"`
	SeedTime    string `json:"seed_time"`
	IsRelay     int    `json:"is_relay"`
	RelayTeamID int64  `json:"relay_team_id,omitempty"`
	Status      int    `json:"status"`
	CreatedAt   string `json:"created_at"`
}

type Arbitration struct {
	ID              int64  `json:"id"`
	OrgID           int64  `json:"org_id"`
	Type            int    `json:"type"`
	RelatedID       int64  `json:"related_id"`
	Title           string `json:"title"`
	Reason          string `json:"reason"`
	ApplicantID     int64  `json:"applicant_id"`
	ApplicantName   string `json:"applicant_name"`
	Status          int    `json:"status"`
	ApproverID      int64  `json:"approver_id,omitempty"`
	ApproverName    string `json:"approver_name,omitempty"`
	ApproveTime     string `json:"approve_time,omitempty"`
	ApproveOpinion  string `json:"approve_opinion,omitempty"`
	BeforeData      string `json:"before_data,omitempty"`
	AfterData       string `json:"after_data,omitempty"`
	CreatedAt       string `json:"created_at"`
}

const (
	LanesPerHeat = 8

	ArbTypeSchedule = 1
	ArbTypeResult   = 2
	ArbTypeRegistration = 3

	ArbStatusPending  = 0
	ArbStatusApproved = 1
	ArbStatusRejected = 2
)

func main() {
	config.LoadConfig()
	database.InitDB()
	redis.InitRedis()
	mq.InitMQ()

	defer database.CloseDB()
	defer redis.CloseRedis()
	defer mq.CloseMQ()

	r := gin.Default()
	r.Use(middleware.CORSMiddleware())

	r.GET("/health", healthCheck)

	sched := r.Group("/scheduling")
	{
		sched.GET("", listSchedules)
		sched.GET("/event/:event_id", getSchedulesByEvent)
		sched.POST("/generate", middleware.JWTAuth(), middleware.RoleAuth(2, 3), generateSchedules)
		sched.POST("/regenerate", middleware.JWTAuth(), middleware.RoleAuth(2, 3), regenerateSchedules)
		sched.GET("/heats", getHeatList)

		arb := sched.Group("/arbitration")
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

		query := `
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, seed_time, is_relay, relay_team_id, status, created_at
			FROM schedules WHERE 1=1
		`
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

		rows, err := db.Query(`
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, seed_time, is_relay, relay_team_id, status
			FROM schedules WHERE event_id = ? ORDER BY heat_no, lane_no
		`, eventID)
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
		EventID int64 `json:"event_id" binding:"required"`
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

	var eventName string
	var isRelay int
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var name string
		var typ int
		err := db.QueryRow("SELECT name, type FROM events WHERE id = ?", req.EventID).Scan(&name, &typ)
		if err == nil {
			eventName = name
			if typ == 2 {
				isRelay = 1
			}
			break
		}
	}

	if eventName == "" {
		response.BusinessError(c, "项目不存在")
		return
	}

	type Entry struct {
		AthleteID   int64
		AthleteName string
		ClubID      int64
		ClubName    string
		SeedTime    string
		SeedSeconds float64
		IsRelay     int
		RelayTeamID int64
		OrgID       int64
	}

	var entries []Entry

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		if isRelay == 1 {
			rows, err := db.Query(`
				SELECT rt.id, rt.team_name, rt.club_id, c.name
				FROM relay_teams rt
				INNER JOIN clubs c ON rt.club_id = c.id
				WHERE rt.event_id = ? AND rt.status = 1 AND c.status = 1
			`, req.EventID)
			if err != nil {
				continue
			}
			defer rows.Close()

			for rows.Next() {
				var relayTeamID int64
				var teamName string
				var clubID int64
				var clubName string
				rows.Scan(&relayTeamID, &teamName, &clubID, &clubName)
				entries = append(entries, Entry{
					AthleteID:   relayTeamID,
					AthleteName: teamName,
					ClubID:      clubID,
					ClubName:    clubName,
					SeedTime:    "00:00.00",
					SeedSeconds: 9999.0,
					IsRelay:     1,
					RelayTeamID: relayTeamID,
					OrgID:       0,
				})
			}
		} else {
			rows, err := db.Query(`
				SELECT r.athlete_id, r.athlete_name, r.club_id, c.name, ri.best_result
				FROM registrations r
				INNER JOIN registration_items ri ON r.id = ri.registration_id
				INNER JOIN clubs c ON r.club_id = c.id
				WHERE ri.event_id = ? AND r.status = 4 AND ri.status = 1 AND c.status = 1
			`, req.EventID)
			if err != nil {
				continue
			}
			defer rows.Close()

			for rows.Next() {
				var athleteID int64
				var athleteName string
				var clubID int64
				var clubName string
				var bestResult sql.NullString
				rows.Scan(&athleteID, &athleteName, &clubID, &clubName, &bestResult)

				seedTime := "00:00.00"
				seedSeconds := 9999.0
				if bestResult.Valid && bestResult.String != "" {
					seedTime = bestResult.String
					seedSeconds = parseTimeToSeconds(seedTime)
				}

				entries = append(entries, Entry{
					AthleteID:   athleteID,
					AthleteName: athleteName,
					ClubID:      clubID,
					ClubName:    clubName,
					SeedTime:    seedTime,
					SeedSeconds: seedSeconds,
					IsRelay:     0,
					OrgID:       0,
				})
			}
		}
	}

	if len(entries) == 0 {
		response.BusinessError(c, "没有符合条件的参赛选手")
		return
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].SeedSeconds != entries[j].SeedSeconds {
			return entries[i].SeedSeconds < entries[j].SeedSeconds
		}
		return rand.Intn(2) == 0
	})

	heatCount := (len(entries) + LanesPerHeat - 1) / LanesPerHeat

	type LaneAssignment struct {
		HeatNo   int
		LaneNo   int
		Entry    Entry
	}

	var assignments []LaneAssignment

	for heat := 0; heat < heatCount; heat++ {
		start := heat * LanesPerHeat
		end := start + LanesPerHeat
		if end > len(entries) {
			end = len(entries)
		}

		heatEntries := entries[start:end]

		if len(heatEntries) > 1 {
			for i := len(heatEntries) - 1; i > 0; i-- {
				j := rand.Intn(i + 1)
				if heatEntries[i].SeedSeconds == heatEntries[j].SeedSeconds {
					heatEntries[i], heatEntries[j] = heatEntries[j], heatEntries[i]
				}
			}
		}

		laneOrder := []int{4, 5, 3, 6, 2, 7, 1, 8}
		if len(heatEntries) <= LanesPerHeat {
			laneOrder = getOptimalLaneOrder(len(heatEntries))
		}

		for idx, entry := range heatEntries {
			if idx < len(laneOrder) {
				assignments = append(assignments, LaneAssignment{
					HeatNo: heat + 1,
					LaneNo: laneOrder[idx],
					Entry:  entry,
				})
			}
		}
	}

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		db.Exec("DELETE FROM schedules WHERE event_id = ?", req.EventID)
	}

	for _, a := range assignments {
		shardIndex := int(a.Entry.AthleteID % 4)
		db := database.GetDBByShard(shardIndex)
		if db == nil {
			db = database.GetDBByShard(0)
		}

		_, err := db.Exec(`
			INSERT INTO schedules (event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, seed_time, is_relay, relay_team_id, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		`, req.EventID, eventName, a.HeatNo, a.LaneNo, a.Entry.AthleteID, a.Entry.AthleteName,
			a.Entry.ClubName, a.Entry.SeedTime, a.Entry.IsRelay, a.Entry.RelayTeamID)
		if err != nil {
			log.Printf("Insert schedule error: %v", err)
		}
	}

	mq.SendMessage(mq.TopicScheduling, mq.TagSchedulingGenerate, utils.Int64ToString(req.EventID), gin.H{
		"event_id":     req.EventID,
		"event_name":   eventName,
		"heat_count":   heatCount,
		"entry_count":  len(entries),
		"operator_id":  userID,
		"operator_name": username,
	})

	response.Success(c, gin.H{
		"event_id":    req.EventID,
		"event_name":  eventName,
		"heat_count":  heatCount,
		"total_count": len(entries),
	})
}

func regenerateSchedules(c *gin.Context) {
	var req struct {
		EventID int64 `json:"event_id" binding:"required"`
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
		rows, _ := db.Query(`
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name, club_name
			FROM schedules WHERE event_id = ?
		`, req.EventID)
		if rows != nil {
			for rows.Next() {
				var s Schedule
				rows.Scan(&s.ID, &s.EventID, &s.EventName, &s.HeatNo, &s.LaneNo,
					&s.AthleteID, &s.AthleteName, &s.ClubName)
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
	result, err := db.Exec(`
		INSERT INTO arbitrations (org_id, type, related_id, title, reason, applicant_id, applicant_name,
			status, before_data, after_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, orgID, ArbTypeSchedule, req.EventID, "重新生成编排申请", req.Reason,
		userID, username, ArbStatusPending, string(beforeJSON), string(afterJSON))
	if err != nil {
		response.ServerError(c, "提交仲裁申请失败")
		return
	}

	arbID, _ := result.LastInsertId()

	mq.SendMessage(mq.TopicScheduling, "arbitration_created", utils.Int64ToString(arbID), gin.H{
		"arbitration_id": arbID,
		"type":           ArbTypeSchedule,
		"related_id":     req.EventID,
		"title":          "重新生成编排申请",
		"applicant":      username,
		"reason":         req.Reason,
		"status":         ArbStatusPending,
	})

	response.Success(c, gin.H{
		"event_id":       req.EventID,
		"arbitration_id": arbID,
		"status":         "pending",
		"message":        "已提交仲裁审批，待仲裁委员审核通过后才会重新生成编排",
	})
}

func doRegenerateSchedulesByEventID(eventID int64, username string) error {
	type Entry struct {
		AthleteID   int64
		AthleteName string
		ClubID      int64
		ClubName    string
		SeedTime    string
		SeedSeconds float64
		IsRelay     int
		RelayTeamID int64
		OrgID       int64
	}

	var eventName string
	var isRelay int
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var name string
		var typ int
		err := db.QueryRow("SELECT name, type FROM events WHERE id = ?", eventID).Scan(&name, &typ)
		if err == nil {
			eventName = name
			if typ == 2 {
				isRelay = 1
			}
			break
		}
	}

	if eventName == "" {
		return fmt.Errorf("event not found: %d", eventID)
	}

	var entries []Entry
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		if isRelay == 1 {
			rows, err := db.Query(`
				SELECT rt.id, rt.team_name, rt.club_id, c.name
				FROM relay_teams rt
				INNER JOIN clubs c ON rt.club_id = c.id
				WHERE rt.event_id = ? AND rt.status = 1 AND c.status = 1
			`, eventID)
			if err == nil && rows != nil {
				for rows.Next() {
					var relayTeamID int64
					var teamName string
					var clubID int64
					var clubName string
					rows.Scan(&relayTeamID, &teamName, &clubID, &clubName)
					entries = append(entries, Entry{
						AthleteID:   relayTeamID,
						AthleteName: teamName,
						ClubID:      clubID,
						ClubName:    clubName,
						SeedTime:    "00:00.00",
						SeedSeconds: 9999.0,
						IsRelay:     1,
						RelayTeamID: relayTeamID,
						OrgID:       0,
					})
				}
				rows.Close()
			}
		} else {
			rows, err := db.Query(`
				SELECT r.athlete_id, r.athlete_name, r.club_id, c.name, ri.best_result
				FROM registrations r
				INNER JOIN registration_items ri ON r.id = ri.registration_id
				INNER JOIN clubs c ON r.club_id = c.id
				WHERE ri.event_id = ? AND r.status = 4 AND ri.status = 1 AND c.status = 1
			`, eventID)
			if err == nil && rows != nil {
				for rows.Next() {
					var athleteID int64
					var athleteName string
					var clubID int64
					var clubName string
					var bestResult sql.NullString
					rows.Scan(&athleteID, &athleteName, &clubID, &clubName, &bestResult)
					seedTime := "00:00.00"
					seedSeconds := 9999.0
					if bestResult.Valid && bestResult.String != "" {
						seedTime = bestResult.String
						seedSeconds = parseTimeToSeconds(seedTime)
					}
					entries = append(entries, Entry{
						AthleteID:   athleteID,
						AthleteName: athleteName,
						ClubID:      clubID,
						ClubName:    clubName,
						SeedTime:    seedTime,
						SeedSeconds: seedSeconds,
						IsRelay:     0,
						OrgID:       0,
					})
				}
				rows.Close()
			}
		}
	}

	if len(entries) == 0 {
		return fmt.Errorf("no entries for event: %d", eventID)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].SeedSeconds != entries[j].SeedSeconds {
			return entries[i].SeedSeconds < entries[j].SeedSeconds
		}
		return rand.Intn(2) == 0
	})

	heatCount := (len(entries) + LanesPerHeat - 1) / LanesPerHeat

	type LaneAssignment struct {
		HeatNo   int
		LaneNo   int
		Entry    Entry
	}

	var assignments []LaneAssignment
	for heat := 0; heat < heatCount; heat++ {
		start := heat * LanesPerHeat
		end := start + LanesPerHeat
		if end > len(entries) {
			end = len(entries)
		}
		heatEntries := entries[start:end]
		if len(heatEntries) > 1 {
			for i := len(heatEntries) - 1; i > 0; i-- {
				j := rand.Intn(i + 1)
				if heatEntries[i].SeedSeconds == heatEntries[j].SeedSeconds {
					heatEntries[i], heatEntries[j] = heatEntries[j], heatEntries[i]
				}
			}
		}
		laneOrder := getOptimalLaneOrder(len(heatEntries))
		for idx, entry := range heatEntries {
			if idx < len(laneOrder) {
				assignments = append(assignments, LaneAssignment{
					HeatNo: heat + 1,
					LaneNo: laneOrder[idx],
					Entry:  entry,
				})
			}
		}
	}

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		db.Exec("DELETE FROM schedules WHERE event_id = ?", eventID)
	}

	for _, a := range assignments {
		shardIndex := int(a.Entry.AthleteID % 4)
		if shardIndex < 0 || shardIndex >= database.GetShardCount() {
			shardIndex = 0
		}
		db := database.GetDBByShard(shardIndex)
		db.Exec(`
			INSERT INTO schedules (event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, seed_time, is_relay, relay_team_id, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		`, eventID, eventName, a.HeatNo, a.LaneNo, a.Entry.AthleteID, a.Entry.AthleteName,
			a.Entry.ClubName, a.Entry.SeedTime, a.Entry.IsRelay, a.Entry.RelayTeamID)
	}

	mq.SendMessage(mq.TopicScheduling, mq.TagSchedulingGenerate, utils.Int64ToString(eventID), gin.H{
		"event_id":     eventID,
		"event_name":   eventName,
		"heat_count":   heatCount,
		"entry_count":  len(entries),
		"operator_name": username,
	})

	return nil
}

func getHeatList(c *gin.Context) {
	eventID := c.Query("event_id")

	type HeatInfo struct {
		EventID    int64  `json:"event_id"`
		EventName  string `json:"event_name"`
		HeatNo     int    `json:"heat_no"`
		SwimmerCount int  `json:"swimmer_count"`
	}

	var heats []HeatInfo
	heatMap := make(map[string]*HeatInfo)

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := `
			SELECT event_id, event_name, heat_no, COUNT(*) as count
			FROM schedules WHERE status = 1
		`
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

		query := `
			SELECT id, org_id, type, related_id, title, reason, applicant_id, applicant_name,
				status, approver_id, approver_name, approve_time, approve_opinion, created_at
			FROM arbitrations WHERE 1=1
		`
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
				var approveTime sql.NullString
				var approverID sql.NullInt64
				var approverName sql.NullString
				var approveOpinion sql.NullString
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
		Type      int    `json:"type" binding:"required"`
		RelatedID int64  `json:"related_id" binding:"required"`
		Title     string `json:"title" binding:"required"`
		Reason    string `json:"reason" binding:"required"`
		BeforeData string `json:"before_data"`
		AfterData  string `json:"after_data"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}

	db := database.GetDBByOrgID(orgID)

	result, err := db.Exec(`
		INSERT INTO arbitrations (org_id, type, related_id, title, reason, applicant_id, applicant_name,
			status, before_data, after_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)
	`, orgID, req.Type, req.RelatedID, req.Title, req.Reason, userID, username, req.BeforeData, req.AfterData)
	if err != nil {
		response.ServerError(c, "提交失败")
		return
	}

	id, _ := result.LastInsertId()

	mq.SendMessage(mq.TopicScheduling, "arbitration_created", utils.Int64ToString(id), gin.H{
		"arbitration_id": id,
		"type":           req.Type,
		"related_id":     req.RelatedID,
		"title":          req.Title,
		"applicant":      username,
	})

	response.Success(c, gin.H{"id": id})
}

func getArbitration(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))

	var arb Arbitration
	var found bool

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var approveTime sql.NullString
		var approverID sql.NullInt64
		var approverName sql.NullString
		var approveOpinion sql.NullString
		var beforeData sql.NullString
		var afterData sql.NullString

		err := db.QueryRow(`
			SELECT id, org_id, type, related_id, title, reason, applicant_id, applicant_name,
				status, approver_id, approver_name, approve_time, approve_opinion, before_data, after_data, created_at
			FROM arbitrations WHERE id = ?
		`, id).Scan(&arb.ID, &arb.OrgID, &arb.Type, &arb.RelatedID, &arb.Title, &arb.Reason,
			&arb.ApplicantID, &arb.ApplicantName, &arb.Status, &approverID, &approverName,
			&approveTime, &approveOpinion, &beforeData, &afterData, &arb.CreatedAt)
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

	var orgID int64
	var arbType int
	var relatedID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempOrgID int64
		var tempType int
		var tempRelatedID int64
		err := db.QueryRow("SELECT org_id, type, related_id FROM arbitrations WHERE id = ? AND status = ?", id, ArbStatusPending).Scan(&tempOrgID, &tempType, &tempRelatedID)
		if err == nil {
			orgID = tempOrgID
			arbType = tempType
			relatedID = tempRelatedID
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
		err := doRegenerateSchedulesByEventID(relatedID, username)
		if err != nil {
			tx.Rollback()
			response.BusinessError(c, "重新生成编排失败: "+err.Error())
			return
		}

		var afterData []Schedule
		for i := 0; i < database.GetShardCount(); i++ {
			sdb := database.GetDBByShard(i)
			rows, _ := sdb.Query(`
				SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name, club_name
				FROM schedules WHERE event_id = ?
			`, relatedID)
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

		_, _ = tx.Exec(`
			UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?, approve_opinion = ?, after_data = ?
			WHERE id = ? AND status = ?
		`, ArbStatusApproved, userID, username, nowStr, req.Opinion, string(afterJSON), id, ArbStatusPending)

	} else if arbType == ArbTypeResult {
		_, _ = tx.Exec(`
			UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?, approve_opinion = ?
			WHERE id = ? AND status = ?
		`, ArbStatusApproved, userID, username, nowStr, req.Opinion, id, ArbStatusPending)
	} else {
		_, _ = tx.Exec(`
			UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?, approve_opinion = ?
			WHERE id = ? AND status = ?
		`, ArbStatusApproved, userID, username, nowStr, req.Opinion, id, ArbStatusPending)
	}

	if err := tx.Commit(); err != nil {
		response.ServerError(c, "审批提交失败")
		return
	}

	mq.SendMessage(mq.TopicScheduling, "arbitration_approved", utils.Int64ToString(id), gin.H{
		"arbitration_id": id,
		"type":           arbType,
		"related_id":     relatedID,
		"approver":       username,
		"org_id":         orgID,
		"status":         ArbStatusApproved,
	})

	response.Success(c, gin.H{
		"arbitration_id": id,
		"status":         "approved",
		"related_id":     relatedID,
		"type":           arbType,
		"message":        "仲裁审批通过，变更已生效",
	})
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

	var shardIndex = -1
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
	_, err := db.Exec(`
		UPDATE arbitrations SET status = ?, approver_id = ?, approver_name = ?, approve_time = ?, approve_opinion = ?
		WHERE id = ? AND status = ?
	`, ArbStatusRejected, userID, username, nowStr, req.Opinion, id, ArbStatusPending)
	if err != nil {
		response.ServerError(c, "审批失败")
		return
	}

	mq.SendMessage(mq.TopicScheduling, "arbitration_rejected", utils.Int64ToString(id), gin.H{
		"arbitration_id": id,
		"approver":       username,
		"reject_reason":  req.Opinion,
		"status":         ArbStatusRejected,
	})

	response.Success(c, gin.H{
		"arbitration_id": id,
		"status":         "rejected",
		"message":        "仲裁已拒绝",
	})
}

func parseTimeToSeconds(timeStr string) float64 {
	if len(timeStr) < 5 {
		return 9999.0
	}

	parts := splitTime(timeStr)
	if len(parts) == 2 {
		minutes := float64(utils.StringToInt(parts[0]))
		seconds := float64(utils.StringToInt(parts[1]))
		return minutes*60 + seconds
	}

	return 9999.0
}

func splitTime(s string) []string {
	var result []string
	current := ""
	for _, c := range s {
		if c == ':' || c == '.' {
			result = append(result, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func getOptimalLaneOrder(count int) []int {
	switch count {
	case 1:
		return []int{4}
	case 2:
		return []int{4, 5}
	case 3:
		return []int{3, 4, 5}
	case 4:
		return []int{3, 4, 5, 6}
	case 5:
		return []int{3, 4, 5, 6, 2}
	case 6:
		return []int{3, 4, 5, 6, 2, 7}
	case 7:
		return []int{4, 5, 3, 6, 2, 7, 1}
	default:
		return []int{4, 5, 3, 6, 2, 7, 1, 8}
	}
}

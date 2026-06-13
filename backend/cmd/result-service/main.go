package main

import (
	"encoding/json"
	"log"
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

type Result struct {
	ID          int64  `json:"id"`
	EventID     int64  `json:"event_id"`
	EventName   string `json:"event_name"`
	HeatNo      int    `json:"heat_no"`
	LaneNo      int    `json:"lane_no"`
	AthleteID   int64  `json:"athlete_id"`
	AthleteName string `json:"athlete_name"`
	ClubName    string `json:"club_name"`
	ResultTime  string `json:"result_time"`
	Rank        int    `json:"rank,omitempty"`
	IsDQ        int    `json:"is_dq"`
	DQReason    string `json:"dq_reason,omitempty"`
	IsRelay     int    `json:"is_relay"`
	Status      int    `json:"status"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

const (
	ResultStatusPreliminary = 0
	ResultStatusSemifinal   = 1
	ResultStatusFinal       = 2
)

func main() {
	config.LoadConfig()
	database.InitDB()
	redis.InitRedis()
	mq.InitMQ()

	defer database.CloseDB()
	defer redis.CloseRedis()
	defer mq.CloseMQ()

	go startConsumer()

	r := gin.Default()
	r.Use(middleware.CORSMiddleware())

	r.GET("/health", healthCheck)

	result := r.Group("/result")
	{
		result.GET("", listResults)
		result.GET("/event/:event_id", getResultsByEvent)
		result.GET("/athlete/:athlete_id", getResultsByAthlete)

		auth := result.Group("")
		auth.Use(middleware.JWTAuth())
		{
			auth.POST("", middleware.RoleAuth(2, 3), createResult)
			auth.PUT("/:id", middleware.RoleAuth(2, 3), updateResult)
			auth.DELETE("/:id", middleware.RoleAuth(2), deleteResult)
			auth.POST("/batch", middleware.RoleAuth(2, 3), batchCreateResults)
			auth.POST("/publish", middleware.RoleAuth(2), publishResults)
		}

		public := result.Group("/public")
		{
			public.GET("", publicListResults)
			public.GET("/ranking", getRanking)
		}
	}

	log.Printf("Result service starting on port %s", config.AppConfig.ServicePort)
	r.Run(":" + config.AppConfig.ServicePort)
}

func healthCheck(c *gin.Context) {
	response.Success(c, gin.H{"status": "ok"})
}

func startConsumer() {
	log.Println("Starting result consumer...")
}

func listResults(c *gin.Context) {
	eventID := c.Query("event_id")
	status := c.Query("status")
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "20"))

	offset, pageSize := utils.Paginate(page, pageSize)

	var results []Result
	var total int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := `
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, result_time, rank, is_dq, dq_reason, is_relay, status, created_at
			FROM results WHERE 1=1
		`
		countQuery := "SELECT COUNT(*) FROM results WHERE 1=1"
		var args []interface{}

		if eventID != "" {
			query += " AND event_id = ?"
			countQuery += " AND event_id = ?"
			args = append(args, eventID)
		}
		if status != "" {
			query += " AND status = ?"
			countQuery += " AND status = ?"
			args = append(args, status)
		}

		var shardTotal int64
		db.QueryRow(countQuery, args...).Scan(&shardTotal)
		total += shardTotal

		query += " ORDER BY event_id, status, heat_no, ISNULL(rank), rank, lane_no"
		rows, _ := db.Query(query+" LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if rows != nil {
			for rows.Next() {
				var r Result
				var dqReason string
				var resultTime string
				rows.Scan(&r.ID, &r.EventID, &r.EventName, &r.HeatNo, &r.LaneNo,
					&r.AthleteID, &r.AthleteName, &r.ClubName, &resultTime, &r.Rank,
					&r.IsDQ, &dqReason, &r.IsRelay, &r.Status, &r.CreatedAt)
				r.ResultTime = resultTime
				r.DQReason = dqReason
				results = append(results, r)
			}
			rows.Close()
		}
	}

	response.Page(c, results, total, page, pageSize)
}

func getResultsByEvent(c *gin.Context) {
	eventID := utils.StringToInt64(c.Param("event_id"))
	status := c.DefaultQuery("status", "2")

	var results []Result

	cacheKey := "result:event:" + utils.Int64ToString(eventID) + ":" + status
	cached, _ := redis.Get(cacheKey)
	if cached != "" {
		json.Unmarshal([]byte(cached), &results)
		response.Success(c, results)
		return
	}

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		rows, err := db.Query(`
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, result_time, rank, is_dq, dq_reason, is_relay, status
			FROM results WHERE event_id = ? AND status = ?
			ORDER BY ISNULL(rank), rank, heat_no, lane_no
		`, eventID, status)
		if err != nil {
			continue
		}
		defer rows.Close()

		for rows.Next() {
			var r Result
			var resultTime string
			var dqReason string
			rows.Scan(&r.ID, &r.EventID, &r.EventName, &r.HeatNo, &r.LaneNo,
				&r.AthleteID, &r.AthleteName, &r.ClubName, &resultTime, &r.Rank,
				&r.IsDQ, &dqReason, &r.IsRelay, &r.Status)
			r.ResultTime = resultTime
			r.DQReason = dqReason
			results = append(results, r)
		}
	}

	if len(results) > 0 {
		data, _ := json.Marshal(results)
		redis.Set(cacheKey, string(data), 5*time.Minute)
	}

	response.Success(c, results)
}

func getResultsByAthlete(c *gin.Context) {
	athleteID := utils.StringToInt64(c.Param("athlete_id"))

	var results []Result

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		rows, err := db.Query(`
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, result_time, rank, is_dq, is_relay, status, created_at
			FROM results WHERE athlete_id = ? ORDER BY created_at DESC
		`, athleteID)
		if err != nil {
			continue
		}
		defer rows.Close()

		for rows.Next() {
			var r Result
			var resultTime string
			rows.Scan(&r.ID, &r.EventID, &r.EventName, &r.HeatNo, &r.LaneNo,
				&r.AthleteID, &r.AthleteName, &r.ClubName, &resultTime, &r.Rank,
				&r.IsDQ, &r.IsRelay, &r.Status, &r.CreatedAt)
			r.ResultTime = resultTime
			results = append(results, r)
		}
	}

	response.Success(c, results)
}

func createResult(c *gin.Context) {
	var req struct {
		EventID     int64  `json:"event_id" binding:"required"`
		HeatNo      int    `json:"heat_no" binding:"required"`
		LaneNo      int    `json:"lane_no" binding:"required"`
		AthleteID   int64  `json:"athlete_id" binding:"required"`
		AthleteName string `json:"athlete_name"`
		ResultTime  string `json:"result_time"`
		IsDQ        int    `json:"is_dq"`
		DQReason    string `json:"dq_reason"`
		IsRelay     int    `json:"is_relay"`
		Status      int    `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}

	var eventName string
	var athleteName string
	var clubName string

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var name string
		err := db.QueryRow("SELECT name FROM events WHERE id = ?", req.EventID).Scan(&name)
		if err == nil {
			eventName = name
			break
		}
	}

	if req.AthleteID > 0 {
		for i := 0; i < database.GetShardCount(); i++ {
			db := database.GetDBByShard(i)
			var name string
			var clubNameTemp string
			err := db.QueryRow("SELECT a.name, c.name FROM athletes a INNER JOIN clubs c ON a.club_id = c.id WHERE a.id = ?", req.AthleteID).Scan(&name, &clubNameTemp)
			if err == nil {
				athleteName = name
				clubName = clubNameTemp
				break
			}
		}
	}

	if req.AthleteName != "" {
		athleteName = req.AthleteName
	}

	shardIndex := int(req.AthleteID % 4)
	if shardIndex < 0 || shardIndex >= database.GetShardCount() {
		shardIndex = 0
	}
	db := database.GetDBByShard(shardIndex)

	result, err := db.Exec(`
		INSERT INTO results (event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
			club_name, result_time, is_dq, dq_reason, is_relay, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, req.EventID, eventName, req.HeatNo, req.LaneNo, req.AthleteID, athleteName,
		clubName, req.ResultTime, req.IsDQ, req.DQReason, req.IsRelay, req.Status)
	if err != nil {
		response.ServerError(c, "创建失败")
		return
	}

	id, _ := result.LastInsertId()

	mq.SendMessage(mq.TopicResult, "result_created", utils.Int64ToString(id), gin.H{
		"result_id":     id,
		"event_id":      req.EventID,
		"event_name":    eventName,
		"athlete_name":  athleteName,
		"result_time":   req.ResultTime,
		"status":        req.Status,
	})

	cacheKey := "result:event:" + utils.Int64ToString(req.EventID)
	redis.Del(cacheKey)

	response.Success(c, gin.H{"id": id})
}

func updateResult(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		ResultTime string `json:"result_time"`
		Rank       int    `json:"rank"`
		IsDQ       int    `json:"is_dq"`
		DQReason   string `json:"dq_reason"`
		Status     int    `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	var eventID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempEventID int64
		err := db.QueryRow("SELECT event_id FROM results WHERE id = ?", id).Scan(&tempEventID)
		if err == nil {
			eventID = tempEventID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		response.BusinessError(c, "成绩记录不存在")
		return
	}

	db := database.GetDBByShard(shardIndex)
	_, err := db.Exec(`
		UPDATE results SET result_time = ?, rank = ?, is_dq = ?, dq_reason = ?, status = ?
		WHERE id = ?
	`, req.ResultTime, req.Rank, req.IsDQ, req.DQReason, req.Status, id)
	if err != nil {
		response.ServerError(c, "更新失败")
		return
	}

	mq.SendMessage(mq.TopicResult, "result_updated", utils.Int64ToString(id), gin.H{
		"result_id":   id,
		"event_id":    eventID,
		"result_time": req.ResultTime,
		"rank":        req.Rank,
		"status":      req.Status,
	})

	cacheKey := "result:event:" + utils.Int64ToString(eventID)
	redis.Del(cacheKey)

	response.Success(c, nil)
}

func deleteResult(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))

	var eventID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempEventID int64
		err := db.QueryRow("SELECT event_id FROM results WHERE id = ?", id).Scan(&tempEventID)
		if err == nil {
			eventID = tempEventID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		response.BusinessError(c, "成绩记录不存在")
		return
	}

	db := database.GetDBByShard(shardIndex)
	_, err := db.Exec("DELETE FROM results WHERE id = ?", id)
	if err != nil {
		response.ServerError(c, "删除失败")
		return
	}

	cacheKey := "result:event:" + utils.Int64ToString(eventID)
	redis.Del(cacheKey)

	response.Success(c, nil)
}

func batchCreateResults(c *gin.Context) {
	var req struct {
		EventID int64    `json:"event_id" binding:"required"`
		HeatNo  int      `json:"heat_no"`
		Status  int      `json:"status"`
		Results []Result `json:"results" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	var eventName string
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var name string
		err := db.QueryRow("SELECT name FROM events WHERE id = ?", req.EventID).Scan(&name)
		if err == nil {
			eventName = name
			break
		}
	}

	createdIDs := []int64{}

	for _, r := range req.Results {
		shardIndex := int(r.AthleteID % 4)
		if shardIndex < 0 || shardIndex >= database.GetShardCount() {
			shardIndex = 0
		}
		db := database.GetDBByShard(shardIndex)

		result, err := db.Exec(`
			INSERT INTO results (event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, result_time, rank, is_dq, dq_reason, is_relay, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, req.EventID, eventName, r.HeatNo, r.LaneNo, r.AthleteID, r.AthleteName,
			r.ClubName, r.ResultTime, r.Rank, r.IsDQ, r.DQReason, r.IsRelay, req.Status)
		if err == nil {
			id, _ := result.LastInsertId()
			createdIDs = append(createdIDs, id)
		}
	}

	mq.SendMessage(mq.TopicResult, "results_batch_created", utils.Int64ToString(req.EventID), gin.H{
		"event_id":   req.EventID,
		"event_name": eventName,
		"count":      len(createdIDs),
		"status":     req.Status,
	})

	cacheKey := "result:event:" + utils.Int64ToString(req.EventID)
	redis.Del(cacheKey)

	response.Success(c, gin.H{
		"created_count": len(createdIDs),
		"ids":           createdIDs,
	})
}

func publishResults(c *gin.Context) {
	var req struct {
		EventID int64 `json:"event_id" binding:"required"`
		Status  int   `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	var results []Result
	var eventName string

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		if eventName == "" {
			var name string
			err := db.QueryRow("SELECT name FROM events WHERE id = ?", req.EventID).Scan(&name)
			if err == nil {
				eventName = name
			}
		}

		rows, err := db.Query(`
			SELECT id, event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, result_time, rank, is_dq, dq_reason, is_relay, status
			FROM results WHERE event_id = ? AND status = ?
			ORDER BY ISNULL(rank), rank
		`, req.EventID, req.Status)
		if err != nil {
			continue
		}
		defer rows.Close()

		for rows.Next() {
			var r Result
			var resultTime string
			var dqReason string
			rows.Scan(&r.ID, &r.EventID, &r.EventName, &r.HeatNo, &r.LaneNo,
				&r.AthleteID, &r.AthleteName, &r.ClubName, &resultTime, &r.Rank,
				&r.IsDQ, &dqReason, &r.IsRelay, &r.Status)
			r.ResultTime = resultTime
			r.DQReason = dqReason
			results = append(results, r)
		}
	}

	mq.SendMessage(mq.TopicResult, mq.TagResultPublish, utils.Int64ToString(req.EventID), gin.H{
		"event_id":   req.EventID,
		"event_name": eventName,
		"status":     req.Status,
		"results":    results,
	})

	mq.SendMessage(mq.TopicResult, mq.TagBigScreenUpdate, utils.Int64ToString(req.EventID), gin.H{
		"event_id":   req.EventID,
		"event_name": eventName,
		"results":    results,
	})

	mq.SendMessage(mq.TopicResult, mq.TagWebsiteUpdate, utils.Int64ToString(req.EventID), gin.H{
		"event_id":   req.EventID,
		"event_name": eventName,
		"results":    results,
	})

	cacheKey := "result:event:" + utils.Int64ToString(req.EventID)
	data, _ := json.Marshal(results)
	redis.Set(cacheKey, string(data), 10*time.Minute)

	response.Success(c, gin.H{
		"event_id":   req.EventID,
		"event_name": eventName,
		"count":      len(results),
		"message":    "成绩已发布到大屏幕和官网",
	})
}

func publicListResults(c *gin.Context) {
	eventID := c.Query("event_id")
	status := c.DefaultQuery("status", "2")
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "20"))

	offset, pageSize := utils.Paginate(page, pageSize)

	var results []Result
	var total int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := `
			SELECT id, event_id, event_name, heat_no, athlete_id, athlete_name,
				club_name, result_time, rank, is_relay, status
			FROM results WHERE status = ?
		`
		countQuery := "SELECT COUNT(*) FROM results WHERE status = ?"
		var args []interface{}
		args = append(args, status)

		if eventID != "" {
			query += " AND event_id = ?"
			countQuery += " AND event_id = ?"
			args = append(args, eventID)
		}

		query += " ORDER BY ISNULL(rank), rank, event_id, heat_no"

		var shardTotal int64
		db.QueryRow(countQuery, args...).Scan(&shardTotal)
		total += shardTotal

		rows, _ := db.Query(query+" LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if rows != nil {
			for rows.Next() {
				var r Result
				var resultTime string
				rows.Scan(&r.ID, &r.EventID, &r.EventName, &r.HeatNo, &r.AthleteID,
					&r.AthleteName, &r.ClubName, &resultTime, &r.Rank, &r.IsRelay, &r.Status)
				r.ResultTime = resultTime
				results = append(results, r)
			}
			rows.Close()
		}
	}

	response.Page(c, results, total, page, pageSize)
}

func getRanking(c *gin.Context) {
	eventID := c.Query("event_id")
	status := c.DefaultQuery("status", "2")

	var rankings []map[string]interface{}

	cacheKey := "ranking:" + eventID + ":" + status
	cached, _ := redis.Get(cacheKey)
	if cached != "" {
		json.Unmarshal([]byte(cached), &rankings)
		response.Success(c, rankings)
		return
	}

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := `
			SELECT event_id, event_name, athlete_name, club_name, result_time, rank, is_dq
			FROM results WHERE status = ? AND rank > 0 AND is_dq = 0
		`
		var args []interface{}
		args = append(args, status)

		if eventID != "" {
			query += " AND event_id = ?"
			args = append(args, eventID)
		}

		query += " ORDER BY event_id, rank"

		rows, _ := db.Query(query, args...)
		if rows != nil {
			for rows.Next() {
				var eventID int64
				var eventName string
				var athleteName string
				var clubName string
				var resultTime string
				var rank int
				var isDQ int
				rows.Scan(&eventID, &eventName, &athleteName, &clubName, &resultTime, &rank, &isDQ)
				rankings = append(rankings, map[string]interface{}{
					"event_id":     eventID,
					"event_name":   eventName,
					"athlete_name": athleteName,
					"club_name":    clubName,
					"result_time":  resultTime,
					"rank":         rank,
				})
			}
			rows.Close()
		}
	}

	if len(rankings) > 0 {
		data, _ := json.Marshal(rankings)
		redis.Set(cacheKey, string(data), 5*time.Minute)
	}

	response.Success(c, rankings)
}

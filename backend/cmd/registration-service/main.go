package main

import (
	"database/sql"
	"log"
	"strconv"
	"strings"
	"time"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/middleware"
	"swimming-championship/internal/mq"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/response"
	"swimming-championship/internal/utils"

	"github.com/gin-gonic/gin"
)

type Athlete struct {
	ID          int64  `json:"id"`
	OrgID       int64  `json:"org_id"`
	ClubID      int64  `json:"club_id"`
	Name        string `json:"name"`
	IDCard      string `json:"id_card"`
	Gender      int    `json:"gender"`
	Birthday    string `json:"birthday"`
	Age         int    `json:"age"`
	Province    string `json:"province"`
	City        string `json:"city"`
	Phone       string `json:"phone"`
	Avatar      string `json:"avatar"`
	Status      int    `json:"status"`
	IDCardFront string `json:"id_card_front,omitempty"`
	CreatedAt   string `json:"created_at"`
}

type Registration struct {
	ID                    int64   `json:"id"`
	OrgID                 int64   `json:"org_id"`
	RegistrationNo        string  `json:"registration_no"`
	ClubID                int64   `json:"club_id"`
	AthleteID             int64   `json:"athlete_id"`
	AthleteName           string  `json:"athlete_name"`
	IDCard                string  `json:"id_card"`
	TotalItems            int     `json:"total_items"`
	TotalFee              float64 `json:"total_fee"`
	Status                int     `json:"status"`
	PaymentStatus         int     `json:"payment_status"`
	QualificationReviewBy int64   `json:"qualification_review_by,omitempty"`
	QualificationReviewTime string `json:"qualification_review_time,omitempty"`
	QualificationRejectReason string `json:"qualification_reject_reason,omitempty"`
	CreatedAt             string  `json:"created_at"`
	Items                 []RegistrationItem `json:"items,omitempty"`
}

type RegistrationItem struct {
	ID        int64   `json:"id"`
	OrgID     int64   `json:"org_id"`
	EventID   int64   `json:"event_id"`
	EventName string  `json:"event_name"`
	IsRelay   int     `json:"is_relay"`
	BestResult string `json:"best_result"`
	Fee       float64 `json:"fee"`
	Status    int     `json:"status"`
}

type Event struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Type       int     `json:"type"`
	Gender     int     `json:"gender"`
	Stroke     int     `json:"stroke"`
	Distance   int     `json:"distance"`
	RelayCount int     `json:"relay_count"`
	Fee        float64 `json:"fee"`
	Status     int     `json:"status"`
	SortOrder  int     `json:"sort_order"`
}

type RelayTeam struct {
	ID           int64  `json:"id"`
	OrgID        int64  `json:"org_id"`
	TeamName     string `json:"team_name"`
	EventID      int64  `json:"event_id"`
	ClubID       int64  `json:"club_id"`
	AthleteCount int    `json:"athlete_count"`
	Status       int    `json:"status"`
	Members      []RelayTeamMember `json:"members,omitempty"`
}

type RelayTeamMember struct {
	ID           int64  `json:"id"`
	RelayTeamID  int64  `json:"relay_team_id"`
	AthleteID    int64  `json:"athlete_id"`
	AthleteName  string `json:"athlete_name"`
	StrokeOrder  int    `json:"stroke_order"`
}

const (
	RegStatusDraft          = 0
	RegStatusPendingPayment = 1
	RegStatusPaid           = 2
	RegStatusReviewing      = 3
	RegStatusQualified      = 4
	RegStatusRejected       = 5

	MaxItemsPerAthlete = 8
	MaxRelayMembers    = 6
	MinRelayMembers    = 4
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

	reg := r.Group("/registration")
	reg.Use(middleware.JWTAuth())
	{
		reg.GET("/events", getEvents)

		athletes := reg.Group("/athletes")
		{
			athletes.GET("", listAthletes)
			athletes.POST("", createAthlete)
			athletes.GET("/:id", getAthlete)
			athletes.PUT("/:id", updateAthlete)
			athletes.DELETE("/:id", deleteAthlete)
		}

		registrations := reg.Group("/registrations")
		{
			registrations.GET("", listRegistrations)
			registrations.POST("", createRegistration)
			registrations.GET("/:id", getRegistration)
			registrations.PUT("/:id", updateRegistration)
			registrations.DELETE("/:id", deleteRegistration)
			registrations.POST("/:id/submit", submitRegistration)
			registrations.POST("/:id/cancel", cancelRegistration)
		}

		relays := reg.Group("/relays")
		{
			relays.GET("", listRelayTeams)
			relays.POST("", createRelayTeam)
			relays.GET("/:id", getRelayTeam)
			relays.PUT("/:id", updateRelayTeam)
			relays.DELETE("/:id", deleteRelayTeam)
			relays.POST("/:id/members", addRelayMember)
			relays.DELETE("/:id/members/:member_id", removeRelayMember)
		}

		review := reg.Group("/review")
		review.Use(middleware.RoleAuth(2, 3))
		{
			review.GET("", listPendingReview)
			review.POST("/:id/approve", approveRegistration)
			review.POST("/:id/reject", rejectRegistration)
		}

		public := reg.Group("/public")
		{
			public.GET("/final-list", getFinalList)
		}
	}

	log.Printf("Registration service starting on port %s", config.AppConfig.ServicePort)
	r.Run(":" + config.AppConfig.ServicePort)
}

func healthCheck(c *gin.Context) {
	response.Success(c, gin.H{"status": "ok"})
}

func getEvents(c *gin.Context) {
	gender := c.Query("gender")
	eventType := c.Query("type")

	db := database.GetDBByShard(0)

	query := "SELECT id, name, type, gender, stroke, distance, relay_count, fee, status, sort_order FROM events WHERE status = 1"
	var args []interface{}

	if gender != "" {
		query += " AND gender = ?"
		args = append(args, gender)
	}
	if eventType != "" {
		query += " AND type = ?"
		args = append(args, eventType)
	}

	query += " ORDER BY sort_order ASC"

	rows, err := db.Query(query, args...)
	if err != nil {
		response.ServerError(c, "查询失败")
		return
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var e Event
		rows.Scan(&e.ID, &e.Name, &e.Type, &e.Gender, &e.Stroke, &e.Distance, &e.RelayCount, &e.Fee, &e.Status, &e.SortOrder)
		events = append(events, e)
	}

	response.Success(c, events)
}

func listAthletes(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))
	keyword := c.Query("keyword")

	offset, pageSize := utils.Paginate(page, pageSize)
	db := database.GetDBByOrgID(orgID)

	query := "SELECT id, org_id, club_id, name, id_card, gender, birthday, age, province, city, phone, status, created_at FROM athletes WHERE org_id = ?"
	countQuery := "SELECT COUNT(*) FROM athletes WHERE org_id = ?"
	var args []interface{}
	args = append(args, orgID)

	if keyword != "" {
		query += " AND (name LIKE ? OR id_card LIKE ?)"
		countQuery += " AND (name LIKE ? OR id_card LIKE ?)"
		args = append(args, "%"+keyword+"%", "%"+keyword+"%")
	}

	var total int64
	db.QueryRow(countQuery, args...).Scan(&total)

	rows, err := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
	if err != nil {
		response.ServerError(c, "查询失败")
		return
	}
	defer rows.Close()

	var athletes []Athlete
	for rows.Next() {
		var a Athlete
		var birthday sql.NullString
		rows.Scan(&a.ID, &a.OrgID, &a.ClubID, &a.Name, &a.IDCard, &a.Gender, &birthday, &a.Age,
			&a.Province, &a.City, &a.Phone, &a.Status, &a.CreatedAt)
		if birthday.Valid {
			a.Birthday = birthday.String
		}
		athletes = append(athletes, a)
	}

	response.Page(c, athletes, total, page, pageSize)
}

func createAthlete(c *gin.Context) {
	orgID := middleware.GetOrgID(c)

	var req struct {
		Name     string `json:"name" binding:"required"`
		IDCard   string `json:"id_card" binding:"required"`
		Gender   int    `json:"gender"`
		Birthday string `json:"birthday"`
		Province string `json:"province"`
		City     string `json:"city"`
		Phone    string `json:"phone"`
		ClubID   int64  `json:"club_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}

	if !utils.IsValidIDCard(req.IDCard) {
		response.ParamError(c, "身份证号格式不正确")
		return
	}

	if req.Gender == 0 {
		req.Gender = utils.GetGenderFromIDCard(req.IDCard)
	}

	age := utils.GetAgeFromIDCard(req.IDCard)

	db := database.GetDBByOrgID(orgID)

	var existing int
	db.QueryRow("SELECT COUNT(*) FROM athletes WHERE org_id = ? AND id_card = ?", orgID, req.IDCard).Scan(&existing)
	if existing > 0 {
		response.BusinessError(c, "该运动员已存在（重名+身份证号冲突）")
		return
	}

	result, err := db.Exec(`
		INSERT INTO athletes (org_id, club_id, name, id_card, gender, birthday, age, province, city, phone, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
	`, orgID, req.ClubID, req.Name, req.IDCard, req.Gender, req.Birthday, age, req.Province, req.City, req.Phone)
	if err != nil {
		response.ServerError(c, "创建失败")
		return
	}

	id, _ := result.LastInsertId()
	response.Success(c, gin.H{"id": id})
}

func getAthlete(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)
	var a Athlete
	var birthday sql.NullString
	err := db.QueryRow(`
		SELECT id, org_id, club_id, name, id_card, gender, birthday, age, province, city, phone, status, created_at
		FROM athletes WHERE id = ? AND org_id = ?
	`, id, orgID).Scan(&a.ID, &a.OrgID, &a.ClubID, &a.Name, &a.IDCard, &a.Gender, &birthday, &a.Age,
		&a.Province, &a.City, &a.Phone, &a.Status, &a.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			response.BusinessError(c, "运动员不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}
	if birthday.Valid {
		a.Birthday = birthday.String
	}

	response.Success(c, a)
}

func calcAgeFromBirthday(birthday string) int {
	if birthday == "" || len(birthday) < 10 {
		return 0
	}
	parts := strings.Split(birthday, "-")
	if len(parts) != 3 {
		return 0
	}
	birthYear, err1 := strconv.Atoi(parts[0])
	birthMonth, err2 := strconv.Atoi(parts[1])
	birthDay, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return 0
	}
	now := time.Now()
	age := now.Year() - birthYear
	if int(now.Month()) < birthMonth || (int(now.Month()) == birthMonth && now.Day() < birthDay) {
		age--
	}
	if age < 0 {
		age = 0
	}
	return age
}

func updateAthlete(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		Name     string `json:"name"`
		Gender   int    `json:"gender"`
		Birthday string `json:"birthday"`
		Province string `json:"province"`
		City     string `json:"city"`
		Phone    string `json:"phone"`
		Status   int    `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(orgID)

	var currentAge int
	var currentBirthday sql.NullString
	db.QueryRow("SELECT age, birthday FROM athletes WHERE id = ? AND org_id = ?", id, orgID).Scan(&currentAge, &currentBirthday)

	age := currentAge
	birthdayToSave := req.Birthday

	if currentBirthday.Valid && currentBirthday.String != "" && (req.Birthday == "" || req.Birthday == currentBirthday.String) {
		birthdayToSave = currentBirthday.String
	}

	if req.Birthday != "" && req.Birthday != currentBirthday.String {
		if len(req.Birthday) == 18 && utils.IsValidIDCard(req.Birthday) {
			age = utils.GetAgeFromIDCard(req.Birthday)
		} else {
			calc := calcAgeFromBirthday(req.Birthday)
			if calc > 0 {
				age = calc
			}
		}
	}

	_, err := db.Exec(`
		UPDATE athletes SET name=?, gender=?, birthday=?, age=?, province=?, city=?, phone=?, status=?
		WHERE id = ? AND org_id = ?
	`, req.Name, req.Gender, birthdayToSave, age, req.Province, req.City, req.Phone, req.Status, id, orgID)
	if err != nil {
		response.ServerError(c, "更新失败")
		return
	}

	response.Success(c, nil)
}

func deleteAthlete(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)

	var regCount int
	db.QueryRow("SELECT COUNT(*) FROM registrations WHERE athlete_id = ? AND org_id = ? AND status >= 2", id, orgID).Scan(&regCount)
	if regCount > 0 {
		response.BusinessError(c, "该运动员已有报名记录，不能删除")
		return
	}

	_, err := db.Exec("DELETE FROM athletes WHERE id = ? AND org_id = ?", id, orgID)
	if err != nil {
		response.ServerError(c, "删除失败")
		return
	}

	response.Success(c, nil)
}

func listRegistrations(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	role := middleware.GetRole(c)
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))
	status := c.Query("status")
	athleteName := c.Query("athlete_name")

	offset, pageSize := utils.Paginate(page, pageSize)

	var registrations []Registration
	var total int64

	if role == 2 || role == 3 {
		for i := 0; i < database.GetShardCount(); i++ {
			db := database.GetDBByShard(i)
			query := `SELECT id, org_id, registration_no, club_id, athlete_id, athlete_name, id_card,
				total_items, total_fee, status, payment_status, created_at FROM registrations WHERE 1=1`
			countQuery := "SELECT COUNT(*) FROM registrations WHERE 1=1"
			var args []interface{}

			if status != "" {
				query += " AND status = ?"
				countQuery += " AND status = ?"
				args = append(args, status)
			}
			if athleteName != "" {
				query += " AND athlete_name LIKE ?"
				countQuery += " AND athlete_name LIKE ?"
				args = append(args, "%"+athleteName+"%")
			}

			var shardTotal int64
			db.QueryRow(countQuery, args...).Scan(&shardTotal)
			total += shardTotal

			rows, _ := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
			if rows != nil {
				for rows.Next() {
					var r Registration
					rows.Scan(&r.ID, &r.OrgID, &r.RegistrationNo, &r.ClubID, &r.AthleteID,
						&r.AthleteName, &r.IDCard, &r.TotalItems, &r.TotalFee, &r.Status, &r.PaymentStatus, &r.CreatedAt)
					registrations = append(registrations, r)
				}
				rows.Close()
			}
		}
	} else {
		db := database.GetDBByOrgID(orgID)
		query := `SELECT id, org_id, registration_no, club_id, athlete_id, athlete_name, id_card,
			total_items, total_fee, status, payment_status, created_at FROM registrations WHERE org_id = ?`
		countQuery := "SELECT COUNT(*) FROM registrations WHERE org_id = ?"
		var args []interface{}
		args = append(args, orgID)

		if status != "" {
			query += " AND status = ?"
			countQuery += " AND status = ?"
			args = append(args, status)
		}
		if athleteName != "" {
			query += " AND athlete_name LIKE ?"
			countQuery += " AND athlete_name LIKE ?"
			args = append(args, "%"+athleteName+"%")
		}

		db.QueryRow(countQuery, args...).Scan(&total)

		rows, err := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if err != nil {
			response.ServerError(c, "查询失败")
			return
		}
		defer rows.Close()

		for rows.Next() {
			var r Registration
			rows.Scan(&r.ID, &r.OrgID, &r.RegistrationNo, &r.ClubID, &r.AthleteID,
				&r.AthleteName, &r.IDCard, &r.TotalItems, &r.TotalFee, &r.Status, &r.PaymentStatus, &r.CreatedAt)
			registrations = append(registrations, r)
		}
	}

	response.Page(c, registrations, total, page, pageSize)
}

func createRegistration(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	userID := middleware.GetUserID(c)

	var req struct {
		AthleteID int64   `json:"athlete_id" binding:"required"`
		EventIDs  []int64 `json:"event_ids"`
		ClubID    int64   `json:"club_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}

	if len(req.EventIDs) > MaxItemsPerAthlete {
		response.BusinessError(c, "每人最多报8项")
		return
	}

	db := database.GetDBByOrgID(orgID)

	var athlete Athlete
	err := db.QueryRow("SELECT id, name, id_card, gender FROM athletes WHERE id = ? AND org_id = ?", req.AthleteID, orgID).Scan(
		&athlete.ID, &athlete.Name, &athlete.IDCard, &athlete.Gender)
	if err != nil {
		response.BusinessError(c, "运动员不存在")
		return
	}

	var existingDraft int
	db.QueryRow("SELECT COUNT(*) FROM registrations WHERE athlete_id = ? AND org_id = ? AND status = 0", req.AthleteID, orgID).Scan(&existingDraft)
	if existingDraft > 0 {
		response.BusinessError(c, "该运动员已有草稿报名，请先提交或删除")
		return
	}

	var events []Event
	eventMap := make(map[int64]Event)
	dbEvents, _ := db.Query("SELECT id, name, type, gender, fee, relay_count FROM events WHERE status = 1")
	if dbEvents != nil {
		for dbEvents.Next() {
			var e Event
			dbEvents.Scan(&e.ID, &e.Name, &e.Type, &e.Gender, &e.Fee, &e.RelayCount)
			eventMap[e.ID] = e
			events = append(events, e)
		}
		dbEvents.Close()
	}

	totalFee := 0.0
	itemCount := 0
	var validItems []RegistrationItem

	for _, eventID := range req.EventIDs {
		event, ok := eventMap[eventID]
		if !ok {
			continue
		}
		if event.Type == 1 && event.Gender != athlete.Gender {
			continue
		}
		totalFee += event.Fee
		itemCount++
		validItems = append(validItems, RegistrationItem{
			EventID:   eventID,
			EventName: event.Name,
			IsRelay:   event.Type,
			Fee:       event.Fee,
		})
	}

	if itemCount == 0 {
		response.BusinessError(c, "请选择至少一个有效项目")
		return
	}

	registrationNo := utils.GenerateRegistrationNo()

	tx, err := db.Begin()
	if err != nil {
		response.ServerError(c, "系统错误")
		return
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		INSERT INTO registrations (org_id, registration_no, club_id, athlete_id, athlete_name, id_card,
			total_items, total_fee, status, payment_status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0)
	`, orgID, registrationNo, req.ClubID, req.AthleteID, athlete.Name, athlete.IDCard,
		itemCount, totalFee)
	if err != nil {
		response.ServerError(c, "创建报名失败")
		return
	}

	regID, _ := result.LastInsertId()

	for _, item := range validItems {
		_, err = tx.Exec(`
			INSERT INTO registration_items (org_id, registration_id, event_id, event_name, is_relay, fee, status)
			VALUES (?, ?, ?, ?, ?, ?, 1)
		`, orgID, regID, item.EventID, item.EventName, item.IsRelay, item.Fee)
		if err != nil {
			response.ServerError(c, "创建报名项目失败")
			return
		}
	}

	tx.Commit()

	mq.SendMessage(mq.TopicRegistration, mq.TagRegistrationCreated, utils.Int64ToString(regID), gin.H{
		"registration_id": regID,
		"org_id":          orgID,
		"athlete_name":    athlete.Name,
		"operator_id":     userID,
	})

	response.Success(c, gin.H{
		"id":              regID,
		"registration_no": registrationNo,
		"total_items":     itemCount,
		"total_fee":       totalFee,
	})
}

func getRegistration(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)
	var r Registration
	err := db.QueryRow(`
		SELECT id, org_id, registration_no, club_id, athlete_id, athlete_name, id_card,
			total_items, total_fee, status, payment_status, created_at
		FROM registrations WHERE id = ? AND org_id = ?
	`, id, orgID).Scan(&r.ID, &r.OrgID, &r.RegistrationNo, &r.ClubID, &r.AthleteID,
		&r.AthleteName, &r.IDCard, &r.TotalItems, &r.TotalFee, &r.Status, &r.PaymentStatus, &r.CreatedAt)
	if err != nil {
		response.BusinessError(c, "报名记录不存在")
		return
	}

	itemRows, _ := db.Query(`
		SELECT id, event_id, event_name, is_relay, best_result, fee, status
		FROM registration_items WHERE registration_id = ? AND status = 1
	`, id)
	if itemRows != nil {
		for itemRows.Next() {
			var item RegistrationItem
			itemRows.Scan(&item.ID, &item.EventID, &item.EventName, &item.IsRelay, &item.BestResult, &item.Fee, &item.Status)
			r.Items = append(r.Items, item)
		}
		itemRows.Close()
	}

	response.Success(c, r)
}

func updateRegistration(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		EventIDs []int64 `json:"event_ids"`
		BestResults map[int64]string `json:"best_results"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	if len(req.EventIDs) > MaxItemsPerAthlete {
		response.BusinessError(c, "每人最多报8项")
		return
	}

	db := database.GetDBByOrgID(orgID)

	var status int
	db.QueryRow("SELECT status FROM registrations WHERE id = ? AND org_id = ?", id, orgID).Scan(&status)
	if status != RegStatusDraft && status != RegStatusPendingPayment {
		response.BusinessError(c, "当前状态不能修改")
		return
	}

	var athleteID int64
	var athleteGender int
	db.QueryRow("SELECT athlete_id, (SELECT gender FROM athletes WHERE id = athlete_id) FROM registrations WHERE id = ?", id).Scan(&athleteID, &athleteGender)

	eventMap := make(map[int64]Event)
	dbEvents, _ := db.Query("SELECT id, name, type, gender, fee FROM events WHERE status = 1")
	if dbEvents != nil {
		for dbEvents.Next() {
			var e Event
			dbEvents.Scan(&e.ID, &e.Name, &e.Type, &e.Gender, &e.Fee)
			eventMap[e.ID] = e
		}
		dbEvents.Close()
	}

	totalFee := 0.0
	itemCount := 0

	for _, eventID := range req.EventIDs {
		event, ok := eventMap[eventID]
		if !ok {
			continue
		}
		if event.Type == 1 && event.Gender != athleteGender {
			continue
		}
		totalFee += event.Fee
		itemCount++
	}

	tx, err := db.Begin()
	if err != nil {
		response.ServerError(c, "系统错误")
		return
	}
	defer tx.Rollback()

	tx.Exec("DELETE FROM registration_items WHERE registration_id = ?", id)

	for _, eventID := range req.EventIDs {
		event, ok := eventMap[eventID]
		if !ok {
			continue
		}
		bestResult := ""
		if req.BestResults != nil {
			bestResult = req.BestResults[eventID]
		}
		tx.Exec(`
			INSERT INTO registration_items (org_id, registration_id, event_id, event_name, is_relay, best_result, fee, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1)
		`, orgID, id, eventID, event.Name, event.Type, bestResult, event.Fee)
	}

	tx.Exec("UPDATE registrations SET total_items = ?, total_fee = ? WHERE id = ?", itemCount, totalFee, id)
	tx.Commit()

	response.Success(c, gin.H{
		"total_items": itemCount,
		"total_fee":   totalFee,
	})
}

func deleteRegistration(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)

	var status int
	db.QueryRow("SELECT status FROM registrations WHERE id = ? AND org_id = ?", id, orgID).Scan(&status)
	if status != RegStatusDraft {
		response.BusinessError(c, "只能删除草稿状态的报名")
		return
	}

	tx, _ := db.Begin()
	tx.Exec("DELETE FROM registration_items WHERE registration_id = ?", id)
	tx.Exec("DELETE FROM registrations WHERE id = ?", id)
	tx.Commit()

	response.Success(c, nil)
}

func submitRegistration(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)

	var status int
	db.QueryRow("SELECT status FROM registrations WHERE id = ? AND org_id = ?", id, orgID).Scan(&status)
	if status != RegStatusDraft {
		response.BusinessError(c, "只能提交草稿状态的报名")
		return
	}

	var itemCount int
	db.QueryRow("SELECT COUNT(*) FROM registration_items WHERE registration_id = ? AND status = 1", id).Scan(&itemCount)
	if itemCount == 0 {
		response.BusinessError(c, "请至少选择一个项目")
		return
	}

	_, err := db.Exec("UPDATE registrations SET status = 1 WHERE id = ?", id)
	if err != nil {
		response.ServerError(c, "提交失败")
		return
	}

	mq.SendMessage(mq.TopicRegistration, "registration_submitted", utils.Int64ToString(id), gin.H{
		"registration_id": id,
		"org_id":          orgID,
		"status":          1,
	})

	response.Success(c, nil)
}

func cancelRegistration(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)

	var status int
	db.QueryRow("SELECT status FROM registrations WHERE id = ? AND org_id = ?", id, orgID).Scan(&status)
	if status >= RegStatusPaid {
		response.BusinessError(c, "已支付的报名不能取消")
		return
	}

	_, err := db.Exec("UPDATE registrations SET status = 0 WHERE id = ?", id)
	if err != nil {
		response.ServerError(c, "取消失败")
		return
	}

	response.Success(c, nil)
}

func listRelayTeams(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	eventID := c.Query("event_id")

	db := database.GetDBByOrgID(orgID)

	query := "SELECT id, org_id, team_name, event_id, club_id, athlete_count, status FROM relay_teams WHERE org_id = ?"
	var args []interface{}
	args = append(args, orgID)

	if eventID != "" {
		query += " AND event_id = ?"
		args = append(args, eventID)
	}

	rows, err := db.Query(query+" ORDER BY id DESC", args...)
	if err != nil {
		response.ServerError(c, "查询失败")
		return
	}
	defer rows.Close()

	var teams []RelayTeam
	for rows.Next() {
		var t RelayTeam
		rows.Scan(&t.ID, &t.OrgID, &t.TeamName, &t.EventID, &t.ClubID, &t.AthleteCount, &t.Status)
		teams = append(teams, t)
	}

	response.Success(c, teams)
}

func createRelayTeam(c *gin.Context) {
	orgID := middleware.GetOrgID(c)

	var req struct {
		TeamName string  `json:"team_name" binding:"required"`
		EventID  int64   `json:"event_id" binding:"required"`
		ClubID   int64   `json:"club_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(orgID)

	result, err := db.Exec(`
		INSERT INTO relay_teams (org_id, team_name, event_id, club_id, athlete_count, status)
		VALUES (?, ?, ?, ?, 0, 1)
	`, orgID, req.TeamName, req.EventID, req.ClubID)
	if err != nil {
		response.ServerError(c, "创建失败")
		return
	}

	id, _ := result.LastInsertId()
	response.Success(c, gin.H{"id": id})
}

func getRelayTeam(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)
	var t RelayTeam
	err := db.QueryRow(`
		SELECT id, org_id, team_name, event_id, club_id, athlete_count, status
		FROM relay_teams WHERE id = ? AND org_id = ?
	`, id, orgID).Scan(&t.ID, &t.OrgID, &t.TeamName, &t.EventID, &t.ClubID, &t.AthleteCount, &t.Status)
	if err != nil {
		response.BusinessError(c, "接力队不存在")
		return
	}

	memberRows, _ := db.Query(`
		SELECT id, relay_team_id, athlete_id, athlete_name, stroke_order
		FROM relay_team_members WHERE relay_team_id = ? ORDER BY stroke_order
	`, id)
	if memberRows != nil {
		for memberRows.Next() {
			var m RelayTeamMember
			memberRows.Scan(&m.ID, &m.RelayTeamID, &m.AthleteID, &m.AthleteName, &m.StrokeOrder)
			t.Members = append(t.Members, m)
		}
		memberRows.Close()
	}

	response.Success(c, t)
}

func updateRelayTeam(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		TeamName string `json:"team_name"`
		Status   int    `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(orgID)
	_, err := db.Exec("UPDATE relay_teams SET team_name = ?, status = ? WHERE id = ? AND org_id = ?",
		req.TeamName, req.Status, id, orgID)
	if err != nil {
		response.ServerError(c, "更新失败")
		return
	}

	response.Success(c, nil)
}

func deleteRelayTeam(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	db := database.GetDBByOrgID(orgID)

	tx, _ := db.Begin()
	tx.Exec("DELETE FROM relay_team_members WHERE relay_team_id = ?", id)
	tx.Exec("DELETE FROM relay_teams WHERE id = ? AND org_id = ?", id, orgID)
	tx.Commit()

	response.Success(c, nil)
}

func addRelayMember(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		AthleteID   int64  `json:"athlete_id" binding:"required"`
		StrokeOrder int    `json:"stroke_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(orgID)

	var athleteCount int
	var eventID int64
	db.QueryRow("SELECT athlete_count, event_id FROM relay_teams WHERE id = ? AND org_id = ?", id, orgID).Scan(&athleteCount, &eventID)

	var relayCount int
	db.QueryRow("SELECT relay_count FROM events WHERE id = ?", eventID).Scan(&relayCount)

	if athleteCount >= MaxRelayMembers {
		response.BusinessError(c, "接力队最多6人")
		return
	}

	var athleteName string
	db.QueryRow("SELECT name FROM athletes WHERE id = ? AND org_id = ?", req.AthleteID, orgID).Scan(&athleteName)
	if athleteName == "" {
		response.BusinessError(c, "运动员不存在")
		return
	}

	var existing int
	db.QueryRow("SELECT COUNT(*) FROM relay_team_members WHERE relay_team_id = ? AND athlete_id = ?", id, req.AthleteID).Scan(&existing)
	if existing > 0 {
		response.BusinessError(c, "该运动员已在接力队中")
		return
	}

	_, err := db.Exec(`
		INSERT INTO relay_team_members (org_id, relay_team_id, athlete_id, athlete_name, stroke_order)
		VALUES (?, ?, ?, ?, ?)
	`, orgID, id, req.AthleteID, athleteName, req.StrokeOrder)
	if err != nil {
		response.ServerError(c, "添加失败")
		return
	}

	db.Exec("UPDATE relay_teams SET athlete_count = athlete_count + 1 WHERE id = ?", id)

	response.Success(c, nil)
}

func removeRelayMember(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	id := utils.StringToInt64(c.Param("id"))
	memberID := utils.StringToInt64(c.Param("member_id"))

	db := database.GetDBByOrgID(orgID)

	_, err := db.Exec("DELETE FROM relay_team_members WHERE id = ? AND relay_team_id = ?", memberID, id)
	if err != nil {
		response.ServerError(c, "删除失败")
		return
	}

	db.Exec("UPDATE relay_teams SET athlete_count = athlete_count - 1 WHERE id = ?", id)

	response.Success(c, nil)
}

func listPendingReview(c *gin.Context) {
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))

	offset, pageSize := utils.Paginate(page, pageSize)

	var registrations []Registration
	var total int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		var shardTotal int64
		db.QueryRow("SELECT COUNT(*) FROM registrations WHERE status = 3").Scan(&shardTotal)
		total += shardTotal

		rows, _ := db.Query(`
			SELECT id, org_id, registration_no, club_id, athlete_id, athlete_name, id_card,
				total_items, total_fee, status, payment_status, created_at
			FROM registrations WHERE status = 3 ORDER BY id DESC LIMIT ? OFFSET ?
		`, pageSize, offset)
		if rows != nil {
			for rows.Next() {
				var r Registration
				rows.Scan(&r.ID, &r.OrgID, &r.RegistrationNo, &r.ClubID, &r.AthleteID,
					&r.AthleteName, &r.IDCard, &r.TotalItems, &r.TotalFee, &r.Status, &r.PaymentStatus, &r.CreatedAt)
				registrations = append(registrations, r)
			}
			rows.Close()
		}
	}

	response.Page(c, registrations, total, page, pageSize)
}

func approveRegistration(c *gin.Context) {
	userID := middleware.GetUserID(c)
	username := middleware.GetUsername(c)
	id := utils.StringToInt64(c.Param("id"))

	var orgID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempOrgID int64
		err := db.QueryRow("SELECT org_id FROM registrations WHERE id = ?", id).Scan(&tempOrgID)
		if err == nil {
			orgID = tempOrgID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		response.BusinessError(c, "报名记录不存在")
		return
	}

	db := database.GetDBByShard(shardIndex)
	_, err := db.Exec(`
		UPDATE registrations SET status = 4, qualification_review_by = ?, qualification_review_time = NOW()
		WHERE id = ? AND status = 3
	`, userID, id)
	if err != nil {
		response.ServerError(c, "审核失败")
		return
	}

	mq.SendMessage(mq.TopicRegistration, "registration_approved", utils.Int64ToString(id), gin.H{
		"registration_id": id,
		"org_id":          orgID,
		"reviewer":        username,
	})

	response.Success(c, nil)
}

func rejectRegistration(c *gin.Context) {
	userID := middleware.GetUserID(c)
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "请填写拒绝原因")
		return
	}

	var orgID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempOrgID int64
		err := db.QueryRow("SELECT org_id FROM registrations WHERE id = ?", id).Scan(&tempOrgID)
		if err == nil {
			orgID = tempOrgID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		response.BusinessError(c, "报名记录不存在")
		return
	}

	nowStr := utils.FormatTime(time.Now())
	db := database.GetDBByShard(shardIndex)
	_, err := db.Exec(`
		UPDATE registrations SET status = 5, qualification_review_by = ?, qualification_review_time = ?,
			qualification_reject_reason = ? WHERE id = ? AND status = 3
	`, userID, nowStr, req.Reason, id)
	if err != nil {
		response.ServerError(c, "审核失败")
		return
	}

	mq.SendMessage(mq.TopicRegistration, "registration_rejected", utils.Int64ToString(id), gin.H{
		"registration_id": id,
		"org_id":          orgID,
		"reason":          req.Reason,
	})

	response.Success(c, nil)
}

func getFinalList(c *gin.Context) {
	eventID := c.Query("event_id")
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "20"))

	offset, pageSize := utils.Paginate(page, pageSize)

	type FinalEntry struct {
		AthleteName string  `json:"athlete_name"`
		ClubName    string  `json:"club_name"`
		EventName   string  `json:"event_name"`
		SeedTime    string  `json:"seed_time"`
	}

	var list []FinalEntry
	var total int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := `
			SELECT r.athlete_name, c.name as club_name, e.name as event_name, ri.best_result
			FROM registrations r
			INNER JOIN registration_items ri ON r.id = ri.registration_id
			INNER JOIN events e ON ri.event_id = e.id
			INNER JOIN clubs c ON r.club_id = c.id
			WHERE r.status = 4 AND ri.status = 1
		`
		countQuery := `
			SELECT COUNT(*) FROM registrations r
			INNER JOIN registration_items ri ON r.id = ri.registration_id
			WHERE r.status = 4 AND ri.status = 1
		`

		var args []interface{}
		if eventID != "" {
			query += " AND ri.event_id = ?"
			countQuery += " AND ri.event_id = ?"
			args = append(args, eventID)
		}

		var shardTotal int64
		db.QueryRow(countQuery, args...).Scan(&shardTotal)
		total += shardTotal

		rows, _ := db.Query(query+" ORDER BY ri.best_result ASC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if rows != nil {
			for rows.Next() {
				var e FinalEntry
				rows.Scan(&e.AthleteName, &e.ClubName, &e.EventName, &e.SeedTime)
				list = append(list, e)
			}
			rows.Close()
		}
	}

	response.Page(c, list, total, page, pageSize)
}

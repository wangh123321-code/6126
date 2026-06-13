package main

import (
	"database/sql"
	"log"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/middleware"
	"swimming-championship/internal/mq"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/response"
	"swimming-championship/internal/utils"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type Club struct {
	ID          int64  `json:"id"`
	OrgID       int64  `json:"org_id"`
	Name        string `json:"name"`
	Type        int    `json:"type"`
	Province    string `json:"province"`
	City        string `json:"city"`
	ContactName string `json:"contact_name"`
	ContactPhone string `json:"contact_phone"`
	ContactEmail string `json:"contact_email"`
	Status      int    `json:"status"`
	RejectReason string `json:"reject_reason,omitempty"`
	ReviewTime  string `json:"review_time,omitempty"`
	CreatedAt   string `json:"created_at"`
}

type User struct {
	ID         int64  `json:"id"`
	OrgID      int64  `json:"org_id"`
	Username   string `json:"username"`
	RealName   string `json:"real_name"`
	Phone      string `json:"phone"`
	Role       int    `json:"role"`
	ClubID     int64  `json:"club_id"`
	Status     int    `json:"status"`
	LastLoginTime string `json:"last_login_time,omitempty"`
	CreatedAt  string `json:"created_at"`
}

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type RegisterRequest struct {
	ClubName    string `json:"club_name" binding:"required"`
	ClubType    int    `json:"club_type" binding:"required"`
	Province    string `json:"province" binding:"required"`
	City        string `json:"city"`
	ContactName string `json:"contact_name" binding:"required"`
	ContactPhone string `json:"contact_phone" binding:"required"`
	ContactEmail string `json:"contact_email"`
	Username    string `json:"username" binding:"required"`
	Password    string `json:"password" binding:"required"`
	RealName    string `json:"real_name" binding:"required"`
}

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

	user := r.Group("/user")
	{
		user.POST("/login", login)
		user.POST("/register", register)
		user.POST("/club/register", clubRegister)

		auth := user.Group("")
		auth.Use(middleware.JWTAuth())
		{
			auth.GET("/info", getUserInfo)
			auth.PUT("/password", changePassword)
			auth.GET("/club", getClubInfo)
			auth.PUT("/club", updateClub)

			admin := auth.Group("")
			admin.Use(middleware.RoleAuth(2))
			{
				admin.GET("/clubs", listClubs)
				admin.PUT("/club/:id/audit", auditClub)
				admin.GET("/users", listUsers)
				admin.POST("/user", createUser)
				admin.PUT("/user/:id", updateUser)
				admin.DELETE("/user/:id", deleteUser)
			}
		}
	}

	log.Printf("User service starting on port %s", config.AppConfig.ServicePort)
	r.Run(":" + config.AppConfig.ServicePort)
}

func healthCheck(c *gin.Context) {
	response.Success(c, gin.H{"status": "ok"})
}

func login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	var user User
	var passwordHash string
	var orgID int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		err := db.QueryRow(`
			SELECT id, org_id, username, real_name, phone, role, club_id, status, password
			FROM users WHERE username = ? AND status = 1
		`, req.Username).Scan(
			&user.ID, &orgID, &user.Username, &user.RealName,
			&user.Phone, &user.Role, &user.ClubID, &user.Status, &passwordHash,
		)
		if err == nil {
			user.OrgID = orgID
			break
		}
	}

	if user.ID == 0 {
		response.BusinessError(c, "用户名或密码错误")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		response.BusinessError(c, "用户名或密码错误")
		return
	}

	token, err := middleware.GenerateToken(user.ID, user.Username, user.OrgID, user.Role)
	if err != nil {
		response.ServerError(c, "生成token失败")
		return
	}

	db := database.GetDBByOrgID(user.OrgID)
	db.Exec("UPDATE users SET last_login_time = NOW() WHERE id = ?", user.ID)

	response.Success(c, gin.H{
		"token": token,
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"real_name": user.RealName,
			"role":     user.Role,
			"org_id":   user.OrgID,
			"club_id":  user.ClubID,
		},
	})
}

func register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}

	if len(req.Username) < 4 {
		response.ParamError(c, "用户名长度不能少于4位")
		return
	}
	if len(req.Password) < 6 {
		response.ParamError(c, "密码长度不能少于6位")
		return
	}
	if !utils.IsValidPhone(req.ContactPhone) {
		response.ParamError(c, "手机号格式不正确")
		return
	}

	orgID := generateOrgID()
	shardIndex := config.GetShardIndex(orgID)
	db := database.GetDBByShard(shardIndex)

	var existingUser int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE username = ?", req.Username).Scan(&existingUser)
	if existingUser > 0 {
		response.BusinessError(c, "用户名已存在")
		return
	}

	tx, err := db.Begin()
	if err != nil {
		response.ServerError(c, "系统错误")
		return
	}
	defer tx.Rollback()

	clubResult, err := tx.Exec(`
		INSERT INTO clubs (org_id, name, type, province, city, contact_name, contact_phone, contact_email, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
	`, orgID, req.ClubName, req.ClubType, req.Province, req.City,
		req.ContactName, req.ContactPhone, req.ContactEmail)
	if err != nil {
		response.ServerError(c, "创建俱乐部失败")
		return
	}

	clubID, _ := clubResult.LastInsertId()

	passwordHash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)

	_, err = tx.Exec(`
		INSERT INTO users (org_id, username, password, real_name, phone, role, club_id, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1)
	`, orgID, req.Username, string(passwordHash), req.RealName, req.ContactPhone, 1, clubID)
	if err != nil {
		response.ServerError(c, "创建用户失败")
		return
	}

	tx.Commit()

	mq.SendMessage(mq.TopicRegistration, "club_registered", utils.Int64ToString(orgID), gin.H{
		"org_id": orgID,
		"club_id": clubID,
		"club_name": req.ClubName,
	})

	response.Success(c, gin.H{
		"org_id":  orgID,
		"club_id": clubID,
		"message": "注册成功，等待审核",
	})
}

func clubRegister(c *gin.Context) {
	var req struct {
		Name         string `json:"name" binding:"required"`
		Type         int    `json:"type" binding:"required"`
		Province     string `json:"province" binding:"required"`
		City         string `json:"city"`
		ContactName  string `json:"contact_name" binding:"required"`
		ContactPhone string `json:"contact_phone" binding:"required"`
		ContactEmail string `json:"contact_email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	orgID := generateOrgID()
	db := database.GetDBByOrgID(orgID)

	result, err := db.Exec(`
		INSERT INTO clubs (org_id, name, type, province, city, contact_name, contact_phone, contact_email, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
	`, orgID, req.Name, req.Type, req.Province, req.City,
		req.ContactName, req.ContactPhone, req.ContactEmail)
	if err != nil {
		response.ServerError(c, "注册失败")
		return
	}

	clubID, _ := result.LastInsertId()

	response.Success(c, gin.H{
		"id":     clubID,
		"org_id": orgID,
		"status": 0,
	})
}

func getUserInfo(c *gin.Context) {
	userID := middleware.GetUserID(c)
	orgID := middleware.GetOrgID(c)

	db := database.GetDBByOrgID(orgID)
	var user User
	err := db.QueryRow(`
		SELECT id, org_id, username, real_name, phone, role, club_id, status, created_at
		FROM users WHERE id = ?
	`, userID).Scan(
		&user.ID, &user.OrgID, &user.Username, &user.RealName,
		&user.Phone, &user.Role, &user.ClubID, &user.Status, &user.CreatedAt,
	)
	if err != nil {
		response.ServerError(c, "获取用户信息失败")
		return
	}

	response.Success(c, user)
}

func changePassword(c *gin.Context) {
	userID := middleware.GetUserID(c)
	orgID := middleware.GetOrgID(c)

	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	if len(req.NewPassword) < 6 {
		response.ParamError(c, "新密码长度不能少于6位")
		return
	}

	db := database.GetDBByOrgID(orgID)
	var oldPasswordHash string
	db.QueryRow("SELECT password FROM users WHERE id = ?", userID).Scan(&oldPasswordHash)

	if err := bcrypt.CompareHashAndPassword([]byte(oldPasswordHash), []byte(req.OldPassword)); err != nil {
		response.BusinessError(c, "原密码错误")
		return
	}

	newPasswordHash, _ := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	_, err := db.Exec("UPDATE users SET password = ? WHERE id = ?", string(newPasswordHash), userID)
	if err != nil {
		response.ServerError(c, "修改密码失败")
		return
	}

	response.Success(c, nil)
}

func getClubInfo(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	db := database.GetDBByOrgID(orgID)

	var club Club
	err := db.QueryRow(`
		SELECT id, org_id, name, type, province, city, contact_name, contact_phone, contact_email, status, created_at
		FROM clubs WHERE org_id = ?
	`, orgID).Scan(
		&club.ID, &club.OrgID, &club.Name, &club.Type, &club.Province,
		&club.City, &club.ContactName, &club.ContactPhone, &club.ContactEmail,
		&club.Status, &club.CreatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			response.BusinessError(c, "俱乐部不存在")
			return
		}
		response.ServerError(c, "查询失败")
		return
	}

	response.Success(c, club)
}

func updateClub(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	db := database.GetDBByOrgID(orgID)

	var req struct {
		Name         string `json:"name"`
		Province     string `json:"province"`
		City         string `json:"city"`
		ContactName  string `json:"contact_name"`
		ContactPhone string `json:"contact_phone"`
		ContactEmail string `json:"contact_email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	_, err := db.Exec(`
		UPDATE clubs SET name=?, province=?, city=?, contact_name=?, contact_phone=?, contact_email=?
		WHERE org_id = ?
	`, req.Name, req.Province, req.City, req.ContactName, req.ContactPhone, req.ContactEmail, orgID)
	if err != nil {
		response.ServerError(c, "更新失败")
		return
	}

	response.Success(c, nil)
}

func listClubs(c *gin.Context) {
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))
	status := c.Query("status")
	keyword := c.Query("keyword")

	offset, pageSize := utils.Paginate(page, pageSize)

	var allClubs []Club
	var total int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := "SELECT id, org_id, name, type, province, city, contact_name, contact_phone, status, created_at FROM clubs WHERE 1=1"
		countQuery := "SELECT COUNT(*) FROM clubs WHERE 1=1"
		var args []interface{}

		if status != "" {
			query += " AND status = ?"
			countQuery += " AND status = ?"
			args = append(args, status)
		}
		if keyword != "" {
			query += " AND name LIKE ?"
			countQuery += " AND name LIKE ?"
			args = append(args, "%"+keyword+"%")
		}

		rows, err := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if err != nil {
			continue
		}

		for rows.Next() {
			var club Club
			rows.Scan(&club.ID, &club.OrgID, &club.Name, &club.Type, &club.Province,
				&club.City, &club.ContactName, &club.ContactPhone, &club.Status, &club.CreatedAt)
			allClubs = append(allClubs, club)
		}
		rows.Close()

		var shardTotal int64
		db.QueryRow(countQuery, args...).Scan(&shardTotal)
		total += shardTotal
	}

	response.Page(c, allClubs, total, page, pageSize)
}

func auditClub(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))

	var req struct {
		Status       int    `json:"status" binding:"required"`
		RejectReason string `json:"reject_reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	var orgID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempOrgID int64
		err := db.QueryRow("SELECT org_id FROM clubs WHERE id = ?", id).Scan(&tempOrgID)
		if err == nil {
			orgID = tempOrgID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		response.BusinessError(c, "俱乐部不存在")
		return
	}

	db := database.GetDBByShard(shardIndex)
	_, err := db.Exec(`
		UPDATE clubs SET status = ?, reject_reason = ?, review_time = NOW() WHERE id = ?
	`, req.Status, req.RejectReason, id)
	if err != nil {
		response.ServerError(c, "审核失败")
		return
	}

	mq.SendMessage(mq.TopicRegistration, "club_audited", utils.Int64ToString(orgID), gin.H{
		"club_id": id,
		"org_id":  orgID,
		"status":  req.Status,
	})

	response.Success(c, nil)
}

func listUsers(c *gin.Context) {
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))
	role := c.Query("role")

	offset, pageSize := utils.Paginate(page, pageSize)

	var allUsers []User
	var total int64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		query := "SELECT id, org_id, username, real_name, phone, role, club_id, status, created_at FROM users WHERE 1=1"
		countQuery := "SELECT COUNT(*) FROM users WHERE 1=1"
		var args []interface{}

		if role != "" {
			query += " AND role = ?"
			countQuery += " AND role = ?"
			args = append(args, role)
		}

		rows, err := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if err != nil {
			continue
		}

		for rows.Next() {
			var user User
			rows.Scan(&user.ID, &user.OrgID, &user.Username, &user.RealName,
				&user.Phone, &user.Role, &user.ClubID, &user.Status, &user.CreatedAt)
			allUsers = append(allUsers, user)
		}
		rows.Close()

		var shardTotal int64
		db.QueryRow(countQuery, args...).Scan(&shardTotal)
		total += shardTotal
	}

	response.Page(c, allUsers, total, page, pageSize)
}

func createUser(c *gin.Context) {
	var req struct {
		OrgID    int64  `json:"org_id" binding:"required"`
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
		RealName string `json:"real_name" binding:"required"`
		Phone    string `json:"phone"`
		Role     int    `json:"role" binding:"required"`
		ClubID   int64  `json:"club_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(req.OrgID)

	var existing int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE username = ?", req.Username).Scan(&existing)
	if existing > 0 {
		response.BusinessError(c, "用户名已存在")
		return
	}

	passwordHash, _ := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)

	result, err := db.Exec(`
		INSERT INTO users (org_id, username, password, real_name, phone, role, club_id, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1)
	`, req.OrgID, req.Username, string(passwordHash), req.RealName, req.Phone, req.Role, req.ClubID)
	if err != nil {
		response.ServerError(c, "创建失败")
		return
	}

	id, _ := result.LastInsertId()
	response.Success(c, gin.H{"id": id})
}

func updateUser(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))
	orgID := utils.StringToInt64(c.Query("org_id"))

	if orgID == 0 {
		for i := 0; i < database.GetShardCount(); i++ {
			db := database.GetDBByShard(i)
			var tempOrgID int64
			err := db.QueryRow("SELECT org_id FROM users WHERE id = ?", id).Scan(&tempOrgID)
			if err == nil {
				orgID = tempOrgID
				break
			}
		}
	}

	var req struct {
		RealName string `json:"real_name"`
		Phone    string `json:"phone"`
		Role     int    `json:"role"`
		Status   int    `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(orgID)
	_, err := db.Exec(`
		UPDATE users SET real_name=?, phone=?, role=?, status=? WHERE id = ?
	`, req.RealName, req.Phone, req.Role, req.Status, id)
	if err != nil {
		response.ServerError(c, "更新失败")
		return
	}

	response.Success(c, nil)
}

func deleteUser(c *gin.Context) {
	id := utils.StringToInt64(c.Param("id"))

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		result, err := db.Exec("DELETE FROM users WHERE id = ? AND role != 2", id)
		if err == nil {
			rows, _ := result.RowsAffected()
			if rows > 0 {
				response.Success(c, nil)
				return
			}
		}
	}

	response.BusinessError(c, "删除失败")
}

func generateOrgID() int64 {
	return 10000000 + int64(utils.StringToInt(utils.RandomNumber(6)))
}

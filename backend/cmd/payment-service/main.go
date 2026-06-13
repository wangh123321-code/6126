package main

import (
	"database/sql"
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

type PaymentOrder struct {
	ID            int64   `json:"id"`
	OrgID         int64   `json:"org_id"`
	OrderNo       string  `json:"order_no"`
	RegistrationID int64  `json:"registration_id"`
	PayType       int     `json:"pay_type"`
	Amount        float64 `json:"amount"`
	Status        int     `json:"status"`
	ThirdPartyNo  string  `json:"third_party_no,omitempty"`
	PaidAt        string  `json:"paid_at,omitempty"`
	CallbackCount int     `json:"callback_count"`
	CreatedAt     string  `json:"created_at"`
}

const (
	PayStatusPending = 0
	PayStatusSuccess = 1
	PayStatusFailed  = 2
	PayStatusRefund  = 3

	PayTypeWechat  = 1
	PayTypeAlipay  = 2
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

	payment := r.Group("/payment")
	{
		payment.POST("/wechat/callback", wechatCallback)
		payment.POST("/alipay/callback", alipayCallback)

		auth := payment.Group("")
		auth.Use(middleware.JWTAuth())
		{
			auth.POST("/create", createPayment)
			auth.GET("/order/:order_no", getPayment)
			auth.GET("/list", listPayments)
			auth.POST("/refund", refund)
			auth.POST("/mock/pay", mockPay)
		}
	}

	log.Printf("Payment service starting on port %s", config.AppConfig.ServicePort)
	r.Run(":" + config.AppConfig.ServicePort)
}

func healthCheck(c *gin.Context) {
	response.Success(c, gin.H{"status": "ok"})
}

func createPayment(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	userID := middleware.GetUserID(c)

	var req struct {
		RegistrationID int64 `json:"registration_id" binding:"required"`
		PayType        int   `json:"pay_type" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误: "+err.Error())
		return
	}

	if req.PayType != PayTypeWechat && req.PayType != PayTypeAlipay {
		response.ParamError(c, "无效的支付方式")
		return
	}

	db := database.GetDBByOrgID(orgID)

	var reg struct {
		ID         int64
		TotalFee   float64
		Status     int
		PayStatus  int
	}
	err := db.QueryRow(`
		SELECT id, total_fee, status, payment_status FROM registrations WHERE id = ? AND org_id = ?
	`, req.RegistrationID, orgID).Scan(&reg.ID, &reg.TotalFee, &reg.Status, &reg.PayStatus)
	if err != nil {
		response.BusinessError(c, "报名记录不存在")
		return
	}

	if reg.PayStatus == PayStatusSuccess {
		response.BusinessError(c, "该报名已支付")
		return
	}

	if reg.Status != 1 {
		response.BusinessError(c, "当前状态不能支付")
		return
	}

	var existingOrderCount int
	db.QueryRow("SELECT COUNT(*) FROM payments WHERE registration_id = ? AND status = 0", req.RegistrationID).Scan(&existingOrderCount)
	if existingOrderCount > 0 {
		var existingOrder PaymentOrder
		db.QueryRow(`
			SELECT id, order_no, pay_type, amount, status FROM payments
			WHERE registration_id = ? AND status = 0 ORDER BY id DESC LIMIT 1
		`, req.RegistrationID).Scan(&existingOrder.ID, &existingOrder.OrderNo, &existingOrder.PayType, &existingOrder.Amount, &existingOrder.Status)
		response.Success(c, gin.H{
			"order_no": existingOrder.OrderNo,
			"pay_type": existingOrder.PayType,
			"amount":   existingOrder.Amount,
		})
		return
	}

	orderNo := utils.GenerateOrderNo()

	_, err = db.Exec(`
		INSERT INTO payments (org_id, order_no, registration_id, pay_type, amount, status)
		VALUES (?, ?, ?, ?, ?, 0)
	`, orgID, orderNo, req.RegistrationID, req.PayType, reg.TotalFee)
	if err != nil {
		response.ServerError(c, "创建订单失败")
		return
	}

	payUrl := ""
	if req.PayType == PayTypeWechat {
		payUrl = generateWechatPayUrl(orderNo, reg.TotalFee)
	} else {
		payUrl = generateAlipayUrl(orderNo, reg.TotalFee)
	}

	mq.SendMessage(mq.TopicPayment, "order_created", orderNo, gin.H{
		"order_no":       orderNo,
		"registration_id": req.RegistrationID,
		"amount":         reg.TotalFee,
		"pay_type":       req.PayType,
		"operator_id":    userID,
	})

	response.Success(c, gin.H{
		"order_no": orderNo,
		"amount":   reg.TotalFee,
		"pay_type": req.PayType,
		"pay_url":  payUrl,
	})
}

func getPayment(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	orderNo := c.Param("order_no")

	db := database.GetDBByOrgID(orgID)
	var order PaymentOrder
	err := db.QueryRow(`
		SELECT id, org_id, order_no, registration_id, pay_type, amount, status, third_party_no, paid_at, callback_count, created_at
		FROM payments WHERE order_no = ? AND org_id = ?
	`, orderNo, orgID).Scan(
		&order.ID, &order.OrgID, &order.OrderNo, &order.RegistrationID,
		&order.PayType, &order.Amount, &order.Status, &order.ThirdPartyNo,
		&order.PaidAt, &order.CallbackCount, &order.CreatedAt,
	)
	if err != nil {
		response.BusinessError(c, "订单不存在")
		return
	}

	response.Success(c, order)
}

func listPayments(c *gin.Context) {
	orgID := middleware.GetOrgID(c)
	role := middleware.GetRole(c)
	page := utils.StringToInt(c.DefaultQuery("page", "1"))
	pageSize := utils.StringToInt(c.DefaultQuery("page_size", "10"))
	status := c.Query("status")
	payType := c.Query("pay_type")

	offset, pageSize := utils.Paginate(page, pageSize)

	var orders []PaymentOrder
	var total int64

	if role == 2 {
		for i := 0; i < database.GetShardCount(); i++ {
			db := database.GetDBByShard(i)
			query := "SELECT id, org_id, order_no, registration_id, pay_type, amount, status, paid_at, created_at FROM payments WHERE 1=1"
			countQuery := "SELECT COUNT(*) FROM payments WHERE 1=1"
			var args []interface{}

			if status != "" {
				query += " AND status = ?"
				countQuery += " AND status = ?"
				args = append(args, status)
			}
			if payType != "" {
				query += " AND pay_type = ?"
				countQuery += " AND pay_type = ?"
				args = append(args, payType)
			}

			var shardTotal int64
			db.QueryRow(countQuery, args...).Scan(&shardTotal)
			total += shardTotal

			rows, _ := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
			if rows != nil {
				for rows.Next() {
					var o PaymentOrder
					rows.Scan(&o.ID, &o.OrgID, &o.OrderNo, &o.RegistrationID,
						&o.PayType, &o.Amount, &o.Status, &o.PaidAt, &o.CreatedAt)
					orders = append(orders, o)
				}
				rows.Close()
			}
		}
	} else {
		db := database.GetDBByOrgID(orgID)
		query := "SELECT id, org_id, order_no, registration_id, pay_type, amount, status, paid_at, created_at FROM payments WHERE org_id = ?"
		countQuery := "SELECT COUNT(*) FROM payments WHERE org_id = ?"
		var args []interface{}
		args = append(args, orgID)

		if status != "" {
			query += " AND status = ?"
			countQuery += " AND status = ?"
			args = append(args, status)
		}
		if payType != "" {
			query += " AND pay_type = ?"
			countQuery += " AND pay_type = ?"
			args = append(args, payType)
		}

		db.QueryRow(countQuery, args...).Scan(&total)

		rows, err := db.Query(query+" ORDER BY id DESC LIMIT ? OFFSET ?", append(args, pageSize, offset)...)
		if err != nil {
			response.ServerError(c, "查询失败")
			return
		}
		defer rows.Close()

		for rows.Next() {
			var o PaymentOrder
			rows.Scan(&o.ID, &o.OrgID, &o.OrderNo, &o.RegistrationID,
				&o.PayType, &o.Amount, &o.Status, &o.PaidAt, &o.CreatedAt)
			orders = append(orders, o)
		}
	}

	response.Page(c, orders, total, page, pageSize)
}

func wechatCallback(c *gin.Context) {
	var callbackData struct {
		OutTradeNo string  `json:"out_trade_no"`
		TransactionID string `json:"transaction_id"`
		TotalFee   float64 `json:"total_fee"`
		ReturnCode string  `json:"return_code"`
		ResultCode string  `json:"result_code"`
	}

	body, _ := c.GetRawData()
	json.Unmarshal(body, &callbackData)

	if callbackData.ReturnCode != "SUCCESS" || callbackData.ResultCode != "SUCCESS" {
		c.XML(200, gin.H{"return_code": "SUCCESS"})
		return
	}

	success, err := processPaymentCallback(callbackData.OutTradeNo, callbackData.TransactionID, callbackData.TotalFee, PayTypeWechat, string(body))
	if err != nil {
		log.Printf("Wechat callback error: %v", err)
		c.XML(200, gin.H{"return_code": "FAIL"})
		return
	}

	if success {
		c.XML(200, gin.H{"return_code": "SUCCESS"})
	} else {
		c.XML(200, gin.H{"return_code": "FAIL"})
	}
}

func alipayCallback(c *gin.Context) {
	outTradeNo := c.PostForm("out_trade_no")
	tradeNo := c.PostForm("trade_no")
	totalAmount := c.PostForm("total_amount")
	tradeStatus := c.PostForm("trade_status")

	if tradeStatus != "TRADE_SUCCESS" && tradeStatus != "TRADE_FINISHED" {
		c.String(200, "success")
		return
	}

	amount := utils.StringToInt(totalAmount)
	amountFloat := float64(amount) / 100.0

	body, _ := json.Marshal(c.Request.PostForm)

	success, err := processPaymentCallback(outTradeNo, tradeNo, amountFloat, PayTypeAlipay, string(body))
	if err != nil {
		log.Printf("Alipay callback error: %v", err)
		c.String(200, "fail")
		return
	}

	if success {
		c.String(200, "success")
	} else {
		c.String(200, "fail")
	}
}

func processPaymentCallback(orderNo, thirdPartyNo string, amount float64, payType int, callbackData string) (bool, error) {
	lockKey := "pay:lock:" + orderNo
	locked, err := redis.SetNX(lockKey, "1", 30*60*1000)
	if err != nil || !locked {
		log.Printf("Payment callback already processing: %s", orderNo)
		return true, nil
	}
	defer redis.Del(lockKey)

	var orgID int64
	var shardIndex = -1

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var tempOrgID int64
		err := db.QueryRow("SELECT org_id FROM payments WHERE order_no = ?", orderNo).Scan(&tempOrgID)
		if err == nil {
			orgID = tempOrgID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		return false, nil
	}

	db := database.GetDBByShard(shardIndex)

	var currentStatus int
	var callbackCount int
	var registrationID int64

	err = db.QueryRow(`
		SELECT status, callback_count, registration_id FROM payments WHERE order_no = ?
	`, orderNo).Scan(&currentStatus, &callbackCount, &registrationID)
	if err != nil {
		return false, err
	}

	if currentStatus == PayStatusSuccess {
		log.Printf("Payment already success: %s", orderNo)
		return true, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		UPDATE payments SET status = 1, third_party_no = ?, paid_at = NOW(), callback_count = callback_count + 1, callback_data = ?
		WHERE order_no = ? AND status = 0
	`, thirdPartyNo, callbackData, orderNo)
	if err != nil {
		return false, err
	}

	result, err := tx.Exec(`
		UPDATE registrations SET status = 3, payment_status = 1 WHERE id = ? AND payment_status = 0
	`, registrationID)
	if err != nil {
		return false, err
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		log.Printf("Registration already updated: %d", registrationID)
	}

	tx.Commit()

	mq.SendMessage(mq.TopicPayment, mq.TagPaymentCallback, orderNo, gin.H{
		"order_no":       orderNo,
		"registration_id": registrationID,
		"org_id":         orgID,
		"amount":         amount,
		"pay_type":       payType,
		"status":         PayStatusSuccess,
	})

	mq.SendMessage(mq.TopicRegistration, mq.TagRegistrationPaid, orderNo, gin.H{
		"registration_id": registrationID,
		"org_id":         orgID,
		"order_no":       orderNo,
	})

	log.Printf("Payment success: %s, registration: %d", orderNo, registrationID)

	return true, nil
}

func mockPay(c *gin.Context) {
	orgID := middleware.GetOrgID(c)

	var req struct {
		OrderNo string `json:"order_no" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamError(c, "参数错误")
		return
	}

	db := database.GetDBByOrgID(orgID)

	var status int
	var payType int
	var registrationID int64
	var amount float64

	err := db.QueryRow(`
		SELECT status, pay_type, registration_id, amount FROM payments WHERE order_no = ? AND org_id = ?
	`, req.OrderNo, orgID).Scan(&status, &payType, &registrationID, &amount)
	if err != nil {
		response.BusinessError(c, "订单不存在")
		return
	}

	if status == PayStatusSuccess {
		response.BusinessError(c, "订单已支付")
		return
	}

	thirdPartyNo := "MOCK" + utils.GenerateOrderNo()

	tx, _ := db.Begin()
	defer tx.Rollback()

	tx.Exec(`
		UPDATE payments SET status = 1, third_party_no = ?, paid_at = NOW(), callback_count = 1
		WHERE order_no = ? AND status = 0
	`, thirdPartyNo, req.OrderNo)

	tx.Exec("UPDATE registrations SET status = 3, payment_status = 1 WHERE id = ? AND payment_status = 0", registrationID)

	tx.Commit()

	mq.SendMessage(mq.TopicPayment, mq.TagPaymentCallback, req.OrderNo, gin.H{
		"order_no":       req.OrderNo,
		"registration_id": registrationID,
		"org_id":         orgID,
		"amount":         amount,
		"pay_type":       payType,
		"status":         PayStatusSuccess,
	})

	mq.SendMessage(mq.TopicRegistration, mq.TagRegistrationPaid, req.OrderNo, gin.H{
		"registration_id": registrationID,
		"org_id":         orgID,
		"order_no":       req.OrderNo,
	})

	response.Success(c, gin.H{
		"status": "success",
		"third_party_no": thirdPartyNo,
	})
}

func refund(c *gin.Context) {
	var req struct {
		OrderNo string `json:"order_no" binding:"required"`
		Reason  string `json:"reason"`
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
		err := db.QueryRow("SELECT org_id FROM payments WHERE order_no = ?", req.OrderNo).Scan(&tempOrgID)
		if err == nil {
			orgID = tempOrgID
			shardIndex = i
			break
		}
	}

	if shardIndex < 0 {
		response.BusinessError(c, "订单不存在")
		return
	}

	db := database.GetDBByShard(shardIndex)

	var status int
	var registrationID int64

	db.QueryRow("SELECT status, registration_id FROM payments WHERE order_no = ?", req.OrderNo).Scan(&status, &registrationID)

	if status != PayStatusSuccess {
		response.BusinessError(c, "只能退款已支付的订单")
		return
	}

	tx, _ := db.Begin()
	tx.Exec("UPDATE payments SET status = 3 WHERE order_no = ?", req.OrderNo)
	tx.Exec("UPDATE registrations SET payment_status = 2 WHERE id = ?", registrationID)
	tx.Commit()

	mq.SendMessage(mq.TopicPayment, "refund_success", req.OrderNo, gin.H{
		"order_no":       req.OrderNo,
		"registration_id": registrationID,
		"org_id":         orgID,
		"reason":         req.Reason,
	})

	response.Success(c, nil)
}

func generateWechatPayUrl(orderNo string, amount float64) string {
	return "https://api.mch.weixin.qq.com/pay/unifiedorder?order=" + orderNo
}

func generateAlipayUrl(orderNo string, amount float64) string {
	return "https://openapi.alipay.com/gateway.do?order=" + orderNo
}

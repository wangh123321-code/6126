package main

import (
	"log"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/mq"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/utils"
	"time"

	"github.com/robfig/cron/v3"
)

type ReconciliationRecord struct {
	ID           int64
	Date         string
	TotalOrders  int
	TotalAmount  float64
	PayOrders    int
	PayAmount    float64
	DiffOrders   int
	DiffAmount   float64
	Status       int
}

const (
	ReconStatusRunning = 0
	ReconStatusSuccess = 1
	ReconStatusDiff    = 2
)

func main() {
	config.LoadConfig()
	database.InitDB()
	redis.InitRedis()
	mq.InitMQ()

	defer database.CloseDB()
	defer redis.CloseRedis()
	defer mq.CloseMQ()

	c := cron.New()
	c.AddFunc("0 0 2 * * *", func() {
		log.Println("Starting daily reconciliation...")
		runReconciliation()
	})
	c.Start()

	log.Println("Reconciliation service started")
	log.Println("Daily reconciliation scheduled at 02:00 AM")

	runReconciliation()

	select {}
}

func runReconciliation() {
	today := time.Now().Format("2006-01-02")
	log.Printf("Reconciliation started for date: %s", today)

	lockKey := "recon:lock:" + today
	locked, _ := redis.SetNX(lockKey, "1", 2*time.Hour)
	if !locked {
		log.Println("Reconciliation already running, skip")
		return
	}
	defer redis.Del(lockKey)

	var totalRegOrders int
	var totalRegAmount float64
	var totalPayOrders int
	var totalPayAmount float64
	var diffOrders int
	var diffAmount float64

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		var reconID int64
		result, _ := db.Exec(`
			INSERT INTO reconciliation_records (reconciliation_date, status)
			VALUES (?, 0)
		`, today)
		reconID, _ = result.LastInsertId()

		var shardRegOrders int
		var shardRegAmount float64
		db.QueryRow(`
			SELECT COUNT(*), COALESCE(SUM(total_fee), 0)
			FROM registrations WHERE DATE(created_at) = ? AND status >= 2
		`, today).Scan(&shardRegOrders, &shardRegAmount)

		var shardPayOrders int
		var shardPayAmount float64
		db.QueryRow(`
			SELECT COUNT(*), COALESCE(SUM(amount), 0)
			FROM payments WHERE DATE(created_at) = ? AND status = 1
		`, today).Scan(&shardPayOrders, &shardPayAmount)

		totalRegOrders += shardRegOrders
		totalRegAmount += shardRegAmount
		totalPayOrders += shardPayOrders
		totalPayAmount += shardPayAmount

		shardDiffOrders := 0
		shardDiffAmount := 0.0

		rows, _ := db.Query(`
			SELECT r.id, r.registration_no, r.total_fee, r.status,
				p.id as payment_id, p.order_no, p.amount, p.status as pay_status
			FROM registrations r
			LEFT JOIN payments p ON r.id = p.registration_id
			WHERE DATE(r.created_at) = ? AND r.status >= 2
		`, today)
		if rows != nil {
			for rows.Next() {
				var regID int64
				var regNo string
				var regFee float64
				var regStatus int
				var payID interface{}
				var payNo interface{}
				var payAmount interface{}
				var payStatus interface{}

				rows.Scan(&regID, &regNo, &regFee, &regStatus, &payID, &payNo, &payAmount, &payStatus)

				if payID == nil {
					shardDiffOrders++
					shardDiffAmount += regFee
					db.Exec(`
						INSERT INTO reconciliation_diffs (reconciliation_id, org_id, order_no, diff_type,
							registration_amount, registration_status, handle_status)
						VALUES (?, 0, ?, 4, ?, ?, 0)
					`, reconID, regNo, regFee, regStatus)
				} else {
					payAmt := payAmount.(float64)
					payStat := payStatus.(int)
					if payAmt != regFee {
						shardDiffOrders++
						shardDiffAmount += payAmt - regFee
						db.Exec(`
							INSERT INTO reconciliation_diffs (reconciliation_id, org_id, order_no, diff_type,
								registration_amount, payment_amount, registration_status, payment_status, handle_status)
							VALUES (?, 0, ?, 1, ?, ?, ?, ?, 0)
						`, reconID, payNo, regFee, payAmt, regStatus, payStat)
					}
				}
			}
			rows.Close()
		}

		payRows, _ := db.Query(`
			SELECT p.order_no, p.amount, p.status, p.registration_id
			FROM payments p
			LEFT JOIN registrations r ON p.registration_id = r.id
			WHERE DATE(p.created_at) = ? AND p.status = 1 AND r.id IS NULL
		`, today)
		if payRows != nil {
			for payRows.Next() {
				var orderNo string
				var amount float64
				var status int
				var regID interface{}
				payRows.Scan(&orderNo, &amount, &status, &regID)
				shardDiffOrders++
				shardDiffAmount += amount
				db.Exec(`
					INSERT INTO reconciliation_diffs (reconciliation_id, org_id, order_no, diff_type,
						payment_amount, payment_status, handle_status)
					VALUES (?, 0, ?, 3, ?, ?, 0)
				`, reconID, orderNo, amount, status)
			}
			payRows.Close()
		}

		diffOrders += shardDiffOrders
		diffAmount += shardDiffAmount

		status := ReconStatusSuccess
		if shardDiffOrders > 0 {
			status = ReconStatusDiff
		}

		db.Exec(`
			UPDATE reconciliation_records SET
				total_orders = ?, total_amount = ?,
				pay_orders = ?, pay_amount = ?,
				diff_orders = ?, diff_amount = ?,
				status = ?
			WHERE id = ?
		`, shardRegOrders, shardRegAmount, shardPayOrders, shardPayAmount,
			shardDiffOrders, shardDiffAmount, status, reconID)
	}

	log.Printf("Reconciliation completed:")
	log.Printf("  Registration orders: %d, amount: %.2f", totalRegOrders, totalRegAmount)
	log.Printf("  Payment orders: %d, amount: %.2f", totalPayOrders, totalPayAmount)
	log.Printf("  Diff orders: %d, amount: %.2f", diffOrders, diffAmount)

	if diffOrders > 0 {
		mq.SendMessage(mq.TopicReconciliation, "diff_found", today, map[string]interface{}{
			"date":         today,
			"diff_orders":  diffOrders,
			"diff_amount":  diffAmount,
		})
	}

	mq.SendMessage(mq.TopicReconciliation, "completed", today, map[string]interface{}{
		"date":          today,
		"total_orders":  totalRegOrders,
		"total_amount":  totalRegAmount,
		"pay_orders":    totalPayOrders,
		"pay_amount":    totalPayAmount,
		"diff_orders":   diffOrders,
		"diff_amount":   diffAmount,
		"status":        1,
	})
}

func ManualReconciliation(date string) {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	runReconciliation()
}

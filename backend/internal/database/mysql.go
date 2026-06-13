package database

import (
	"database/sql"
	"fmt"
	"log"
	"swimming-championship/internal/config"
	"sync"

	_ "github.com/go-sql-driver/mysql"
)

var (
	dbs    []*sql.DB
	dbOnce sync.Once
)

func InitDB() {
	dbOnce.Do(func() {
		shardCount := len(config.AppConfig.DBHosts)
		dbs = make([]*sql.DB, shardCount)

		for i, host := range config.AppConfig.DBHosts {
			dbName := fmt.Sprintf("swimming_shard_%d", i)
			dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
				config.AppConfig.DBUser,
				config.AppConfig.DBPassword,
				host,
				dbName,
			)

			db, err := sql.Open("mysql", dsn)
			if err != nil {
				log.Fatalf("Failed to open database shard %d: %v", i, err)
			}

			db.SetMaxOpenConns(100)
			db.SetMaxIdleConns(20)

			if err = db.Ping(); err != nil {
				log.Printf("Warning: Failed to ping database shard %d: %v", i, err)
			}

			dbs[i] = db
			log.Printf("Database shard %d connected: %s", i, host)
		}
	})
}

func GetDBByOrgID(orgID int64) *sql.DB {
	shardIndex := config.GetShardIndex(orgID)
	return dbs[shardIndex]
}

func GetDBByShard(shardIndex int) *sql.DB {
	if shardIndex < 0 || shardIndex >= len(dbs) {
		return nil
	}
	return dbs[shardIndex]
}

func GetShardCount() int {
	return len(dbs)
}

func GetAllDBs() []*sql.DB {
	return dbs
}

func CloseDB() {
	for _, db := range dbs {
		if db != nil {
			db.Close()
		}
	}
}

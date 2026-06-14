package utils

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

func GenerateUUID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")
}

func GenerateOrderNo() string {
	now := time.Now()
	rand.Seed(now.UnixNano())
	random := rand.Intn(1000000)
	return fmt.Sprintf("ORD%s%06d", now.Format("20060102150405"), random)
}

func GenerateRegistrationNo() string {
	now := time.Now()
	rand.Seed(now.UnixNano())
	random := rand.Intn(100000)
	return fmt.Sprintf("REG%s%05d", now.Format("20060102"), random)
}

func MD5(str string) string {
	h := md5.New()
	h.Write([]byte(str))
	return hex.EncodeToString(h.Sum(nil))
}

func IsValidIDCard(idCard string) bool {
	if len(idCard) != 18 {
		return false
	}

	matched, _ := regexp.MatchString(`^[1-9]\d{5}(19|20)\d{2}(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])\d{3}[\dXx]$`, idCard)
	return matched
}

func IsValidPhone(phone string) bool {
	matched, _ := regexp.MatchString(`^1[3-9]\d{9}$`, phone)
	return matched
}

func IsValidEmail(email string) bool {
	matched, _ := regexp.MatchString(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`, email)
	return matched
}

func GetAgeFromIDCard(idCard string) int {
	if len(idCard) < 14 {
		return 0
	}

	birthYear, _ := strconv.Atoi(idCard[6:10])
	birthMonth, _ := strconv.Atoi(idCard[10:12])
	birthDay, _ := strconv.Atoi(idCard[12:14])

	now := time.Now()
	age := now.Year() - birthYear

	if int(now.Month()) < birthMonth || (int(now.Month()) == birthMonth && now.Day() < birthDay) {
		age--
	}

	return age
}

func GetGenderFromIDCard(idCard string) int {
	if len(idCard) < 17 {
		return 0
	}

	num, _ := strconv.Atoi(string(idCard[16]))
	if num%2 == 1 {
		return 1
	}
	return 2
}

func ParseTime(timeStr string) (time.Time, error) {
	formats := []string{
		"2006-01-02 15:04:05",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02",
	}

	for _, format := range formats {
		if t, err := time.ParseInLocation(format, timeStr, time.Local); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("invalid time format: %s", timeStr)
}

func FormatTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

func FormatDate(t time.Time) string {
	return t.Format("2006-01-02")
}

func Int64ToString(n int64) string {
	return strconv.FormatInt(n, 10)
}

func StringToInt64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func IntToString(n int) string {
	return strconv.Itoa(n)
}

func StringToInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func Substring(s string, start, length int) string {
	if start < 0 || start >= len(s) {
		return ""
	}

	end := start + length
	if end > len(s) {
		end = len(s)
	}

	return s[start:end]
}

func RandomString(length int) string {
	rand.Seed(time.Now().UnixNano())
	chars := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	result := make([]byte, length)
	for i := range result {
		result[i] = chars[rand.Intn(len(chars))]
	}
	return string(result)
}

func RandomNumber(length int) string {
	rand.Seed(time.Now().UnixNano())
	result := make([]byte, length)
	for i := range result {
		result[i] = byte('0' + rand.Intn(10))
	}
	return string(result)
}

func Shuffle(slice []interface{}) {
	rand.Seed(time.Now().UnixNano())
	for i := len(slice) - 1; i > 0; i-- {
		j := rand.Intn(i + 1)
		slice[i], slice[j] = slice[j], slice[i]
	}
}

func InArray(val interface{}, array interface{}) bool {
	switch array := array.(type) {
	case []int:
		for _, v := range array {
			if v == val {
				return true
			}
		}
	case []int64:
		for _, v := range array {
			if v == val {
				return true
			}
		}
	case []string:
		for _, v := range array {
			if v == val {
				return true
			}
		}
	}
	return false
}

func Paginate(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}
	offset := (page - 1) * pageSize
	return offset, pageSize
}

func MarshalJSON(v interface{}) []byte {
	data, _ := json.Marshal(v)
	return data
}

package mq

import (
	"encoding/json"
	"log"
	"swimming-championship/internal/config"
	"sync"
)

type Message struct {
	Topic string
	Tag   string
	Key   string
	Body  interface{}
}

type ConsumerHandler func(msg *Message) error

var (
	producers map[string]interface{}
	consumers map[string]interface{}
	mqOnce    sync.Once
)

const (
	TopicRegistration = "registration_topic"
	TopicPayment      = "payment_topic"
	TopicScheduling   = "scheduling_topic"
	TopicResult       = "result_topic"
	TopicNotification = "notification_topic"
	TopicReconciliation = "reconciliation_topic"

	TagRegistrationCreated  = "registration_created"
	TagRegistrationPaid     = "registration_paid"
	TagPaymentCallback      = "payment_callback"
	TagSchedulingGenerate   = "scheduling_generate"
	TagResultPublish        = "result_publish"
	TagBigScreenUpdate      = "bigscreen_update"
	TagWebsiteUpdate        = "website_update"
)

func InitMQ() {
	mqOnce.Do(func() {
		producers = make(map[string]interface{})
		consumers = make(map[string]interface{})
		log.Println("RocketMQ initialized (simulated)")
	})
}

func SendMessage(topic, tag, key string, body interface{}) error {
	msgBody, _ := json.Marshal(body)
	log.Printf("[MQ Send] Topic: %s, Tag: %s, Key: %s, Body: %s", topic, tag, key, string(msgBody))
	return nil
}

func SendDelayMessage(topic, tag, key string, body interface{}, delayLevel int) error {
	msgBody, _ := json.Marshal(body)
	log.Printf("[MQ Delay Send] Topic: %s, Tag: %s, Key: %s, Level: %d, Body: %s",
		topic, tag, key, delayLevel, string(msgBody))
	return nil
}

func Subscribe(topic, tag string, handler ConsumerHandler) error {
	log.Printf("[MQ Subscribe] Topic: %s, Tag: %s", topic, tag)
	return nil
}

func CloseMQ() {
	log.Println("RocketMQ closed")
}

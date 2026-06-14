package rating

import "time"

type HistoricalResult struct {
	ID                int64
	OrgID             int64
	HistoricalEventID int64
	EventID           int64
	EventName         string
	AthleteID         int64
	AthleteName       string
	ClubID            int64
	ClubName          string
	ResultTime        string
	ResultSeconds     float64
	Rank              int
	HeatNo            int
	LaneNo            int
	IsRelay           int
	IsDQ              int
	CompetitionDate   time.Time
	EventLevel        int
	EventLevelWeight  float64
	TimeDecayWeight   float64
	WeightedScore     float64
}

type AthleteRating struct {
	ID                    int64
	OrgID                 int64
	AthleteID             int64
	AthleteName           string
	ClubID                int64
	EventID               int64
	EventName             string
	RatingScore           int
	BestResultTime        string
	BestResultSeconds     float64
	BestResultDate        time.Time
	BestEventLevel        int
	WeightedResultSeconds float64
	TotalParticipations   int
	LastCalculatedAt      time.Time
}

type EventBenchmark struct {
	EventID               int
	Gender                int
	Distance              int
	Stroke                int
	WorldRecordSeconds    float64
	NationalRecordSeconds float64
	FinaBaseA             float64
	FinaBaseB             float64
}

type CalcDetail struct {
	Method            string              `json:"method"`
	ResultsConsidered int                 `json:"results_considered"`
	Entries           []CalcDetailEntry   `json:"entries"`
	FinalSeconds      float64             `json:"final_seconds"`
	RatingScore       int                 `json:"rating_score"`
	BenchmarkUsed     CalcDetailBenchmark `json:"benchmark_used"`
}

type CalcDetailEntry struct {
	ResultID          int64     `json:"result_id"`
	ResultSeconds     float64   `json:"result_seconds"`
	CompetitionDate   time.Time `json:"competition_date"`
	EventLevel        int       `json:"event_level"`
	EventLevelWeight  float64   `json:"event_level_weight"`
	YearsAgo          int       `json:"years_ago"`
	TimeDecayWeight   float64   `json:"time_decay_weight"`
	CombinedWeight    float64   `json:"combined_weight"`
	WeightedSeconds   float64   `json:"weighted_seconds"`
	RatingContribution float64  `json:"rating_contribution"`
}

type CalcDetailBenchmark struct {
	WorldRecordSeconds    float64 `json:"world_record_seconds"`
	NationalRecordSeconds float64 `json:"national_record_seconds"`
}

const (
	MaxRatingScore      = 2000
	MinRatingScore      = 0
	RatingYearsWindow   = 3
	DecayWeightYear1    = 1.0
	DecayWeightYear2    = 0.7
	DecayWeightYear3    = 0.4
	DecayWeightBeyond   = 0.1
	EventLevelNational  = 1
	EventLevelProvincial = 2
	EventLevelMunicipal = 3
	SeedTimeWeight      = 0.6
	RatingScoreWeight   = 0.4
	AnomalyThreshold    = 0.30
)

var EventLevelWeights = map[int]float64{
	EventLevelNational:     1.0,
	EventLevelProvincial:   0.7,
	EventLevelMunicipal:    0.4,
}

func GetTimeDecayWeight(yearsAgo int) float64 {
	switch yearsAgo {
	case 0:
		return DecayWeightYear1
	case 1:
		return DecayWeightYear2
	case 2:
		return DecayWeightYear3
	default:
		if yearsAgo < 0 {
			return DecayWeightYear1
		}
		return DecayWeightBeyond
	}
}

func GetEventLevelWeight(levelID int) float64 {
	if w, ok := EventLevelWeights[levelID]; ok {
		return w
	}
	return 0.3
}

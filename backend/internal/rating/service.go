package rating

import (
	"database/sql"
	"encoding/json"
	"log"
	"math"
	"sort"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/utils"
	"time"
)

type RatingService struct {
}

func NewRatingService() *RatingService {
	return &RatingService{}
}

func (s *RatingService) ParseTimeToSeconds(timeStr string) float64 {
	if len(timeStr) < 5 {
		return 9999.0
	}

	parts := splitTime(timeStr)
	if len(parts) >= 3 {
		hours := float64(utils.StringToInt(parts[0]))
		minutes := float64(utils.StringToInt(parts[1]))
		seconds := float64(utils.StringToInt(parts[2]))
		var ms float64
		if len(parts) >= 4 {
			ms = float64(utils.StringToInt(parts[3])) / 100.0
		}
		return hours*3600 + minutes*60 + seconds + ms
	}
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

func (s *RatingService) CalculateFINAPoints(resultSeconds, worldRecordSeconds float64) float64 {
	if worldRecordSeconds <= 0 || resultSeconds <= 0 {
		return 0
	}
	ratio := worldRecordSeconds / resultSeconds
	if ratio >= 1.0 {
		return MaxRatingScore
	}
	points := MaxRatingScore * math.Pow(ratio, 2.5)
	if points > MaxRatingScore {
		points = MaxRatingScore
	}
	if points < 0 {
		points = 0
	}
	return points
}

func (s *RatingService) CalculateRatingScore(weightedSeconds, worldRecordSeconds float64) int {
	points := s.CalculateFINAPoints(weightedSeconds, worldRecordSeconds)
	return int(math.Round(points))
}

func (s *RatingService) GetEventBenchmark(eventID int64, gender int) *EventBenchmark {
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var b EventBenchmark
		var nationalSec sql.NullFloat64
		var finaA, finaB sql.NullFloat64
		err := db.QueryRow(`
			SELECT event_id, gender, distance, stroke, world_record_seconds,
				national_record_seconds, fina_base_a, fina_base_b
			FROM event_benchmarks WHERE event_id = ? AND gender = ?
		`, eventID, gender).Scan(&b.EventID, &b.Gender, &b.Distance, &b.Stroke,
			&b.WorldRecordSeconds, &nationalSec, &finaA, &finaB)
		if err == nil {
			if nationalSec.Valid {
				b.NationalRecordSeconds = nationalSec.Float64
			}
			if finaA.Valid {
				b.FinaBaseA = finaA.Float64
			}
			if finaB.Valid {
				b.FinaBaseB = finaB.Float64
			}
			return &b
		}
	}
	return s.getFallbackBenchmark(eventID)
}

func (s *RatingService) getFallbackBenchmark(eventID int64) *EventBenchmark {
	benchmarks := map[int64]map[int]*EventBenchmark{
		1: { // 男子50米自由泳
			1: {EventID: 1, Gender: 1, Distance: 50, Stroke: 1, WorldRecordSeconds: 20.16, NationalRecordSeconds: 21.95},
			2: {EventID: 14, Gender: 2, Distance: 50, Stroke: 1, WorldRecordSeconds: 23.67, NationalRecordSeconds: 24.30},
		},
		2: { // 男子100米自由泳
			1: {EventID: 2, Gender: 1, Distance: 100, Stroke: 1, WorldRecordSeconds: 46.86, NationalRecordSeconds: 47.91},
			2: {EventID: 15, Gender: 2, Distance: 100, Stroke: 1, WorldRecordSeconds: 51.71, NationalRecordSeconds: 53.22},
		},
		3: { // 男子200米自由泳
			1: {EventID: 3, Gender: 1, Distance: 200, Stroke: 1, WorldRecordSeconds: 102.00, NationalRecordSeconds: 105.10},
			2: {EventID: 16, Gender: 2, Distance: 200, Stroke: 1, WorldRecordSeconds: 112.85, NationalRecordSeconds: 115.50},
		},
		4: { // 男子400米自由泳
			1: {EventID: 4, Gender: 1, Distance: 400, Stroke: 1, WorldRecordSeconds: 220.07, NationalRecordSeconds: 227.00},
			2: {EventID: 17, Gender: 2, Distance: 400, Stroke: 1, WorldRecordSeconds: 236.40, NationalRecordSeconds: 240.85},
		},
		5: { // 男子50米蛙泳
			1: {EventID: 5, Gender: 1, Distance: 50, Stroke: 2, WorldRecordSeconds: 25.95, NationalRecordSeconds: 27.06},
			2: {EventID: 18, Gender: 2, Distance: 50, Stroke: 2, WorldRecordSeconds: 29.30, NationalRecordSeconds: 30.46},
		},
		6: { // 男子100米蛙泳
			1: {EventID: 6, Gender: 1, Distance: 100, Stroke: 2, WorldRecordSeconds: 56.88, NationalRecordSeconds: 58.20},
			2: {EventID: 19, Gender: 2, Distance: 100, Stroke: 2, WorldRecordSeconds: 64.13, NationalRecordSeconds: 65.62},
		},
		7: { // 男子50米仰泳
			1: {EventID: 7, Gender: 1, Distance: 50, Stroke: 3, WorldRecordSeconds: 23.71, NationalRecordSeconds: 24.60},
			2: {EventID: 20, Gender: 2, Distance: 50, Stroke: 3, WorldRecordSeconds: 26.98, NationalRecordSeconds: 27.50},
		},
		8: { // 男子100米仰泳
			1: {EventID: 8, Gender: 1, Distance: 100, Stroke: 3, WorldRecordSeconds: 51.60, NationalRecordSeconds: 52.88},
			2: {EventID: 21, Gender: 2, Distance: 100, Stroke: 3, WorldRecordSeconds: 57.45, NationalRecordSeconds: 58.72},
		},
		9: { // 男子50米蝶泳
			1: {EventID: 9, Gender: 1, Distance: 50, Stroke: 4, WorldRecordSeconds: 22.27, NationalRecordSeconds: 23.20},
			2: {EventID: 22, Gender: 2, Distance: 50, Stroke: 4, WorldRecordSeconds: 24.43, NationalRecordSeconds: 25.46},
		},
		10: { // 男子100米蝶泳
			1: {EventID: 10, Gender: 1, Distance: 100, Stroke: 4, WorldRecordSeconds: 49.45, NationalRecordSeconds: 51.00},
			2: {EventID: 23, Gender: 2, Distance: 100, Stroke: 4, WorldRecordSeconds: 55.48, NationalRecordSeconds: 56.77},
		},
		11: { // 男子200米混合泳
			1: {EventID: 11, Gender: 1, Distance: 200, Stroke: 5, WorldRecordSeconds: 113.98, NationalRecordSeconds: 116.80},
			2: {EventID: 24, Gender: 2, Distance: 200, Stroke: 5, WorldRecordSeconds: 124.38, NationalRecordSeconds: 127.20},
		},
		12: { // 男子4x100自由泳接力
			1: {EventID: 12, Gender: 1, Distance: 400, Stroke: 1, WorldRecordSeconds: 206.66, NationalRecordSeconds: 211.50},
		},
		13: { // 男子4x100混合泳接力
			1: {EventID: 13, Gender: 1, Distance: 400, Stroke: 5, WorldRecordSeconds: 208.46, NationalRecordSeconds: 213.10},
		},
		25: { // 女子4x100自由泳接力
			2: {EventID: 25, Gender: 2, Distance: 400, Stroke: 1, WorldRecordSeconds: 231.00, NationalRecordSeconds: 237.00},
		},
		26: { // 女子4x100混合泳接力
			2: {EventID: 26, Gender: 2, Distance: 400, Stroke: 5, WorldRecordSeconds: 233.70, NationalRecordSeconds: 240.50},
		},
	}

	baseEventID := eventID
	if eventID >= 14 && eventID <= 24 {
		baseEventID = eventID - 13
		genderMap := 2
		if gMap, ok := benchmarks[baseEventID]; ok {
			if b, ok2 := gMap[genderMap]; ok2 {
				return b
			}
		}
	}
	if gMap, ok := benchmarks[baseEventID]; ok {
		if b, ok2 := gMap[gender]; ok2 {
			return b
		}
	}
	return &EventBenchmark{
		EventID:               int(eventID),
		Gender:                gender,
		WorldRecordSeconds:    60.0,
		NationalRecordSeconds: 65.0,
	}
}

func (s *RatingService) CalculateYearsAgo(competitionDate time.Time, now time.Time) int {
	years := now.Year() - competitionDate.Year()
	if now.YearDay() < competitionDate.YearDay() {
		years--
	}
	if years < 0 {
		years = 0
	}
	return years
}

func (s *RatingService) FetchHistoricalResults(athleteID, eventID int64, gender int) ([]*HistoricalResult, error) {
	var results []*HistoricalResult
	cutoffDate := time.Now().AddDate(-RatingYearsWindow-1, 0, 0)

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		rows, err := db.Query(`
			SELECT hr.id, hr.org_id, hr.historical_event_id, hr.event_id, hr.event_name,
				hr.athlete_id, hr.athlete_name, hr.club_id, hr.club_name,
				hr.result_time, hr.result_seconds, hr.rank, hr.heat_no, hr.lane_no,
				hr.is_relay, hr.is_dq, hr.competition_date, he.level_id
			FROM historical_results hr
			INNER JOIN historical_events he ON hr.historical_event_id = he.id
			WHERE hr.athlete_id = ? AND hr.event_id = ?
				AND hr.is_dq = 0 AND hr.is_relay = 0
				AND hr.competition_date >= ?
			ORDER BY hr.competition_date DESC
		`, athleteID, eventID, cutoffDate)
		if err != nil {
			continue
		}
		defer rows.Close()

		for rows.Next() {
			var r HistoricalResult
			var compDate string
			err := rows.Scan(&r.ID, &r.OrgID, &r.HistoricalEventID, &r.EventID, &r.EventName,
				&r.AthleteID, &r.AthleteName, &r.ClubID, &r.ClubName,
				&r.ResultTime, &r.ResultSeconds, &r.Rank, &r.HeatNo, &r.LaneNo,
				&r.IsRelay, &r.IsDQ, &compDate, &r.EventLevel)
			if err != nil {
				continue
			}
			r.CompetitionDate, _ = utils.ParseTime(compDate)
			if r.CompetitionDate.IsZero() {
				r.CompetitionDate, _ = time.ParseInLocation("2006-01-02", compDate, time.Local)
			}
			results = append(results, &r)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].ResultSeconds < results[j].ResultSeconds
	})

	return results, nil
}

func (s *RatingService) ComputeAthleteRating(orgID, athleteID, eventID int64, athleteName string, clubID int64, gender int, triggerSource string) (*AthleteRating, *CalcDetail, error) {
	now := time.Now()

	results, err := s.FetchHistoricalResults(athleteID, eventID, gender)
	if err != nil {
		log.Printf("FetchHistoricalResults error: %v", err)
	}

	benchmark := s.GetEventBenchmark(eventID, gender)
	if benchmark == nil {
		benchmark = s.getFallbackBenchmark(eventID)
	}

	detail := &CalcDetail{
		Method:  "weighted-fina",
		BenchmarkUsed: CalcDetailBenchmark{
			WorldRecordSeconds:    benchmark.WorldRecordSeconds,
			NationalRecordSeconds: benchmark.NationalRecordSeconds,
		},
		Entries: make([]CalcDetailEntry, 0),
	}

	if len(results) == 0 {
		rating := &AthleteRating{
			OrgID:                 orgID,
			AthleteID:             athleteID,
			AthleteName:           athleteName,
			ClubID:                clubID,
			EventID:               eventID,
			RatingScore:           100,
			WeightedResultSeconds: 9999.0,
			TotalParticipations:   0,
			LastCalculatedAt:      now,
		}
		detail.FinalSeconds = 9999.0
		detail.RatingScore = 100
		return rating, detail, nil
	}

	bestSeconds := 9999.0
	var bestDate time.Time
	var bestLevel int
	var bestTimeStr string

	var totalWeightedRating float64
	var totalWeight float64

	for _, r := range results {
		yearsAgo := s.CalculateYearsAgo(r.CompetitionDate, now)
		if yearsAgo > RatingYearsWindow {
			continue
		}

		timeDecay := GetTimeDecayWeight(yearsAgo)
		levelWeight := GetEventLevelWeight(r.EventLevel)
		combinedWeight := timeDecay * levelWeight

		weightedSeconds := r.ResultSeconds / combinedWeight
		entryRating := s.CalculateRatingScore(r.ResultSeconds, benchmark.WorldRecordSeconds)
		weightedRating := float64(entryRating) * combinedWeight

		entry := CalcDetailEntry{
			ResultID:           r.ID,
			ResultSeconds:      r.ResultSeconds,
			CompetitionDate:    r.CompetitionDate,
			EventLevel:         r.EventLevel,
			EventLevelWeight:   levelWeight,
			YearsAgo:           yearsAgo,
			TimeDecayWeight:    timeDecay,
			CombinedWeight:     combinedWeight,
			WeightedSeconds:    weightedSeconds,
			RatingContribution: weightedRating,
		}
		detail.Entries = append(detail.Entries, entry)

		totalWeightedRating += weightedRating
		totalWeight += combinedWeight

		if r.ResultSeconds < bestSeconds {
			bestSeconds = r.ResultSeconds
			bestDate = r.CompetitionDate
			bestLevel = r.EventLevel
			bestTimeStr = r.ResultTime
		}
	}

	detail.ResultsConsidered = len(detail.Entries)

	var finalRating int
	var finalWeightedSeconds float64

	if totalWeight > 0 {
		avgWeightedRating := totalWeightedRating / totalWeight
		finalRating = int(math.Round(avgWeightedRating))

		bestEntryRating := s.CalculateRatingScore(bestSeconds, benchmark.WorldRecordSeconds)
		finalRating = int(math.Round(float64(finalRating)*0.6 + float64(bestEntryRating)*0.4))

		finalWeightedSeconds = bestSeconds
	} else {
		finalRating = 100
		finalWeightedSeconds = bestSeconds
	}

	if finalRating > MaxRatingScore {
		finalRating = MaxRatingScore
	}
	if finalRating < MinRatingScore {
		finalRating = MinRatingScore
	}

	detail.FinalSeconds = finalWeightedSeconds
	detail.RatingScore = finalRating

	rating := &AthleteRating{
		OrgID:                 orgID,
		AthleteID:             athleteID,
		AthleteName:           athleteName,
		ClubID:                clubID,
		EventID:               eventID,
		RatingScore:           finalRating,
		BestResultTime:        bestTimeStr,
		BestResultSeconds:     bestSeconds,
		BestResultDate:        bestDate,
		BestEventLevel:        bestLevel,
		WeightedResultSeconds: finalWeightedSeconds,
		TotalParticipations:   len(results),
		LastCalculatedAt:      now,
	}

	return rating, detail, nil
}

func (s *RatingService) SaveRating(rating *AthleteRating, detail *CalcDetail, calcMethod, triggerSource string) error {
	shardIndex := config.GetShardIndex(rating.OrgID)
	db := database.GetDBByShard(shardIndex)
	if db == nil {
		db = database.GetDBByShard(0)
	}

	detailJSON, _ := json.Marshal(detail)

	var existingID int64
	var oldRating int
	var oldWeighted float64

	db.QueryRow(`
		SELECT id, rating_score, weighted_result_seconds
		FROM athlete_ratings
		WHERE org_id = ? AND athlete_id = ? AND event_id = ?
	`, rating.OrgID, rating.AthleteID, rating.EventID).Scan(&existingID, &oldRating, &oldWeighted)

	bestDateStr := ""
	if !rating.BestResultDate.IsZero() {
		bestDateStr = rating.BestResultDate.Format("2006-01-02")
	}
	lastCalcStr := rating.LastCalculatedAt.Format("2006-01-02 15:04:05")

	var err error
	if existingID > 0 {
		_, err = db.Exec(`
			UPDATE athlete_ratings SET
				rating_score = ?, best_result_time = ?, best_result_seconds = ?,
				best_result_date = ?, best_event_level = ?, weighted_result_seconds = ?,
				total_participations = ?, last_calculated_at = ?
			WHERE id = ?
		`, rating.RatingScore, rating.BestResultTime, rating.BestResultSeconds,
			bestDateStr, rating.BestEventLevel, rating.WeightedResultSeconds,
			rating.TotalParticipations, lastCalcStr, existingID)
	} else {
		result, e := db.Exec(`
			INSERT INTO athlete_ratings (org_id, athlete_id, athlete_name, club_id,
				event_id, event_name, rating_score, best_result_time, best_result_seconds,
				best_result_date, best_event_level, weighted_result_seconds,
				total_participations, last_calculated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, rating.OrgID, rating.AthleteID, rating.AthleteName, rating.ClubID,
			rating.EventID, rating.EventName, rating.RatingScore, rating.BestResultTime,
			rating.BestResultSeconds, bestDateStr, rating.BestEventLevel,
			rating.WeightedResultSeconds, rating.TotalParticipations, lastCalcStr)
		if e == nil {
			existingID, _ = result.LastInsertId()
		}
		err = e
	}

	_, _ = db.Exec(`
		INSERT INTO rating_calc_logs (org_id, athlete_id, event_id, old_rating, new_rating,
			old_weighted_seconds, new_weighted_seconds, calc_method, trigger_source, detail_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rating.OrgID, rating.AthleteID, rating.EventID, oldRating, rating.RatingScore,
		oldWeighted, rating.WeightedResultSeconds, calcMethod, triggerSource, string(detailJSON))

	return err
}

func (s *RatingService) GetAthleteRating(orgID, athleteID, eventID int64) (*AthleteRating, error) {
	shardIndex := config.GetShardIndex(orgID)
	db := database.GetDBByShard(shardIndex)
	if db == nil {
		db = database.GetDBByShard(0)
	}

	var r AthleteRating
	var bestDate, lastCalc sql.NullString
	err := db.QueryRow(`
		SELECT id, org_id, athlete_id, athlete_name, club_id, event_id, event_name,
			rating_score, best_result_time, best_result_seconds, best_result_date,
			best_event_level, weighted_result_seconds, total_participations, last_calculated_at
		FROM athlete_ratings
		WHERE org_id = ? AND athlete_id = ? AND event_id = ?
	`, orgID, athleteID, eventID).Scan(&r.ID, &r.OrgID, &r.AthleteID, &r.AthleteName,
		&r.ClubID, &r.EventID, &r.EventName, &r.RatingScore, &r.BestResultTime,
		&r.BestResultSeconds, &bestDate, &r.BestEventLevel, &r.WeightedResultSeconds,
		&r.TotalParticipations, &lastCalc)
	if err != nil {
		return nil, err
	}

	if bestDate.Valid {
		r.BestResultDate, _ = time.ParseInLocation("2006-01-02", bestDate.String, time.Local)
	}
	if lastCalc.Valid {
		r.LastCalculatedAt, _ = utils.ParseTime(lastCalc.String)
	}

	return &r, nil
}

type CompositeScoreResult struct {
	CompositeScore    float64
	SeedScore         float64
	RatingScore       float64
	NeedManualReview  bool
	ReviewReason      string
}

func (s *RatingService) CalculateCompositeScore(seedSeconds, ratingScore, worldRecordSeconds float64) CompositeScoreResult {
	result := CompositeScoreResult{}

	if seedSeconds > 0 && seedSeconds < 9999 {
		seedFINAPoints := s.CalculateFINAPoints(seedSeconds, worldRecordSeconds)
		result.SeedScore = seedFINAPoints
	} else {
		result.SeedScore = 100
	}

	result.RatingScore = ratingScore

	result.CompositeScore = result.SeedScore*SeedTimeWeight + result.RatingScore*RatingScoreWeight

	baseScore := math.Max(result.SeedScore, result.RatingScore)
	if baseScore > 0 {
		diffPct := math.Abs(result.SeedScore-result.RatingScore) / baseScore
		if diffPct > AnomalyThreshold && result.RatingScore > 300 {
			result.NeedManualReview = true
			if result.SeedScore > result.RatingScore {
				result.ReviewReason = "报名成绩显著高于历史积分，可能存在成绩虚报，建议人工复核"
			} else {
				result.ReviewReason = "历史积分显著高于报名成绩，可能是有实力的新人报低了成绩，建议人工复核"
			}
		}
	}

	return result
}

func CalculateFINAPoints(resultSeconds, worldRecordSeconds float64) float64 {
	if worldRecordSeconds <= 0 || resultSeconds <= 0 {
		return 0
	}
	ratio := worldRecordSeconds / resultSeconds
	if ratio >= 1.0 {
		return MaxRatingScore
	}
	points := MaxRatingScore * math.Pow(ratio, 2.5)
	if points > MaxRatingScore {
		points = MaxRatingScore
	}
	if points < 0 {
		points = 0
	}
	return points
}

func CalculateCompositeScore(seedSeconds, ratingScore, worldRecordSeconds float64) (float64, bool) {
	var seedFINAPoints float64
	if seedSeconds > 0 && seedSeconds < 9999 {
		seedFINAPoints = CalculateFINAPoints(seedSeconds, worldRecordSeconds)
	} else {
		seedFINAPoints = 100
	}
	composite := seedFINAPoints*SeedTimeWeight + ratingScore*RatingScoreWeight
	baseScore := math.Max(seedFINAPoints, ratingScore)
	needReview := false
	if baseScore > 0 {
		diffPct := math.Abs(seedFINAPoints-ratingScore) / baseScore
		if diffPct > AnomalyThreshold && ratingScore > 300 {
			needReview = true
		}
	}
	return composite, needReview
}

func ComputeAthleteRating(results []*HistoricalResult, worldRecordSeconds float64) (int, *CalcDetail, error) {
	now := time.Now()
	detail := &CalcDetail{
		Method: "weighted-fina",
		BenchmarkUsed: CalcDetailBenchmark{
			WorldRecordSeconds: worldRecordSeconds,
		},
		Entries: make([]CalcDetailEntry, 0),
	}
	if len(results) == 0 {
		detail.FinalSeconds = 9999.0
		detail.RatingScore = 100
		return 100, detail, nil
	}
	bestSeconds := 9999.0
	var bestDate time.Time
	var bestLevel int
	var totalWeightedRating float64
	var totalWeight float64
	for _, r := range results {
		yearsAgo := int(now.Sub(r.CompetitionDate).Hours() / 24 / 365)
		if yearsAgo < 0 {
			yearsAgo = 0
		}
		if yearsAgo > RatingYearsWindow {
			continue
		}
		timeDecay := GetTimeDecayWeight(yearsAgo)
		levelWeight := GetEventLevelWeight(r.EventLevel)
		combinedWeight := timeDecay * levelWeight
		weightedSeconds := r.ResultSeconds / combinedWeight
		entryRating := int(math.Round(CalculateFINAPoints(r.ResultSeconds, worldRecordSeconds)))
		weightedRating := float64(entryRating) * combinedWeight
		entry := CalcDetailEntry{
			ResultID:           r.ID,
			ResultSeconds:      r.ResultSeconds,
			CompetitionDate:    r.CompetitionDate,
			EventLevel:         r.EventLevel,
			EventLevelWeight:   levelWeight,
			YearsAgo:           yearsAgo,
			TimeDecayWeight:    timeDecay,
			CombinedWeight:     combinedWeight,
			WeightedSeconds:    weightedSeconds,
			RatingContribution: weightedRating,
		}
		detail.Entries = append(detail.Entries, entry)
		totalWeightedRating += weightedRating
		totalWeight += combinedWeight
		if r.ResultSeconds < bestSeconds {
			bestSeconds = r.ResultSeconds
			bestDate = r.CompetitionDate
			bestLevel = r.EventLevel
		}
	}
	detail.ResultsConsidered = len(detail.Entries)
	var finalRating int
	if totalWeight > 0 {
		avgWeightedRating := totalWeightedRating / totalWeight
		finalRating = int(math.Round(avgWeightedRating))
		bestEntryRating := int(math.Round(CalculateFINAPoints(bestSeconds, worldRecordSeconds)))
		finalRating = int(math.Round(float64(finalRating)*0.6 + float64(bestEntryRating)*0.4))
	} else {
		finalRating = 100
	}
	if finalRating > MaxRatingScore {
		finalRating = MaxRatingScore
	}
	if finalRating < MinRatingScore {
		finalRating = MinRatingScore
	}
	detail.FinalSeconds = bestSeconds
	_ = bestDate
	_ = bestLevel
	detail.RatingScore = finalRating
	return finalRating, detail, nil
}

func (s *RatingService) RecalcAllRatingsForEvent(eventID int64) (int, error) {
	count := 0
	for shard := 0; shard < database.GetShardCount(); shard++ {
		db := database.GetDBByShard(shard)

		rows, err := db.Query(`
			SELECT DISTINCT r.org_id, r.athlete_id, r.athlete_name, r.club_id, a.gender
			FROM registrations r
			INNER JOIN registration_items ri ON r.id = ri.registration_id
			INNER JOIN athletes a ON r.athlete_id = a.id
			WHERE ri.event_id = ? AND r.status = 4 AND ri.status = 1
		`, eventID)
		if err != nil {
			continue
		}

		for rows.Next() {
			var orgID, athleteID, clubID int64
			var athleteName string
			var gender int
			err := rows.Scan(&orgID, &athleteID, &athleteName, &clubID, &gender)
			if err != nil {
				continue
			}

			rating, detail, err := s.ComputeAthleteRating(orgID, athleteID, eventID, athleteName, clubID, gender, "bulk-recalc-event")
			if err != nil {
				continue
			}

			var eventName string
			for i := 0; i < database.GetShardCount(); i++ {
				txdb := database.GetDBByShard(i)
				e := txdb.QueryRow("SELECT name FROM events WHERE id = ?", eventID).Scan(&eventName)
				if e == nil {
					break
				}
			}
			rating.EventName = eventName

			_ = s.SaveRating(rating, detail, "recalc", "bulk-recalc-event-"+utils.Int64ToString(eventID))
			count++
		}
		rows.Close()
	}
	return count, nil
}

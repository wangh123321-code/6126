package scheduling

import (
	"database/sql"
	"fmt"
	"log"
	"math"
	"swimming-championship/internal/config"
	"swimming-championship/internal/database"
	"swimming-championship/internal/mq"
	"swimming-championship/internal/rating"
	"swimming-championship/internal/utils"
	"time"

	"github.com/gin-gonic/gin"
)

type EventEntry struct {
	AthleteID    int64
	AthleteName  string
	ClubID       int64
	ClubName     string
	CoachID      int64
	CoachName    string
	SeedTime     string
	SeedSeconds  float64
	IsRelay      int
	RelayTeamID  int64
	OrgID        int64
	IsDisabled   bool
	IsRookie     bool
	Gender       int
	RatingScore  int
	CompositeScore float64
	NeedReview   bool
}

type GenerateContext struct {
	EventID       int64
	EventName     string
	IsRelay       int
	Gender        int
	RandomSeed    int64
	CustomLanes   int
	UserID        int64
	Username      string
	Entries       []EventEntry
	Athletes      []*Athlete
	GAConfig      GAConfig
	StartTime     time.Time
	ScheduleResult *ScheduleResult
	FairnessReport *FairnessReport
}

type Handler struct {
	RatingService    *rating.RatingService
	RearrangeService *RearrangeService
}

func NewHandler() *Handler {
	return &Handler{
		RatingService:    rating.NewRatingService(),
		RearrangeService: NewRearrangeService(8),
	}
}

func (h *Handler) LoadEventEntries(eventID int64, eventName string, isRelay int) ([]EventEntry, error) {
	var entries []EventEntry

	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)

		if isRelay == 1 {
			rows, err := db.Query(`
				SELECT rt.id, rt.team_name, rt.club_id, c.name, c.org_id
				FROM relay_teams rt
				INNER JOIN clubs c ON rt.club_id = c.id
				WHERE rt.event_id = ? AND rt.status = 1 AND c.status = 1
			`, eventID)
			if err != nil {
				continue
			}
			defer rows.Close()
			for rows.Next() {
				var relayTeamID int64
				var teamName string
				var clubID int64
				var clubName string
				var orgID int64
				rows.Scan(&relayTeamID, &teamName, &clubID, &clubName, &orgID)
				entries = append(entries, EventEntry{
					AthleteID:   relayTeamID,
					AthleteName: teamName,
					ClubID:      clubID,
					ClubName:    clubName,
					SeedTime:    "00:00.00",
					SeedSeconds: 9999.0,
					IsRelay:     1,
					RelayTeamID: relayTeamID,
					OrgID:       orgID,
					Gender:      1,
				})
			}
		} else {
			rows, err := db.Query(`
				SELECT r.athlete_id, r.athlete_name, r.club_id, c.name, c.org_id,
					ri.best_result, a.coach_id, a.coach_name,
					a.is_disabled, a.is_rookie, a.gender
				FROM registrations r
				INNER JOIN registration_items ri ON r.id = ri.registration_id
				INNER JOIN clubs c ON r.club_id = c.id
				INNER JOIN athletes a ON r.athlete_id = a.id
				WHERE ri.event_id = ? AND r.status = 4 AND ri.status = 1 AND c.status = 1
			`, eventID)
			if err != nil {
				log.Printf("Query entries error (shard %d): %v", i, err)
				continue
			}
			defer rows.Close()

			for rows.Next() {
				var athleteID int64
				var athleteName string
				var clubID int64
				var clubName string
				var orgID int64
				var bestResult sql.NullString
				var coachID sql.NullInt64
				var coachName sql.NullString
				var isDisabled sql.NullInt64
				var isRookie sql.NullInt64
				var gender int
				rows.Scan(&athleteID, &athleteName, &clubID, &clubName, &orgID,
					&bestResult, &coachID, &coachName, &isDisabled, &isRookie, &gender)

				seedTime := "00:00.00"
				seedSeconds := 9999.0
				if bestResult.Valid && bestResult.String != "" {
					seedTime = bestResult.String
					seedSeconds = ParseTimeStrToSeconds(seedTime)
				}

				entry := EventEntry{
					AthleteID:   athleteID,
					AthleteName: athleteName,
					ClubID:      clubID,
					ClubName:    clubName,
					SeedTime:    seedTime,
					SeedSeconds: seedSeconds,
					IsRelay:     0,
					OrgID:       orgID,
					Gender:      gender,
				}
				if coachID.Valid {
					entry.CoachID = coachID.Int64
				}
				if coachName.Valid {
					entry.CoachName = coachName.String
				}
				if isDisabled.Valid && isDisabled.Int64 == 1 {
					entry.IsDisabled = true
				}
				if isRookie.Valid && isRookie.Int64 == 1 {
					entry.IsRookie = true
				}
				entries = append(entries, entry)
			}
		}
	}
	return entries, nil
}

func ParseTimeStrToSeconds(timeStr string) float64 {
	if len(timeStr) < 5 {
		return 9999.0
	}
	parts := splitTimeStr(timeStr)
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

func splitTimeStr(s string) []string {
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

func (h *Handler) BuildSchedulingAthletes(entries []EventEntry, gender int, eventID int64) []*Athlete {
	athletes := make([]*Athlete, 0, len(entries))
	for idx, e := range entries {
		a := &Athlete{
			ID:            e.AthleteID,
			Name:          e.AthleteName,
			ClubID:        e.ClubID,
			ClubName:      e.ClubName,
			CoachID:       e.CoachID,
			CoachName:     e.CoachName,
			SeedTime:      e.SeedTime,
			SeedSeconds:   e.SeedSeconds,
			IsDisabled:    e.IsDisabled,
			IsRookie:      e.IsRookie,
			IsRelay:       e.IsRelay == 1,
			RelayTeamID:   e.RelayTeamID,
			OriginalIndex: idx,
		}

		rt, err := h.RatingService.GetAthleteRating(e.OrgID, e.AthleteID, eventID)
		ratingScore := 0
		if err == nil && rt != nil {
			ratingScore = rt.RatingScore
			a.RatingScore = ratingScore
		} else {
			ratingScore = h.EstimateRookieRating(e, gender, eventID)
			a.RatingScore = ratingScore
		}

		worldRec := 60.0
		for shard := 0; shard < database.GetShardCount(); shard++ {
			db := database.GetDBByShard(shard)
			var wr float64
			e := db.QueryRow("SELECT world_record_seconds FROM event_benchmarks WHERE event_id = ? AND gender = ?",
				eventID, gender).Scan(&wr)
			if e == nil && wr > 0 {
				worldRec = wr
				break
			}
		}

		compositeResult := h.RatingService.CalculateCompositeScore(e.SeedSeconds, float64(ratingScore), worldRec)
		a.CompositeScore = compositeResult.CompositeScore
		a.NeedReview = compositeResult.NeedManualReview
		athletes = append(athletes, a)
	}
	return athletes
}

func (h *Handler) EstimateRookieRating(e EventEntry, gender int, eventID int64) int {
	if e.SeedSeconds > 0 && e.SeedSeconds < 9999 {
		for shard := 0; shard < database.GetShardCount(); shard++ {
			db := database.GetDBByShard(shard)
			var worldRec float64
			err := db.QueryRow("SELECT world_record_seconds FROM event_benchmarks WHERE event_id = ? AND gender = ?",
				eventID, gender).Scan(&worldRec)
			if err == nil && worldRec > 0 {
				ratio := worldRec / e.SeedSeconds
				if ratio > 1.0 {
					ratio = 1.0
				}
				points := 2000.0 * math.Pow(ratio, 2.5)
				if points > 2000 {
					points = 2000
				}
				if points < 100 {
					points = 100
				}
				return int(math.Round(points))
			}
		}
	}
	return 100
}

func (h *Handler) SaveAssignmentsToDB(eventID int64, eventName string, assignments []*LaneAssignment, isRelay int) {
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		db.Exec("DELETE FROM schedules WHERE event_id = ?", eventID)
	}

	for _, a := range assignments {
		if a.Athlete == nil {
			continue
		}
		shardIndex := int(a.Athlete.ID % 4)
		if shardIndex < 0 || shardIndex >= database.GetShardCount() {
			shardIndex = 0
		}
		db := database.GetDBByShard(shardIndex)
		if db == nil {
			db = database.GetDBByShard(0)
		}

		relayTeamID := int64(0)
		if a.Athlete.IsRelay {
			relayTeamID = a.Athlete.RelayTeamID
		}
		ir := 0
		if a.Athlete.IsRelay {
			ir = 1
		}

		_, err := db.Exec(`
			INSERT INTO schedules (event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
				club_name, seed_time, is_relay, relay_team_id, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		`, eventID, eventName, a.HeatNo, a.LaneNo, a.Athlete.ID, a.Athlete.Name,
			a.Athlete.ClubName, a.Athlete.SeedTime, ir, relayTeamID)
		if err != nil {
			log.Printf("Insert schedule error: %v", err)
		}
	}
}

func (h *Handler) SaveFairnessReport(eventID int64, totalAthletes int, report *FairnessReport, createdBy int64) {
	needReview := 0
	if report.NeedManualReview {
		needReview = 1
	}
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		_, err := db.Exec(`
			INSERT INTO schedule_fairness_reports (event_id, total_athletes, heat_count, avg_integral,
				integral_std_dev, integral_cv, club_conflict_count, club_conflict_rate,
				club_gap_2_count, club_gap_1_count, club_gap_0_count,
				disabled_lane_score, rookie_veteran_mix_score, coach_group_score,
				monte_carlo_top3_balance, overall_score, need_manual_review,
				review_reason, random_seed, generation_ms, ga_generations, created_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, eventID, totalAthletes, report.HeatCount, report.AvgIntegral,
			report.IntegralStdDev, report.IntegralCV, report.ClubConflictCount, report.ClubConflictRate,
			report.ClubGap2Count, report.ClubGap1Count, report.ClubGap0Count,
			report.DisabledLaneScore, report.RookieVeteranMixScore, report.CoachGroupScore,
			report.MonteCarloTop3Balance, report.OverallScore, needReview,
			report.ReviewReason, report.RandomSeed, report.GenerationMs, report.GAGenerations, createdBy)
		if err == nil {
			break
		}
	}
}

func (h *Handler) SendGenerationMQ(eventID int64, eventName string, heatCount, entryCount int, userID int64, username string,
	report *FairnessReport, elapsedMs int64, generations int, conflictRate float64) {
	mq.SendMessage(mq.TopicScheduling, mq.TagSchedulingGenerate, utils.Int64ToString(eventID), gin.H{
		"event_id":     eventID,
		"event_name":   eventName,
		"heat_count":   heatCount,
		"entry_count":  entryCount,
		"operator_id":  userID,
		"operator_name": username,
		"fairness_score": func() interface{} {
			if report != nil {
				return report.OverallScore
			}
			return 0
		}(),
		"generation_ms": elapsedMs,
		"ga_generations": generations,
		"club_conflict_rate": conflictRate,
	})
}

func (h *Handler) GetEventInfo(eventID int64) (name string, isRelay int, gender int) {
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var n string
		var typ int
		var gdr sql.NullInt64
		err := db.QueryRow("SELECT name, type, gender FROM events WHERE id = ?", eventID).Scan(&n, &typ, &gdr)
		if err == nil {
			name = n
			if typ == 2 {
				isRelay = 1
			}
			if gdr.Valid {
				gender = int(gdr.Int64)
			}
			break
		}
	}
	return
}

func (h *Handler) LoadWaitlistFromDB(eventID int64) []*WaitlistAthlete {
	waitlist := make([]*WaitlistAthlete, 0)
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		rows, err := db.Query(`
			SELECT athlete_id, athlete_name, club_id, club_name,
				rating_score, seed_time, seed_seconds, composite_score,
				is_disabled, is_rookie, waitlist_rank, status
			FROM waitlist_entries WHERE event_id = ? AND status = 0 ORDER BY waitlist_rank
		`, eventID)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var w WaitlistAthlete
			var cid, rating, rank, status sql.NullInt64
			var seedSec, compSec sql.NullFloat64
			var isDis, isRook sql.NullInt64
			rows.Scan(&w.ID, &w.Name, &cid, &w.ClubName,
				&rating, &w.SeedTime, &seedSec, &compSec,
				&isDis, &isRook, &rank, &status)
			if cid.Valid {
				w.ClubID = cid.Int64
			}
			if rating.Valid {
				w.RatingScore = int(rating.Int64)
			}
			if seedSec.Valid {
				w.SeedSeconds = seedSec.Float64
			}
			if compSec.Valid {
				w.CompositeScore = compSec.Float64
			}
			if isDis.Valid && isDis.Int64 == 1 {
				w.IsDisabled = true
			}
			if isRook.Valid && isRook.Int64 == 1 {
				w.IsRookie = true
			}
			if rank.Valid {
				w.WaitlistRank = int(rank.Int64)
			}
			if status.Valid {
				w.Status = int(status.Int64)
			}
			waitlist = append(waitlist, &w)
		}
	}
	return waitlist
}

func (h *Handler) UpdateWaitlistPromoted(eventID int64, promoted *WaitlistAthlete, heat, lane int) {
	if promoted == nil {
		return
	}
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		nowStr := utils.FormatTime(time.Now())
		_, _ = db.Exec(`
			UPDATE waitlist_entries SET status = 1, promoted_at = ?, promoted_to_heat = ?, promoted_to_lane = ?
			WHERE event_id = ? AND athlete_id = ?
		`, nowStr, heat, lane, eventID, promoted.ID)
	}
}

func (h *Handler) SaveWithdrawLog(orgID, eventID, athleteID int64, athleteName string, heat, lane int,
	result *RearrangeResult, operatorID int64) {
	detailJSON, _ := utils.MarshalJSON(result)
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		var promotedID sql.NullInt64
		var promotedN sql.NullString
		if result.PromotedAthlete != nil {
			promotedID.Int64 = result.PromotedAthlete.ID
			promotedID.Valid = true
			promotedN.String = result.PromotedAthlete.Name
			promotedN.Valid = true
		}
		_, err := db.Exec(`
			INSERT INTO withdrawal_rearrange_logs (org_id, event_id, withdrawn_athlete_id,
				withdrawn_athlete_name, withdrawn_heat, withdrawn_lane,
				promoted_athlete_id, promoted_athlete_name,
				affected_heat_count, affected_athlete_count, rearrange_method, detail_json, operator_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, orgID, eventID, athleteID, athleteName, heat, lane,
			promotedID, promotedN,
			result.AffectedHeatCount, result.AffectedAthleteCount, result.Method, string(detailJSON), operatorID)
		if err == nil {
			break
		}
	}
}

func (h *Handler) LoadAssignmentsFromDB(eventID int64) ([]*LaneAssignment, string) {
	var eventName string
	assignments := make([]*LaneAssignment, 0)

	for shard := 0; shard < database.GetShardCount(); shard++ {
		db := database.GetDBByShard(shard)
		rows, err := db.Query(`
			SELECT heat_no, lane_no, athlete_id, athlete_name, club_id, club_name,
				coach_id, seed_time, is_relay, relay_team_id, event_name
			FROM schedules WHERE event_id = ? AND status = 1
		`, eventID)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var h, l int
			var aid int64
			var aname, cname, seedTime, ename string
			var cid, coachID, relayID sql.NullInt64
			var isRel int
			rows.Scan(&h, &l, &aid, &aname, &cid, &cname, &coachID, &seedTime, &isRel, &relayID, &ename)

			eventName = ename
			athlete := &Athlete{
				ID:            aid,
				Name:          aname,
				ClubName:      cname,
				SeedTime:      seedTime,
				SeedSeconds:   ParseTimeStrToSeconds(seedTime),
			}
			if cid.Valid {
				athlete.ClubID = cid.Int64
			}
			if coachID.Valid {
				athlete.CoachID = coachID.Int64
			}
			if relayID.Valid {
				athlete.RelayTeamID = relayID.Int64
				athlete.IsRelay = relayID.Int64 == 1
			}
			assignments = append(assignments, &LaneAssignment{
				HeatNo:  h,
				LaneNo:  l,
				Athlete: athlete,
			})
		}
	}
	return assignments, eventName
}

func (h *Handler) ApplyRearrangeResultToDB(eventID, withdrawnAthleteID int64, eventName string, result *RearrangeResult) {
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		db.Exec("UPDATE schedules SET status = 2 WHERE event_id = ? AND athlete_id = ?",
			eventID, withdrawnAthleteID)
	}

	if result.PromotedAthlete != nil {
		for _, a := range result.NewAssignments {
			if a.Athlete != nil && a.Athlete.ID == result.PromotedAthlete.ID {
				shardIdx := int(a.Athlete.ID % 4)
				if shardIdx < 0 || shardIdx >= database.GetShardCount() {
					shardIdx = 0
				}
				db := database.GetDBByShard(shardIdx)
				isRel := 0
				if a.Athlete.IsRelay {
					isRel = 1
				}
				_, _ = db.Exec(`
					INSERT INTO schedules (event_id, event_name, heat_no, lane_no, athlete_id, athlete_name,
						club_name, seed_time, is_relay, relay_team_id, status)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
				`, eventID, eventName, a.HeatNo, a.LaneNo, a.Athlete.ID, a.Athlete.Name,
					a.Athlete.ClubName, a.Athlete.SeedTime, isRel, a.Athlete.RelayTeamID)
			}
		}
	}
}

func (h *Handler) GenerateWaitlistToDB(eventID int64, entries []EventEntry, athletes []*Athlete, lanesPerHeat int) int {
	for i := 0; i < database.GetShardCount(); i++ {
		db := database.GetDBByShard(i)
		db.Exec("DELETE FROM waitlist_entries WHERE event_id = ?", eventID)
	}

	heatCount := (len(athletes) + lanesPerHeat - 1) / lanesPerHeat
	capacity := heatCount * lanesPerHeat
	if len(athletes) <= capacity {
		return 0
	}

	waitlistAthletes := athletes[capacity:]
	rank := 1
	for _, a := range waitlistAthletes {
		for _, e := range entries {
			if e.AthleteID == a.ID {
				shardIdx := config.GetShardIndex(e.OrgID)
				if shardIdx < 0 || shardIdx >= database.GetShardCount() {
					shardIdx = 0
				}
				db := database.GetDBByShard(shardIdx)
				_, _ = db.Exec(`
					INSERT INTO waitlist_entries (org_id, event_id, athlete_id, athlete_name,
						club_id, club_name, rating_score, seed_time, seed_seconds,
						composite_score, waitlist_rank, status)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
				`, e.OrgID, eventID, a.ID, a.Name,
					e.ClubID, e.ClubName, a.RatingScore, a.SeedTime, a.SeedSeconds,
					a.CompositeScore, rank)
				rank++
				break
			}
		}
	}
	return rank - 1
}

func (h *Handler) CalcAllMissingRatings(eventID int64, entries []EventEntry, gender int) {
	_, _ = h.RatingService.RecalcAllRatingsForEvent(eventID)

	for _, e := range entries {
		if e.IsRelay == 1 {
			continue
		}
		rt, err := h.RatingService.GetAthleteRating(e.OrgID, e.AthleteID, eventID)
		if err == nil && rt != nil && rt.TotalParticipations > 0 {
			continue
		}
		newRt, detail, calcErr := h.RatingService.ComputeAthleteRating(
			e.OrgID, e.AthleteID, eventID, e.AthleteName, e.ClubID, gender, "schedule-generate")
		if calcErr == nil && newRt != nil {
			_ = h.RatingService.SaveRating(newRt, detail, "update",
				fmt.Sprintf("schedule-generate-%d", eventID))
		}
	}
}

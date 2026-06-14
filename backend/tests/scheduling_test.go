package tests

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
	"time"

	"swimming-championship/internal/rating"
	"swimming-championship/internal/scheduling"
)

const (
	worldRecord50Free = 20.91
	worldRecord100Free = 46.91
	worldRecord200Free = 102.00
)

type TestScenario struct {
	Name           string
	AthleteCount   int
	ClubCount      int
	CoachCount     int
	DisabledRatio  float64
	RookieRatio    float64
	ClubConcentrate float64
	LanesPerHeat   int
	RandomSeed     int64
}

func generateTestAthletes(scenario TestScenario) []*scheduling.Athlete {
	rng := rand.New(rand.NewSource(scenario.RandomSeed))
	athletes := make([]*scheduling.Athlete, scenario.AthleteCount)

	clubSizes := make([]int, scenario.ClubCount)
	concentratedClubs := int(float64(scenario.ClubCount) * scenario.ClubConcentrate)
	if concentratedClubs < 1 {
		concentratedClubs = 1
	}
	baseSize := scenario.AthleteCount / scenario.ClubCount
	for i := 0; i < concentratedClubs; i++ {
		clubSizes[i] = baseSize * 2
	}
	remaining := scenario.AthleteCount
	for i := 0; i < concentratedClubs; i++ {
		remaining -= clubSizes[i]
	}
	for i := concentratedClubs; i < scenario.ClubCount; i++ {
		if i == scenario.ClubCount-1 {
			clubSizes[i] = remaining
		} else {
			clubSizes[i] = remaining / (scenario.ClubCount - concentratedClubs)
			remaining -= clubSizes[i]
		}
	}

	clubAthleteIdx := make([]int, scenario.ClubCount)
	athleteIdx := 0

	for i := 0; i < scenario.AthleteCount; i++ {
		var clubID int64
		for c := 0; c < scenario.ClubCount; c++ {
			if clubAthleteIdx[c] < clubSizes[c] {
				clubID = int64(c + 1)
				clubAthleteIdx[c]++
				break
			}
		}

		coachID := (clubID-1)*int64(math.Max(1, float64(scenario.CoachCount)/float64(scenario.ClubCount))) + 1
		if coachID > int64(scenario.CoachCount) {
			coachID = int64(scenario.CoachCount)
		}

		baseSeconds := worldRecord100Free * (1.0 + rng.Float64()*0.8)
		ratingScore := rating.MaxRatingScore - int(baseSeconds/worldRecord100Free*500)
		if ratingScore < rating.MinRatingScore {
			ratingScore = rating.MinRatingScore
		}
		if ratingScore > rating.MaxRatingScore {
			ratingScore = rating.MaxRatingScore
		}

		seedSeconds := baseSeconds * (0.95 + rng.Float64()*0.1)

		composite, _ := rating.CalculateCompositeScore(seedSeconds, float64(ratingScore), worldRecord100Free)

		isDisabled := rng.Float64() < scenario.DisabledRatio
		isRookie := rng.Float64() < scenario.RookieRatio

		athletes[athleteIdx] = &scheduling.Athlete{
			ID:             int64(i + 1),
			Name:           fmt.Sprintf("Athlete_%04d", i+1),
			ClubID:         clubID,
			ClubName:       fmt.Sprintf("Club_%02d", clubID),
			CoachID:        coachID,
			CoachName:      fmt.Sprintf("Coach_%02d", coachID),
			SeedSeconds:    seedSeconds,
			RatingScore:    ratingScore,
			CompositeScore: composite,
			IsDisabled:     isDisabled,
			IsRookie:       isRookie,
			OriginalIndex:  i,
		}
		athleteIdx++
	}

	return athletes
}

func countClubConflicts(assignments []*scheduling.LaneAssignment, lanesPerHeat int) (int, int, int, int) {
	heatMap := make(map[int][]*scheduling.Athlete)
	for _, a := range assignments {
		if a.Athlete == nil {
			continue
		}
		heatMap[a.HeatNo] = append(heatMap[a.HeatNo], a.Athlete)
	}

	laneHeatMap := make(map[int]map[int]*scheduling.Athlete)
	for _, a := range assignments {
		if a.Athlete == nil {
			continue
		}
		if _, ok := laneHeatMap[a.HeatNo]; !ok {
			laneHeatMap[a.HeatNo] = make(map[int]*scheduling.Athlete)
		}
		laneHeatMap[a.HeatNo][a.LaneNo] = a.Athlete
	}

	gap0 := 0
	gap1 := 0
	gap2 := 0
	totalPairs := 0

	for heatNo, athletes := range heatMap {
		for i := 0; i < len(athletes); i++ {
			for j := i + 1; j < len(athletes); j++ {
				if athletes[i].ClubID == athletes[j].ClubID {
					totalPairs++
					laneI := -1
					laneJ := -1
					for ln, ath := range laneHeatMap[heatNo] {
						if ath.ID == athletes[i].ID {
							laneI = ln
						}
						if ath.ID == athletes[j].ID {
							laneJ = ln
						}
					}
					if laneI >= 0 && laneJ >= 0 {
						gap := int(math.Abs(float64(laneI - laneJ)))
						if gap <= 1 {
							gap0++
						} else if gap <= 2 {
							gap1++
						} else {
							gap2++
						}
					}
				}
			}
		}
	}

	return gap0, gap1, gap2, totalPairs
}

func TestGAEngine_SingleScenario(t *testing.T) {
	scenario := TestScenario{
		Name:           "basic_80athletes_10clubs",
		AthleteCount:   80,
		ClubCount:      10,
		CoachCount:     15,
		DisabledRatio:  0.05,
		RookieRatio:    0.2,
		ClubConcentrate: 0.3,
		LanesPerHeat:   8,
		RandomSeed:     42,
	}

	athletes := generateTestAthletes(scenario)

	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	ga := scheduling.NewGAEngine(athletes, cfg)
	result := ga.Run()

	if result == nil {
		t.Fatal("GA returned nil result")
	}

	if len(result.Assignments) == 0 {
		t.Fatal("No assignments produced")
	}

	t.Logf("Scenario: %s", scenario.Name)
	t.Logf("  Athletes: %d, Heats: %d, Generations: %d", scenario.AthleteCount, result.HeatCount, result.GenerationUsed)
	t.Logf("  Fitness: %.2f", result.Fitness)
	t.Logf("  Club conflicts - Gap0(adjacent): %d, Gap1: %d, Gap2+: %d, Total pairs: %d",
		result.ClubGapStats.Gap0Count, result.ClubGapStats.Gap1Count, result.ClubGapStats.Gap2Count, result.ClubGapStats.TotalPairs)
	t.Logf("  Club conflict rate (Gap0): %.2f%%", result.ClubConflictRate*100)

	if result.ClubConflictRate > 0.02 {
		t.Errorf("Club conflict rate %.2f%% exceeds 2%% threshold", result.ClubConflictRate*100)
	}
}

func TestGAEngine_100Scenarios(t *testing.T) {
	scenarioConfigs := []TestScenario{}

	baseSeed := int64(1000)
	athleteCounts := []int{40, 60, 80, 100, 160, 200, 320, 500}
	clubCounts := []int{5, 8, 10, 15, 20, 30}
	disabledRatios := []float64{0.0, 0.03, 0.05, 0.1, 0.15}
	rookieRatios := []float64{0.0, 0.1, 0.2, 0.3, 0.5}
	clubConcentrates := []float64{0.1, 0.3, 0.5, 0.7}
	lanesPerHeatOptions := []int{6, 8, 10}

	idx := 0
	for ai, ac := range athleteCounts {
		for ci, cc := range clubCounts {
			for di, dr := range disabledRatios {
				for ri, rr := range rookieRatios {
					for li, lp := range lanesPerHeatOptions {
						if idx >= 100 {
							break
						}
						concIdx := (ai + ci + di + ri + li) % len(clubConcentrates)
						coachCount := int(math.Max(float64(cc), float64(cc/2)+2))
						scenarioConfigs = append(scenarioConfigs, TestScenario{
							Name:            fmt.Sprintf("scenario_%03d_a%d_c%d_d%d_r%d_l%d", idx, ac, cc, int(dr*100), int(rr*100), lp),
							AthleteCount:    ac,
							ClubCount:       cc,
							CoachCount:      coachCount,
							DisabledRatio:   dr,
							RookieRatio:     rr,
							ClubConcentrate: clubConcentrates[concIdx],
							LanesPerHeat:    lp,
							RandomSeed:      baseSeed + int64(idx),
						})
						idx++
					}
				}
			}
		}
	}

	totalScenarios := len(scenarioConfigs)
	if totalScenarios > 100 {
		totalScenarios = 100
		scenarioConfigs = scenarioConfigs[:100]
	}

	totalGap0Conflicts := 0
	totalClubPairs := 0
	scenariosOverThreshold := 0
	maxConflictRate := 0.0
	var maxConflictScenario string
	avgGenerations := 0
	fairnessPassCount := 0

	for si, scenario := range scenarioConfigs {
		if scenario.ClubCount > scenario.AthleteCount {
			continue
		}

		t.Run(scenario.Name, func(t *testing.T) {
			athletes := generateTestAthletes(scenario)

			cfg := scheduling.DefaultGAConfig()
			cfg.RandomSeed = scenario.RandomSeed
			cfg.LanesPerHeat = scenario.LanesPerHeat
			cfg.TimeLimitMs = 5000

			ga := scheduling.NewGAEngine(athletes, cfg)
			result := ga.Run()

			if result == nil {
				t.Fatalf("Scenario %s returned nil result", scenario.Name)
			}

			assignments := result.Assignments
			gap0, _, _, totalPairs := countClubConflicts(assignments, scenario.LanesPerHeat)

			totalGap0Conflicts += gap0
			totalClubPairs += totalPairs
			avgGenerations += result.GenerationUsed

			conflictRate := 0.0
			if totalPairs > 0 {
				conflictRate = float64(gap0) / float64(totalPairs)
			}

			if conflictRate > maxConflictRate {
				maxConflictRate = conflictRate
				maxConflictScenario = scenario.Name
			}

			if conflictRate > 0.02 {
				scenariosOverThreshold++
			}

			fe := scheduling.NewFairnessEvaluator(assignments, result.HeatCount, scenario.LanesPerHeat)
			report := fe.Evaluate(result.GenerationUsed, 0, scenario.RandomSeed, 0)
			if report.OverallScore >= 80.0 {
				fairnessPassCount++
			}

			if si%10 == 0 {
				t.Logf("[%3d/%d] %s: athletes=%d heats=%d gens=%d gap0=%d pairs=%d rate=%.2f%% fairness=%.1f",
					si+1, totalScenarios, scenario.Name,
					scenario.AthleteCount, result.HeatCount, result.GenerationUsed,
					gap0, totalPairs, conflictRate*100, report.OverallScore)
			}
		})
	}

	overallConflictRate := 0.0
	if totalClubPairs > 0 {
		overallConflictRate = float64(totalGap0Conflicts) / float64(totalClubPairs)
	}
	avgGen := 0
	if totalScenarios > 0 {
		avgGen = avgGenerations / totalScenarios
	}

	t.Log("========================================")
	t.Log("100 SCENARIOS REGRESSION TEST SUMMARY")
	t.Log("========================================")
	t.Logf("Total scenarios tested:     %d", totalScenarios)
	t.Logf("Total club pairs:           %d", totalClubPairs)
	t.Logf("Total adjacent conflicts:   %d", totalGap0Conflicts)
	t.Logf("Overall conflict rate:      %.4f%%", overallConflictRate*100)
	t.Logf("Scenarios over 2%%:          %d", scenariosOverThreshold)
	t.Logf("Max single scenario rate:   %.4f%% (%s)", maxConflictRate*100, maxConflictScenario)
	t.Logf("Avg generations used:       %d", avgGen)
	t.Logf("Fairness score >= 80 count: %d / %d", fairnessPassCount, totalScenarios)
	t.Log("========================================")

	if overallConflictRate > 0.02 {
		t.Errorf("OVERALL FAILURE: Overall club adjacent conflict rate %.4f%% exceeds 2%% threshold", overallConflictRate*100)
	}

	if scenariosOverThreshold > totalScenarios/20 {
		t.Errorf("OVERALL FAILURE: %d scenarios (%.0f%%) exceed 2%% conflict threshold",
			scenariosOverThreshold, float64(scenariosOverThreshold)/float64(totalScenarios)*100)
	}
}

func TestFairnessEvaluator_ReportCompleteness(t *testing.T) {
	scenario := TestScenario{
		Name:           "fairness_test_100",
		AthleteCount:   100,
		ClubCount:      12,
		CoachCount:     18,
		DisabledRatio:  0.08,
		RookieRatio:    0.25,
		ClubConcentrate: 0.4,
		LanesPerHeat:   8,
		RandomSeed:     12345,
	}

	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	ga := scheduling.NewGAEngine(athletes, cfg)
	start := time.Now()
	result := ga.Run()
	elapsed := time.Since(start).Milliseconds()

	fe := scheduling.NewFairnessEvaluator(result.Assignments, result.HeatCount, scenario.LanesPerHeat)
	report := fe.Evaluate(result.GenerationUsed, elapsed, scenario.RandomSeed, 0)

	t.Logf("Fairness Report:")
	t.Logf("  Total Athletes:        %d", report.TotalAthletes)
	t.Logf("  Heat Count:            %d", report.HeatCount)
	t.Logf("  Avg Integral:          %.2f", report.AvgIntegral)
	t.Logf("  Integral StdDev:       %.2f", report.IntegralStdDev)
	t.Logf("  Integral CV:           %.4f", report.IntegralCV)
	t.Logf("  Club Conflict Rate:    %.2f%%", report.ClubConflictRate*100)
	t.Logf("  Club Gap0/Gap1/Gap2:   %d / %d / %d (of %d)",
		report.ClubGap0Count, report.ClubGap1Count, report.ClubGap2Count, report.ClubTotalPairs)
	t.Logf("  Disabled Lane Score:   %.2f", report.DisabledLaneScore)
	t.Logf("  Rookie/Vet Mix Score:  %.2f", report.RookieVeteranMixScore)
	t.Logf("  Coach Group Score:     %.2f", report.CoachGroupScore)
	t.Logf("  MC Top3 Balance:       %.2f", report.MonteCarloTop3Balance)
	t.Logf("  Overall Score:         %.2f", report.OverallScore)
	t.Logf("  Need Manual Review:    %v", report.NeedManualReview)
	t.Logf("  GA Generations used:   %d", report.GAGenerations)
	t.Logf("  Generation time:       %d ms", report.GenerationMs)

	if report.TotalAthletes != scenario.AthleteCount {
		t.Errorf("Expected %d athletes, got %d", scenario.AthleteCount, report.TotalAthletes)
	}

	if report.HeatCount != result.HeatCount {
		t.Errorf("Expected %d heats, got %d", result.HeatCount, report.HeatCount)
	}

	if len(report.MonteCarloResults) == 0 {
		t.Error("Monte Carlo results should not be empty")
	}

	if report.OverallScore <= 0 || report.OverallScore > 100 {
		t.Errorf("Overall score %.2f out of valid range [0, 100]", report.OverallScore)
	}
}

func TestMonteCarloSimulation(t *testing.T) {
	scenario := TestScenario{
		Name:           "mc_test_60",
		AthleteCount:   60,
		ClubCount:      8,
		CoachCount:     12,
		DisabledRatio:  0.0,
		RookieRatio:    0.2,
		ClubConcentrate: 0.3,
		LanesPerHeat:   8,
		RandomSeed:     999,
	}

	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed

	ga := scheduling.NewGAEngine(athletes, cfg)
	result := ga.Run()

	fe := scheduling.NewFairnessEvaluator(result.Assignments, result.HeatCount, scenario.LanesPerHeat)
	report := fe.Evaluate(result.GenerationUsed, 0, scenario.RandomSeed, 0)

	t.Logf("Monte Carlo Results for %d heats:", len(report.MonteCarloResults))
	for _, mc := range report.MonteCarloResults {
		t.Logf("  Heat %d (%s): Top1=%.1f%% Top2=%.1f%% Top3=%.1f%% Final=%.1f%% ExpectedRank=%.2f",
			mc.HeatNo, mc.HeatName, mc.Top1Prob*100, mc.Top2Prob*100, mc.Top3Prob*100, mc.FinalProb*100, mc.ExpectedRank)
	}

	if len(report.MonteCarloResults) != result.HeatCount {
		t.Errorf("Expected %d MC results, got %d", result.HeatCount, len(report.MonteCarloResults))
	}

	if report.MonteCarloTop3Balance < 0 || report.MonteCarloTop3Balance > 1 {
		t.Errorf("MC Top3 balance %.4f out of range [0, 1]", report.MonteCarloTop3Balance)
	}
}

func TestRearrangeService_Withdrawal(t *testing.T) {
	scenario := TestScenario{
		Name:           "rearrange_test_48",
		AthleteCount:   48,
		ClubCount:      6,
		CoachCount:     9,
		DisabledRatio:  0.05,
		RookieRatio:    0.2,
		ClubConcentrate: 0.3,
		LanesPerHeat:   8,
		RandomSeed:     777,
	}

	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	ga := scheduling.NewGAEngine(athletes, cfg)
	result := ga.Run()

	waitlist := make([]*scheduling.WaitlistAthlete, 10)
	for i := 0; i < 10; i++ {
		baseSeconds := worldRecord100Free * (1.2 + float64(i)*0.02)
		ratingScore := rating.MaxRatingScore - int(baseSeconds/worldRecord100Free*600)
		seedSeconds := baseSeconds
		composite, _ := rating.CalculateCompositeScore(seedSeconds, float64(ratingScore), worldRecord100Free)
		waitlist[i] = &scheduling.WaitlistAthlete{
			ID:             int64(1000 + i),
			Name:           fmt.Sprintf("Waitlist_%03d", i),
			ClubID:         int64(i%scenario.ClubCount + 1),
			CoachID:        int64(i%scenario.CoachCount + 1),
			RatingScore:    ratingScore,
			SeedSeconds:    seedSeconds,
			CompositeScore: composite,
			IsDisabled:     i == 3,
			IsRookie:       i < 3,
		}
	}

	rs := scheduling.NewRearrangeService(scenario.LanesPerHeat)
	rs.SortWaitlist(waitlist)

	withdrawHeat, withdrawLane := 2, 4

	rearrangeResult, _ := rs.HandleWithdrawal(result.Assignments, withdrawHeat, withdrawLane, waitlist, "min-impact")

	if rearrangeResult == nil {
		t.Fatal("Rearrange returned nil result")
	}

	t.Logf("Rearrange Result:")
	t.Logf("  Method:               %s", rearrangeResult.Method)
	t.Logf("  Withdrawn:            Heat %d, Lane %d", rearrangeResult.WithdrawnHeat, rearrangeResult.WithdrawnLane)
	if rearrangeResult.PromotedAthlete != nil {
		t.Logf("  Promoted:             %s (Rank %d) -> Heat %d Lane %d",
			rearrangeResult.PromotedAthlete.Name, rearrangeResult.PromotedAthlete.WaitlistRank,
			rearrangeResult.PromotedToHeat, rearrangeResult.PromotedToLane)
	}
	t.Logf("  Affected heats:       %d", rearrangeResult.AffectedHeatCount)
	t.Logf("  Affected athletes:    %d", rearrangeResult.AffectedAthleteCount)
	t.Logf("  Total rearranged:     %d", rearrangeResult.RearrangedCount)
	t.Logf("  Changed assignments:  %d", len(rearrangeResult.ChangedAssignments))

	if rearrangeResult.PromotedAthlete == nil {
		t.Error("Expected a waitlist athlete to be promoted")
	}

	if rearrangeResult.PromotedToHeat != withdrawHeat {
		t.Errorf("Expected promoted to heat %d (same as withdrawn), got %d", withdrawHeat, rearrangeResult.PromotedToHeat)
	}
}

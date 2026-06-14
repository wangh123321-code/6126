package tests

import (
	"fmt"
	"testing"
	"time"

	"swimming-championship/internal/rating"
	"swimming-championship/internal/scheduling"
)

func BenchmarkGAEngine_100Athletes(b *testing.B) {
	scenario := TestScenario{
		Name:            "bench_100",
		AthleteCount:    100,
		ClubCount:       15,
		CoachCount:      22,
		DisabledRatio:   0.05,
		RookieRatio:     0.2,
		ClubConcentrate: 0.4,
		LanesPerHeat:    8,
		RandomSeed:      12345,
	}
	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ga := scheduling.NewGAEngine(athletes, cfg)
		result := ga.Run()
		if result == nil || len(result.Assignments) == 0 {
			b.Fatal("GA returned invalid result")
		}
	}
}

func BenchmarkGAEngine_300Athletes(b *testing.B) {
	scenario := TestScenario{
		Name:            "bench_300",
		AthleteCount:    300,
		ClubCount:       30,
		CoachCount:      45,
		DisabledRatio:   0.05,
		RookieRatio:     0.2,
		ClubConcentrate: 0.4,
		LanesPerHeat:    8,
		RandomSeed:      12345,
	}
	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ga := scheduling.NewGAEngine(athletes, cfg)
		result := ga.Run()
		if result == nil || len(result.Assignments) == 0 {
			b.Fatal("GA returned invalid result")
		}
	}
}

func BenchmarkGAEngine_500Athletes(b *testing.B) {
	scenario := TestScenario{
		Name:            "bench_500",
		AthleteCount:    500,
		ClubCount:       40,
		CoachCount:      60,
		DisabledRatio:   0.05,
		RookieRatio:     0.2,
		ClubConcentrate: 0.4,
		LanesPerHeat:    8,
		RandomSeed:      12345,
	}
	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ga := scheduling.NewGAEngine(athletes, cfg)
		result := ga.Run()
		if result == nil || len(result.Assignments) == 0 {
			b.Fatal("GA returned invalid result")
		}
	}
}

func BenchmarkGAEngine_1000Athletes(b *testing.B) {
	scenario := TestScenario{
		Name:            "bench_1000",
		AthleteCount:    1000,
		ClubCount:       60,
		CoachCount:      90,
		DisabledRatio:   0.05,
		RookieRatio:     0.2,
		ClubConcentrate: 0.4,
		LanesPerHeat:    8,
		RandomSeed:      12345,
	}
	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat
	cfg.TimeLimitMs = 30000

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ga := scheduling.NewGAEngine(athletes, cfg)
		result := ga.Run()
		if result == nil || len(result.Assignments) == 0 {
			b.Fatal("GA returned invalid result")
		}
	}
}

func BenchmarkFairnessEvaluator_100Athletes(b *testing.B) {
	scenario := TestScenario{
		Name:            "bench_fairness_100",
		AthleteCount:    100,
		ClubCount:       15,
		CoachCount:      22,
		DisabledRatio:   0.05,
		RookieRatio:     0.2,
		ClubConcentrate: 0.4,
		LanesPerHeat:    8,
		RandomSeed:      12345,
	}
	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.LanesPerHeat = scenario.LanesPerHeat

	ga := scheduling.NewGAEngine(athletes, cfg)
	result := ga.Run()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fe := scheduling.NewFairnessEvaluator(result.Assignments, result.HeatCount, scenario.LanesPerHeat)
		report := fe.Evaluate(result.GenerationUsed, 0, scenario.RandomSeed, 0)
		if report.OverallScore <= 0 {
			b.Fatal("Fairness report invalid")
		}
	}
}

func BenchmarkRatingCalculateFINAPoints(b *testing.B) {
	wr := worldRecord100Free
	times := make([]float64, 100)
	for i := 0; i < 100; i++ {
		times[i] = wr * (1.0 + float64(i)*0.005)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rating.CalculateFINAPoints(times[i%100], wr)
	}
}

func BenchmarkCalculateCompositeScore(b *testing.B) {
	wr := worldRecord100Free
	seeds := make([]float64, 100)
	ratings := make([]float64, 100)
	for i := 0; i < 100; i++ {
		seeds[i] = wr * (1.0 + float64(i)*0.003)
		ratings[i] = float64(2000 - i*15)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rating.CalculateCompositeScore(seeds[i%100], ratings[i%100], wr)
	}
}

func TestGAEngine_PerformanceTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping performance test in short mode")
	}

	testCases := []struct {
		athletes   int
		timeLimit  int
		name       string
	}{
		{100, 5000, "100_athletes_5s"},
		{300, 10000, "300_athletes_10s"},
		{500, 15000, "500_athletes_15s"},
		{1000, 30000, "1000_athletes_30s"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			clubCount := tc.athletes / 10
			if clubCount < 5 {
				clubCount = 5
			}
			if clubCount > 80 {
				clubCount = 80
			}
			coachCount := clubCount + clubCount/2

			scenario := TestScenario{
				Name:            fmt.Sprintf("perf_%d", tc.athletes),
				AthleteCount:    tc.athletes,
				ClubCount:       clubCount,
				CoachCount:      coachCount,
				DisabledRatio:   0.05,
				RookieRatio:     0.2,
				ClubConcentrate: 0.4,
				LanesPerHeat:    8,
				RandomSeed:      int64(tc.athletes * 17),
			}

			athletes := generateTestAthletes(scenario)
			cfg := scheduling.DefaultGAConfig()
			cfg.RandomSeed = scenario.RandomSeed
			cfg.LanesPerHeat = scenario.LanesPerHeat
			cfg.TimeLimitMs = tc.timeLimit

			start := time.Now()
			ga := scheduling.NewGAEngine(athletes, cfg)
			result := ga.Run()
			elapsed := time.Since(start)

			if result == nil {
				t.Fatal("GA returned nil result")
			}

			heats := tc.athletes / scenario.LanesPerHeat
			if tc.athletes%scenario.LanesPerHeat > 0 {
				heats++
			}

			fe := scheduling.NewFairnessEvaluator(result.Assignments, result.HeatCount, scenario.LanesPerHeat)
			report := fe.Evaluate(result.GenerationUsed, elapsed.Milliseconds(), scenario.RandomSeed, 0)

			t.Logf("========================================")
			t.Logf("Performance Test: %d Athletes", tc.athletes)
			t.Logf("========================================")
			t.Logf("  Target time limit:    %d ms", tc.timeLimit)
			t.Logf("  Actual elapsed:       %d ms", elapsed.Milliseconds())
			t.Logf("  Heats generated:      %d (expected ~%d)", result.HeatCount, heats)
			t.Logf("  GA generations used:  %d / %d", result.GenerationUsed, cfg.MaxGenerations)
			t.Logf("  Final fitness:        %.2f", result.Fitness)
			t.Logf("  Club conflict rate:   %.4f%%", result.ClubConflictRate*100)
			t.Logf("  Overall fairness:     %.2f", report.OverallScore)
			t.Logf("  Need manual review:   %v", report.NeedManualReview)
			t.Logf("========================================")

			if elapsed.Milliseconds() > int64(tc.timeLimit)+1000 {
				t.Errorf("Performance FAIL: %d athletes took %d ms, target %d ms (with 1s buffer)",
					tc.athletes, elapsed.Milliseconds(), tc.timeLimit)
			}

			if result.HeatCount != heats {
				t.Errorf("Expected %d heats, got %d", heats, result.HeatCount)
			}

			if result.ClubConflictRate > 0.02 {
				t.Logf("WARNING: Club conflict rate %.4f%% exceeds 2%% target", result.ClubConflictRate*100)
			}
		})
	}
}

func TestGAEngine_Convergence(t *testing.T) {
	scenario := TestScenario{
		Name:            "convergence_test_200",
		AthleteCount:    200,
		ClubCount:       20,
		CoachCount:      30,
		DisabledRatio:   0.05,
		RookieRatio:     0.2,
		ClubConcentrate: 0.5,
		LanesPerHeat:    8,
		RandomSeed:      98765,
	}

	athletes := generateTestAthletes(scenario)
	cfg := scheduling.DefaultGAConfig()
	cfg.RandomSeed = scenario.RandomSeed
	cfg.MaxGenerations = 500
	cfg.ConvergenceWindow = 30

	start := time.Now()
	ga := scheduling.NewGAEngine(athletes, cfg)
	result := ga.Run()
	elapsed := time.Since(start)

	t.Logf("Convergence Test:")
	t.Logf("  Max generations:    %d", cfg.MaxGenerations)
	t.Logf("  Generations used:   %d", result.GenerationUsed)
	t.Logf("  Time elapsed:       %d ms", elapsed.Milliseconds())
	t.Logf("  Final fitness:      %.2f", result.Fitness)
	t.Logf("  Club gap0 pairs:    %d", result.ClubGapStats.Gap0Count)
	t.Logf("  Club total pairs:   %d", result.ClubGapStats.TotalPairs)

	if result.GenerationUsed > cfg.MaxGenerations {
		t.Errorf("Used more generations (%d) than max (%d)", result.GenerationUsed, cfg.MaxGenerations)
	}

	t.Logf("  Convergence ratio:  %.1f%%", float64(result.GenerationUsed)/float64(cfg.MaxGenerations)*100)
}

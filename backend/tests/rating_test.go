package tests

import (
	"testing"
	"time"

	"swimming-championship/internal/rating"
)

func TestCalculateFINAPoints(t *testing.T) {
	tests := []struct {
		name            string
		resultSeconds   float64
		worldRecord     float64
		expectedMin     float64
		expectedMax     float64
	}{
		{"World Record", worldRecord100Free, worldRecord100Free, 1900, 2000},
		{"5% Slower", worldRecord100Free * 1.05, worldRecord100Free, 1500, 1900},
		{"10% Slower", worldRecord100Free * 1.10, worldRecord100Free, 1200, 1700},
		{"20% Slower", worldRecord100Free * 1.20, worldRecord100Free, 800, 1400},
		{"50% Slower", worldRecord100Free * 1.50, worldRecord100Free, 0, 1000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			points := rating.CalculateFINAPoints(tt.resultSeconds, tt.worldRecord)
			t.Logf("  Result: %.2fs, WR: %.2fs, FINA Points: %.0f", tt.resultSeconds, tt.worldRecord, points)

			if points < float64(rating.MinRatingScore) || points > float64(rating.MaxRatingScore) {
				t.Errorf("FINA points %.0f out of valid range [%d, %d]", points, rating.MinRatingScore, rating.MaxRatingScore)
			}

			if points < tt.expectedMin || points > tt.expectedMax {
				t.Errorf("Expected points in range [%.0f, %.0f], got %.0f", tt.expectedMin, tt.expectedMax, points)
			}
		})
	}
}

func TestCalculateCompositeScore(t *testing.T) {
	tests := []struct {
		name            string
		seedSeconds     float64
		ratingScore     float64
		worldRecord     float64
	}{
		{"Consistent Values", worldRecord100Free * 1.10, 1500, worldRecord100Free},
		{"Fast Seed, Low Rating", worldRecord100Free * 1.05, 800, worldRecord100Free},
		{"Slow Seed, High Rating", worldRecord100Free * 1.30, 1800, worldRecord100Free},
		{"Extreme Difference - Fast", worldRecord100Free * 1.02, 500, worldRecord100Free},
		{"Extreme Difference - Slow", worldRecord100Free * 1.50, 1900, worldRecord100Free},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			composite, needReview := rating.CalculateCompositeScore(tt.seedSeconds, tt.ratingScore, tt.worldRecord)
			t.Logf("  Seed: %.2fs, Rating: %.0f pts, Composite: %.4f, NeedReview: %v",
				tt.seedSeconds, tt.ratingScore, composite, needReview)

			if composite <= 0 {
				t.Error("Composite score should be positive")
			}

			seedFINA := rating.CalculateFINAPoints(tt.seedSeconds, tt.worldRecord)
			diffRatio := 0.0
			if seedFINA > 0 {
				diffRatio = abs(seedFINA - tt.ratingScore) / seedFINA
			}
			expectedReview := diffRatio > rating.AnomalyThreshold
			if needReview != expectedReview {
				t.Logf("  Seed FINA: %.0f, Diff Ratio: %.4f, Threshold: %.2f", seedFINA, diffRatio, rating.AnomalyThreshold)
				t.Errorf("Expected NeedReview=%v, got %v", expectedReview, needReview)
			}
		})
	}
}

func TestTimeDecayWeight(t *testing.T) {
	tests := []struct {
		yearsAgo int
		expected float64
	}{
		{0, 1.0},
		{1, 0.7},
		{2, 0.4},
		{3, 0.1},
		{5, 0.1},
		{10, 0.1},
		{-1, 1.0},
	}

	for _, tt := range tests {
		t.Run("years_"+itoa(tt.yearsAgo), func(t *testing.T) {
			weight := rating.GetTimeDecayWeight(tt.yearsAgo)
			if weight != tt.expected {
				t.Errorf("YearsAgo=%d: expected %.1f, got %.1f", tt.yearsAgo, tt.expected, weight)
			}
		})
	}
}

func TestEventLevelWeight(t *testing.T) {
	tests := []struct {
		level    int
		expected float64
	}{
		{rating.EventLevelNational, 1.0},
		{rating.EventLevelProvincial, 0.7},
		{rating.EventLevelMunicipal, 0.4},
		{99, 0.3},
	}

	for _, tt := range tests {
		t.Run("level_"+itoa(tt.level), func(t *testing.T) {
			weight := rating.GetEventLevelWeight(tt.level)
			if weight != tt.expected {
				t.Errorf("Level=%d: expected %.1f, got %.1f", tt.level, tt.expected, weight)
			}
		})
	}
}

func TestComputeAthleteRating(t *testing.T) {
	now := time.Now()

	results := []*rating.HistoricalResult{
		{
			ID:              1,
			AthleteID:       1001,
			ResultSeconds:   worldRecord100Free * 1.08,
			CompetitionDate: now.AddDate(0, -6, 0),
			EventLevel:      rating.EventLevelNational,
		},
		{
			ID:              2,
			AthleteID:       1001,
			ResultSeconds:   worldRecord100Free * 1.12,
			CompetitionDate: now.AddDate(-1, 0, 0),
			EventLevel:      rating.EventLevelProvincial,
		},
		{
			ID:              3,
			AthleteID:       1001,
			ResultSeconds:   worldRecord100Free * 1.15,
			CompetitionDate: now.AddDate(-2, 0, 0),
			EventLevel:      rating.EventLevelMunicipal,
		},
		{
			ID:              4,
			AthleteID:       1001,
			ResultSeconds:   worldRecord100Free * 1.20,
			CompetitionDate: now.AddDate(-4, 0, 0),
			EventLevel:      rating.EventLevelNational,
		},
	}

	for _, r := range results {
		r.EventLevelWeight = rating.GetEventLevelWeight(r.EventLevel)
		yearsAgo := int(now.Sub(r.CompetitionDate).Hours() / 24 / 365)
		r.TimeDecayWeight = rating.GetTimeDecayWeight(yearsAgo)
	}

	ratingScore, detail, err := rating.ComputeAthleteRating(results, worldRecord100Free)
	if err != nil {
		t.Fatalf("ComputeAthleteRating failed: %v", err)
	}

	t.Logf("Computed Rating Score: %d", ratingScore)
	t.Logf("  Results considered: %d", detail.ResultsConsidered)
	t.Logf("  Final weighted seconds: %.4f", detail.FinalSeconds)
	t.Logf("  Rating Score: %d", detail.RatingScore)
	for i, entry := range detail.Entries {
		t.Logf("  Result #%d: %.2fs | Level:%d(%.1f) | Decay:%dy(%.1f) | Weight:%.2f | Ws:%.4f | Contribution:%.0f",
			i+1, entry.ResultSeconds, entry.EventLevel, entry.EventLevelWeight,
			entry.YearsAgo, entry.TimeDecayWeight, entry.CombinedWeight, entry.WeightedSeconds, entry.RatingContribution)
	}

	if ratingScore < rating.MinRatingScore || ratingScore > rating.MaxRatingScore {
		t.Errorf("Rating score %d out of valid range", ratingScore)
	}

	if detail.ResultsConsidered != 4 {
		t.Errorf("Expected 4 results considered, got %d", detail.ResultsConsidered)
	}

	if detail.Entries[0].YearsAgo > 0 {
		t.Errorf("First result should be from this year, got %d years ago", detail.Entries[0].YearsAgo)
	}
}

func TestRatingWeightConstants(t *testing.T) {
	if rating.SeedTimeWeight+rating.RatingScoreWeight != 1.0 {
		t.Errorf("SeedTimeWeight (%.1f) + RatingScoreWeight (%.1f) should equal 1.0",
			rating.SeedTimeWeight, rating.RatingScoreWeight)
	}

	if rating.SeedTimeWeight != 0.6 {
		t.Errorf("Expected SeedTimeWeight=0.6, got %.1f", rating.SeedTimeWeight)
	}

	if rating.RatingScoreWeight != 0.4 {
		t.Errorf("Expected RatingScoreWeight=0.4, got %.1f", rating.RatingScoreWeight)
	}

	if rating.AnomalyThreshold != 0.30 {
		t.Errorf("Expected AnomalyThreshold=0.30, got %.2f", rating.AnomalyThreshold)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

package scheduling

import (
	"math"
	"math/rand"
	"time"
)

type FairnessReport struct {
	EventID               int64
	TotalAthletes         int
	HeatCount             int
	AvgIntegral           float64
	IntegralStdDev        float64
	IntegralCV            float64
	HeatIntegrals         []float64
	ClubConflictCount     int
	ClubConflictRate      float64
	ClubGap0Count         int
	ClubGap1Count         int
	ClubGap2Count         int
	ClubTotalPairs        int
	DisabledLaneScore     float64
	RookieVeteranMixScore float64
	CoachGroupScore       float64
	MonteCarloTop3Balance float64
	MonteCarloResults     []MonteCarloResult
	OverallScore          float64
	NeedManualReview      bool
	ReviewReason          string
	AnomalousAthletes     []int64
	GenerationMs          int64
	GAGenerations         int
	RandomSeed            int64
	ConstraintsViolated   int
}

type MonteCarloResult struct {
	HeatNo         int
	HeatName       string
	Top1Prob       float64
	Top2Prob       float64
	Top3Prob       float64
	FinalProb      float64
	ExpectedRank   float64
}

type FairnessEvaluator struct {
	assignments []*LaneAssignment
	heatCount   int
	lanesPerHeat int
	rng         *rand.Rand
}

func NewFairnessEvaluator(assignments []*LaneAssignment, heatCount, lanesPerHeat int) *FairnessEvaluator {
	return &FairnessEvaluator{
		assignments: assignments,
		heatCount:   heatCount,
		lanesPerHeat: lanesPerHeat,
		rng:         rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (fe *FairnessEvaluator) Evaluate(generationsUsed int, elapsedMs int64, seed int64, hardViolations int) *FairnessReport {
	report := &FairnessReport{
		TotalAthletes:  len(fe.assignments),
		HeatCount:      fe.heatCount,
		GAGenerations:  generationsUsed,
		GenerationMs:   elapsedMs,
		RandomSeed:     seed,
		ConstraintsViolated: hardViolations,
	}

	heats := fe.buildHeatStructure()

	fe.evaluateHeatBalance(heats, report)
	fe.evaluateClubSeparation(heats, report)
	fe.evaluateDisabledLanes(heats, report)
	fe.evaluateRookieVeteranMix(heats, report)
	fe.evaluateCoachGroups(heats, report)
	fe.runMonteCarloSimulation(heats, report, 1000)
	fe.calculateOverallScore(report)
	fe.detectAnomalies(heats, report)

	return report
}

func (fe *FairnessEvaluator) buildHeatStructure() [][]*Athlete {
	heats := make([][]*Athlete, fe.heatCount)
	for h := range heats {
		heats[h] = make([]*Athlete, fe.lanesPerHeat)
	}

	for _, a := range fe.assignments {
		if a.HeatNo >= 1 && a.HeatNo <= fe.heatCount && a.LaneNo >= 1 && a.LaneNo <= fe.lanesPerHeat {
			heats[a.HeatNo-1][a.LaneNo-1] = a.Athlete
		}
	}

	return heats
}

func (fe *FairnessEvaluator) evaluateHeatBalance(heats [][]*Athlete, report *FairnessReport) {
	heatAvgs := make([]float64, fe.heatCount)
	heatCounts := make([]int, fe.heatCount)

	for h := 0; h < fe.heatCount; h++ {
		sum := 0.0
		count := 0
		for l := 0; l < fe.lanesPerHeat; l++ {
			a := heats[h][l]
			if a != nil {
				sum += a.CompositeScore
				count++
			}
		}
		heatCounts[h] = count
		if count > 0 {
			heatAvgs[h] = sum / float64(count)
		}
	}
	report.HeatIntegrals = heatAvgs

	nonEmptyAvgs := make([]float64, 0)
	for h := 0; h < fe.heatCount; h++ {
		if heatCounts[h] > 0 {
			nonEmptyAvgs = append(nonEmptyAvgs, heatAvgs[h])
		}
	}

	if len(nonEmptyAvgs) > 0 {
		mean := 0.0
		for _, v := range nonEmptyAvgs {
			mean += v
		}
		mean /= float64(len(nonEmptyAvgs))
		report.AvgIntegral = mean

		if len(nonEmptyAvgs) > 1 {
			variance := 0.0
			for _, v := range nonEmptyAvgs {
				diff := v - mean
				variance += diff * diff
			}
			variance /= float64(len(nonEmptyAvgs))
			report.IntegralStdDev = math.Sqrt(variance)
			if mean > 0 {
				report.IntegralCV = report.IntegralStdDev / mean
			}
		}
	}
}

func (fe *FairnessEvaluator) evaluateClubSeparation(heats [][]*Athlete, report *FairnessReport) {
	totalPairs := 0
	gap0 := 0
	gap1 := 0
	gap2 := 0

	for h := 0; h < fe.heatCount; h++ {
		heat := heats[h]
		for l1 := 0; l1 < fe.lanesPerHeat; l1++ {
			a1 := heat[l1]
			if a1 == nil {
				continue
			}
			for l2 := l1 + 1; l2 < fe.lanesPerHeat; l2++ {
				a2 := heat[l2]
				if a2 == nil {
					continue
				}
				if a1.ClubID == a2.ClubID && a1.ClubID > 0 {
					gap := int(math.Abs(float64(l1 - l2)))
					totalPairs++
					switch {
					case gap == 1:
						gap0++
					case gap == 2:
						gap1++
					default:
						gap2++
					}
				}
			}
		}
	}

	report.ClubTotalPairs = totalPairs
	report.ClubGap0Count = gap0
	report.ClubGap1Count = gap1
	report.ClubGap2Count = gap2
	report.ClubConflictCount = gap0
	if totalPairs > 0 {
		report.ClubConflictRate = float64(gap0) / float64(totalPairs)
	}
}

func (fe *FairnessEvaluator) evaluateDisabledLanes(heats [][]*Athlete, report *FairnessReport) {
	edgeLanes := map[int]bool{0: true, 7: true}

	totalDisabled := 0
	wellPlaced := 0

	for h := 0; h < fe.heatCount; h++ {
		heat := heats[h]
		for l := 0; l < fe.lanesPerHeat; l++ {
			a := heat[l]
			if a != nil && a.IsDisabled {
				totalDisabled++
				if edgeLanes[l] {
					wellPlaced++
				}
			}
		}
	}

	if totalDisabled > 0 {
		report.DisabledLaneScore = float64(wellPlaced) / float64(totalDisabled) * 100.0
	} else {
		report.DisabledLaneScore = 100.0
	}
}

func (fe *FairnessEvaluator) evaluateRookieVeteranMix(heats [][]*Athlete, report *FairnessReport) {
	totalHeatsWithAthletes := 0
	goodMixCount := 0

	for h := 0; h < fe.heatCount; h++ {
		heat := heats[h]
		rookies := 0
		veterans := 0
		for l := 0; l < fe.lanesPerHeat; l++ {
			a := heat[l]
			if a == nil {
				continue
			}
			if a.IsRookie {
				rookies++
			} else {
				veterans++
			}
		}
		total := rookies + veterans
		if total > 0 {
			totalHeatsWithAthletes++
			ratio := float64(rookies) / float64(total)
			if ratio >= 0.25 && ratio <= 0.55 {
				goodMixCount++
			}
		}
	}

	if totalHeatsWithAthletes > 0 {
		report.RookieVeteranMixScore = float64(goodMixCount) / float64(totalHeatsWithAthletes) * 100.0
	} else {
		report.RookieVeteranMixScore = 100.0
	}
}

func (fe *FairnessEvaluator) evaluateCoachGroups(heats [][]*Athlete, report *FairnessReport) {
	coachHeats := make(map[int64][]int)
	totalCoachGroups := 0
	wellSeparated := 0

	for h := 0; h < fe.heatCount; h++ {
		heatCoaches := make(map[int64]bool)
		for l := 0; l < fe.lanesPerHeat; l++ {
			a := heats[h][l]
			if a != nil && a.CoachID > 0 {
				heatCoaches[a.CoachID] = true
			}
		}
		for cid := range heatCoaches {
			coachHeats[cid] = append(coachHeats[cid], h)
		}
	}

	for _, heats := range coachHeats {
		if len(heats) < 2 {
			continue
		}
		totalCoachGroups++
		allSeparated := true
		for i := 0; i < len(heats)-1; i++ {
			if heats[i+1]-heats[i] < 2 {
				allSeparated = false
				break
			}
		}
		if allSeparated {
			wellSeparated++
		}
	}

	if totalCoachGroups > 0 {
		report.CoachGroupScore = float64(wellSeparated) / float64(totalCoachGroups) * 100.0
	} else {
		report.CoachGroupScore = 100.0
	}
}

func (fe *FairnessEvaluator) runMonteCarloSimulation(heats [][]*Athlete, report *FairnessReport, iterations int) {
	heatResults := make([]MonteCarloResult, fe.heatCount)
	heatTop3Wins := make([]int, fe.heatCount)
	heatTop1Wins := make([]int, fe.heatCount)
	totalTop3 := 0

	for iter := 0; iter < iterations; iter++ {
		globalRankings := make([]*Athlete, 0, len(fe.assignments))
		globalScores := make(map[int64]float64)

		for h := 0; h < fe.heatCount; h++ {
			heat := heats[h]
			heatScores := make([]struct {
				a      *Athlete
				score  float64
				lane   int
			}, 0, fe.lanesPerHeat)

			for l := 0; l < fe.lanesPerHeat; l++ {
				a := heat[l]
				if a == nil {
					continue
				}
				baseScore := a.CompositeScore
				noise := (fe.rng.Float64() - 0.5) * baseScore * 0.15
				laneAdvantage := 0.0
				if l == 3 || l == 4 {
					laneAdvantage = baseScore * 0.02
				} else if l == 2 || l == 5 {
					laneAdvantage = baseScore * 0.01
				}
				finalScore := baseScore + noise + laneAdvantage
				heatScores = append(heatScores, struct {
					a      *Athlete
					score  float64
					lane   int
				}{a, finalScore, l})

				globalScores[a.ID] = finalScore
				globalRankings = append(globalRankings, a)
			}
		}

		sortAthletesByScore(globalRankings, globalScores)

		top3Set := make(map[int64]bool)
		top1Set := make(map[int64]bool)
		for i := 0; i < len(globalRankings) && i < 3; i++ {
			top3Set[globalRankings[i].ID] = true
			if i == 0 {
				top1Set[globalRankings[i].ID] = true
			}
		}
		if len(globalRankings) >= 3 {
			totalTop3++
		}

		for h := 0; h < fe.heatCount; h++ {
			heat := heats[h]
			hasTop3 := false
			hasTop1 := false
			for l := 0; l < fe.lanesPerHeat; l++ {
				a := heat[l]
				if a == nil {
					continue
				}
				if top3Set[a.ID] {
					hasTop3 = true
				}
				if top1Set[a.ID] {
					hasTop1 = true
				}
			}
			if hasTop3 {
				heatTop3Wins[h]++
			}
			if hasTop1 {
				heatTop1Wins[h]++
			}
		}
	}

	for h := 0; h < fe.heatCount; h++ {
		heatResults[h].HeatNo = h + 1
		if iterations > 0 {
			heatResults[h].Top1Prob = float64(heatTop1Wins[h]) / float64(iterations) * 100.0
			heatResults[h].Top3Prob = float64(heatTop3Wins[h]) / float64(iterations) * 100.0
		}
	}

	report.MonteCarloResults = heatResults

	if fe.heatCount > 0 && iterations > 0 {
		top3Probs := make([]float64, fe.heatCount)
		for h := 0; h < fe.heatCount; h++ {
			top3Probs[h] = heatResults[h].Top3Prob
		}

		meanProb := 0.0
		for _, p := range top3Probs {
			meanProb += p
		}
		meanProb /= float64(fe.heatCount)

		if meanProb > 0 {
			stdDev := 0.0
			for _, p := range top3Probs {
				diff := p - meanProb
				stdDev += diff * diff
			}
			stdDev = math.Sqrt(stdDev / float64(fe.heatCount))
			cv := stdDev / meanProb
			if cv < 0.1 {
				report.MonteCarloTop3Balance = 100.0
			} else if cv < 0.2 {
				report.MonteCarloTop3Balance = 85.0
			} else if cv < 0.3 {
				report.MonteCarloTop3Balance = 65.0
			} else if cv < 0.5 {
				report.MonteCarloTop3Balance = 45.0
			} else {
				report.MonteCarloTop3Balance = 25.0
			}
		} else {
			report.MonteCarloTop3Balance = 50.0
		}
	}
}

func sortAthletesByScore(athletes []*Athlete, scores map[int64]float64) {
	for i := 0; i < len(athletes)-1; i++ {
		for j := i + 1; j < len(athletes); j++ {
			if scores[athletes[j].ID] > scores[athletes[i].ID] {
				athletes[i], athletes[j] = athletes[j], athletes[i]
			}
		}
	}
}

func (fe *FairnessEvaluator) calculateOverallScore(report *FairnessReport) {
	score := 0.0
	weights := 0.0

	w := 25.0
	cvScore := 0.0
	if report.IntegralCV < 0.05 {
		cvScore = 100.0
	} else if report.IntegralCV < 0.10 {
		cvScore = 80.0
	} else if report.IntegralCV < 0.15 {
		cvScore = 60.0
	} else if report.IntegralCV < 0.20 {
		cvScore = 40.0
	} else {
		cvScore = 20.0
	}
	score += cvScore * w
	weights += w

	w = 25.0
	clubScore := 0.0
	if report.ClubTotalPairs == 0 {
		clubScore = 100.0
	} else if report.ClubConflictRate <= 0.02 {
		clubScore = 100.0
	} else if report.ClubConflictRate <= 0.05 {
		clubScore = 85.0
	} else if report.ClubConflictRate <= 0.10 {
		clubScore = 65.0
	} else if report.ClubConflictRate <= 0.15 {
		clubScore = 45.0
	} else {
		clubScore = 25.0
	}
	score += clubScore * w
	weights += w

	w = 15.0
	score += report.DisabledLaneScore * w
	weights += w

	w = 15.0
	score += report.RookieVeteranMixScore * w
	weights += w

	w = 10.0
	score += report.CoachGroupScore * w
	weights += w

	w = 10.0
	score += report.MonteCarloTop3Balance * w
	weights += w

	if weights > 0 {
		report.OverallScore = score / weights
	}

	report.NeedManualReview = report.OverallScore < 80.0
	if report.NeedManualReview {
		reasons := make([]string, 0)
		if cvScore < 60 {
			reasons = append(reasons, "各组平均积分差异过大")
		}
		if report.ClubConflictRate > 0.05 {
			reasons = append(reasons, "同俱乐部相邻泳道冲突率过高")
		}
		if report.MonteCarloTop3Balance < 60 {
			reasons = append(reasons, "各组实力分布不均衡")
		}
		if len(reasons) > 0 {
			report.ReviewReason = "需要裁判长复核: "
			for i, r := range reasons {
				if i > 0 {
					report.ReviewReason += "; "
				}
				report.ReviewReason += r
			}
		}
	}
}

func (fe *FairnessEvaluator) detectAnomalies(heats [][]*Athlete, report *FairnessReport) {
	anomalies := make([]int64, 0)
	for h := 0; h < fe.heatCount; h++ {
		for l := 0; l < fe.lanesPerHeat; l++ {
			a := heats[h][l]
			if a != nil && a.NeedReview {
				anomalies = append(anomalies, a.ID)
			}
		}
	}
	report.AnomalousAthletes = anomalies
}

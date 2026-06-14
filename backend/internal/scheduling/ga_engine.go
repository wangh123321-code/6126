package scheduling

import (
	"math"
	"math/rand"
	"sort"
	"time"
)

type GAEngine struct {
	config       GAConfig
	athletes     []*Athlete
	heatCount    int
	lanesPerHeat int
	rng          *rand.Rand
}

func NewGAEngine(athletes []*Athlete, config GAConfig) *GAEngine {
	lanes := config.LanesPerHeat
	if lanes <= 0 {
		lanes = 8
	}
	heatCount := (len(athletes) + lanes - 1) / lanes

	seed := config.RandomSeed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}

	return &GAEngine{
		config:       config,
		athletes:     athletes,
		heatCount:    heatCount,
		lanesPerHeat: lanes,
		rng:          rand.New(rand.NewSource(seed)),
	}
}

func (ga *GAEngine) positionToHeatLane(pos int) (heat, lane int) {
	heat = pos / ga.lanesPerHeat
	lane = pos % ga.lanesPerHeat
	return heat, lane
}

func (ga *GAEngine) heatLaneToPosition(heat, lane int) int {
	return heat*ga.lanesPerHeat + lane
}

func (ga *GAEngine) getLaneOrder(laneCount int) []int {
	switch laneCount {
	case 1:
		return []int{4}
	case 2:
		return []int{4, 5}
	case 3:
		return []int{3, 4, 5}
	case 4:
		return []int{3, 4, 5, 6}
	case 5:
		return []int{3, 4, 5, 6, 2}
	case 6:
		return []int{3, 4, 5, 6, 2, 7}
	case 7:
		return []int{4, 5, 3, 6, 2, 7, 1}
	default:
		return []int{4, 5, 3, 6, 2, 7, 1, 8}
	}
}

func (ga *GAEngine) createIndividual() *Individual {
	totalPositions := ga.heatCount * ga.lanesPerHeat
	genes := make([]int, totalPositions)
	for i := range genes {
		genes[i] = -1
	}

	athleteIndices := make([]int, len(ga.athletes))
	for i := range athleteIndices {
		athleteIndices[i] = i
	}

	sort.SliceStable(athleteIndices, func(i, j int) bool {
		return ga.athletes[athleteIndices[i]].CompositeScore > ga.athletes[athleteIndices[j]].CompositeScore
	})

	heatAssignments := make([][]int, ga.heatCount)
	for h := range heatAssignments {
		heatAssignments[h] = make([]int, 0, ga.lanesPerHeat)
	}

	for idx, ai := range athleteIndices {
		heatIdx := idx % ga.heatCount
		heatAssignments[heatIdx] = append(heatAssignments[heatIdx], ai)
	}

	for h := 0; h < ga.heatCount; h++ {
		heatAthletes := heatAssignments[h]
		laneOrder := ga.getLaneOrder(len(heatAthletes))
		for posInHeat, ai := range heatAthletes {
			if posInHeat < len(laneOrder) {
				lane := laneOrder[posInHeat] - 1
				genes[ga.heatLaneToPosition(h, lane)] = ai
			}
		}
	}

	ind := &Individual{Genes: genes}
	ga.buildHeatLanes(ind)
	ga.evaluate(ind)
	return ind
}

func (ga *GAEngine) createRandomIndividual() *Individual {
	totalPositions := ga.heatCount * ga.lanesPerHeat
	genes := make([]int, totalPositions)
	for i := range genes {
		genes[i] = -1
	}

	positions := make([]int, totalPositions)
	for i := range positions {
		positions[i] = i
	}
	ga.rng.Shuffle(len(positions), func(i, j int) {
		positions[i], positions[j] = positions[j], positions[i]
	})

	for i, ai := 0, 0; ai < len(ga.athletes) && i < len(positions); i++ {
		genes[positions[i]] = ai
		ai++
	}

	ind := &Individual{Genes: genes}
	ga.buildHeatLanes(ind)
	ga.evaluate(ind)
	return ind
}

func (ga *GAEngine) buildHeatLanes(ind *Individual) {
	ind.HeatLanes = make([][]*Athlete, ga.heatCount)
	for h := range ind.HeatLanes {
		ind.HeatLanes[h] = make([]*Athlete, ga.lanesPerHeat)
	}

	for pos, ai := range ind.Genes {
		if ai >= 0 && ai < len(ga.athletes) {
			h, l := ga.positionToHeatLane(pos)
			ind.HeatLanes[h][l] = ga.athletes[ai]
		}
	}
}

func (ga *GAEngine) evaluate(ind *Individual) {
	violations := &ConstraintViolations{}
	score := 0.0
	w := ga.config.Weights

	score += ga.calcClubSeparation(ind, violations) * w.ClubSeparation
	score += ga.calcCoachSeparation(ind, violations) * w.CoachSeparation
	score += ga.calcDisabledLaneScore(ind) * w.DisabledLane
	score += ga.calcRookieVeteranMixScore(ind) * w.RookieVeteranMix
	score += ga.calcLevelBalanceScore(ind) * w.LevelBalance
	score += ga.calcLaneOptimizationScore(ind) * w.LaneOptimization
	score += ga.calcCompositeSortScore(ind) * w.CompositeSort

	penalty := float64(violations.Total) * w.HardConstraintPenalty
	ind.Fitness = score - penalty
	ind.Violations = violations.Total
	ind.ClubViolations = violations.ClubAdjacentCount
	ind.CoachViolations = violations.CoachAdjacentHeatCount
}

func (ga *GAEngine) calcClubSeparation(ind *Individual, violations *ConstraintViolations) float64 {
	score := 0.0
	minGap := ga.config.ClubMinLaneGap

	for h := 0; h < ga.heatCount; h++ {
		heat := ind.HeatLanes[h]
		for l1 := 0; l1 < ga.lanesPerHeat; l1++ {
			a1 := heat[l1]
			if a1 == nil {
				continue
			}
			for l2 := l1 + 1; l2 < ga.lanesPerHeat; l2++ {
				a2 := heat[l2]
				if a2 == nil {
					continue
				}
				if a1.ClubID == a2.ClubID && a1.ClubID > 0 {
					gap := int(math.Abs(float64(l1 - l2)))
					violations.TotalPairs++
					switch {
					case gap == 0:
					case gap == 1:
						violations.Gap0Count++
						violations.ClubAdjacentCount++
						violations.Total++
					case gap == 2:
						violations.Gap1Count++
					default:
						violations.Gap2Count++
					}
					if gap < minGap {
						score -= float64(minGap - gap)
					} else {
						score += float64(gap-minGap) * 0.5
					}
				}
			}
		}
	}

	return score
}

func (ga *GAEngine) calcCoachSeparation(ind *Individual, violations *ConstraintViolations) float64 {
	score := 0.0
	minGap := ga.config.CoachMinHeatGap

	coachHeats := make(map[int64][]int)
	for h := 0; h < ga.heatCount; h++ {
		heatCoaches := make(map[int64]bool)
		for l := 0; l < ga.lanesPerHeat; l++ {
			a := ind.HeatLanes[h][l]
			if a != nil && a.CoachID > 0 {
				heatCoaches[a.CoachID] = true
			}
		}
		for cid := range heatCoaches {
			coachHeats[cid] = append(coachHeats[cid], h)
		}
	}

	for _, heats := range coachHeats {
		sort.Ints(heats)
		for i := 0; i < len(heats); i++ {
			for j := i + 1; j < len(heats); j++ {
				gap := heats[j] - heats[i]
				if gap < minGap {
					violations.CoachAdjacentHeatCount++
					score -= float64(minGap - gap) * 0.5
				} else {
					score += 0.1
				}
			}
		}
	}

	return score
}

func (ga *GAEngine) calcDisabledLaneScore(ind *Individual) float64 {
	score := 0.0
	edgeLanes := ga.config.EdgeLanes
	if len(edgeLanes) == 0 {
		edgeLanes = []int{1, 8}
	}

	edgeLaneSet := make(map[int]bool)
	for _, l := range edgeLanes {
		edgeLaneSet[l-1] = true
	}

	for h := 0; h < ga.heatCount; h++ {
		heat := ind.HeatLanes[h]
		for l := 0; l < ga.lanesPerHeat; l++ {
			a := heat[l]
			if a == nil {
				continue
			}
			if a.IsDisabled {
				if edgeLaneSet[l] {
					score += 1.0
				} else {
					score -= 0.8
				}
			} else {
				if edgeLaneSet[l] {
					score += 0.05
				}
			}
		}
	}

	return score
}

func (ga *GAEngine) calcRookieVeteranMixScore(ind *Individual) float64 {
	score := 0.0

	for h := 0; h < ga.heatCount; h++ {
		heat := ind.HeatLanes[h]
		rookies := 0
		veterans := 0
		for l := 0; l < ga.lanesPerHeat; l++ {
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
		if total == 0 {
			continue
		}
		rookieRatio := float64(rookies) / float64(total)
		targetRatio := 0.4
		diff := math.Abs(rookieRatio - targetRatio)
		if diff <= 0.1 {
			score += 1.0
		} else if diff <= 0.2 {
			score += 0.5
		} else {
			score -= diff
		}
	}

	return score
}

func (ga *GAEngine) calcLevelBalanceScore(ind *Individual) float64 {
	score := 0.0

	heatAvgs := make([]float64, ga.heatCount)
	heatCounts := make([]int, ga.heatCount)
	for h := 0; h < ga.heatCount; h++ {
		sum := 0.0
		count := 0
		for l := 0; l < ga.lanesPerHeat; l++ {
			a := ind.HeatLanes[h][l]
			if a != nil {
				sum += a.CompositeScore
				count++
			}
		}
		if count > 0 {
			heatAvgs[h] = sum / float64(count)
			heatCounts[h] = count
		}
	}

	nonEmptyAvgs := make([]float64, 0)
	for h := 0; h < ga.heatCount; h++ {
		if heatCounts[h] > 0 {
			nonEmptyAvgs = append(nonEmptyAvgs, heatAvgs[h])
		}
	}

	if len(nonEmptyAvgs) <= 1 {
		return score
	}

	mean := 0.0
	for _, v := range nonEmptyAvgs {
		mean += v
	}
	mean /= float64(len(nonEmptyAvgs))

	variance := 0.0
	for _, v := range nonEmptyAvgs {
		diff := v - mean
		variance += diff * diff
	}
	variance /= float64(len(nonEmptyAvgs))
	stdDev := math.Sqrt(variance)

	if mean > 0 {
		cv := stdDev / mean
		if cv < 0.05 {
			score += 10.0
		} else if cv < 0.10 {
			score += 7.0
		} else if cv < 0.15 {
			score += 4.0
		} else if cv < 0.20 {
			score += 1.0
		} else {
			score -= cv * 5
		}
	}

	return score
}

func (ga *GAEngine) calcLaneOptimizationScore(ind *Individual) float64 {
	score := 0.0
	optimalLanes := map[int]int{4: 4, 5: 3, 3: 2, 6: 2, 2: 1, 7: 1, 1: 0, 8: 0}

	for h := 0; h < ga.heatCount; h++ {
		heatAthletes := make([]*Athlete, 0)
		heatLanes := make([]int, 0)
		for l := 0; l < ga.lanesPerHeat; l++ {
			a := ind.HeatLanes[h][l]
			if a != nil {
				heatAthletes = append(heatAthletes, a)
				heatLanes = append(heatLanes, l)
			}
		}

		indices := make([]int, len(heatAthletes))
		for i := range indices {
			indices[i] = i
		}
		sort.Slice(indices, func(i, j int) bool {
			return heatAthletes[indices[i]].CompositeScore > heatAthletes[indices[j]].CompositeScore
		})

		sortedLanes := make([]int, len(heatLanes))
		copy(sortedLanes, heatLanes)
		sort.Ints(sortedLanes)

		for rank, origIdx := range indices {
			actualLane := heatLanes[origIdx] + 1
			laneOrder := ga.getLaneOrder(len(heatAthletes))
			if rank < len(laneOrder) {
				expectedLane := laneOrder[rank]
				if actualLane == expectedLane {
					if pts, ok := optimalLanes[expectedLane]; ok {
						score += float64(pts)
					}
				} else {
					score -= 0.3
				}
			}
		}
	}

	return score
}

func (ga *GAEngine) calcCompositeSortScore(ind *Individual) float64 {
	score := 0.0

	for h := 0; h < ga.heatCount-1; h++ {
		heat1 := ind.HeatLanes[h]
		heat2 := ind.HeatLanes[h+1]

		avg1 := 0.0
		count1 := 0
		for l := 0; l < ga.lanesPerHeat; l++ {
			if heat1[l] != nil {
				avg1 += heat1[l].CompositeScore
				count1++
			}
		}
		avg2 := 0.0
		count2 := 0
		for l := 0; l < ga.lanesPerHeat; l++ {
			if heat2[l] != nil {
				avg2 += heat2[l].CompositeScore
				count2++
			}
		}

		if count1 > 0 && count2 > 0 {
			avg1 /= float64(count1)
			avg2 /= float64(count2)
			if avg1 < avg2 {
				score += 0.5
			} else {
				score += 0.2
			}
		}
	}

	return score
}

func (ga *GAEngine) tournamentSelect(population []*Individual) *Individual {
	best := population[ga.rng.Intn(len(population))]
	for i := 1; i < ga.config.TournamentSize; i++ {
		idx := ga.rng.Intn(len(population))
		if population[idx].Fitness > best.Fitness {
			best = population[idx]
		}
	}
	return best
}

func (ga *GAEngine) crossover(parent1, parent2 *Individual) (*Individual, *Individual) {
	if ga.rng.Float64() > ga.config.CrossoverRate {
		c1 := &Individual{Genes: make([]int, len(parent1.Genes))}
		c2 := &Individual{Genes: make([]int, len(parent2.Genes))}
		copy(c1.Genes, parent1.Genes)
		copy(c2.Genes, parent2.Genes)
		ga.buildHeatLanes(c1)
		ga.evaluate(c1)
		ga.buildHeatLanes(c2)
		ga.evaluate(c2)
		return c1, c2
	}

	size := len(parent1.Genes)
	point1 := ga.rng.Intn(size)
	point2 := ga.rng.Intn(size)
	if point1 > point2 {
		point1, point2 = point2, point1
	}

	c1Genes := make([]int, size)
	c2Genes := make([]int, size)
	copy(c1Genes, parent1.Genes)
	copy(c2Genes, parent2.Genes)

	used1 := make(map[int]bool)
	used2 := make(map[int]bool)
	for i := 0; i < size; i++ {
		if i < point1 || i >= point2 {
			if parent1.Genes[i] >= 0 {
				used1[parent1.Genes[i]] = true
			}
			if parent2.Genes[i] >= 0 {
				used2[parent2.Genes[i]] = true
			}
		}
	}

	for i := point1; i < point2; i++ {
		if parent2.Genes[i] >= 0 && !used1[parent2.Genes[i]] {
			c1Genes[i] = parent2.Genes[i]
			used1[parent2.Genes[i]] = true
		} else {
			c1Genes[i] = -1
		}
		if parent1.Genes[i] >= 0 && !used2[parent1.Genes[i]] {
			c2Genes[i] = parent1.Genes[i]
			used2[parent1.Genes[i]] = true
		} else {
			c2Genes[i] = -1
		}
	}

	missing1 := make([]int, 0)
	missing2 := make([]int, 0)
	for ai := 0; ai < len(ga.athletes); ai++ {
		if !used1[ai] {
			missing1 = append(missing1, ai)
		}
		if !used2[ai] {
			missing2 = append(missing2, ai)
		}
	}
	ga.rng.Shuffle(len(missing1), func(i, j int) { missing1[i], missing1[j] = missing1[j], missing1[i] })
	ga.rng.Shuffle(len(missing2), func(i, j int) { missing2[i], missing2[j] = missing2[j], missing2[i] })

	m1Idx, m2Idx := 0, 0
	for i := 0; i < size && (m1Idx < len(missing1) || m2Idx < len(missing2)); i++ {
		if c1Genes[i] == -1 && m1Idx < len(missing1) {
			c1Genes[i] = missing1[m1Idx]
			m1Idx++
		}
		if c2Genes[i] == -1 && m2Idx < len(missing2) {
			c2Genes[i] = missing2[m2Idx]
			m2Idx++
		}
	}

	for i := 0; i < size && m1Idx < len(missing1); i++ {
		if c1Genes[i] == -1 {
			c1Genes[i] = missing1[m1Idx]
			m1Idx++
		}
	}
	for i := 0; i < size && m2Idx < len(missing2); i++ {
		if c2Genes[i] == -1 {
			c2Genes[i] = missing2[m2Idx]
			m2Idx++
		}
	}

	c1 := &Individual{Genes: c1Genes}
	c2 := &Individual{Genes: c2Genes}
	ga.buildHeatLanes(c1)
	ga.evaluate(c1)
	ga.buildHeatLanes(c2)
	ga.evaluate(c2)
	return c1, c2
}

func (ga *GAEngine) mutate(ind *Individual) {
	if ga.rng.Float64() > ga.config.MutationRate {
		return
	}

	size := len(ind.Genes)
	mutationType := ga.rng.Intn(4)

	switch mutationType {
	case 0:
		i := ga.rng.Intn(size)
		j := ga.rng.Intn(size)
		ind.Genes[i], ind.Genes[j] = ind.Genes[j], ind.Genes[i]

	case 1:
		heat := ga.rng.Intn(ga.heatCount)
		start := heat * ga.lanesPerHeat
		end := start + ga.lanesPerHeat
		subset := ind.Genes[start:end]
		ga.rng.Shuffle(len(subset), func(i, j int) {
			subset[i], subset[j] = subset[j], subset[i]
		})

	case 2:
		h1 := ga.rng.Intn(ga.heatCount)
		h2 := ga.rng.Intn(ga.heatCount)
		l := ga.rng.Intn(ga.lanesPerHeat)
		p1 := h1*ga.lanesPerHeat + l
		p2 := h2*ga.lanesPerHeat + l
		ind.Genes[p1], ind.Genes[p2] = ind.Genes[p2], ind.Genes[p1]

	case 3:
		h1 := ga.rng.Intn(ga.heatCount)
		h2 := ga.rng.Intn(ga.heatCount)
		for l := 0; l < ga.lanesPerHeat; l++ {
			p1 := h1*ga.lanesPerHeat + l
			p2 := h2*ga.lanesPerHeat + l
			ind.Genes[p1], ind.Genes[p2] = ind.Genes[p2], ind.Genes[p1]
		}
	}

	ga.buildHeatLanes(ind)
	ga.evaluate(ind)
}

func (ga *GAEngine) Run() *ScheduleResult {
	startTime := time.Now()
	config := ga.config

	population := make([]*Individual, config.PopulationSize)
	population[0] = ga.createIndividual()
	for i := 1; i < config.EliteCount; i++ {
		population[i] = ga.createIndividual()
	}
	for i := config.EliteCount; i < config.PopulationSize; i++ {
		population[i] = ga.createRandomIndividual()
	}

	sort.Slice(population, func(i, j int) bool {
		return population[i].Fitness > population[j].Fitness
	})

	bestFitness := population[0].Fitness
	bestInd := population[0]

	convergenceCounter := 0
	generationUsed := 0
	fitnessHistory := make([]float64, 0, config.MaxGenerations)

	for gen := 0; gen < config.MaxGenerations; gen++ {
		generationUsed = gen + 1

		if config.TimeLimitMs > 0 {
			elapsed := time.Since(startTime).Milliseconds()
			if elapsed >= int64(config.TimeLimitMs) {
				break
			}
		}

		newPopulation := make([]*Individual, 0, config.PopulationSize)

		for i := 0; i < config.EliteCount && i < len(population); i++ {
			newPopulation = append(newPopulation, population[i])
		}

		for len(newPopulation) < config.PopulationSize {
			p1 := ga.tournamentSelect(population)
			p2 := ga.tournamentSelect(population)
			c1, c2 := ga.crossover(p1, p2)
			ga.mutate(c1)
			ga.mutate(c2)
			newPopulation = append(newPopulation, c1, c2)
		}

		if len(newPopulation) > config.PopulationSize {
			newPopulation = newPopulation[:config.PopulationSize]
		}

		sort.Slice(newPopulation, func(i, j int) bool {
			return newPopulation[i].Fitness > newPopulation[j].Fitness
		})
		population = newPopulation

		fitnessHistory = append(fitnessHistory, population[0].Fitness)

		if population[0].Fitness > bestFitness+0.001 {
			bestFitness = population[0].Fitness
			bestInd = population[0]
			convergenceCounter = 0
		} else {
			convergenceCounter++
		}

		if convergenceCounter >= config.ConvergenceWindow {
			if len(fitnessHistory) > config.ConvergenceWindow {
				window := fitnessHistory[len(fitnessHistory)-config.ConvergenceWindow:]
				_, maxF := minMaxFloat64(window)
				diff := maxF - bestFitness
				if math.Abs(diff) <= config.ConvergenceEpsilon {
					break
				}
			}
		}

		if bestInd.Violations == 0 && convergenceCounter >= 15 {
			break
		}
	}

	result := ga.indToResult(bestInd)
	result.GenerationUsed = generationUsed
	return result
}

func minMaxFloat64(arr []float64) (float64, float64) {
	min, max := arr[0], arr[0]
	for _, v := range arr {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	return min, max
}

func (ga *GAEngine) indToResult(ind *Individual) *ScheduleResult {
	result := &ScheduleResult{
		HeatCount:   ga.heatCount,
		Fitness:     ind.Fitness,
		Assignments: make([]*LaneAssignment, 0),
	}

	for pos, ai := range ind.Genes {
		if ai >= 0 && ai < len(ga.athletes) {
			h, l := ga.positionToHeatLane(pos)
			result.Assignments = append(result.Assignments, &LaneAssignment{
				HeatNo:  h + 1,
				LaneNo:  l + 1,
				Athlete: ga.athletes[ai],
			})
		}
	}

	totalClubPairs := 0
	for h := 0; h < ga.heatCount; h++ {
		heat := ind.HeatLanes[h]
		for l1 := 0; l1 < ga.lanesPerHeat; l1++ {
			a1 := heat[l1]
			if a1 == nil {
				continue
			}
			for l2 := l1 + 1; l2 < ga.lanesPerHeat; l2++ {
				a2 := heat[l2]
				if a2 == nil {
					continue
				}
				if a1.ClubID == a2.ClubID && a1.ClubID > 0 {
					gap := int(math.Abs(float64(l1 - l2)))
					totalClubPairs++
					switch {
					case gap == 1:
						result.ClubGapStats.Gap0Count++
					case gap == 2:
						result.ClubGapStats.Gap1Count++
					default:
						result.ClubGapStats.Gap2Count++
					}
				}
			}
		}
	}
	result.ClubGapStats.TotalPairs = totalClubPairs
	if totalClubPairs > 0 {
		result.ClubConflictRate = float64(result.ClubGapStats.Gap0Count) / float64(totalClubPairs)
	}

	return result
}

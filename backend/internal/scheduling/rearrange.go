package scheduling

import (
	"sort"
)

type WaitlistAthlete struct {
	ID             int64
	Name           string
	ClubID         int64
	ClubName       string
	CoachID        int64
	RatingScore    int
	SeedTime       string
	SeedSeconds    float64
	CompositeScore float64
	IsDisabled     bool
	IsRookie       bool
	WaitlistRank   int
	Status         int
}

type RearrangeResult struct {
	Method               string
	WithdrawnHeat        int
	WithdrawnLane        int
	PromotedAthlete      *WaitlistAthlete
	PromotedToHeat       int
	PromotedToLane       int
	AffectedHeatCount    int
	AffectedAthleteCount int
	RearrangedCount      int
	NewAssignments       []*LaneAssignment
	ChangedAssignments   map[string]bool
}

type RearrangeService struct {
	lanesPerHeat int
}

func NewRearrangeService(lanesPerHeat int) *RearrangeService {
	if lanesPerHeat <= 0 {
		lanesPerHeat = 8
	}
	return &RearrangeService{lanesPerHeat: lanesPerHeat}
}

func (rs *RearrangeService) SortWaitlist(waitlist []*WaitlistAthlete) {
	sort.SliceStable(waitlist, func(i, j int) bool {
		return waitlist[i].CompositeScore > waitlist[j].CompositeScore
	})
	for i, w := range waitlist {
		w.WaitlistRank = i + 1
	}
}

func (rs *RearrangeService) BuildHeatMap(assignments []*LaneAssignment) map[int]map[int]*Athlete {
	heatMap := make(map[int]map[int]*Athlete)
	for _, a := range assignments {
		if _, ok := heatMap[a.HeatNo]; !ok {
			heatMap[a.HeatNo] = make(map[int]*Athlete)
		}
		heatMap[a.HeatNo][a.LaneNo] = a.Athlete
	}
	return heatMap
}

func (rs *RearrangeService) FindAssignmentIndex(assignments []*LaneAssignment, heatNo, laneNo int) int {
	for i, a := range assignments {
		if a.HeatNo == heatNo && a.LaneNo == laneNo {
			return i
		}
	}
	return -1
}

func (rs *RearrangeService) HandleWithdrawal(
	assignments []*LaneAssignment,
	withdrawHeatNo, withdrawLaneNo int,
	waitlist []*WaitlistAthlete,
	method string,
) (*RearrangeResult, []*WaitlistAthlete) {

	result := &RearrangeResult{
		Method:               method,
		WithdrawnHeat:        withdrawHeatNo,
		WithdrawnLane:        withdrawLaneNo,
		ChangedAssignments:   make(map[string]bool),
	}

	rs.SortWaitlist(waitlist)

	withdrawIdx := rs.FindAssignmentIndex(assignments, withdrawHeatNo, withdrawLaneNo)
	if withdrawIdx < 0 {
		return result, waitlist
	}

	var availableWaitlist *WaitlistAthlete
	remainingWaitlist := make([]*WaitlistAthlete, 0, len(waitlist))
	for i, w := range waitlist {
		if i == 0 && w.Status == 0 {
			availableWaitlist = w
		} else {
			remainingWaitlist = append(remainingWaitlist, w)
		}
	}

	switch method {
	case "min-impact":
		return rs.doMinImpactRearrange(assignments, withdrawIdx, withdrawHeatNo, withdrawLaneNo,
			availableWaitlist, result, remainingWaitlist)
	case "swap-within-heat":
		return rs.doSwapWithinHeat(assignments, withdrawIdx, withdrawHeatNo, withdrawLaneNo,
			availableWaitlist, result, remainingWaitlist)
	case "full-regenerate":
		return rs.doFullRegeneratePlaceholder(assignments, withdrawIdx, withdrawHeatNo, withdrawLaneNo,
			availableWaitlist, result, remainingWaitlist)
	default:
		return rs.doMinImpactRearrange(assignments, withdrawIdx, withdrawHeatNo, withdrawLaneNo,
			availableWaitlist, result, remainingWaitlist)
	}
}

func (rs *RearrangeService) doMinImpactRearrange(
	assignments []*LaneAssignment,
	withdrawIdx int,
	withdrawHeatNo, withdrawLaneNo int,
	waitlistAthlete *WaitlistAthlete,
	result *RearrangeResult,
	remainingWaitlist []*WaitlistAthlete,
) (*RearrangeResult, []*WaitlistAthlete) {

	newAssignments := make([]*LaneAssignment, len(assignments))
	copy(newAssignments, assignments)

	result.AffectedHeatCount = 0
	result.AffectedAthleteCount = 0
	result.RearrangedCount = 0

	changedAthletes := make(map[int64]bool)
	changedHeats := make(map[int]bool)

	if waitlistAthlete != nil {
		promotedAthlete := &Athlete{
			ID:             waitlistAthlete.ID,
			Name:           waitlistAthlete.Name,
			ClubID:         waitlistAthlete.ClubID,
			ClubName:       waitlistAthlete.ClubName,
			CoachID:        waitlistAthlete.CoachID,
			SeedTime:       waitlistAthlete.SeedTime,
			SeedSeconds:    waitlistAthlete.SeedSeconds,
			RatingScore:    waitlistAthlete.RatingScore,
			CompositeScore: waitlistAthlete.CompositeScore,
			IsDisabled:     waitlistAthlete.IsDisabled,
			IsRookie:       waitlistAthlete.IsRookie,
		}

		newAssignments[withdrawIdx] = &LaneAssignment{
			HeatNo:  withdrawHeatNo,
			LaneNo:  withdrawLaneNo,
			Athlete: promotedAthlete,
		}

		result.PromotedAthlete = waitlistAthlete
		result.PromotedToHeat = withdrawHeatNo
		result.PromotedToLane = withdrawLaneNo
		result.RearrangedCount++
		result.ChangedAssignments[heatLaneKey(withdrawHeatNo, withdrawLaneNo)] = true
		changedHeats[withdrawHeatNo] = true

		result = rs.applyClubSeparationFixes(newAssignments, result, changedAthletes, changedHeats)
	} else {
		newAssignments = append(newAssignments[:withdrawIdx], newAssignments[withdrawIdx+1:]...)
		result.ChangedAssignments[heatLaneKey(withdrawHeatNo, withdrawLaneNo)] = true
		changedHeats[withdrawHeatNo] = true

		result = rs.rebalanceHeat(newAssignments, withdrawHeatNo, result, changedAthletes, changedHeats)
	}

	result.AffectedHeatCount = len(changedHeats)
	result.AffectedAthleteCount = len(changedAthletes)
	result.NewAssignments = newAssignments

	return result, remainingWaitlist
}

func (rs *RearrangeService) applyClubSeparationFixes(
	assignments []*LaneAssignment,
	result *RearrangeResult,
	changedAthletes map[int64]bool,
	changedHeats map[int]bool,
) *RearrangeResult {

	heatMap := rs.BuildHeatMap(assignments)

	for heatNo := range changedHeats {
		lanes := heatMap[heatNo]
		if lanes == nil {
			continue
		}

		clubLanes := make(map[int64][]int)
		for laneNo, a := range lanes {
			if a != nil && a.ClubID > 0 {
				clubLanes[a.ClubID] = append(clubLanes[a.ClubID], laneNo)
			}
		}

		for _, laneList := range clubLanes {
			if len(laneList) < 2 {
				continue
			}

			sort.Ints(laneList)
			for i := 0; i < len(laneList)-1; i++ {
				gap := laneList[i+1] - laneList[i]
				if gap < 3 {
					swapFound := rs.trySwapToFixGap(assignments, heatMap, heatNo, laneList[i],
						laneList[i+1], changedAthletes, changedHeats, result)
					if swapFound {
						result.RearrangedCount++
					}
				}
			}
		}
	}

	return result
}

func (rs *RearrangeService) trySwapToFixGap(
	assignments []*LaneAssignment,
	heatMap map[int]map[int]*Athlete,
	heatNo int,
	lane1, lane2 int,
	changedAthletes map[int64]bool,
	changedHeats map[int]bool,
	result *RearrangeResult,
) bool {

	a1 := heatMap[heatNo][lane1]
	a2 := heatMap[heatNo][lane2]
	if a1 == nil || a2 == nil {
		return false
	}

	targetLane := lane1 - 2
	if targetLane < 1 {
		targetLane = lane2 + 2
	}
	if targetLane < 1 || targetLane > rs.lanesPerHeat {
		return false
	}

	for otherHeat := 1; otherHeat <= len(heatMap); otherHeat++ {
		if otherHeat == heatNo {
			continue
		}
		otherLanes := heatMap[otherHeat]
		if otherLanes == nil {
			continue
		}
		for otherLane, otherAthlete := range otherLanes {
			if otherAthlete == nil {
				continue
			}
			if otherAthlete.ClubID == a1.ClubID || otherAthlete.ClubID == a2.ClubID {
				continue
			}

			idx1 := rs.FindAssignmentIndex(assignments, heatNo, lane1)
			idx2 := rs.FindAssignmentIndex(assignments, otherHeat, otherLane)
			if idx1 < 0 || idx2 < 0 {
				continue
			}

			tmp := assignments[idx1].Athlete
			assignments[idx1].Athlete = assignments[idx2].Athlete
			assignments[idx2].Athlete = tmp

			result.ChangedAssignments[heatLaneKey(heatNo, lane1)] = true
			result.ChangedAssignments[heatLaneKey(otherHeat, otherLane)] = true
			changedAthletes[a1.ID] = true
			changedAthletes[otherAthlete.ID] = true
			changedHeats[heatNo] = true
			changedHeats[otherHeat] = true

			heatMap[heatNo][lane1] = otherAthlete
			heatMap[otherHeat][otherLane] = a1

			return true
		}
	}
	return false
}

func (rs *RearrangeService) rebalanceHeat(
	assignments []*LaneAssignment,
	heatNo int,
	result *RearrangeResult,
	changedAthletes map[int64]bool,
	changedHeats map[int]bool,
) *RearrangeResult {

	heatMap := rs.BuildHeatMap(assignments)
	currentHeat := heatMap[heatNo]
	if currentHeat == nil {
		return result
	}

	heatSize := len(currentHeat)
	if heatSize >= rs.lanesPerHeat-1 {
		return result
	}

	previousHeat := heatNo - 1
	if previousHeat >= 1 {
		prevHeat := heatMap[previousHeat]
		if prevHeat != nil && len(prevHeat) > rs.lanesPerHeat/2 {
			lanesSorted := make([]int, 0, rs.lanesPerHeat)
			for l := range prevHeat {
				lanesSorted = append(lanesSorted, l)
			}
			sort.Ints(lanesSorted)

			for _, lane := range lanesSorted {
				a := prevHeat[lane]
				if a == nil {
					continue
				}
				idxPrev := rs.FindAssignmentIndex(assignments, previousHeat, lane)
				if idxPrev < 0 {
					continue
				}
				for newLane := 1; newLane <= rs.lanesPerHeat; newLane++ {
					if _, exists := currentHeat[newLane]; !exists {
						assignments[idxPrev].HeatNo = heatNo
						assignments[idxPrev].LaneNo = newLane
						assignments[idxPrev].Athlete = a

						result.ChangedAssignments[heatLaneKey(previousHeat, lane)] = true
						result.ChangedAssignments[heatLaneKey(heatNo, newLane)] = true
						changedAthletes[a.ID] = true
						changedHeats[heatNo] = true
						changedHeats[previousHeat] = true
						result.RearrangedCount++

						delete(heatMap[previousHeat], lane)
						heatMap[heatNo][newLane] = a
						currentHeat[newLane] = a

						break
					}
				}

				if len(currentHeat) >= rs.lanesPerHeat-1 || len(heatMap[previousHeat]) <= rs.lanesPerHeat/2 {
					break
				}
			}
		}
	}

	return result
}

func (rs *RearrangeService) doSwapWithinHeat(
	assignments []*LaneAssignment,
	withdrawIdx int,
	withdrawHeatNo, withdrawLaneNo int,
	waitlistAthlete *WaitlistAthlete,
	result *RearrangeResult,
	remainingWaitlist []*WaitlistAthlete,
) (*RearrangeResult, []*WaitlistAthlete) {

	if waitlistAthlete == nil {
		assignments = append(assignments[:withdrawIdx], assignments[withdrawIdx+1:]...)
		result.NewAssignments = assignments
		return result, remainingWaitlist
	}

	newAssignments := make([]*LaneAssignment, len(assignments))
	copy(newAssignments, assignments)

	promotedAthlete := &Athlete{
		ID:             waitlistAthlete.ID,
		Name:           waitlistAthlete.Name,
		ClubID:         waitlistAthlete.ClubID,
		ClubName:       waitlistAthlete.ClubName,
		CoachID:        waitlistAthlete.CoachID,
		SeedTime:       waitlistAthlete.SeedTime,
		SeedSeconds:    waitlistAthlete.SeedSeconds,
		RatingScore:    waitlistAthlete.RatingScore,
		CompositeScore: waitlistAthlete.CompositeScore,
		IsDisabled:     waitlistAthlete.IsDisabled,
		IsRookie:       waitlistAthlete.IsRookie,
	}

	newAssignments[withdrawIdx] = &LaneAssignment{
		HeatNo:  withdrawHeatNo,
		LaneNo:  withdrawLaneNo,
		Athlete: promotedAthlete,
	}

	result.PromotedAthlete = waitlistAthlete
	result.PromotedToHeat = withdrawHeatNo
	result.PromotedToLane = withdrawLaneNo
	result.AffectedHeatCount = 1
	result.AffectedAthleteCount = 2
	result.RearrangedCount = 1
	result.ChangedAssignments[heatLaneKey(withdrawHeatNo, withdrawLaneNo)] = true
	result.NewAssignments = newAssignments

	return result, remainingWaitlist
}

func (rs *RearrangeService) doFullRegeneratePlaceholder(
	assignments []*LaneAssignment,
	withdrawIdx int,
	withdrawHeatNo, withdrawLaneNo int,
	waitlistAthlete *WaitlistAthlete,
	result *RearrangeResult,
	remainingWaitlist []*WaitlistAthlete,
) (*RearrangeResult, []*WaitlistAthlete) {

	result.Method = "full-regenerate"
	result.AffectedHeatCount = len(assignments) / rs.lanesPerHeat
	result.AffectedAthleteCount = len(assignments)

	newAssignments := make([]*LaneAssignment, len(assignments))
	copy(newAssignments, assignments)

	if withdrawIdx >= 0 && withdrawIdx < len(newAssignments) {
		if waitlistAthlete != nil {
			promotedAthlete := &Athlete{
				ID:             waitlistAthlete.ID,
				Name:           waitlistAthlete.Name,
				ClubID:         waitlistAthlete.ClubID,
				ClubName:       waitlistAthlete.ClubName,
				CoachID:        waitlistAthlete.CoachID,
				SeedTime:       waitlistAthlete.SeedTime,
				SeedSeconds:    waitlistAthlete.SeedSeconds,
				RatingScore:    waitlistAthlete.RatingScore,
				CompositeScore: waitlistAthlete.CompositeScore,
				IsDisabled:     waitlistAthlete.IsDisabled,
				IsRookie:       waitlistAthlete.IsRookie,
			}
			newAssignments[withdrawIdx].Athlete = promotedAthlete
			result.PromotedAthlete = waitlistAthlete
			result.PromotedToHeat = withdrawHeatNo
			result.PromotedToLane = withdrawLaneNo
		} else {
			newAssignments = append(newAssignments[:withdrawIdx], newAssignments[withdrawIdx+1:]...)
		}
	}

	for _, a := range newAssignments {
		result.ChangedAssignments[heatLaneKey(a.HeatNo, a.LaneNo)] = true
	}
	result.RearrangedCount = len(newAssignments)
	result.NewAssignments = newAssignments

	return result, remainingWaitlist
}

func heatLaneKey(heat, lane int) string {
	return "H" + intToStr(heat) + "_L" + intToStr(lane)
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	digits := make([]byte, 0)
	for n > 0 {
		digits = append(digits, byte('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

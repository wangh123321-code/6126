package scheduling

type Athlete struct {
	ID              int64
	Name            string
	ClubID          int64
	ClubName        string
	CoachID         int64
	CoachName       string
	SeedTime        string
	SeedSeconds     float64
	RatingScore     int
	CompositeScore  float64
	IsDisabled      bool
	IsRookie        bool
	IsRelay         bool
	RelayTeamID     int64
	NeedReview      bool
	OriginalIndex   int
}

type LaneAssignment struct {
	HeatNo   int
	LaneNo   int
	Athlete  *Athlete
}

type ScheduleResult struct {
	Assignments      []*LaneAssignment
	HeatCount        int
	Fitness          float64
	ClubConflictRate float64
	ClubGapStats     ClubGapStats
	GenerationUsed   int
}

type ClubGapStats struct {
	Gap0Count  int
	Gap1Count  int
	Gap2Count  int
	TotalPairs int
}

type GAConfig struct {
	PopulationSize     int
	MaxGenerations     int
	TournamentSize     int
	CrossoverRate      float64
	MutationRate       float64
	EliteCount         int
	RandomSeed         int64
	TimeLimitMs        int
	ConvergenceWindow  int
	ConvergenceEpsilon float64
	ClubMinLaneGap     int
	CoachMinHeatGap    int
	LanesPerHeat       int
	EdgeLanes          []int
	Weights            GAWeights
}

type GAWeights struct {
	ClubSeparation       float64
	CoachSeparation      float64
	DisabledLane         float64
	RookieVeteranMix     float64
	LevelBalance         float64
	LaneOptimization     float64
	CompositeSort        float64
	HardConstraintPenalty float64
}

func DefaultGAConfig() GAConfig {
	return GAConfig{
		PopulationSize:     200,
		MaxGenerations:     500,
		TournamentSize:     5,
		CrossoverRate:      0.85,
		MutationRate:       0.15,
		EliteCount:         20,
		RandomSeed:         0,
		TimeLimitMs:        25000,
		ConvergenceWindow:  30,
		ConvergenceEpsilon: 1e-6,
		ClubMinLaneGap:     2,
		CoachMinHeatGap:    1,
		LanesPerHeat:       8,
		EdgeLanes:          []int{1, 8},
		Weights: GAWeights{
			ClubSeparation:       300.0,
			CoachSeparation:      100.0,
			DisabledLane:         150.0,
			RookieVeteranMix:     120.0,
			LevelBalance:         180.0,
			LaneOptimization:     80.0,
			CompositeSort:        70.0,
			HardConstraintPenalty: 10000.0,
		},
	}
}

type Individual struct {
	Genes       []int
	Fitness     float64
	HeatLanes   [][]*Athlete
	Violations  int
	ClubViolations int
	CoachViolations int
}

type ConstraintViolations struct {
	ClubAdjacentCount int
	ClubSameHeatCount int
	CoachAdjacentHeatCount int
	Total              int
}

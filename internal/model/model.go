// Package model defines the domain entities, enums and errors for the
// irrigation water-distribution scheduling engine.
//
// All numeric fields are integer fixed-point (see 题面 for units). Types carry
// JSON tags using snake_case so that the service and store layers can marshal
// and unmarshal them directly without a manual mapping layer.
package model

import "errors"

// RequestState is the lifecycle state of a delivery request.
type RequestState string

const (
	StateRequested  RequestState = "REQUESTED"
	StateScheduled  RequestState = "SCHEDULED"
	StateReleasing  RequestState = "RELEASING"
	StateDelivering RequestState = "DELIVERING"
	StateCompleted  RequestState = "COMPLETED"
	StateCurtailed  RequestState = "CURTAILED"
	StateCancelled  RequestState = "CANCELLED"
)

// IsActive reports whether the state represents an in-flight request whose
// derived schedule still drives reach flows and reservoir release.
func (s RequestState) IsActive() bool {
	switch s {
	case StateScheduled, StateReleasing, StateDelivering:
		return true
	}
	return false
}

// GateState is the derived operating state of a gate.
type GateState string

const (
	GateClosed   GateState = "CLOSED"
	GateOpening  GateState = "OPENING"
	GateOpen     GateState = "OPEN"
	GateClosing  GateState = "CLOSING"
)

// Reservoir is the single water source at the upstream end of the canal DAG.
type Reservoir struct {
	ID              string `json:"id"`
	Capacity        int64  `json:"capacity"`         // L
	Storage         int64  `json:"storage"`          // L, current
	MinPool         int64  `json:"min_pool"`          // L
	MaxReleaseRate  int64  `json:"max_release_rate"` // L/s
	CurrentRelease  int64  `json:"current_release"`  // L/s, derived/authoritative snapshot
	Inflow          int64  `json:"inflow"`           // L/s, natural inflow
	LossRateBp      int64  `json:"loss_rate_bp"`     // bp/km reservoir surface loss (scaled)
	InitialStorage  int64  `json:"initial_storage"`  // L, authoritative baseline for recovery replay
}

// Reach is a directed segment of the canal network.
type Reach struct {
	ID        string `json:"id"`
	FromNode  string `json:"from_node"`
	ToNode    string `json:"to_node"`
	Length    int64  `json:"length"`    // m
	Capacity  int64  `json:"capacity"`  // L/s design capacity
	Velocity  int64  `json:"velocity"`  // mm/s
	SeepageBp int64  `json:"seepage_bp"` // bp/km
	EvapBp    int64  `json:"evap_bp"`   // bp/km
}

// Gate is an adjustable gate placed at a canal node.
type Gate struct {
	ID           string `json:"id"`
	NodeID       string `json:"node_id"`
	MaxOpening   int64  `json:"max_opening"`   // 0-100
	MinOpening   int64  `json:"min_opening"`  // 0-100
	RampRate     int64  `json:"ramp_rate"`     // %/s, max opening change per second
	DischargeCoef int64 `json:"discharge_coef"` // L/s at 100% opening
}

// Turnout is the point where water leaves a reach into a farm, tied to a water right.
type Turnout struct {
	ID           string `json:"id"`
	ReachID      string `json:"reach_id"`
	WaterRightID string `json:"water_right_id"`
}

// WaterRight is a prior-appropriation entitlement to a seasonal volume.
type WaterRight struct {
	ID          string `json:"id"`
	Holder      string `json:"holder"`
	Priority    int64  `json:"priority"`    // smaller = more senior
	SeasonalCap int64  `json:"seasonal_cap"` // L
	Used        int64  `json:"used"`        // L
	TurnoutID   string `json:"turnout_id"`
}

// DeliveryRequest is the scheduling subject.
type DeliveryRequest struct {
	ID             string `json:"id"`
	WaterRightID   string `json:"water_right_id"`
	RequestedFlow  int64  `json:"requested_flow"` // L/s
	Duration       int64  `json:"duration"`        // s
	WantStart      int64  `json:"want_start"`      // s, desired delivery start at turnout
	State          RequestState `json:"state"`
	ActualFlow     int64  `json:"actual_flow"`     // L/s, post-curtailment
	FulfillmentBp  int64  `json:"fulfillment_bp"`  // 0.01 units, 10000 = full
	ReleaseFlow    int64  `json:"release_flow"`    // L/s, upstream release incl. losses
	ArrivalAt      int64  `json:"arrival_at"`      // s, water reaches turnout
	ScheduledAt    int64  `json:"scheduled_at"`     // s, gate fully open command time (open_at)
	RampStart      int64  `json:"ramp_start"`      // s, gate begins ramping
	TravelTime     int64  `json:"travel_time"`      // s
	PathReaches    string `json:"path_reaches"`    // ordered comma-separated reach IDs
}

// GateSchedule is one gate's open/close plan for one request.
type GateSchedule struct {
	ID            string `json:"id"`
	RequestID     string `json:"request_id"`
	GateID        string `json:"gate_id"`
	OpenAt        int64  `json:"open_at"`         // s, fully open command
	CloseAt       int64  `json:"close_at"`        // s, begin closing
	TargetOpening int64  `json:"target_opening"` // 0-100
}

// DeliveryRecord is the settlement of a completed or curtailed request.
type DeliveryRecord struct {
	ID            string `json:"id"`
	RequestID     string `json:"request_id"`
	Delivered     int64  `json:"delivered"`       // L
	Losses        int64  `json:"losses"`          // L
	StartAt       int64  `json:"start_at"`       // s, arrival_at
	EndAt         int64  `json:"end_at"`          // s, may be 0 if still open
	FulfillmentBp int64  `json:"fulfillment_bp"`
}

// Event is an authoritative write, replayed by recovery.
type Event struct {
	Seq     int64  `json:"seq"`
	Type    string `json:"type"`
	Payload string `json:"payload"`
	At      int64  `json:"at"`
}

// QualityResult is the mass-balance outcome for a reach or reservoir step.
type QualityResult struct {
	Subject   string `json:"subject"`     // reach id or "reservoir"
	Inflow    int64  `json:"inflow"`      // L/s
	Outflow   int64  `json:"outflow"`     // L/s
	Loss      int64  `json:"loss"`        // L/s
	Delta     int64  `json:"delta"`       // L/s, inflow - outflow - loss
	Pass      bool   `json:"pass"`
}

// CurtailmentLine is one water right's curtailment outcome.
type CurtailmentLine struct {
	WaterRightID  string `json:"water_right_id"`
	Priority      int64  `json:"priority"`
	RequestedFlow int64  `json:"requested_flow"`
	ActualFlow    int64  `json:"actual_flow"`
	FulfillmentBp int64  `json:"fulfillment_bp"`
	Curtailed     bool   `json:"curtailed"`
}

// CurtailmentResult is the output of a shortage curtailment run.
type CurtailmentResult struct {
	AvailableFlow int64            `json:"available_flow"`
	TotalDemand   int64            `json:"total_demand"`
	Lines         []CurtailmentLine `json:"lines"`
}

// APIError is a typed error carrying a stable code for HTTP responses.
type APIError struct {
	Code    string
	Message string
	Status  int
}

func (e *APIError) Error() string { return e.Message }

// NewAPIError constructs a typed API error.
func NewAPIError(code, msg string, status int) *APIError {
	return &APIError{Code: code, Message: msg, Status: status}
}

// Common sentinel / codes.
var (
	ErrNotFound         = errors.New("not found")
	ErrStateConflict    = NewAPIError("state_conflict", "state transition not allowed", 409)
	ErrInvariant        = NewAPIError("invariant", "invariant violated", 422)
	ErrCapacity         = NewAPIError("capacity", "capacity exceeded", 422)
	ErrInsufficientQuota = NewAPIError("insufficient_quota", "water right quota insufficient", 422)
	ErrCycle            = NewAPIError("cycle", "canal network must be a DAG", 422)
	ErrNoPath           = NewAPIError("no_path", "no path from reservoir to turnout", 422)
	ErrTooLate          = NewAPIError("too_late", "cannot schedule ramp-up before now", 422)
	ErrBadValue         = NewAPIError("bad_value", "invalid value", 400)
)

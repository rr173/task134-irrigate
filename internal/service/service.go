// Package service is the orchestration layer: it validates inputs, drives the
// hydraulic / priority / gate computations, persists authoritative writes and
// derived state in a single transaction, and exposes the methods the HTTP
// handlers call. All scheduling mutations go through WithTx so capacity
// reservations and request state change atomically.
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"task134-irrigate/internal/canalnet"
	"task134-irrigate/internal/clock"
	"task134-irrigate/internal/idlib"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/store"
)

// Service holds the store, clock and a mutex that serialises scheduling runs.
// The single-connection DB already serialises writes, but the mutex keeps the
// in-memory network snapshot consistent within a run.
type Service struct {
	store *store.Store
	clock clock.Clock
	mu    sync.Mutex
}

// New constructs a Service.
func New(st *store.Store, clk clock.Clock) *Service {
	return &Service{store: st, clock: clk}
}

// ---------------- Reservoirs ----------------

// ReservoirInput is the create/update payload.
type ReservoirInput struct {
	Capacity       int64 `json:"capacity"`
	Storage        int64 `json:"storage"`
	MinPool        int64 `json:"min_pool"`
	MaxReleaseRate int64 `json:"max_release_rate"`
	Inflow         int64 `json:"inflow"`
	LossRateBp     int64 `json:"loss_rate_bp"`
}

// CreateReservoir validates and persists a reservoir.
func (s *Service) CreateReservoir(ctx context.Context, in ReservoirInput) (model.Reservoir, error) {
	if in.Capacity <= 0 {
		return model.Reservoir{}, model.ErrBadValue
	}
	if in.MinPool < 0 || in.MinPool > in.Capacity {
		return model.Reservoir{}, model.ErrBadValue
	}
	if in.Storage < in.MinPool || in.Storage > in.Capacity {
		return model.Reservoir{}, model.ErrBadValue
	}
	if in.MaxReleaseRate <= 0 {
		return model.Reservoir{}, model.ErrBadValue
	}
	if in.LossRateBp < 0 {
		return model.Reservoir{}, model.ErrBadValue
	}
	r := model.Reservoir{
		ID:             idlib.New("res"),
		Capacity:       in.Capacity,
		Storage:        in.Storage,
		MinPool:        in.MinPool,
		MaxReleaseRate: in.MaxReleaseRate,
		CurrentRelease: 0,
		Inflow:         in.Inflow,
		LossRateBp:     in.LossRateBp,
		InitialStorage: in.Storage,
	}
	err := s.store.WithTx(ctx, func(st *store.Store) error {
		if err := st.UpsertReservoir(ctx, r); err != nil {
			return err
		}
		return st.SetClock(ctx, s.clock.Now())
	})
	if err != nil {
		return model.Reservoir{}, err
	}
	s.appendEvent(ctx, "reservoir.create", r.ID)
	return r, nil
}

// ListReservoirs returns all reservoirs.
func (s *Service) ListReservoirs(ctx context.Context) ([]model.Reservoir, error) {
	return s.store.ListReservoirs(ctx)
}

// GetReservoir returns a reservoir by id.
func (s *Service) GetReservoir(ctx context.Context, id string) (model.Reservoir, error) {
	return s.store.GetReservoir(ctx, id)
}

// SetReservoirInflow adjusts the natural inflow rate.
func (s *Service) SetReservoirInflow(ctx context.Context, id string, inflow int64) (model.Reservoir, error) {
	if inflow < 0 {
		return model.Reservoir{}, model.ErrBadValue
	}
	r, err := s.store.GetReservoir(ctx, id)
	if err != nil {
		return model.Reservoir{}, err
	}
	r.Inflow = inflow
	if err := s.store.UpsertReservoir(ctx, r); err != nil {
		return model.Reservoir{}, err
	}
	s.appendEvent(ctx, "reservoir.inflow", id)
	return r, nil
}

// ---------------- Reaches ----------------

// ReachInput is the create payload.
type ReachInput struct {
	ID        string `json:"id"`
	FromNode  string `json:"from_node"`
	ToNode    string `json:"to_node"`
	Length    int64  `json:"length"`
	Capacity  int64  `json:"capacity"`
	Velocity  int64  `json:"velocity"`
	SeepageBp int64  `json:"seepage_bp"`
	EvapBp    int64  `json:"evap_bp"`
}

// AddReach validates a reach, appends it and rebuilds the network to reject
// cycles. The head reach must start at canalnet.ReservoirOutletNode.
func (s *Service) AddReach(ctx context.Context, in ReachInput) (model.Reach, error) {
	if in.FromNode == "" || in.ToNode == "" {
		return model.Reach{}, model.ErrBadValue
	}
	if in.Length <= 0 || in.Capacity <= 0 || in.Velocity <= 0 {
		return model.Reach{}, model.ErrBadValue
	}
	if in.SeepageBp < 0 || in.EvapBp < 0 {
		return model.Reach{}, model.ErrBadValue
	}
	if in.ID == "" {
		in.ID = idlib.New("rch")
	}
	r := model.Reach{
		ID: in.ID, FromNode: in.FromNode, ToNode: in.ToNode,
		Length: in.Length, Capacity: in.Capacity, Velocity: in.Velocity,
		SeepageBp: in.SeepageBp, EvapBp: in.EvapBp,
	}
	// Insert, then rebuild network to detect a cycle; roll back on failure.
	err := s.store.WithTx(ctx, func(st *store.Store) error {
		if err := st.InsertReach(ctx, r); err != nil {
			return err
		}
		reaches, err := st.ListReaches(ctx)
		if err != nil {
			return err
		}
		if _, err := canalnet.Build(reaches); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return model.Reach{}, err
	}
	s.appendEvent(ctx, "reach.create", r.ID)
	return r, nil
}

// ListReaches returns all reaches.
func (s *Service) ListReaches(ctx context.Context) ([]model.Reach, error) {
	return s.store.ListReaches(ctx)
}

// ---------------- Gates ----------------

// GateInput is the create payload.
type GateInput struct {
	NodeID        string `json:"node_id"`
	MaxOpening    int64  `json:"max_opening"`
	MinOpening    int64  `json:"min_opening"`
	RampRate      int64  `json:"ramp_rate"`
	DischargeCoef int64  `json:"discharge_coef"`
}

// AddGate validates and persists a gate.
func (s *Service) AddGate(ctx context.Context, in GateInput) (model.Gate, error) {
	if in.NodeID == "" {
		return model.Gate{}, model.ErrBadValue
	}
	if in.MaxOpening <= 0 || in.MaxOpening > 100 {
		return model.Gate{}, model.ErrBadValue
	}
	if in.MinOpening < 0 || in.MinOpening >= in.MaxOpening {
		return model.Gate{}, model.ErrBadValue
	}
	if in.RampRate <= 0 {
		return model.Gate{}, model.ErrBadValue
	}
	if in.DischargeCoef <= 0 {
		return model.Gate{}, model.ErrBadValue
	}
	g := model.Gate{
		ID: idlib.New("gte"), NodeID: in.NodeID,
		MaxOpening: in.MaxOpening, MinOpening: in.MinOpening,
		RampRate: in.RampRate, DischargeCoef: in.DischargeCoef,
	}
	if err := s.store.InsertGate(ctx, g); err != nil {
		return model.Gate{}, err
	}
	s.appendEvent(ctx, "gate.create", g.ID)
	return g, nil
}

// ListGates returns all gates.
func (s *Service) ListGates(ctx context.Context) ([]model.Gate, error) {
	return s.store.ListGates(ctx)
}

// GetGate returns a gate by id.
func (s *Service) GetGate(ctx context.Context, id string) (model.Gate, error) {
	return s.store.GetGate(ctx, id)
}

// ---------------- Turnouts ----------------

// TurnoutInput is the create payload.
type TurnoutInput struct {
	ReachID string `json:"reach_id"`
}

// AddTurnout creates a turnout on a reach.
func (s *Service) AddTurnout(ctx context.Context, in TurnoutInput) (model.Turnout, error) {
	if in.ReachID == "" {
		return model.Turnout{}, model.ErrBadValue
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return model.Turnout{}, err
	}
	found := false
	for _, r := range reaches {
		if r.ID == in.ReachID {
			found = true
			break
		}
	}
	if !found {
		return model.Turnout{}, fmt.Errorf("%w: reach %s", model.ErrNotFound, in.ReachID)
	}
	t := model.Turnout{ID: idlib.New("tnt"), ReachID: in.ReachID}
	if err := s.store.InsertTurnout(ctx, t); err != nil {
		return model.Turnout{}, err
	}
	s.appendEvent(ctx, "turnout.create", t.ID)
	return t, nil
}

// ListTurnouts returns all turnouts.
func (s *Service) ListTurnouts(ctx context.Context) ([]model.Turnout, error) {
	return s.store.ListTurnouts(ctx)
}

// ---------------- Water rights ----------------

// WaterRightInput is the create payload.
type WaterRightInput struct {
	Holder      string `json:"holder"`
	Priority    int64  `json:"priority"`
	SeasonalCap int64  `json:"seasonal_cap"`
	TurnoutID   string `json:"turnout_id"`
}

// RegisterWaterRight validates and persists a water right, linking it to its
// turnout.
func (s *Service) RegisterWaterRight(ctx context.Context, in WaterRightInput) (model.WaterRight, error) {
	if in.Holder == "" {
		return model.WaterRight{}, model.ErrBadValue
	}
	if in.Priority <= 0 {
		return model.WaterRight{}, model.ErrBadValue
	}
	if in.SeasonalCap <= 0 {
		return model.WaterRight{}, model.ErrBadValue
	}
	if _, err := s.store.GetTurnout(ctx, in.TurnoutID); err != nil {
		return model.WaterRight{}, fmt.Errorf("%w: turnout %s", model.ErrNotFound, in.TurnoutID)
	}
	w := model.WaterRight{
		ID: idlib.New("wr"), Holder: in.Holder, Priority: in.Priority,
		SeasonalCap: in.SeasonalCap, Used: 0, TurnoutID: in.TurnoutID,
	}
	if err := s.store.InsertWaterRight(ctx, w); err != nil {
		return model.WaterRight{}, err
	}
	s.appendEvent(ctx, "waterright.create", w.ID)
	return w, nil
}

// ListWaterRights returns all rights, senior first.
func (s *Service) ListWaterRights(ctx context.Context) ([]model.WaterRight, error) {
	return s.store.ListWaterRights(ctx)
}

// GetWaterRight returns a right by id.
func (s *Service) GetWaterRight(ctx context.Context, id string) (model.WaterRight, error) {
	return s.store.GetWaterRight(ctx, id)
}

// ---------------- helpers ----------------

// appendEvent is best-effort: event persistence must not mask the main result.
func (s *Service) appendEvent(ctx context.Context, typ, subject string) {
	enc, _ := json.Marshal(map[string]string{"id": subject})
	_ = s.store.AppendEvent(ctx, model.Event{Type: typ, Payload: string(enc), At: s.clock.Now()})
}

// buildNetwork loads reaches and constructs the canal DAG.
func (s *Service) buildNetwork(ctx context.Context) (*canalnet.Network, []model.Reach, error) {
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return nil, nil, err
	}
	net, err := canalnet.Build(reaches)
	if err != nil {
		return nil, nil, err
	}
	return net, reaches, nil
}

// gatesByNode indexes gates by their node id.
func gatesByNode(gates []model.Gate) map[string][]model.Gate {
	m := map[string][]model.Gate{}
	for _, g := range gates {
		m[g.NodeID] = append(m[g.NodeID], g)
	}
	return m
}

// joinPath serialises a reach path to the comma-separated column form.
func joinPath(ids []string) string { return strings.Join(ids, ",") }

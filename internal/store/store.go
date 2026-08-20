// Package store is the SQLite persistence layer. It owns the schema, the
// DBTX abstraction (so the same query methods work against *sql.DB and a live
// transaction) and the CRUD methods for the authoritative and derived tables.
//
// The connection pool is pinned to a single open connection
// (SetMaxOpenConns(1)) so that a transaction sees its own writes; methods that
// read inside a transaction MUST accept the DBTX (the tx) rather than the store
// DB, otherwise they would block on the single connection.
package store

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, CGO_ENABLED=0

	"task134-irrigate/internal/model"
)

// DBTX is the minimal database surface the query methods need. Both *sql.DB
// and *sql.Tx satisfy it.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Store wraps a DBTX and exposes per-entity query methods.
type Store struct {
	db DBTX
}

// New opens a SQLite database at path and applies the schema.
func New(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return &Store{db: db}, nil
}

// NewFromDB wraps an existing *sql.DB without re-applying the schema (for tests
// that share one in-memory DB across subtests).
func NewFromDB(db *sql.DB) *Store {
	db.SetMaxOpenConns(1)
	return &Store{db: db}
}

// DB returns the underlying *sql.DB for Close/health checks.
func (s *Store) DB() *sql.DB {
	if db, ok := s.db.(*sql.DB); ok {
		return db
	}
	return nil
}

// WithTx runs fn inside a transaction. fn receives a *Store bound to the tx so
// its reads see the tx's uncommitted writes. A non-nil error rolls back.
func (s *Store) WithTx(ctx context.Context, fn func(*Store) error) error {
	db, ok := s.db.(*sql.DB)
	if !ok {
		return fmt.Errorf("WithTx requires *sql.DB backing store")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	txs := &Store{db: tx}
	if err := fn(txs); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	if db, ok := s.db.(*sql.DB); ok {
		return db.Close()
	}
	return nil
}

const schema = `
CREATE TABLE IF NOT EXISTS reservoirs (
  id TEXT PRIMARY KEY,
  capacity INTEGER NOT NULL,
  storage INTEGER NOT NULL,
  min_pool INTEGER NOT NULL,
  max_release_rate INTEGER NOT NULL,
  current_release INTEGER NOT NULL,
  inflow INTEGER NOT NULL,
  loss_rate_bp INTEGER NOT NULL,
  initial_storage INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS reaches (
  id TEXT PRIMARY KEY,
  from_node TEXT NOT NULL,
  to_node TEXT NOT NULL,
  length INTEGER NOT NULL,
  capacity INTEGER NOT NULL,
  velocity INTEGER NOT NULL,
  seepage_bp INTEGER NOT NULL,
  evap_bp INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS gates (
  id TEXT PRIMARY KEY,
  node_id TEXT NOT NULL,
  max_opening INTEGER NOT NULL,
  min_opening INTEGER NOT NULL,
  ramp_rate INTEGER NOT NULL,
  discharge_coef INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS turnouts (
  id TEXT PRIMARY KEY,
  reach_id TEXT NOT NULL,
  water_right_id TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS water_rights (
  id TEXT PRIMARY KEY,
  holder TEXT NOT NULL,
  priority INTEGER NOT NULL,
  seasonal_cap INTEGER NOT NULL,
  used INTEGER NOT NULL,
  turnout_id TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS delivery_requests (
  id TEXT PRIMARY KEY,
  water_right_id TEXT NOT NULL,
  requested_flow INTEGER NOT NULL,
  duration INTEGER NOT NULL,
  want_start INTEGER NOT NULL,
  state TEXT NOT NULL,
  actual_flow INTEGER NOT NULL,
  fulfillment_bp INTEGER NOT NULL,
  release_flow INTEGER NOT NULL,
  arrival_at INTEGER NOT NULL,
  scheduled_at INTEGER NOT NULL,
  ramp_start INTEGER NOT NULL,
  travel_time INTEGER NOT NULL,
  path_reaches TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS gate_schedules (
  id TEXT PRIMARY KEY,
  request_id TEXT NOT NULL,
  gate_id TEXT NOT NULL,
  open_at INTEGER NOT NULL,
  close_at INTEGER NOT NULL,
  target_opening INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS delivery_records (
  id TEXT PRIMARY KEY,
  request_id TEXT NOT NULL,
  delivered INTEGER NOT NULL,
  losses INTEGER NOT NULL,
  start_at INTEGER NOT NULL,
  end_at INTEGER NOT NULL,
  fulfillment_bp INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  type TEXT NOT NULL,
  payload TEXT NOT NULL,
  at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS clock_state (
  k TEXT PRIMARY KEY,
  v INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_reaches_from ON reaches(from_node);
CREATE INDEX IF NOT EXISTS idx_schedules_gate ON gate_schedules(gate_id);
CREATE INDEX IF NOT EXISTS idx_schedules_req ON gate_schedules(request_id);
CREATE INDEX IF NOT EXISTS idx_requests_state ON delivery_requests(state);
`

// ---------------- Reservoirs ----------------

// UpsertReservoir inserts or replaces a reservoir row.
func (s *Store) UpsertReservoir(ctx context.Context, r model.Reservoir) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO reservoirs
(id,capacity,storage,min_pool,max_release_rate,current_release,inflow,loss_rate_bp,initial_storage)
VALUES (?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET capacity=excluded.capacity,storage=excluded.storage,min_pool=excluded.min_pool,
max_release_rate=excluded.max_release_rate,current_release=excluded.current_release,inflow=excluded.inflow,
loss_rate_bp=excluded.loss_rate_bp,initial_storage=excluded.initial_storage`,
		r.ID, r.Capacity, r.Storage, r.MinPool, r.MaxReleaseRate, r.CurrentRelease, r.Inflow, r.LossRateBp, r.InitialStorage)
	return err
}

// GetReservoir loads a reservoir by id.
func (s *Store) GetReservoir(ctx context.Context, id string) (model.Reservoir, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,capacity,storage,min_pool,max_release_rate,current_release,inflow,loss_rate_bp,initial_storage FROM reservoirs WHERE id=?`, id)
	var r model.Reservoir
	err := row.Scan(&r.ID, &r.Capacity, &r.Storage, &r.MinPool, &r.MaxReleaseRate, &r.CurrentRelease, &r.Inflow, &r.LossRateBp, &r.InitialStorage)
	if err != nil {
		if err == sql.ErrNoRows {
			return r, model.ErrNotFound
		}
		return r, err
	}
	return r, nil
}

// ListReservoirs returns all reservoirs.
func (s *Store) ListReservoirs(ctx context.Context) ([]model.Reservoir, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,capacity,storage,min_pool,max_release_rate,current_release,inflow,loss_rate_bp,initial_storage FROM reservoirs ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Reservoir
	for rows.Next() {
		var r model.Reservoir
		if err := rows.Scan(&r.ID, &r.Capacity, &r.Storage, &r.MinPool, &r.MaxReleaseRate, &r.CurrentRelease, &r.Inflow, &r.LossRateBp, &r.InitialStorage); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------- Reaches ----------------

// InsertReach adds a reach.
func (s *Store) InsertReach(ctx context.Context, r model.Reach) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO reaches (id,from_node,to_node,length,capacity,velocity,seepage_bp,evap_bp) VALUES (?,?,?,?,?,?,?,?)`,
		r.ID, r.FromNode, r.ToNode, r.Length, r.Capacity, r.Velocity, r.SeepageBp, r.EvapBp)
	return err
}

// ListReaches returns all reaches.
func (s *Store) ListReaches(ctx context.Context) ([]model.Reach, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,from_node,to_node,length,capacity,velocity,seepage_bp,evap_bp FROM reaches ORDER BY from_node, to_node`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Reach
	for rows.Next() {
		var r model.Reach
		if err := rows.Scan(&r.ID, &r.FromNode, &r.ToNode, &r.Length, &r.Capacity, &r.Velocity, &r.SeepageBp, &r.EvapBp); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------------- Gates ----------------

// InsertGate adds a gate.
func (s *Store) InsertGate(ctx context.Context, g model.Gate) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO gates (id,node_id,max_opening,min_opening,ramp_rate,discharge_coef) VALUES (?,?,?,?,?,?)`,
		g.ID, g.NodeID, g.MaxOpening, g.MinOpening, g.RampRate, g.DischargeCoef)
	return err
}

// ListGates returns all gates.
func (s *Store) ListGates(ctx context.Context) ([]model.Gate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,node_id,max_opening,min_opening,ramp_rate,discharge_coef FROM gates ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Gate
	for rows.Next() {
		var g model.Gate
		if err := rows.Scan(&g.ID, &g.NodeID, &g.MaxOpening, &g.MinOpening, &g.RampRate, &g.DischargeCoef); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// GetGate returns a gate by id.
func (s *Store) GetGate(ctx context.Context, id string) (model.Gate, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,node_id,max_opening,min_opening,ramp_rate,discharge_coef FROM gates WHERE id=?`, id)
	var g model.Gate
	err := row.Scan(&g.ID, &g.NodeID, &g.MaxOpening, &g.MinOpening, &g.RampRate, &g.DischargeCoef)
	if err != nil {
		if err == sql.ErrNoRows {
			return g, model.ErrNotFound
		}
		return g, err
	}
	return g, nil
}

// ---------------- Turnouts ----------------

// InsertTurnout adds a turnout.
func (s *Store) InsertTurnout(ctx context.Context, t model.Turnout) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO turnouts (id,reach_id,water_right_id) VALUES (?,?,?)`, t.ID, t.ReachID, t.WaterRightID)
	return err
}

// ListTurnouts returns all turnouts.
func (s *Store) ListTurnouts(ctx context.Context) ([]model.Turnout, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,reach_id,water_right_id FROM turnouts ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Turnout
	for rows.Next() {
		var t model.Turnout
		if err := rows.Scan(&t.ID, &t.ReachID, &t.WaterRightID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTurnout returns a turnout by id.
func (s *Store) GetTurnout(ctx context.Context, id string) (model.Turnout, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,reach_id,water_right_id FROM turnouts WHERE id=?`, id)
	var t model.Turnout
	err := row.Scan(&t.ID, &t.ReachID, &t.WaterRightID)
	if err != nil {
		if err == sql.ErrNoRows {
			return t, model.ErrNotFound
		}
		return t, err
	}
	return t, nil
}

// ---------------- Water rights ----------------

// InsertWaterRight adds a water right.
func (s *Store) InsertWaterRight(ctx context.Context, w model.WaterRight) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO water_rights (id,holder,priority,seasonal_cap,used,turnout_id) VALUES (?,?,?,?,?,?)`,
		w.ID, w.Holder, w.Priority, w.SeasonalCap, w.Used, w.TurnoutID)
	return err
}

// GetWaterRight returns a water right by id.
func (s *Store) GetWaterRight(ctx context.Context, id string) (model.WaterRight, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,holder,priority,seasonal_cap,used,turnout_id FROM water_rights WHERE id=?`, id)
	var w model.WaterRight
	err := row.Scan(&w.ID, &w.Holder, &w.Priority, &w.SeasonalCap, &w.Used, &w.TurnoutID)
	if err != nil {
		if err == sql.ErrNoRows {
			return w, model.ErrNotFound
		}
		return w, err
	}
	return w, nil
}

// ListWaterRights returns all water rights, ordered by priority (senior first).
func (s *Store) ListWaterRights(ctx context.Context) ([]model.WaterRight, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,holder,priority,seasonal_cap,used,turnout_id FROM water_rights ORDER BY priority ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.WaterRight
	for rows.Next() {
		var w model.WaterRight
		if err := rows.Scan(&w.ID, &w.Holder, &w.Priority, &w.SeasonalCap, &w.Used, &w.TurnoutID); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// AddUsed increments a water right's used counter by delta (may be negative for
// corrections). Used inside the completion transaction.
func (s *Store) AddUsed(ctx context.Context, id string, delta int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE water_rights SET used = used + ? WHERE id = ?`, delta, id)
	return err
}

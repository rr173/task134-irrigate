package store

import (
	"context"
	"database/sql"
	"strings"

	"task134-irrigate/internal/model"
)

// ---------------- Delivery requests ----------------

// InsertDeliveryRequest persists a request.
func (s *Store) InsertDeliveryRequest(ctx context.Context, r model.DeliveryRequest) error {
	const cols = "id,water_right_id,requested_flow,duration,want_start,state,actual_flow,fulfillment_bp,release_flow,arrival_at,scheduled_at,ramp_start,travel_time,path_reaches"
	const q = `INSERT INTO delivery_requests (` + cols + `) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`
	_, err := s.db.ExecContext(ctx, q,
		r.ID, r.WaterRightID, r.RequestedFlow, r.Duration, r.WantStart, string(r.State),
		r.ActualFlow, r.FulfillmentBp, r.ReleaseFlow, r.ArrivalAt, r.ScheduledAt, r.RampStart, r.TravelTime, r.PathReaches)
	return err
}

// UpdateDeliveryRequest replaces all mutable fields of a request (state and the
// derived scheduling fields).
func (s *Store) UpdateDeliveryRequest(ctx context.Context, r model.DeliveryRequest) error {
	const q = `UPDATE delivery_requests SET
water_right_id=?,requested_flow=?,duration=?,want_start=?,state=?,actual_flow=?,fulfillment_bp=?,
release_flow=?,arrival_at=?,scheduled_at=?,ramp_start=?,travel_time=?,path_reaches=? WHERE id=?`
	_, err := s.db.ExecContext(ctx, q,
		r.WaterRightID, r.RequestedFlow, r.Duration, r.WantStart, string(r.State),
		r.ActualFlow, r.FulfillmentBp, r.ReleaseFlow, r.ArrivalAt, r.ScheduledAt, r.RampStart, r.TravelTime, r.PathReaches, r.ID)
	return err
}

// SetRequestState updates only the state of a request.
func (s *Store) SetRequestState(ctx context.Context, id string, state model.RequestState) error {
	_, err := s.db.ExecContext(ctx, `UPDATE delivery_requests SET state=? WHERE id=?`, string(state), id)
	return err
}

// GetDeliveryRequest loads a request by id.
func (s *Store) GetDeliveryRequest(ctx context.Context, id string) (model.DeliveryRequest, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,water_right_id,requested_flow,duration,want_start,state,actual_flow,fulfillment_bp,release_flow,arrival_at,scheduled_at,ramp_start,travel_time,path_reaches FROM delivery_requests WHERE id=?`, id)
	return scanRequest(row)
}

// ListDeliveryRequests returns all requests ordered by want_start.
func (s *Store) ListDeliveryRequests(ctx context.Context) ([]model.DeliveryRequest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,water_right_id,requested_flow,duration,want_start,state,actual_flow,fulfillment_bp,release_flow,arrival_at,scheduled_at,ramp_start,travel_time,path_reaches FROM delivery_requests ORDER BY want_start, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DeliveryRequest
	for rows.Next() {
		r, err := scanRequestRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListActiveRequests returns requests whose state is scheduled/releasing/delivering.
func (s *Store) ListActiveRequests(ctx context.Context) ([]model.DeliveryRequest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,water_right_id,requested_flow,duration,want_start,state,actual_flow,fulfillment_bp,release_flow,arrival_at,scheduled_at,ramp_start,travel_time,path_reaches FROM delivery_requests WHERE state IN ('SCHEDULED','RELEASING','DELIVERING') ORDER BY want_start, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DeliveryRequest
	for rows.Next() {
		r, err := scanRequestRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRequestsForCurtailment returns active requests joined to water-right
// priority for a shortage window. We fetch active requests then resolve the
// priority via the water_rights table in the service layer to avoid a complex
// join across the tx boundary.
func (s *Store) ListRequestsForCurtailment(ctx context.Context) ([]model.DeliveryRequest, error) {
	return s.ListActiveRequests(ctx)
}

func scanRequest(row *sql.Row) (model.DeliveryRequest, error) {
	var r model.DeliveryRequest
	var state string
	err := row.Scan(&r.ID, &r.WaterRightID, &r.RequestedFlow, &r.Duration, &r.WantStart, &state,
		&r.ActualFlow, &r.FulfillmentBp, &r.ReleaseFlow, &r.ArrivalAt, &r.ScheduledAt, &r.RampStart, &r.TravelTime, &r.PathReaches)
	if err != nil {
		if err == sql.ErrNoRows {
			return r, model.ErrNotFound
		}
		return r, err
	}
	r.State = model.RequestState(state)
	return r, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanRequestRow(rows *sql.Rows) (model.DeliveryRequest, error) {
	var r model.DeliveryRequest
	var state string
	err := rows.Scan(&r.ID, &r.WaterRightID, &r.RequestedFlow, &r.Duration, &r.WantStart, &state,
		&r.ActualFlow, &r.FulfillmentBp, &r.ReleaseFlow, &r.ArrivalAt, &r.ScheduledAt, &r.RampStart, &r.TravelTime, &r.PathReaches)
	if err != nil {
		return r, err
	}
	r.State = model.RequestState(state)
	return r, nil
}

// PathReachIDs splits the comma-separated path column back into a slice.
func PathReachIDs(pathReaches string) []string {
	if pathReaches == "" {
		return nil
	}
	parts := strings.Split(pathReaches, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ---------------- Gate schedules ----------------

// InsertGateSchedule persists a gate schedule row.
func (s *Store) InsertGateSchedule(ctx context.Context, gs model.GateSchedule) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO gate_schedules (id,request_id,gate_id,open_at,close_at,target_opening) VALUES (?,?,?,?,?,?)`,
		gs.ID, gs.RequestID, gs.GateID, gs.OpenAt, gs.CloseAt, gs.TargetOpening)
	return err
}

// UpdateGateSchedule changes the derived opening target while preserving the
// request window and gate identity.
func (s *Store) UpdateGateSchedule(ctx context.Context, gs model.GateSchedule) error {
	_, err := s.db.ExecContext(ctx, `UPDATE gate_schedules SET open_at=?,close_at=?,target_opening=? WHERE id=?`,
		gs.OpenAt, gs.CloseAt, gs.TargetOpening, gs.ID)
	return err
}

// ListGateSchedules returns all schedules, optionally filtered by gate or request.
func (s *Store) ListGateSchedules(ctx context.Context, gateID, requestID string) ([]model.GateSchedule, error) {
	q := `SELECT id,request_id,gate_id,open_at,close_at,target_opening FROM gate_schedules`
	var (
		args  []any
		where []string
	)
	if gateID != "" {
		where = append(where, "gate_id=?")
		args = append(args, gateID)
	}
	if requestID != "" {
		where = append(where, "request_id=?")
		args = append(args, requestID)
	}
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY open_at, id"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.GateSchedule
	for rows.Next() {
		var gs model.GateSchedule
		if err := rows.Scan(&gs.ID, &gs.RequestID, &gs.GateID, &gs.OpenAt, &gs.CloseAt, &gs.TargetOpening); err != nil {
			return nil, err
		}
		out = append(out, gs)
	}
	return out, rows.Err()
}

// DeleteGateSchedulesForRequest removes all schedules belonging to a request
// (used on cancel/curtail rollback).
func (s *Store) DeleteGateSchedulesForRequest(ctx context.Context, requestID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM gate_schedules WHERE request_id=?`, requestID)
	return err
}

// ---------------- Delivery records ----------------

// UpsertDeliveryRecord inserts or updates a delivery record by id.
func (s *Store) UpsertDeliveryRecord(ctx context.Context, rec model.DeliveryRecord) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO delivery_records
(id,request_id,delivered,losses,start_at,end_at,fulfillment_bp)
VALUES (?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET delivered=excluded.delivered,losses=excluded.losses,
start_at=excluded.start_at,end_at=excluded.end_at,fulfillment_bp=excluded.fulfillment_bp`,
		rec.ID, rec.RequestID, rec.Delivered, rec.Losses, rec.StartAt, rec.EndAt, rec.FulfillmentBp)
	return err
}

// GetDeliveryRecord loads the record for a request (one row per request).
func (s *Store) GetDeliveryRecord(ctx context.Context, requestID string) (model.DeliveryRecord, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,request_id,delivered,losses,start_at,end_at,fulfillment_bp FROM delivery_records WHERE request_id=?`, requestID)
	var rec model.DeliveryRecord
	err := row.Scan(&rec.ID, &rec.RequestID, &rec.Delivered, &rec.Losses, &rec.StartAt, &rec.EndAt, &rec.FulfillmentBp)
	if err != nil {
		if err == sql.ErrNoRows {
			return rec, model.ErrNotFound
		}
		return rec, err
	}
	return rec, nil
}

// ListDeliveryRecords returns all records.
func (s *Store) ListDeliveryRecords(ctx context.Context) ([]model.DeliveryRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,request_id,delivered,losses,start_at,end_at,fulfillment_bp FROM delivery_records ORDER BY start_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.DeliveryRecord
	for rows.Next() {
		var rec model.DeliveryRecord
		if err := rows.Scan(&rec.ID, &rec.RequestID, &rec.Delivered, &rec.Losses, &rec.StartAt, &rec.EndAt, &rec.FulfillmentBp); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// ---------------- Events & clock ----------------

// AppendEvent records an authoritative write.
func (s *Store) AppendEvent(ctx context.Context, e model.Event) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO events (type,payload,at) VALUES (?,?,?)`, e.Type, e.Payload, e.At)
	return err
}

// ListEvents returns all events in sequence order.
func (s *Store) ListEvents(ctx context.Context) ([]model.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq,type,payload,at FROM events ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Event
	for rows.Next() {
		var e model.Event
		if err := rows.Scan(&e.Seq, &e.Type, &e.Payload, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetClock persists the simulation clock.
func (s *Store) SetClock(ctx context.Context, t int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO clock_state (k,v) VALUES ('now',?)
	ON CONFLICT(k) DO UPDATE SET v=excluded.v`, t)
	return err
}

// GetClock returns the persisted simulation clock, or 0 if unset.
func (s *Store) GetClock(ctx context.Context) (int64, error) {
	row := s.db.QueryRowContext(ctx, `SELECT v FROM clock_state WHERE k='now'`)
	var t int64
	err := row.Scan(&t)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return t, err
}

// SetReservoirStorage updates the storage snapshot column (used after a clock
// step to persist the new storage).
func (s *Store) SetReservoirStorage(ctx context.Context, id string, storage, currentRelease int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE reservoirs SET storage=?, current_release=? WHERE id=?`, storage, currentRelease, id)
	return err
}

// Frontend for the irrigation scheduling engine. Native JS, no build step.
// Talks to the Go API; covers a real read/write flow: build reservoir ->
// canal network -> gate -> turnout -> water right -> submit request ->
// see schedule + reach flows; advance clock; run curtailment; reconcile.

const api = (path, opts = {}) =>
  fetch(path, { headers: { "Content-Type": "application/json" }, ...opts }).then(async (r) => {
    const txt = await r.text();
    let data = null;
    try { data = txt ? JSON.parse(txt) : null; } catch { data = txt; }
    if (!r.ok) throw { status: r.status, data };
    return data;
  });

const $ = (id) => document.getElementById(id);
const show = (id, v) => { $(id).textContent = typeof v === "string" ? v : JSON.stringify(v, null, 2); };
const err = (id, e) => {
  const msg = e && e.data ? (e.data.error || JSON.stringify(e.data)) : String(e);
  $(id).textContent = "✗ " + (e && e.status ? `[${e.status}] ` : "") + msg;
};
const body = (o) => JSON.stringify(o);

async function refreshClock() {
  try {
    const c = await api("/clock");
    $("clockBadge").textContent = "时钟: " + c.now + "s";
    if (!$("reqStart").value) $("reqStart").value = (c.now + 1000);
  } catch (e) { $("clockBadge").textContent = "时钟: 不可用"; }
}

$("btnRes").onclick = async () => {
  const o = {
    capacity: +$("cap").value, storage: +$("storage").value, min_pool: +$("minpool").value,
    max_release_rate: +$("maxrel").value, inflow: +$("inflow").value, loss_rate_bp: +$("lossbp").value,
  };
  try { show("resOut", await api("/reservoirs", { method: "POST", body: body(o) })); refreshClock(); }
  catch (e) { err("resOut", e); }
};

$("btnReach").onclick = async () => {
  const o = {
    id: $("rchId").value || undefined, from_node: $("fromN").value, to_node: $("toN").value,
    length: +$("len").value, capacity: +$("cap2").value, velocity: +$("vel").value,
    seepage_bp: +$("seep").value, evap_bp: +$("evap").value,
  };
  try { show("netOut", await api("/reaches", { method: "POST", body: body(o) })); }
  catch (e) { err("netOut", e); }
};

$("btnNet").onclick = async () => {
  try { show("netOut", await api("/reaches")); } catch (e) { err("netOut", e); }
};

$("btnGate").onclick = async () => {
  const o = {
    node_id: $("gNode").value, max_opening: +$("gMax").value, min_opening: +$("gMin").value,
    ramp_rate: +$("gRamp").value, discharge_coef: +$("gCoef").value,
  };
  try { show("netOut", await api("/gates", { method: "POST", body: body(o) })); }
  catch (e) { err("netOut", e); }
};

$("btnTurn").onclick = async () => {
  try { show("netOut", await api("/turnouts", { method: "POST", body: body({ reach_id: $("tReach").value }) })); }
  catch (e) { err("netOut", e); }
};

$("btnWR").onclick = async () => {
  const o = {
    holder: $("wrHolder").value, priority: +$("wrPrio").value,
    seasonal_cap: +$("wrCap").value, turnout_id: $("wrTurn").value,
  };
  try { show("netOut", await api("/water-rights", { method: "POST", body: body(o) })); }
  catch (e) { err("netOut", e); }
};

$("btnReq").onclick = async () => {
  const o = {
    water_right_id: $("reqWR").value, requested_flow: +$("reqFlow").value,
    duration: +$("reqDur").value, want_start: +$("reqStart").value,
  };
  try { show("reqOut", await api("/delivery-requests", { method: "POST", body: body(o) })); }
  catch (e) { err("reqOut", e); }
};

$("btnAdv").onclick = async () => {
  try {
    const r = await api("/clock/advance", { method: "POST", body: body({ dt: +$("advDt").value }) });
    show("advOut", r); refreshClock();
  } catch (e) { err("advOut", e); }
};

$("btnCut").onclick = async () => {
  try { show("advOut", await api("/curtailment/run", { method: "POST", body: body({ available_flow: +$("cutAvail").value }) })); }
  catch (e) { err("advOut", e); }
};

$("btnRecon").onclick = async () => {
  try { show("advOut", await api("/reconcile", { method: "POST", body: "{}" })); }
  catch (e) { err("advOut", e); }
};

$("btnFlow").onclick = async () => {
  try { show("flowOut", await api("/reports/reach-flows")); }
  catch (e) { err("flowOut", e); }
};

refreshClock();

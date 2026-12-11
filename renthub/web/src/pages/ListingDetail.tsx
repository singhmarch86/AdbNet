import { useEffect, useMemo, useState } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { api, money, type Listing } from "../api";
import { useAuth } from "../auth";

const SERVICE_FEE_RATE = 0.1;

export default function ListingDetail() {
  const { id } = useParams();
  const nav = useNavigate();
  const { user } = useAuth();
  const [listing, setListing] = useState<Listing | null>(null);
  const [booked, setBooked] = useState<{ startDate: string; endDate: string }[]>([]);
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [err, setErr] = useState("");
  const [ok, setOk] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!id) return;
    api.listing(id).then(setListing).catch(() => setErr("Listing not found"));
    api.availability(id).then((r) => setBooked(r.booked)).catch(() => {});
  }, [id]);

  const days = useMemo(() => {
    if (!start || !end) return 0;
    const d = (new Date(end).getTime() - new Date(start).getTime()) / 86400000;
    return d > 0 ? Math.round(d) : 0;
  }, [start, end]);

  const total = listing ? listing.pricePerDay * days : 0;
  const fee = Math.round(total * SERVICE_FEE_RATE);
  const today = new Date().toISOString().slice(0, 10);

  const submit = async () => {
    setErr("");
    setOk("");
    if (!user) return nav("/login");
    if (days < 1) return setErr("Pick a valid date range.");
    setBusy(true);
    try {
      await api.book(listing!.id, start, end);
      setOk("Booked! 🎉 See it under My Trips.");
      api.availability(listing!.id).then((r) => setBooked(r.booked));
      setStart("");
      setEnd("");
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (err && !listing) return <div className="container page empty">{err}</div>;
  if (!listing) return <div className="container page">Loading…</div>;

  const img = listing.images?.[0] || "https://images.unsplash.com/photo-1494976388531-d1058494cdd8?w=1200";
  const attrs = Object.entries(listing.attributes || {});
  const isOwn = user?.id === listing.hostId;

  return (
    <div className="container page">
      <div className="detail">
        <div>
          <div className="gallery">
            <img src={img} alt={listing.title} />
          </div>
          <div className="spread" style={{ marginTop: 18 }}>
            <div>
              <h1 style={{ margin: "0 0 4px", letterSpacing: "-0.02em" }}>{listing.title}</h1>
              <div className="muted">
                📍 {listing.city} · <span style={{ textTransform: "capitalize" }}>{listing.category}</span>
                {listing.rating > 0 && <> · ★ {listing.rating.toFixed(1)}</>}
              </div>
            </div>
          </div>

          {attrs.length > 0 && (
            <div className="specs">
              {attrs.map(([k, v]) => (
                <div className="spec" key={k}>
                  <div className="k">{k.replace(/([A-Z])/g, " $1")}</div>
                  <div className="v">{String(v)}</div>
                </div>
              ))}
            </div>
          )}

          <h3 className="section-title" style={{ fontSize: 18 }}>About this rental</h3>
          <p className="muted" style={{ lineHeight: 1.6 }}>{listing.description || "No description provided."}</p>

          <div className="panel" style={{ marginTop: 18 }}>
            <div className="row">
              <div className="avatar" style={{ background: "var(--violet)" }}>{listing.hostName.charAt(0).toUpperCase()}</div>
              <div>
                <div style={{ fontWeight: 700 }}>Hosted by {listing.hostName}</div>
                <div className="muted" style={{ fontSize: 13 }}>Member of the RentHub community</div>
              </div>
            </div>
          </div>
        </div>

        {/* Booking widget */}
        <aside className="book-box">
          <div className="panel">
            <div className="price" style={{ fontSize: 26, marginBottom: 2 }}>
              {money(listing.pricePerDay, listing.currency)} <small>/ day</small>
            </div>
            {listing.pricePerHour ? (
              <div className="muted" style={{ fontSize: 13, marginBottom: 14 }}>
                or {money(listing.pricePerHour, listing.currency)} / hour
              </div>
            ) : (
              <div style={{ height: 10 }} />
            )}

            {ok && <div className="alert ok">{ok}</div>}
            {err && <div className="alert err">{err}</div>}

            <div className="form-grid">
              <div className="field">
                <label>Pickup</label>
                <input className="input" type="date" min={today} value={start} onChange={(e) => setStart(e.target.value)} />
              </div>
              <div className="field">
                <label>Drop-off</label>
                <input className="input" type="date" min={start || today} value={end} onChange={(e) => setEnd(e.target.value)} />
              </div>
            </div>

            {days > 0 && (
              <div style={{ margin: "6px 0 14px" }}>
                <div className="price-row">
                  <span>{money(listing.pricePerDay, listing.currency)} × {days} day{days > 1 ? "s" : ""}</span>
                  <span>{money(total, listing.currency)}</span>
                </div>
                <div className="price-row">
                  <span className="muted">Service fee</span>
                  <span>{money(fee, listing.currency)}</span>
                </div>
                <div className="price-row total">
                  <span>Total</span>
                  <span>{money(total + fee, listing.currency)}</span>
                </div>
              </div>
            )}

            {isOwn ? (
              <div className="alert">This is your own listing.</div>
            ) : (
              <button className="btn btn-primary btn-block" disabled={busy || days < 1} onClick={submit}>
                {busy ? "Booking…" : user ? "Book now" : "Log in to book"}
              </button>
            )}

            {booked.length > 0 && (
              <div style={{ marginTop: 16 }}>
                <div className="muted" style={{ fontSize: 12, fontWeight: 700, textTransform: "uppercase", letterSpacing: ".05em" }}>
                  Already booked
                </div>
                <ul style={{ margin: "6px 0 0", paddingLeft: 18, fontSize: 13, color: "var(--muted)" }}>
                  {booked.map((b, i) => (
                    <li key={i}>
                      {b.startDate} → {b.endDate}
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        </aside>
      </div>
    </div>
  );
}

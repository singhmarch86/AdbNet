import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, money, type Booking } from "../api";

export default function Trips() {
  const [bookings, setBookings] = useState<Booking[]>([]);
  const [loading, setLoading] = useState(true);

  const load = () => {
    setLoading(true);
    api.myBookings().then((r) => setBookings(r.bookings)).finally(() => setLoading(false));
  };
  useEffect(load, []);

  const cancel = async (id: string) => {
    await api.cancelBooking(id);
    load();
  };

  if (loading) return <div className="container page">Loading…</div>;

  return (
    <div className="container page">
      <h1 style={{ letterSpacing: "-0.02em" }}>My Trips</h1>
      {bookings.length === 0 ? (
        <div className="empty">
          <div className="big">🧳</div>
          <p>No trips yet.</p>
          <Link to="/" className="btn btn-primary">
            Explore rentals
          </Link>
        </div>
      ) : (
        <div style={{ display: "grid", gap: 14, marginTop: 18 }}>
          {bookings.map((b) => (
            <div className="panel spread" key={b.id}>
              <div>
                <div className="row" style={{ gap: 10 }}>
                  <strong style={{ fontSize: 17 }}>{b.listingTitle}</strong>
                  <span className={"pill " + (b.status === "cancelled" ? "cancel" : "ok")}>{b.status}</span>
                </div>
                <div className="muted" style={{ fontSize: 14, marginTop: 4 }}>
                  {b.startDate} → {b.endDate} · {b.days} day{b.days > 1 ? "s" : ""}
                </div>
              </div>
              <div style={{ textAlign: "right" }}>
                <div className="price">{money(b.totalPrice + b.serviceFee, b.currency)}</div>
                {b.status === "confirmed" && (
                  <button className="btn btn-ghost btn-sm" style={{ color: "var(--err)" }} onClick={() => cancel(b.id)}>
                    Cancel
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

import { useEffect, useState } from "react";
import { api, money, type Booking, type Category, type Earnings, type Listing } from "../api";
import { useAuth } from "../auth";

type Tab = "listings" | "bookings" | "earnings";
type AttrRow = { key: string; value: string };

const BLANK = {
  title: "",
  category: "car",
  city: "",
  pricePerDay: "",
  pricePerHour: "",
  description: "",
  image: "",
};

export default function Host() {
  const { user } = useAuth();
  const [tab, setTab] = useState<Tab>("listings");
  const [cats, setCats] = useState<Category[]>([]);
  const [listings, setListings] = useState<Listing[]>([]);
  const [bookings, setBookings] = useState<Booking[]>([]);
  const [earnings, setEarnings] = useState<Earnings | null>(null);

  const [showForm, setShowForm] = useState(false);
  const [editId, setEditId] = useState<string | null>(null);
  const [form, setForm] = useState({ ...BLANK });
  const [attrs, setAttrs] = useState<AttrRow[]>([{ key: "", value: "" }]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  const loadAll = () => {
    if (!user) return;
    api.listings({ hostId: user.id }).then((r) => setListings(r.listings));
    api.hostBookings().then((r) => setBookings(r.bookings));
    api.earnings().then(setEarnings);
  };
  useEffect(() => {
    api.categories().then(setCats);
    loadAll();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.id]);

  const openCreate = () => {
    setEditId(null);
    setForm({ ...BLANK });
    setAttrs([{ key: "", value: "" }]);
    setErr("");
    setShowForm(true);
  };
  const openEdit = (l: Listing) => {
    setEditId(l.id);
    setForm({
      title: l.title,
      category: l.category,
      city: l.city,
      pricePerDay: String(l.pricePerDay),
      pricePerHour: l.pricePerHour ? String(l.pricePerHour) : "",
      description: l.description,
      image: l.images?.[0] || "",
    });
    const rows = Object.entries(l.attributes || {}).map(([k, v]) => ({ key: k, value: String(v) }));
    setAttrs(rows.length ? rows : [{ key: "", value: "" }]);
    setErr("");
    setShowForm(true);
  };

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr("");
    setBusy(true);
    const attributes: Record<string, unknown> = {};
    for (const { key, value } of attrs) {
      if (!key.trim()) continue;
      const num = Number(value);
      attributes[key.trim()] = value !== "" && !isNaN(num) ? num : value;
    }
    const body = {
      title: form.title,
      category: form.category,
      city: form.city,
      description: form.description,
      pricePerDay: Number(form.pricePerDay),
      pricePerHour: form.pricePerHour ? Number(form.pricePerHour) : 0,
      images: form.image ? [form.image] : [],
      attributes,
    };
    try {
      if (editId) await api.updateListing(editId, body);
      else await api.createListing(body);
      setShowForm(false);
      loadAll();
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const remove = async (id: string) => {
    if (!confirm("Delete this listing?")) return;
    await api.deleteListing(id);
    loadAll();
  };

  const setF = (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>) =>
    setForm({ ...form, [k]: e.target.value });

  return (
    <div className="container page">
      <div className="spread">
        <div>
          <h1 style={{ margin: 0, letterSpacing: "-0.02em" }}>Host Dashboard</h1>
          <p className="muted" style={{ margin: "4px 0 0" }}>
            {user?.accountType === "agency" && user.businessName ? user.businessName : user?.name} · turn your idle assets into income
          </p>
        </div>
        <button className="btn btn-primary" onClick={openCreate}>
          + New listing
        </button>
      </div>

      <div className="stats" style={{ marginTop: 22 }}>
        <div className="stat">
          <div className="label">Active listings</div>
          <div className="value">{listings.filter((l) => l.active).length}</div>
        </div>
        <div className="stat">
          <div className="label">Bookings received</div>
          <div className="value">{earnings?.totalBookings ?? 0}</div>
        </div>
        <div className="stat">
          <div className="label">Net payout</div>
          <div className="value">{money(earnings?.netPayout ?? 0, earnings?.currency)}</div>
        </div>
      </div>

      <div className="tabs" style={{ marginTop: 24 }}>
        {(["listings", "bookings", "earnings"] as Tab[]).map((t) => (
          <button key={t} className={"tab" + (tab === t ? " active" : "")} onClick={() => setTab(t)}>
            {t === "listings" ? "My Listings" : t === "bookings" ? "Bookings" : "Earnings"}
          </button>
        ))}
      </div>

      {showForm && (
        <div className="panel" style={{ marginBottom: 24 }}>
          <div className="spread" style={{ marginBottom: 12 }}>
            <strong style={{ fontSize: 18 }}>{editId ? "Edit listing" : "List a new rental"}</strong>
            <button className="btn btn-ghost btn-sm" onClick={() => setShowForm(false)}>
              ✕ Close
            </button>
          </div>
          {err && <div className="alert err">{err}</div>}
          <form onSubmit={save}>
            <div className="form-grid">
              <div className="field">
                <label>Title</label>
                <input className="input" value={form.title} onChange={setF("title")} required placeholder="e.g. Honda Activa 6G" />
              </div>
              <div className="field">
                <label>Category</label>
                <select className="select" value={form.category} onChange={setF("category")}>
                  {cats.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.icon} {c.label}
                    </option>
                  ))}
                </select>
              </div>
              <div className="field">
                <label>City</label>
                <input className="input" value={form.city} onChange={setF("city")} required placeholder="e.g. Bengaluru" />
              </div>
              <div className="field">
                <label>Image URL</label>
                <input className="input" value={form.image} onChange={setF("image")} placeholder="https://…" />
              </div>
              <div className="field">
                <label>Price / day (₹)</label>
                <input className="input" type="number" value={form.pricePerDay} onChange={setF("pricePerDay")} required placeholder="1200" />
              </div>
              <div className="field">
                <label>Price / hour (₹, optional)</label>
                <input className="input" type="number" value={form.pricePerHour} onChange={setF("pricePerHour")} placeholder="99" />
              </div>
            </div>
            <div className="field">
              <label>Description</label>
              <textarea className="textarea" value={form.description} onChange={setF("description")} placeholder="Tell renters what makes this great…" />
            </div>

            <div className="field">
              <label>Details (e.g. fuel → petrol, seats → 5, bedrooms → 2)</label>
              {attrs.map((row, i) => (
                <div className="row" key={i} style={{ marginBottom: 8, flexWrap: "nowrap" }}>
                  <input
                    className="input"
                    placeholder="attribute"
                    value={row.key}
                    onChange={(e) => setAttrs(attrs.map((r, j) => (j === i ? { ...r, key: e.target.value } : r)))}
                  />
                  <input
                    className="input"
                    placeholder="value"
                    value={row.value}
                    onChange={(e) => setAttrs(attrs.map((r, j) => (j === i ? { ...r, value: e.target.value } : r)))}
                  />
                  <button
                    type="button"
                    className="btn btn-ghost btn-sm"
                    onClick={() => setAttrs(attrs.length > 1 ? attrs.filter((_, j) => j !== i) : [{ key: "", value: "" }])}
                  >
                    ✕
                  </button>
                </div>
              ))}
              <button type="button" className="btn btn-sm" onClick={() => setAttrs([...attrs, { key: "", value: "" }])}>
                + Add detail
              </button>
            </div>

            <button className="btn btn-primary btn-block" disabled={busy} style={{ marginTop: 10 }}>
              {busy ? "Saving…" : editId ? "Save changes" : "Publish listing"}
            </button>
          </form>
        </div>
      )}

      {tab === "listings" &&
        (listings.length === 0 ? (
          <div className="empty">
            <div className="big">📋</div>
            <p>You haven't listed anything yet.</p>
            <button className="btn btn-primary" onClick={openCreate}>
              Create your first listing
            </button>
          </div>
        ) : (
          <div className="grid">
            {listings.map((l) => (
              <div className="card" key={l.id}>
                <div className="card-img">
                  <img src={l.images?.[0] || "https://images.unsplash.com/photo-1494976388531-d1058494cdd8?w=900"} alt={l.title} />
                  {!l.active && <span className="card-badge" style={{ background: "var(--err)" }}>inactive</span>}
                </div>
                <div className="card-body">
                  <div className="card-title">{l.title}</div>
                  <div className="card-meta">📍 {l.city}</div>
                  <div className="card-foot">
                    <div className="price">{money(l.pricePerDay, l.currency)} <small>/ day</small></div>
                  </div>
                  <div className="row" style={{ marginTop: 10 }}>
                    <button className="btn btn-sm" onClick={() => openEdit(l)}>Edit</button>
                    <button className="btn btn-ghost btn-sm" style={{ color: "var(--err)" }} onClick={() => remove(l.id)}>Delete</button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        ))}

      {tab === "bookings" &&
        (bookings.length === 0 ? (
          <div className="empty">
            <div className="big">📭</div>
            <p>No bookings on your listings yet.</p>
          </div>
        ) : (
          <div style={{ display: "grid", gap: 14 }}>
            {bookings.map((b) => (
              <div className="panel spread" key={b.id}>
                <div>
                  <div className="row" style={{ gap: 10 }}>
                    <strong style={{ fontSize: 17 }}>{b.listingTitle}</strong>
                    <span className={"pill " + (b.status === "cancelled" ? "cancel" : "ok")}>{b.status}</span>
                  </div>
                  <div className="muted" style={{ fontSize: 14, marginTop: 4 }}>
                    {b.renterName} · {b.startDate} → {b.endDate} · {b.days} day{b.days > 1 ? "s" : ""}
                  </div>
                </div>
                <div style={{ textAlign: "right" }}>
                  <div className="price">{money(b.hostPayout, b.currency)}</div>
                  <div className="muted" style={{ fontSize: 12 }}>your payout</div>
                </div>
              </div>
            ))}
          </div>
        ))}

      {tab === "earnings" && earnings && (
        <div className="panel" style={{ maxWidth: 460 }}>
          <h3 style={{ marginTop: 0 }}>Earnings summary</h3>
          <div className="price-row">
            <span className="muted">Confirmed bookings</span>
            <span>{earnings.totalBookings}</span>
          </div>
          <div className="price-row">
            <span className="muted">Gross revenue</span>
            <span>{money(earnings.grossRevenue, earnings.currency)}</span>
          </div>
          <div className="price-row">
            <span className="muted">Platform service fees</span>
            <span>− {money(earnings.serviceFees, earnings.currency)}</span>
          </div>
          <div className="price-row total">
            <span>Net payout</span>
            <span>{money(earnings.netPayout, earnings.currency)}</span>
          </div>
        </div>
      )}
    </div>
  );
}

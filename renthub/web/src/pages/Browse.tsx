import { useEffect, useState } from "react";
import { api, type Category, type Listing } from "../api";
import { ListingCard } from "../components/ListingCard";

export default function Browse() {
  const [cats, setCats] = useState<Category[]>([]);
  const [listings, setListings] = useState<Listing[]>([]);
  const [loading, setLoading] = useState(true);
  const [category, setCategory] = useState("");
  const [city, setCity] = useState("");
  const [q, setQ] = useState("");
  const [maxPrice, setMaxPrice] = useState("");

  const load = () => {
    setLoading(true);
    const params: Record<string, string> = {};
    if (category) params.category = category;
    if (city.trim()) params.city = city.trim();
    if (q.trim()) params.q = q.trim();
    if (maxPrice) params.maxPrice = maxPrice;
    api
      .listings(params)
      .then((r) => setListings(r.listings))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    api.categories().then(setCats);
  }, []);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(load, [category]);

  return (
    <>
      <section className="hero">
        <div className="container">
          <h1>Rent anything, from anyone.</h1>
          <p>Cars, scooters, bikes, homes, gear & services — listed by individuals and agencies near you.</p>
          <form
            className="search-bar"
            onSubmit={(e) => {
              e.preventDefault();
              load();
            }}
          >
            <div className="search-field">
              <label>What</label>
              <input placeholder="Search e.g. Thar, drone, 2BHK" value={q} onChange={(e) => setQ(e.target.value)} />
            </div>
            <div className="search-field">
              <label>Where</label>
              <input placeholder="City" value={city} onChange={(e) => setCity(e.target.value)} />
            </div>
            <div className="search-field">
              <label>Max price / day</label>
              <input type="number" placeholder="Any" value={maxPrice} onChange={(e) => setMaxPrice(e.target.value)} />
            </div>
            <button className="btn btn-lime" type="submit">
              Search
            </button>
          </form>
        </div>
      </section>

      <div className="container page">
        <div className="chips" style={{ marginBottom: 18 }}>
          <button className={"chip" + (category === "" ? " active" : "")} onClick={() => setCategory("")}>
            ✨ All
          </button>
          {cats.map((c) => (
            <button key={c.id} className={"chip" + (category === c.id ? " active" : "")} onClick={() => setCategory(c.id)}>
              {c.icon} {c.label}
            </button>
          ))}
        </div>

        <div className="spread">
          <div className="section-title" style={{ margin: "6px 0 16px" }}>
            {loading ? "Finding rentals…" : `${listings.length} rental${listings.length === 1 ? "" : "s"} available`}
          </div>
        </div>

        {loading ? (
          <div className="grid">
            {Array.from({ length: 6 }).map((_, i) => (
              <div key={i} className="card" style={{ height: 300, opacity: 0.4 }} />
            ))}
          </div>
        ) : listings.length === 0 ? (
          <div className="empty">
            <div className="big">🔍</div>
            <p>No rentals match your search. Try widening your filters.</p>
          </div>
        ) : (
          <div className="grid">
            {listings.map((l) => (
              <ListingCard key={l.id} listing={l} />
            ))}
          </div>
        )}
      </div>
    </>
  );
}

import { Link } from "react-router-dom";
import { type Listing, money } from "../api";

const FALLBACK = "https://images.unsplash.com/photo-1494976388531-d1058494cdd8?w=900";

export function ListingCard({ listing }: { listing: Listing }) {
  const img = listing.images?.[0] || FALLBACK;
  return (
    <Link to={`/listing/${listing.id}`} className="card">
      <div className="card-img">
        <img src={img} alt={listing.title} loading="lazy" onError={(e) => ((e.target as HTMLImageElement).src = FALLBACK)} />
        <span className="card-badge">{listing.category}</span>
        {listing.rating > 0 && <span className="card-rating">★ {listing.rating.toFixed(1)}</span>}
      </div>
      <div className="card-body">
        <div className="card-title">{listing.title}</div>
        <div className="card-meta">
          <span>📍 {listing.city}</span>
          {attrPreview(listing).map((a) => (
            <span key={a}>· {a}</span>
          ))}
        </div>
        <div className="card-foot">
          <div className="price">
            {money(listing.pricePerDay, listing.currency)} <small>/ day</small>
          </div>
          <span className="btn btn-sm">View</span>
        </div>
      </div>
    </Link>
  );
}

// attrPreview surfaces a couple of the most relevant category attributes.
function attrPreview(l: Listing): string[] {
  const a = l.attributes || {};
  const out: string[] = [];
  for (const key of ["fuel", "transmission", "seats", "bedrooms", "engine", "range"]) {
    if (a[key] != null) out.push(String(a[key]));
    if (out.length >= 2) break;
  }
  return out;
}

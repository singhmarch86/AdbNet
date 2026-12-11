// Typed client for the RentHub API gateway. In dev, requests go to "/api"
// which Vite proxies to the Go gateway; in prod set VITE_API_URL.
const BASE = import.meta.env.VITE_API_URL ? "" : "/api";
const API = (import.meta.env.VITE_API_URL || "") + BASE;

export interface User {
  id: string;
  name: string;
  email: string;
  phone?: string;
  accountType: "individual" | "agency";
  businessName?: string;
}

export interface Listing {
  id: string;
  hostId: string;
  hostName: string;
  title: string;
  category: string;
  description: string;
  pricePerDay: number;
  pricePerHour?: number;
  currency: string;
  city: string;
  images: string[];
  attributes: Record<string, unknown>;
  active: boolean;
  rating: number;
  createdAt: string;
}

export interface Booking {
  id: string;
  listingId: string;
  listingTitle: string;
  hostId: string;
  renterId: string;
  renterName: string;
  startDate: string;
  endDate: string;
  days: number;
  unitPrice: number;
  totalPrice: number;
  serviceFee: number;
  hostPayout: number;
  currency: string;
  status: "confirmed" | "cancelled" | "completed";
  createdAt: string;
}

export interface Earnings {
  currency: string;
  totalBookings: number;
  grossRevenue: number;
  serviceFees: number;
  netPayout: number;
}

export interface Category {
  id: string;
  label: string;
  icon: string;
}

let token: string | null = localStorage.getItem("renthub_token");
export const setToken = (t: string | null) => {
  token = t;
  if (t) localStorage.setItem("renthub_token", t);
  else localStorage.removeItem("renthub_token");
};
export const getToken = () => token;

async function req<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const headers: Record<string, string> = { "Content-Type": "application/json", ...(opts.headers as Record<string, string>) };
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch(API + path, { ...opts, headers });
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  if (!res.ok) throw new Error(data?.message || data?.error || `Request failed (${res.status})`);
  return data as T;
}

export const api = {
  // auth
  register: (body: {
    name: string; email: string; password: string; phone?: string;
    accountType: string; businessName?: string;
  }) => req<{ token: string; user: User }>("/auth/register", { method: "POST", body: JSON.stringify(body) }),
  login: (email: string, password: string) =>
    req<{ token: string; user: User }>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }),
  me: () => req<User>("/auth/me"),

  // listings
  categories: () => req<Category[]>("/categories"),
  listings: (params: Record<string, string> = {}) => {
    const qs = new URLSearchParams(params).toString();
    return req<{ listings: Listing[]; count: number }>(`/listings${qs ? "?" + qs : ""}`);
  },
  listing: (id: string) => req<Listing>(`/listings/${id}`),
  createListing: (body: Partial<Listing>) => req<Listing>("/listings", { method: "POST", body: JSON.stringify(body) }),
  updateListing: (id: string, body: Partial<Listing>) => req<Listing>(`/listings/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteListing: (id: string) => req<{ status: string }>(`/listings/${id}`, { method: "DELETE" }),

  // bookings
  availability: (id: string) => req<{ booked: { startDate: string; endDate: string }[] }>(`/listings/${id}/availability`),
  book: (listingId: string, startDate: string, endDate: string) =>
    req<Booking>("/bookings", { method: "POST", body: JSON.stringify({ listingId, startDate, endDate }) }),
  myBookings: () => req<{ bookings: Booking[] }>("/bookings/mine"),
  hostBookings: () => req<{ bookings: Booking[] }>("/bookings/host"),
  earnings: () => req<Earnings>("/bookings/earnings"),
  cancelBooking: (id: string) => req<{ status: string }>(`/bookings/${id}/cancel`, { method: "POST" }),
};

export const money = (n: number, ccy = "INR") =>
  new Intl.NumberFormat("en-IN", { style: "currency", currency: ccy, maximumFractionDigits: 0 }).format(n);

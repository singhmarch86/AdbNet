import { type ReactNode } from "react";
import { Link, NavLink, useNavigate } from "react-router-dom";
import { useAuth } from "./auth";

export function Layout({ children }: { children: ReactNode }) {
  const { user, logout } = useAuth();
  const nav = useNavigate();

  return (
    <>
      <header className="header">
        <div className="container header-inner">
          <Link to="/" className="logo">
            <span className="logo-mark">R</span> RentHub
          </Link>
          <div className="header-spacer" />
          <nav className="desktop-nav row" style={{ gap: 4 }}>
            <NavLink to="/" className={({ isActive }) => "nav-link" + (isActive ? " active" : "")}>
              Explore
            </NavLink>
            {user && (
              <>
                <NavLink to="/trips" className={({ isActive }) => "nav-link" + (isActive ? " active" : "")}>
                  My Trips
                </NavLink>
                <NavLink to="/host" className={({ isActive }) => "nav-link" + (isActive ? " active" : "")}>
                  Host Dashboard
                </NavLink>
              </>
            )}
          </nav>
          {user ? (
            <div className="row" style={{ gap: 10 }}>
              <button className="btn btn-lime btn-sm desktop-nav" onClick={() => nav("/host")}>
                + List your item
              </button>
              <button
                className="avatar"
                title={`${user.name} — log out`}
                onClick={() => {
                  logout();
                  nav("/");
                }}
              >
                {user.name.charAt(0).toUpperCase()}
              </button>
            </div>
          ) : (
            <button className="btn btn-primary btn-sm" onClick={() => nav("/login")}>
              Log in
            </button>
          )}
        </div>
      </header>

      <main>{children}</main>

      {/* Mobile bottom navigation (Zoomcar-style) */}
      <nav className="mobile-nav">
        <NavLink to="/" end className={({ isActive }) => (isActive ? "active" : "")}>
          <span className="ic">🔍</span> Explore
        </NavLink>
        <NavLink to="/trips" className={({ isActive }) => (isActive ? "active" : "")}>
          <span className="ic">🧳</span> Trips
        </NavLink>
        <NavLink to="/host" className={({ isActive }) => (isActive ? "active" : "")}>
          <span className="ic">📋</span> Host
        </NavLink>
        <NavLink to={user ? "/host" : "/login"} className={({ isActive }) => (isActive ? "active" : "")}>
          <span className="ic">{user ? user.name.charAt(0).toUpperCase() : "👤"}</span> {user ? "You" : "Log in"}
        </NavLink>
      </nav>
    </>
  );
}

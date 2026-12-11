import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter, Routes, Route, Navigate } from "react-router-dom";
import { AuthProvider, useAuth } from "./auth";
import { Layout } from "./Layout";
import Browse from "./pages/Browse";
import ListingDetail from "./pages/ListingDetail";
import AuthPage from "./pages/AuthPage";
import Trips from "./pages/Trips";
import Host from "./pages/Host";
import "./styles.css";

function Protected({ children }: { children: React.ReactNode }) {
  const { user, loading } = useAuth();
  if (loading) return <div className="container page">Loading…</div>;
  if (!user) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <BrowserRouter>
      <AuthProvider>
        <Layout>
          <Routes>
            <Route path="/" element={<Browse />} />
            <Route path="/listing/:id" element={<ListingDetail />} />
            <Route path="/login" element={<AuthPage />} />
            <Route path="/trips" element={<Protected><Trips /></Protected>} />
            <Route path="/host" element={<Protected><Host /></Protected>} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Layout>
      </AuthProvider>
    </BrowserRouter>
  </React.StrictMode>
);

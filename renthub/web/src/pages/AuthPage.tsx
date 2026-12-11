import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useAuth } from "../auth";

export default function AuthPage() {
  const { login, register } = useAuth();
  const nav = useNavigate();
  const [mode, setMode] = useState<"login" | "register">("login");
  const [accountType, setAccountType] = useState<"individual" | "agency">("individual");
  const [form, setForm] = useState({ name: "", email: "", password: "", phone: "", businessName: "" });
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  const set = (k: string) => (e: React.ChangeEvent<HTMLInputElement>) => setForm({ ...form, [k]: e.target.value });

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      if (mode === "login") {
        await login(form.email, form.password);
      } else {
        await register({
          name: form.name,
          email: form.email,
          password: form.password,
          phone: form.phone,
          accountType,
          businessName: accountType === "agency" ? form.businessName : "",
        });
      }
      nav("/");
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="container page">
      <div className="auth-wrap panel">
        <div className="auth-toggle">
          <button className={mode === "login" ? "active" : ""} onClick={() => setMode("login")}>
            Log in
          </button>
          <button className={mode === "register" ? "active" : ""} onClick={() => setMode("register")}>
            Sign up
          </button>
        </div>

        {err && <div className="alert err">{err}</div>}

        <form onSubmit={submit}>
          {mode === "register" && (
            <>
              <div className="auth-toggle" style={{ background: "#f3f0fa" }}>
                <button type="button" className={accountType === "individual" ? "active" : ""} onClick={() => setAccountType("individual")}>
                  👤 Individual
                </button>
                <button type="button" className={accountType === "agency" ? "active" : ""} onClick={() => setAccountType("agency")}>
                  🏢 Agency
                </button>
              </div>
              <div className="field">
                <label>{accountType === "agency" ? "Contact name" : "Full name"}</label>
                <input className="input" value={form.name} onChange={set("name")} required placeholder="Your name" />
              </div>
              {accountType === "agency" && (
                <div className="field">
                  <label>Business name</label>
                  <input className="input" value={form.businessName} onChange={set("businessName")} placeholder="e.g. SpeedWheels Rentals" />
                </div>
              )}
              <div className="field">
                <label>Phone</label>
                <input className="input" value={form.phone} onChange={set("phone")} placeholder="+91 …" />
              </div>
            </>
          )}
          <div className="field">
            <label>Email</label>
            <input className="input" type="email" value={form.email} onChange={set("email")} required placeholder="you@example.com" />
          </div>
          <div className="field">
            <label>Password</label>
            <input className="input" type="password" value={form.password} onChange={set("password")} required placeholder="At least 6 characters" />
          </div>
          <button className="btn btn-primary btn-block" disabled={busy}>
            {busy ? "Please wait…" : mode === "login" ? "Log in" : "Create account"}
          </button>
        </form>

        {mode === "login" && (
          <p className="muted" style={{ fontSize: 13, textAlign: "center", marginTop: 14 }}>
            Try the demo host: <strong>demo@renthub.dev</strong> / <strong>password123</strong>
          </p>
        )}
      </div>
    </div>
  );
}

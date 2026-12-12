import { useCallback, useEffect, useState } from "react";
import { Alert, Box, Button, Card, CardContent, Container, Stack, TextField, Typography } from "@mui/material";
import { BrowserRouter, Link, Navigate, Route, Routes, useNavigate } from "react-router-dom";
import Calculator from "./App.jsx";

async function request(path, options) {
  const response = await fetch(path, { credentials: "same-origin", ...options });
  if (!response.ok) {
    let message = `Request failed (HTTP ${response.status})`;
    const data = await response.json().catch(() => null);
    if (typeof data?.error === "string") message = data.error;
    throw new Error(message);
  }
  return response.status === 204 ? null : response.json();
}

function AuthForm({ mode, onAuthenticated }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const navigate = useNavigate();
  const register = mode === "register";
  async function submit(event) {
    event.preventDefault();
    setError("");
    if (register && password !== confirm) {
      setError("Passwords do not match.");
      return;
    }
    setBusy(true);
    try {
      const result = await request(`/api/auth/${mode}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
      onAuthenticated(result.user);
      navigate("/", { replace: true });
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  return <Container maxWidth="xs" sx={{ py: 8 }}>
    <Card><CardContent sx={{ p: 3 }}>
      <Typography component="h1" variant="h5" gutterBottom>{register ? "Create an account" : "Log in"}</Typography>
      <Box component="form" onSubmit={submit}>
        <Stack spacing={2}>
          {error && <Alert severity="error" role="alert">{error}</Alert>}
          <TextField label="Email" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
          <TextField label="Password" type="password" autoComplete={register ? "new-password" : "current-password"} required slotProps={{ htmlInput: { minLength: 8, maxLength: 72 } }} helperText={register ? "8–72 bytes." : undefined} value={password} onChange={(e) => setPassword(e.target.value)} />
          {register && <TextField label="Confirm password" type="password" autoComplete="new-password" required value={confirm} onChange={(e) => setConfirm(e.target.value)} />}
          <Button type="submit" variant="contained" disabled={busy}>{busy ? "Please wait…" : register ? "Register" : "Log in"}</Button>
          <Link to={register ? "/login" : "/register"}>{register ? "Already have an account? Log in" : "Create an account"}</Link>
          {!register && <Link to="/forgot-password">Forgot password?</Link>}
        </Stack>
      </Box>
    </CardContent></Card>
  </Container>;
}

function ForgotPassword() {
  return <Container maxWidth="xs" sx={{ py: 8 }}><Card><CardContent sx={{ p: 3 }}>
    <Typography component="h1" variant="h5" gutterBottom>Forgot password</Typography>
    <Alert severity="info" sx={{ mb: 2 }}>Password recovery is not available yet. No reset email will be sent.</Alert>
    <Link to="/login">Back to login</Link>
  </CardContent></Card></Container>;
}

function AuthRoutes() {
  const [user, setUser] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [logoutBusy, setLogoutBusy] = useState(false);
  const checkSession = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await fetch("/api/auth/me", { credentials: "same-origin", cache: "no-store" });
      if (response.status === 401) setUser(null);
      else if (!response.ok) {
        const data = await response.json().catch(() => null);
        const message = typeof data?.error === "string" ? `: ${data.error}` : "";
        throw new Error(`Could not check session (HTTP ${response.status})${message}`);
      }
      else setUser((await response.json()).user);
    } catch (err) {
      setError(err.message);
    } finally {
      setLoading(false);
    }
  }, []);
  useEffect(() => { checkSession(); }, [checkSession]);
  async function logout() {
    setLogoutBusy(true);
    setError("");
    try {
      await request("/api/auth/logout", { method: "POST" });
      setUser(null);
    } catch (err) {
      setError(err.message);
    } finally {
      setLogoutBusy(false);
    }
  }
  if (loading) return <Container sx={{ py: 5 }}><Typography>Checking session…</Typography></Container>;
  if (error && !user) return <Container sx={{ py: 5 }}><Alert severity="error">{error}</Alert><Button onClick={checkSession}>Retry</Button></Container>;
  return <Routes>
    <Route path="/login" element={user ? <Navigate to="/" replace /> : <AuthForm key="login" mode="login" onAuthenticated={setUser} />} />
    <Route path="/register" element={user ? <Navigate to="/" replace /> : <AuthForm key="register" mode="register" onAuthenticated={setUser} />} />
    <Route path="/forgot-password" element={<ForgotPassword />} />
    <Route path="/" element={user ? <>
      <Container maxWidth="md" sx={{ pt: 2 }}>
        <Stack direction="row" justifyContent="space-between" alignItems="center">
          <Typography variant="body2">{user.email}</Typography>
          <Button onClick={logout} disabled={logoutBusy}>Log out</Button>
        </Stack>
        {error && <Alert severity="error">{error}</Alert>}
      </Container>
      <Calculator />
    </> : <Navigate to="/login" replace />} />
    <Route path="*" element={<Navigate to="/" replace />} />
  </Routes>;
}

export default function AuthApp() {
  return <BrowserRouter><AuthRoutes /></BrowserRouter>;
}

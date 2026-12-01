import { getMe } from "./api.js";

let session = null;
let lastAuthStatus = 0;

export async function refreshAuthSession() {
  const me = await getMe();
  lastAuthStatus = me.status;
  session = me.status === 200 && me.data.id ? me.data : null;
  return Boolean(session);
}

export function authFailedOffline() {
  return lastAuthStatus === 0;
}

export function currentSession() {
  return session;
}

export function isAuthenticated() {
  return Boolean(session);
}

export function getAuthEmailFromToken() {
  return session?.email || null;
}

export function isPlatformAdmin() {
  return session?.role === "admin";
}

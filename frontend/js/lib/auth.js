import { getMe } from "./api.js";

let session = null;

export async function refreshAuthSession() {
  const me = await getMe();
  session = me.status === 200 && me.data.id ? me.data : null;
  return Boolean(session);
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

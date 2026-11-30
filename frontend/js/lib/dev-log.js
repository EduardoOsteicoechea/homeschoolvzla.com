export const mustLog = location.hostname === "127.0.0.1" || location.hostname === "localhost";

export function sessionLog(step, detail = {}) {
  if (mustLog) console.log(`[session] ${step}`, detail);
}

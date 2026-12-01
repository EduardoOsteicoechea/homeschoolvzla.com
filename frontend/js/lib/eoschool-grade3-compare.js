import { apiSend } from "./api.js";

const areas = new Map();

export async function loadComparisonArea(area) {
  if (areas.has(area)) return areas.get(area);
  const pending = apiSend(`/eoschool/curriculum/comparison?${new URLSearchParams({ area })}`).then((res) => {
    if (res.status < 200 || res.status >= 300) {
      areas.delete(area);
      const error = new Error(res.data?.message || "No se pudo cargar la comparación.");
      error.requestId = res.requestId;
      throw error;
    }
    return res.data;
  });
  areas.set(area, pending);
  return pending;
}

export async function loadComparisonClass(planDay, section) {
  const res = await apiSend(`/eoschool/curriculum/comparison?${new URLSearchParams({
    planDay: String(planDay),
    section,
  })}`);
  if (res.status === 404) return null;
  if (res.status < 200 || res.status >= 300) {
    const error = new Error(res.data?.message || "No se pudo cargar la comparación.");
    error.requestId = res.requestId;
    throw error;
  }
  return res.data;
}

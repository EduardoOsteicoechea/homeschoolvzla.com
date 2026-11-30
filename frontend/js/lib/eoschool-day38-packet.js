const DAY38_PLAN_DAY = 38;
const DAY38_PACKET_HREF = "/eoschool/classes/dia-38.pdf";
const DAY38_PACKET_NAME = "dia-38.pdf";
const DAY39_PLAN_DAY = 39;
const DAY39_PACKET_HREF = "/eoschool/classes/dia-39.pdf";
const DAY39_PACKET_NAME = "dia-39.pdf";
const DAY40_PLAN_DAY = 40;
const DAY40_PACKET_HREF = "/eoschool/classes/dia-40.pdf";
const DAY40_PACKET_NAME = "dia-40.pdf";
const DAY_PACKETS = {
  [DAY38_PLAN_DAY]: DAY38_PACKET_HREF,
  [DAY39_PLAN_DAY]: DAY39_PACKET_HREF,
  [DAY40_PLAN_DAY]: DAY40_PACKET_HREF
};
function dayPacketHref(planDay) {
  return DAY_PACKETS[planDay] ?? null;
}
function dayPacketName(href) {
  const name = href.split("/").pop();
  return name && name.length > 0 ? name : DAY38_PACKET_NAME;
}
export {
  DAY38_PACKET_HREF,
  DAY38_PACKET_NAME,
  DAY38_PLAN_DAY,
  DAY39_PACKET_HREF,
  DAY39_PACKET_NAME,
  DAY39_PLAN_DAY,
  DAY40_PACKET_HREF,
  DAY40_PACKET_NAME,
  DAY40_PLAN_DAY,
  dayPacketHref,
  dayPacketName
};

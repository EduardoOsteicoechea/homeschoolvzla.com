export function clonePdfBytes(pdfBytes) {
  const copy = new Uint8Array(pdfBytes.byteLength);
  copy.set(pdfBytes);
  return copy;
}

export function downloadPdfBytes(pdfBytes, fileName) {
  const blob = new Blob([clonePdfBytes(pdfBytes)], { type: "application/pdf" });
  const objectUrl = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = objectUrl;
  a.download = fileName.endsWith(".pdf") ? fileName : `${fileName}.pdf`;
  a.rel = "noopener";
  document.body.append(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(objectUrl), 30000);
}

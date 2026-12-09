"""Hoja base US Letter apaisada.

El trazo va centrado en la coordenada del margen: negro #000, 0,1 mm.

De afuera hacia adentro, en horizontal:

- margen exterior a 6 mm del borde (también arriba y abajo)
- en la mitad exacta de la hoja, una línea 6 mm a la izquierda y otra 6 mm a la derecha
- en el espacio que queda entre el margen exterior y ese par central, el centro de
  ese tramo lleva otro par: 6 mm a la izquierda y 6 mm a la derecha

Eso deja cuatro columnas iguales, separadas por calles de 12 mm.
Dentro de cada columna, de izquierda a derecha, hay subcolumnas de 6 mm
hasta que la siguiente ya no cabe. De arriba hacia abajo, el mismo paso
forma las filas. Esos cortes van discontinuos, en naranja claro.
"""

from __future__ import annotations

from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path

INCH_MM = Decimal("25.4")
PAGE_W = Decimal("11") * INCH_MM
PAGE_H = Decimal("8.5") * INCH_MM
MARGIN = Decimal("6")
SUBCOLUMN = Decimal("6")
STROKE = Decimal("0.1")
DASH = Decimal("1.2")
GAP = Decimal("0.6")
INK = "#000000"
GRID = "#F6B26B"

PT_PER_MM = Decimal("72") / INCH_MM
MM_Q = Decimal("0.01")
PT_Q = Decimal("0.000001")


def _q(value: Decimal, quantum: Decimal) -> Decimal:
    return value.quantize(quantum, rounding=ROUND_HALF_UP)


def _mm(value: Decimal) -> str:
    return format(_q(value, MM_Q), "f")


def _pt(value_mm: Decimal) -> str:
    return format(_q(value_mm * PT_PER_MM, PT_Q), "f")


def guides() -> dict[str, tuple[Decimal, Decimal]]:
    """Pares verticales (izquierda, derecha), en mm desde el borde izquierdo."""
    center = PAGE_W / 2
    outer_l = MARGIN
    outer_r = PAGE_W - MARGIN
    central_l = center - MARGIN
    central_r = center + MARGIN
    left_mid = (outer_l + central_l) / 2
    right_mid = (central_r + outer_r) / 2
    return {
        "outer": (outer_l, outer_r),
        "central": (central_l, central_r),
        "soft_left": (left_mid - MARGIN, left_mid + MARGIN),
        "soft_right": (right_mid - MARGIN, right_mid + MARGIN),
    }


def columns() -> tuple[tuple[Decimal, Decimal], ...]:
    """Las cuatro columnas (izquierda, derecha), sin las calles."""
    g = guides()
    return (
        (g["outer"][0], g["soft_left"][0]),
        (g["soft_left"][1], g["central"][0]),
        (g["central"][1], g["soft_right"][0]),
        (g["soft_right"][1], g["outer"][1]),
    )


def _steps(start: Decimal, end: Decimal) -> tuple[Decimal, ...]:
    """Cortes cada 6 mm desde start, sin caer sobre end."""
    marks = []
    cursor = start + SUBCOLUMN
    while cursor < end:
        marks.append(cursor)
        cursor += SUBCOLUMN
    return tuple(marks)


def subcolumn_marks() -> tuple[tuple[Decimal, ...], ...]:
    """Cortes verticales cada 6 mm, sin repetir el borde sólido de la columna."""
    return tuple(_steps(left, right) for left, right in columns())


def row_marks() -> tuple[Decimal, ...]:
    """Cortes horizontales cada 6 mm, de arriba hacia abajo."""
    return _steps(MARGIN, PAGE_H - MARGIN)


def _check() -> None:
    g = guides()
    xs = [
        g["outer"][0],
        g["soft_left"][0],
        g["soft_left"][1],
        g["central"][0],
        g["central"][1],
        g["soft_right"][0],
        g["soft_right"][1],
        g["outer"][1],
    ]
    if xs != sorted(xs):
        raise SystemExit("las guías verticales no quedan en orden")
    bands = [xs[i + 1] - xs[i] for i in range(len(xs) - 1)]
    widths = (bands[0], bands[2], bands[4], bands[6])
    gutters = (bands[1], bands[3], bands[5])
    if len(set(widths)) != 1 or len(set(gutters)) != 1:
        raise SystemExit(f"columnas {widths} calles {gutters}")
    if gutters[0] != MARGIN * 2:
        raise SystemExit(f"la calle no mide {MARGIN * 2} mm")
    content = PAGE_W - MARGIN * 2
    if sum(bands) != content:
        raise SystemExit("las bandas no cubren el ancho interior")
    if PAGE_W != Decimal("279.4") or PAGE_H != Decimal("215.9"):
        raise SystemExit("la página no es US Letter")
    for (left, right), marks in zip(columns(), subcolumn_marks()):
        if not marks or marks[0] != left + SUBCOLUMN:
            raise SystemExit("la primera subcolumna no mide 6 mm")
        if any(b - a != SUBCOLUMN for a, b in zip(marks, marks[1:])):
            raise SystemExit("las subcolumnas no miden 6 mm")
        remainder = right - marks[-1]
        if remainder <= 0 or remainder >= SUBCOLUMN:
            raise SystemExit(f"el resto de la columna no cuadra: {remainder}")
    rows = row_marks()
    top = MARGIN
    bottom = PAGE_H - MARGIN
    if not rows or rows[0] != top + SUBCOLUMN:
        raise SystemExit("la primera fila no mide 6 mm")
    if any(b - a != SUBCOLUMN for a, b in zip(rows, rows[1:])):
        raise SystemExit("las filas no miden 6 mm")
    row_rest = bottom - rows[-1]
    if row_rest <= 0 or row_rest >= SUBCOLUMN:
        raise SystemExit(f"el resto de las filas no cuadra: {row_rest}")


def svg() -> str:
    g = guides()
    top = MARGIN
    bottom = PAGE_H - MARGIN
    outer_l, outer_r = g["outer"]
    lines = [
        ("margin-central", g["central"]),
        ("margin-soft", g["soft_left"] + g["soft_right"]),
    ]
    parts = [
        '<?xml version="1.0" encoding="UTF-8"?>',
        (
            f'<svg xmlns="http://www.w3.org/2000/svg" '
            f'width="{_mm(PAGE_W)}mm" height="{_mm(PAGE_H)}mm" '
            f'viewBox="0 0 {_mm(PAGE_W)} {_mm(PAGE_H)}">'
        ),
        f'<rect width="{_mm(PAGE_W)}" height="{_mm(PAGE_H)}" fill="#ffffff"/>',
        (
            f'<g id="margins" fill="none" stroke="{INK}" '
            f'stroke-width="{_mm(STROKE)}" stroke-linecap="butt">'
        ),
        (
            f'<rect id="margin-outer" x="{_mm(outer_l)}" y="{_mm(top)}" '
            f'width="{_mm(outer_r - outer_l)}" height="{_mm(bottom - top)}"/>'
        ),
    ]
    for group_id, coords in lines:
        parts.append(f'<g id="{group_id}">')
        for x in coords:
            parts.append(
                f'<line x1="{_mm(x)}" y1="{_mm(top)}" x2="{_mm(x)}" y2="{_mm(bottom)}"/>'
            )
        parts.append("</g>")
    parts.append("</g>")
    parts.append(
        f'<g id="grid" fill="none" stroke="{GRID}" '
        f'stroke-width="{_mm(STROKE)}" stroke-linecap="butt" '
        f'stroke-dasharray="{_mm(DASH)} {_mm(GAP)}">'
    )
    for (left, right), marks in zip(columns(), subcolumn_marks()):
        for x in marks:
            parts.append(
                f'<line x1="{_mm(x)}" y1="{_mm(top)}" x2="{_mm(x)}" y2="{_mm(bottom)}"/>'
            )
        for y in row_marks():
            parts.append(
                f'<line x1="{_mm(left)}" y1="{_mm(y)}" x2="{_mm(right)}" y2="{_mm(y)}"/>'
            )
    parts.append("</g>")
    parts.append("</svg>")
    return "\n".join(parts) + "\n"


def _pdf_stream() -> str:
    g = guides()
    top = MARGIN
    bottom = PAGE_H - MARGIN
    ops = [
        "1 1 1 rg",
        f"0 0 {_pt(PAGE_W)} {_pt(PAGE_H)} re f",
        f"{INK_RGB} RG",
        f"{_pt(STROKE)} w",
        "0 J",
        "0 j",
    ]
    x0, x1 = g["outer"]
    y0 = _pt(PAGE_H - bottom)
    y1 = _pt(PAGE_H - top)
    ops.append(f"{_pt(x0)} {y0} {_pt(x1 - x0)} {_pt(bottom - top)} re S")
    for pair in (g["central"], g["soft_left"], g["soft_right"]):
        for x in pair:
            ops.append(f"{_pt(x)} {y0} m {_pt(x)} {y1} l S")
    ops.append(f"{GRID_RGB} RG")
    ops.append(f"[{_pt(DASH)} {_pt(GAP)}] 0 d")
    for (left, right), marks in zip(columns(), subcolumn_marks()):
        for x in marks:
            ops.append(f"{_pt(x)} {y0} m {_pt(x)} {y1} l S")
        for y in row_marks():
            yp = _pt(PAGE_H - y)
            ops.append(f"{_pt(left)} {yp} m {_pt(right)} {yp} l S")
    return "\n".join(ops) + "\n"


INK_RGB = "0 0 0"
GRID_RGB = "0.964706 0.698039 0.419608"


def pdf() -> bytes:
    stream = _pdf_stream().encode("ascii")
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
        (
            b"<< /Type /Page /Parent 2 0 R "
            + f"/MediaBox [0 0 {_pt(PAGE_W)} {_pt(PAGE_H)}] ".encode("ascii")
            + b"/Contents 4 0 R /Resources << >> >>"
        ),
        b"<< /Length " + str(len(stream)).encode("ascii") + b" >>\nstream\n" + stream + b"endstream",
    ]
    out = bytearray(b"%PDF-1.4\n")
    offsets = [0]
    for index, body in enumerate(objects, start=1):
        offsets.append(len(out))
        out += f"{index} 0 obj\n".encode("ascii")
        out += body
        out += b"\nendobj\n"
    xref = len(out)
    out += f"xref\n0 {len(objects) + 1}\n".encode("ascii")
    out += b"0000000000 65535 f \n"
    for offset in offsets[1:]:
        out += f"{offset:010d} 00000 n \n".encode("ascii")
    out += (
        f"trailer << /Size {len(objects) + 1} /Root 1 0 R >>\n"
        f"startxref\n{xref}\n%%EOF\n"
    ).encode("ascii")
    return bytes(out)


def write(directory: Path | None = None) -> tuple[Path, Path]:
    _check()
    folder = directory or Path(__file__).resolve().parent
    folder.mkdir(parents=True, exist_ok=True)
    svg_path = folder / "base.svg"
    pdf_path = folder / "base.pdf"
    svg_path.write_text(svg(), encoding="utf-8")
    pdf_path.write_bytes(pdf())
    return svg_path, pdf_path


def main() -> None:
    svg_path, pdf_path = write()
    g = guides()
    print(f"pagina {_mm(PAGE_W)} x {_mm(PAGE_H)} mm")
    print(f"trazo {_mm(STROKE)} mm margenes {INK} reticula {GRID}")
    for name, pair in g.items():
        print(f"{name} {_mm(pair[0])} mm, {_mm(pair[1])} mm")
    marks = subcolumn_marks()
    print(f"subcolumnas {_mm(SUBCOLUMN)} mm, {len(marks[0])} cortes por columna")
    print(f"filas {_mm(SUBCOLUMN)} mm, {len(row_marks())} cortes")
    print(svg_path)
    print(pdf_path)


if __name__ == "__main__":
    main()

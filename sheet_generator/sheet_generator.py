"""Hoja base US Letter apaisada.

El trazo va centrado en la coordenada del margen: negro #000, 0,1 mm.

De afuera hacia adentro, en horizontal:

- margen exterior a 6 mm del borde (también arriba y abajo)
- en la mitad exacta de la hoja, una línea 6 mm a la izquierda y otra 6 mm a la derecha
- en el espacio que queda entre el margen exterior y ese par central, el centro de
  ese tramo lleva otro par: 6 mm a la izquierda y 6 mm a la derecha

Eso deja cuatro columnas iguales, separadas por calles de 12 mm.
Dentro de cada columna, de izquierda a derecha, hay subcolumnas de 3 mm
hasta que la siguiente ya no cabe. De arriba hacia abajo, cada fila mide
3 mm y entre fila y fila hay 1 mm de separación. El texto mide lo mismo
que la fila. Esos cortes van discontinuos, en naranja claro.

La primera fila de cada hoja no lleva clase. Lleva el código de esa
columna: nivel, semana, día, materia, hoja, columna y fecha. Esa fila
cierra con un borde negro. Debajo hay una fila en blanco, y el contenido
empieza en la siguiente, con su propio borde negro arriba. Los bordes
verticales no cruzan esa franja: empiezan en el borde del contenido.
"""

from __future__ import annotations

import json
import re
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path

INCH_MM = Decimal("25.4")
PAGE_W = Decimal("11") * INCH_MM
PAGE_H = Decimal("8.5") * INCH_MM
MARGIN = Decimal("6")
SUBCOLUMN = Decimal("3")
ROW = Decimal("3")
ROW_GAP = Decimal("1")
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
    """Cortes cada SUBCOLUMN desde start, sin caer sobre end."""
    marks = []
    cursor = start + SUBCOLUMN
    while cursor < end:
        marks.append(cursor)
        cursor += SUBCOLUMN
    return tuple(marks)


def subcolumn_marks() -> tuple[tuple[Decimal, ...], ...]:
    """Cortes verticales cada SUBCOLUMN, sin repetir el borde sólido de la columna."""
    return tuple(_steps(left, right) for left, right in columns())


def row_bands() -> tuple[tuple[Decimal, Decimal], ...]:
    """Filas de ROW, con ROW_GAP de separación entre una y la siguiente."""
    top = MARGIN
    bottom = PAGE_H - MARGIN
    bands = []
    y = top
    while y + ROW <= bottom:
        bands.append((y, y + ROW))
        y += ROW + ROW_GAP
    return tuple(bands)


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
            raise SystemExit(f"la primera subcolumna no mide {SUBCOLUMN} mm")
        if any(b - a != SUBCOLUMN for a, b in zip(marks, marks[1:])):
            raise SystemExit(f"las subcolumnas no miden {SUBCOLUMN} mm")
        remainder = right - marks[-1]
        if remainder <= 0 or remainder >= SUBCOLUMN:
            raise SystemExit(f"el resto de la columna no cuadra: {remainder}")
    bands = row_bands()
    top = MARGIN
    bottom = PAGE_H - MARGIN
    if not bands or bands[0][0] != top or bands[0][1] - bands[0][0] != ROW:
        raise SystemExit(f"la primera fila no mide {ROW} mm")
    for (a0, a1), (b0, b1) in zip(bands, bands[1:]):
        if a1 - a0 != ROW or b0 - a1 != ROW_GAP:
            raise SystemExit(f"las filas no quedan a {ROW} mm con {ROW_GAP} mm de separación")
    row_rest = bottom - bands[-1][1]
    if row_rest < 0 or row_rest >= ROW + ROW_GAP:
        raise SystemExit(f"el resto de las filas no cuadra: {row_rest}")


def _header_rules() -> tuple[Decimal, Decimal]:
    """Borde bajo el código y borde sobre el contenido, en mm desde arriba."""
    bands = row_bands()
    if bands[BLANK_ROW][0] <= bands[CODE_ROW][1]:
        raise SystemExit("la fila en blanco no queda debajo del código")
    if bands[CONTENT_ROW][0] <= bands[BLANK_ROW][1]:
        raise SystemExit("el contenido no queda debajo de la fila en blanco")
    return bands[CODE_ROW][1], bands[CONTENT_ROW][0]


def svg() -> str:
    g = guides()
    top = MARGIN
    bottom = PAGE_H - MARGIN
    outer_l, outer_r = g["outer"]
    code_bottom, content_top = _header_rules()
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
            f'<line id="margin-top" x1="{_mm(outer_l)}" y1="{_mm(top)}" '
            f'x2="{_mm(outer_r)}" y2="{_mm(top)}"/>'
        ),
        (
            f'<line id="margin-bottom" x1="{_mm(outer_l)}" y1="{_mm(bottom)}" '
            f'x2="{_mm(outer_r)}" y2="{_mm(bottom)}"/>'
        ),
        (
            f'<line id="margin-left" x1="{_mm(outer_l)}" y1="{_mm(content_top)}" '
            f'x2="{_mm(outer_l)}" y2="{_mm(bottom)}"/>'
        ),
        (
            f'<line id="margin-right" x1="{_mm(outer_r)}" y1="{_mm(content_top)}" '
            f'x2="{_mm(outer_r)}" y2="{_mm(bottom)}"/>'
        ),
    ]
    for group_id, coords in lines:
        parts.append(f'<g id="{group_id}">')
        for x in coords:
            parts.append(
                f'<line x1="{_mm(x)}" y1="{_mm(content_top)}" x2="{_mm(x)}" y2="{_mm(bottom)}"/>'
            )
        parts.append("</g>")
    parts.append("</g>")
    parts.append(
        f'<g id="grid" fill="none" stroke="{GRID}" '
        f'stroke-width="{_mm(STROKE)}" stroke-linecap="butt" '
        f'stroke-dasharray="{_mm(DASH)} {_mm(GAP)}">'
    )
    for (left, right), marks in zip(columns(), subcolumn_marks()):
        for top_y, bot_y in row_bands():
            for x in marks:
                parts.append(
                    f'<line x1="{_mm(x)}" y1="{_mm(top_y)}" x2="{_mm(x)}" y2="{_mm(bot_y)}"/>'
                )
            if top_y != top and top_y != content_top:
                parts.append(
                    f'<line x1="{_mm(left)}" y1="{_mm(top_y)}" x2="{_mm(right)}" y2="{_mm(top_y)}"/>'
                )
            if bot_y != code_bottom:
                parts.append(
                    f'<line x1="{_mm(left)}" y1="{_mm(bot_y)}" x2="{_mm(right)}" y2="{_mm(bot_y)}"/>'
                )
    parts.append("</g>")
    parts.append(
        f'<g id="header-rules" fill="none" stroke="{INK}" '
        f'stroke-width="{_mm(STROKE)}" stroke-linecap="butt">'
    )
    for left, right in columns():
        parts.append(
            f'<line x1="{_mm(left)}" y1="{_mm(code_bottom)}" '
            f'x2="{_mm(right)}" y2="{_mm(code_bottom)}"/>'
        )
        parts.append(
            f'<line x1="{_mm(left)}" y1="{_mm(content_top)}" '
            f'x2="{_mm(right)}" y2="{_mm(content_top)}"/>'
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
    y_bottom = _pt(PAGE_H - bottom)
    y_top = _pt(PAGE_H - top)
    code_bottom, content_top = _header_rules()
    y_content = _pt(PAGE_H - content_top)
    ops.append(f"{_pt(x0)} {y_top} m {_pt(x1)} {y_top} l S")
    ops.append(f"{_pt(x0)} {y_bottom} m {_pt(x1)} {y_bottom} l S")
    ops.append(f"{_pt(x0)} {y_bottom} m {_pt(x0)} {y_content} l S")
    ops.append(f"{_pt(x1)} {y_bottom} m {_pt(x1)} {y_content} l S")
    for pair in (g["central"], g["soft_left"], g["soft_right"]):
        for x in pair:
            ops.append(f"{_pt(x)} {y_bottom} m {_pt(x)} {y_content} l S")
    ops.append(f"{GRID_RGB} RG")
    ops.append(f"[{_pt(DASH)} {_pt(GAP)}] 0 d")
    for (left, right), marks in zip(columns(), subcolumn_marks()):
        for top_y, bot_y in row_bands():
            y_hi = _pt(PAGE_H - top_y)
            y_lo = _pt(PAGE_H - bot_y)
            for x in marks:
                ops.append(f"{_pt(x)} {y_lo} m {_pt(x)} {y_hi} l S")
            if top_y != top and top_y != content_top:
                ops.append(f"{_pt(left)} {y_hi} m {_pt(right)} {y_hi} l S")
            if bot_y != code_bottom:
                ops.append(f"{_pt(left)} {y_lo} m {_pt(right)} {y_lo} l S")
    ops.append("[] 0 d")
    ops.append(f"{INK_RGB} RG")
    ops.append(f"{_pt(STROKE)} w")
    for left, right in columns():
        for y in (code_bottom, content_top):
            rule = _pt(PAGE_H - y)
            ops.append(f"{_pt(left)} {rule} m {_pt(right)} {rule} l S")
    return "\n".join(ops) + "\n"


INK_RGB = "0 0 0"
GRID_RGB = "0.964706 0.698039 0.419608"
TEXT_INSET = Decimal("1")
# Arial: el ascendente es 0,91 em. La línea de base queda dentro de la fila
# y el descendente usa el milímetro de separación. El cuerpo es el alto de la fila.
BASELINE = ROW * Decimal("91") / Decimal("100")
QUESTION_RULES = 2
# Fila 0: código. Fila 1: en blanco. La clase empieza en la fila 2.
CODE_ROW = 0
BLANK_ROW = 1
CONTENT_ROW = 2
DAY48 = ("biblia", "lenguaje", "ciencias", "matematica", "ingles", "ia")
SUBJECT_CODE = {
    "biblia": "bib",
    "lenguaje": "len",
    "ciencias": "cie",
    "matematica": "mat",
    "ingles": "eng",
    "ia": "ia",
}
FONT_RESOURCES = (
    b"<< /Font << "
    b"/F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica "
    b"/Encoding /WinAnsiEncoding >> "
    b"/F2 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold "
    b"/Encoding /WinAnsiEncoding >> "
    b">> >>"
)


def _pdf_document(streams: list[bytes], resources: bytes) -> bytes:
    kids = [3 + 2 * i for i in range(len(streams))]
    objects: list[bytes] = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        (
            b"<< /Type /Pages /Count "
            + str(len(streams)).encode("ascii")
            + b" /Kids ["
            + b" ".join(f"{n} 0 R".encode("ascii") for n in kids)
            + b"] >>"
        ),
    ]
    for index, stream in enumerate(streams):
        objects.append(
            b"<< /Type /Page /Parent 2 0 R "
            + f"/MediaBox [0 0 {_pt(PAGE_W)} {_pt(PAGE_H)}] ".encode("ascii")
            + f"/Contents {4 + 2 * index} 0 R ".encode("ascii")
            + b"/Resources "
            + resources
            + b" >>"
        )
        objects.append(
            b"<< /Length "
            + str(len(stream)).encode("ascii")
            + b" >>\nstream\n"
            + stream
            + b"endstream"
        )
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


def pdf() -> bytes:
    return _pdf_document([_pdf_stream().encode("ascii")], b"<< >>")


def _measure_font(bold: bool = False):
    from PIL import ImageFont

    path = r"C:\Windows\Fonts\arialbd.ttf" if bold else r"C:\Windows\Fonts\arial.ttf"
    return ImageFont.truetype(path, 100)


def _text_width_mm(font, text: str) -> Decimal:
    return Decimal(str(font.getlength(text))) * ROW / Decimal(100)


def _wrap(font, text: str, width: Decimal) -> list[str]:
    words = text.split()
    if not words:
        return []
    lines: list[str] = []
    current = words[0]
    for word in words[1:]:
        trial = f"{current} {word}"
        if _text_width_mm(font, trial) <= width:
            current = trial
        else:
            lines.append(current)
            current = word
    lines.append(current)
    return lines


def _pdf_literal(text: str) -> str:
    raw = text.encode("cp1252")
    parts: list[str] = []
    for byte in raw:
        if byte in (40, 41, 92):
            parts.append("\\" + chr(byte))
        elif 32 <= byte < 127:
            parts.append(chr(byte))
        else:
            parts.append(f"\\{byte:03o}")
    return "(" + "".join(parts) + ")"


def _append_paragraph(items: list[tuple[str, str]], raw: str) -> None:
    """El punto y seguido sigue en el mismo párrafo. El punto y aparte es la línea en blanco."""
    if items and items[-1][0] == "text":
        items[-1] = ("text", items[-1][1] + " " + raw)
        return
    items.append(("text", raw))


def _parse_class(text: str) -> list[tuple[str, str]]:
    items: list[tuple[str, str]] = []
    lines = text.splitlines()
    index = 0
    while index < len(lines):
        raw = lines[index].strip()
        index += 1
        if raw == "@@COL":
            continue
        if not raw:
            if not items or items[-1][0] != "gap":
                items.append(("gap", ""))
            continue
        if raw == "@@HOJA":
            items.append(("sheet", ""))
            continue
        if raw.startswith("@@TITULO ") or raw.startswith("@@SUB "):
            continue
        if raw.startswith("## "):
            items.append(("heading", raw[3:]))
            continue
        if raw.startswith("Lo que aprendes hoy:"):
            items.append(("heading", raw))
            continue
        if raw.startswith("____"):
            items.append(("rule", ""))
            continue
        if re.match(r"^\d+\.\s", raw):
            items.append(("question", raw))
            while index < len(lines) and lines[index].strip().startswith("____"):
                index += 1
            continue
        _append_paragraph(items, raw)
    return items


class _ColumnFlow:
    def __init__(self) -> None:
        self.bands = row_bands()
        self.cols = columns()
        self.pages: list[list[str]] = [[]]
        self.col = 0
        self.row = CONTENT_ROW

    def _advance(self) -> None:
        self.col += 1
        self.row = CONTENT_ROW
        if self.col >= len(self.cols):
            self.pages.append([])
            self.col = 0

    def _slot(self) -> tuple[Decimal, Decimal, Decimal]:
        left, right = self.cols[self.col]
        top, _bottom = self.bands[self.row]
        return left, right, top

    def _text_op(self, text: str, face: str = "/F1") -> None:
        left, right, top = self._slot()
        x = left + TEXT_INSET
        y = top + BASELINE
        self.pages[-1].append(
            "BT "
            + face
            + " "
            + _pt(ROW)
            + " Tf "
            + _pt(x)
            + " "
            + _pt(PAGE_H - y)
            + " Td "
            + _pdf_literal(text)
            + " Tj ET"
        )
        self.row += 1
        if self.row >= len(self.bands):
            self._advance()

    def _rule_op(self) -> None:
        left, right, top = self._slot()
        y = top + BASELINE
        self.pages[-1].append(
            "[] 0 d 0 0 0 RG "
            + _pt(Decimal("0.3"))
            + " w "
            + _pt(left + TEXT_INSET)
            + " "
            + _pt(PAGE_H - y)
            + " m "
            + _pt(right - TEXT_INSET)
            + " "
            + _pt(PAGE_H - y)
            + " l S"
        )
        self.row += 1
        if self.row >= len(self.bands):
            self._advance()

    def _reserve(self, count: int) -> None:
        if count <= len(self.bands) and self.row + count > len(self.bands):
            self._advance()

    def _width(self) -> Decimal:
        # 1 mm de margen extra: Helvetica puede medir un poco más que Arial.
        left, right = self.cols[self.col]
        return right - left - 2 * TEXT_INSET - Decimal("1")

    def text(self, font, value: str, face: str = "/F1") -> None:
        for line in _wrap(font, value, self._width()):
            self._text_op(line, face)

    def heading(self, font, value: str) -> None:
        self.text(font, value, "/F2")

    def question(self, font, value: str) -> None:
        width = self._width()
        lines = _wrap(font, value, width)
        self._reserve(len(lines) + QUESTION_RULES)
        for line in lines:
            self._text_op(line)
        for _ in range(QUESTION_RULES):
            self._rule_op()

    def rule(self) -> None:
        self._rule_op()

    def gap(self) -> None:
        if self.row <= CONTENT_ROW:
            return
        self.row += 1
        if self.row >= len(self.bands):
            self._advance()

    def sheet(self) -> None:
        if self.pages[-1] or self.col or self.row > CONTENT_ROW:
            self.pages.append([])
            self.col = 0
            self.row = CONTENT_ROW


def _day_record() -> dict:
    path = (
        Path(__file__).resolve().parents[1]
        / "frontend"
        / "eoschool"
        / "requirements"
        / "curriculum"
        / "day-sheets"
        / "d48.mppe-day.json"
    )
    return json.loads(path.read_text(encoding="utf-8"))


def _code_line(font, text: str, left: Decimal, right: Decimal, top: Decimal) -> str:
    width = right - left - 2 * TEXT_INSET - Decimal("1")
    lines = _wrap(font, text, width)
    if len(lines) != 1:
        raise SystemExit(f"el código no cabe en la primera fila: {text}")
    x = left + TEXT_INSET
    y = top + BASELINE
    return (
        "BT /F1 "
        + _pt(ROW)
        + " Tf "
        + _pt(x)
        + " "
        + _pt(PAGE_H - y)
        + " Td "
        + _pdf_literal(text)
        + " Tj ET"
    )


def _class_streams(name: str) -> list[bytes]:
    font = _measure_font()
    bold = _measure_font(bold=True)
    record = _day_record()
    level = str(record["grade"]).split()[0]
    week = record["week"]
    day = record["planDay"]
    date = record["calendarDate"]
    subject = SUBJECT_CODE[name]
    source = Path(__file__).resolve().parents[1] / "backend" / "pkg" / "pdf" / "classsrc" / "d48" / f"{name}.txt"
    flow = _ColumnFlow()
    for kind, value in _parse_class(source.read_text(encoding="utf-8")):
        if kind == "sheet":
            flow.sheet()
        elif kind == "gap":
            flow.gap()
        elif kind == "heading":
            flow.heading(bold, value)
        elif kind == "question":
            flow.question(font, value)
        elif kind == "rule":
            flow.rule()
        else:
            flow.text(font, value)
    while flow.pages and not flow.pages[-1] and len(flow.pages) > 1:
        flow.pages.pop()
    if not any(flow.pages):
        raise SystemExit(f"{name} quedó sin texto")
    top = row_bands()[0][0]
    for hoja, ops in enumerate(flow.pages, start=1):
        codes = [
            _code_line(
                font,
                f"{level}.{week}.{day}.{subject}.{hoja}.{column}.{date}",
                left,
                right,
                top,
            )
            for column, (left, right) in enumerate(columns(), start=1)
        ]
        ops[:0] = codes
    grid = _pdf_stream().encode("ascii")
    ink = b"0 0 0 rg\n"
    return [grid + ink + ("\n".join(ops) + "\n").encode("ascii") for ops in flow.pages]


def write_day48(directory: Path | None = None) -> list[Path]:
    folder = (directory or Path(__file__).resolve().parent) / "d48"
    folder.mkdir(parents=True, exist_ok=True)
    paths = []
    for name in DAY48:
        path = folder / f"{name}.pdf"
        path.write_bytes(_pdf_document(_class_streams(name), FONT_RESOURCES))
        paths.append(path)
    return paths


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
    print(f"filas {_mm(ROW)} mm, separacion {_mm(ROW_GAP)} mm, {len(row_bands())} filas")
    print(svg_path)
    print(pdf_path)
    for day in write_day48():
        print(day)


if __name__ == "__main__":
    main()

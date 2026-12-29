package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const defaultSandboxTimeout = 30 * time.Second

// ClientV1DocumentRequest represents a structured request to generate a real Office or PDF document.
type ClientV1DocumentRequest struct {
	Kind       string         // pptx | docx | xlsx | pdf
	Title      string         `json:"title"`
	Spec       map[string]any `json:"spec"`
	ImageFiles map[string][]byte
	Timeout    time.Duration
}

// ClientV1DocumentOutput holds the generated binary document plus a synchronized HTML preview.
type ClientV1DocumentOutput struct {
	Kind        string
	FileName    string
	MimeType    string
	Data        []byte
	PreviewHTML string
	PageCount   int
}

const sandboxPythonScript = `
import html as html_lib
import json
import os
import sys

WORK_DIR = os.path.abspath(sys.argv[1])
SPEC_PATH = os.path.join(WORK_DIR, "spec.json")
with open(SPEC_PATH, "r", encoding="utf-8") as f:
    payload = json.load(f)

kind = payload.get("kind", "").lower()
title = str(payload.get("title") or "Document").strip() or "Document"
spec = payload.get("spec") or {}

THEMES = {
    "midnight": {"bg": "#0F172A", "card": "#1E293B", "ink": "#F8FAFC", "muted": "#94A3B8", "accent": "#38BDF8", "accent2": "#818CF8"},
    "corporate_blue": {"bg": "#F8FAFC", "card": "#FFFFFF", "ink": "#0F172A", "muted": "#475569", "accent": "#1D4ED8", "accent2": "#0EA5E9"},
    "minimal_light": {"bg": "#FFFFFF", "card": "#F4F4F5", "ink": "#18181B", "muted": "#52525B", "accent": "#18181B", "accent2": "#3B82F6"},
    "warm_editorial": {"bg": "#FAF7F2", "card": "#FFFFFF", "ink": "#292524", "muted": "#57534E", "accent": "#B45309", "accent2": "#D97706"},
    "forest_green": {"bg": "#F3F8F5", "card": "#FFFFFF", "ink": "#143326", "muted": "#3F6253", "accent": "#0F766E", "accent2": "#16A34A"},
}

def hex_to_rgb(h):
    h = h.lstrip("#")
    return int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16)

def safe_text(v):
    return "" if v is None else str(v)

def build_pptx():
    from pptx import Presentation
    from pptx.util import Inches, Pt
    from pptx.dml.color import RGBColor
    from pptx.enum.text import PP_ALIGN
    from pptx.enum.shapes import MSO_SHAPE

    theme_name = str(spec.get("theme") or "corporate_blue").lower()
    theme = THEMES.get(theme_name, THEMES["corporate_blue"])
    c_bg = RGBColor(*hex_to_rgb(theme["bg"]))
    c_card = RGBColor(*hex_to_rgb(theme["card"]))
    c_ink = RGBColor(*hex_to_rgb(theme["ink"]))
    c_muted = RGBColor(*hex_to_rgb(theme["muted"]))
    c_accent = RGBColor(*hex_to_rgb(theme["accent"]))
    c_accent2 = RGBColor(*hex_to_rgb(theme["accent2"]))

    prs = Presentation()
    prs.slide_width = Inches(13.333)
    prs.slide_height = Inches(7.5)
    blank = prs.slide_layouts[6]

    def set_bg(slide, color):
        bg = slide.background
        fill = bg.fill
        fill.solid()
        fill.fore_color.rgb = color

    def add_textbox(slide, left, top, width, height, text, font_size=18, bold=False, color=c_ink, align=PP_ALIGN.LEFT):
        box = slide.shapes.add_textbox(Inches(left), Inches(top), Inches(width), Inches(height))
        tf = box.text_frame
        tf.word_wrap = True
        p = tf.paragraphs[0]
        p.alignment = align
        r = p.add_run()
        r.text = safe_text(text)
        r.font.size = Pt(font_size)
        r.font.bold = bold
        r.font.color.rgb = color
        return box

    def add_bullets(slide, left, top, width, height, bullets, font_size=18, color=c_ink):
        box = slide.shapes.add_textbox(Inches(left), Inches(top), Inches(width), Inches(height))
        tf = box.text_frame
        tf.word_wrap = True
        for i, item in enumerate(bullets):
            p = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
            p.space_after = Pt(12)
            r = p.add_run()
            r.text = "•  " + safe_text(item)
            r.font.size = Pt(font_size)
            r.font.color.rgb = color
        return box

    def add_accent_bar(slide, left, top, width, height, color=c_accent):
        shape = slide.shapes.add_shape(MSO_SHAPE.RECTANGLE, Inches(left), Inches(top), Inches(width), Inches(height))
        shape.fill.solid()
        shape.fill.fore_color.rgb = color
        shape.line.fill.background()

    slides_in = spec.get("slides") or []
    subtitle = safe_text(spec.get("subtitle") or "")
    author = safe_text(spec.get("author") or "MouliMouli")

    html_slides = []

    # Cover slide
    cover = prs.slides.add_slide(blank)
    set_bg(cover, c_bg)
    add_accent_bar(cover, 0, 0, 0.32, 7.5, c_accent)
    add_textbox(cover, 1.1, 2.2, 11.2, 1.5, title, font_size=44, bold=True, color=c_ink)
    if subtitle:
        add_textbox(cover, 1.1, 3.85, 10.6, 1.0, subtitle, font_size=22, color=c_muted)
    add_textbox(cover, 1.1, 6.2, 6.0, 0.5, author, font_size=14, color=c_accent)
    cover_img = spec.get("cover_image_path")
    if cover_img and os.path.isfile(os.path.join(WORK_DIR, cover_img)):
        try:
            cover.shapes.add_picture(os.path.join(WORK_DIR, cover_img), Inches(8.6), Inches(1.7), width=Inches(4.0))
        except Exception:
            pass
    html_slides.append(
        f'<section class="slide active cover"><div class="accent-line"></div>'
        f'<h1>{html_lib.escape(title)}</h1>'
        f'<p class="subtitle">{html_lib.escape(subtitle)}</p>'
        f'<div class="meta">{html_lib.escape(author)}</div></section>'
    )

    for idx, s in enumerate(slides_in, start=1):
        sl = prs.slides.add_slide(blank)
        set_bg(sl, c_bg)
        s_title = safe_text(s.get("title") or f"Slide {idx}")
        s_sub = safe_text(s.get("subtitle") or "")
        bullets = s.get("bullets") or []
        left_col = s.get("left_column") or []
        right_col = s.get("right_column") or []
        metrics = s.get("metrics") or []
        table = s.get("table") or {}
        notes = safe_text(s.get("notes") or "")
        img_rel = safe_text(s.get("image_path") or "")

        add_accent_bar(sl, 0.7, 0.55, 0.9, 0.08, c_accent)
        add_textbox(sl, 0.7, 0.72, 11.8, 0.85, s_title, font_size=30, bold=True, color=c_ink)
        if s_sub:
            add_textbox(sl, 0.7, 1.48, 11.8, 0.45, s_sub, font_size=15, color=c_muted)

        body_html_parts = [f'<h2>{html_lib.escape(s_title)}</h2>']
        if s_sub:
            body_html_parts.append(f'<p class="slide-sub">{html_lib.escape(s_sub)}</p>')

        content_top = 2.05 if s_sub else 1.75
        has_image = bool(img_rel and os.path.isfile(os.path.join(WORK_DIR, img_rel)))

        if metrics:
            count = min(len(metrics), 4)
            gap = 0.35
            card_w = (11.9 - gap * (count - 1)) / max(count, 1)
            metric_cards_html = []
            for mi, m in enumerate(metrics[:4]):
                cx = 0.7 + mi * (card_w + gap)
                rect = sl.shapes.add_shape(MSO_SHAPE.ROUNDED_RECTANGLE, Inches(cx), Inches(content_top + 0.15), Inches(card_w), Inches(2.2))
                rect.fill.solid()
                rect.fill.fore_color.rgb = c_card
                rect.line.color.rgb = c_accent2
                rect.line.width = Pt(1)
                add_textbox(sl, cx + 0.25, content_top + 0.4, card_w - 0.5, 0.45, m.get("label", ""), font_size=14, color=c_muted)
                add_textbox(sl, cx + 0.25, content_top + 0.85, card_w - 0.5, 0.85, m.get("value", ""), font_size=34, bold=True, color=c_accent)
                if m.get("note"):
                    add_textbox(sl, cx + 0.25, content_top + 1.75, card_w - 0.5, 0.45, m.get("note", ""), font_size=12, color=c_muted)
                metric_cards_html.append(
                    f'<div class="kpi"><div class="kpi-label">{html_lib.escape(safe_text(m.get("label")))}</div>'
                    f'<div class="kpi-val">{html_lib.escape(safe_text(m.get("value")))}</div>'
                    f'<div class="kpi-note">{html_lib.escape(safe_text(m.get("note")))}</div></div>'
                )
            body_html_parts.append(f'<div class="kpis">{"".join(metric_cards_html)}</div>')
            content_top += 2.6

        if table and table.get("headers"):
            headers = [safe_text(h) for h in table.get("headers", [])]
            rows = table.get("rows") or []
            n_rows = 1 + len(rows)
            n_cols = max(1, len(headers))
            tbl_shape = sl.shapes.add_table(n_rows, n_cols, Inches(0.7), Inches(content_top), Inches(11.9), Inches(min(4.2, 0.55 * n_rows)))
            tbl = tbl_shape.table
            for ci, h in enumerate(headers):
                cell = tbl.cell(0, ci)
                cell.fill.solid()
                cell.fill.fore_color.rgb = c_accent
                p = cell.text_frame.paragraphs[0]
                r = p.add_run()
                r.text = h
                r.font.size = Pt(14)
                r.font.bold = True
                r.font.color.rgb = RGBColor(255, 255, 255)
            for ri, row in enumerate(rows, start=1):
                for ci in range(n_cols):
                    val = safe_text(row[ci]) if ci < len(row) else ""
                    cell = tbl.cell(ri, ci)
                    cell.fill.solid()
                    cell.fill.fore_color.rgb = c_card
                    p = cell.text_frame.paragraphs[0]
                    r = p.add_run()
                    r.text = val
                    r.font.size = Pt(13)
                    r.font.color.rgb = c_ink
            thead = "".join(f"<th>{html_lib.escape(h)}</th>" for h in headers)
            tbody_rows = []
            for row in rows:
                tds = "".join(f"<td>{html_lib.escape(safe_text(row[ci]) if ci < len(row) else '')}</td>" for ci in range(n_cols))
                tbody_rows.append(f"<tr>{tds}</tr>")
            body_html_parts.append(f'<div class="tbl-wrap"><table><thead><tr>{thead}</tr></thead><tbody>{"".join(tbody_rows)}</tbody></table></div>')
        elif left_col or right_col:
            card_w = 5.75
            for cx, col_items in [(0.7, left_col), (6.85, right_col)]:
                rect = sl.shapes.add_shape(MSO_SHAPE.ROUNDED_RECTANGLE, Inches(cx), Inches(content_top), Inches(card_w), Inches(4.5))
                rect.fill.solid()
                rect.fill.fore_color.rgb = c_card
                rect.line.fill.background()
                add_bullets(sl, cx + 0.35, content_top + 0.35, card_w - 0.7, 3.8, col_items, font_size=17, color=c_ink)
            l_html = "".join(f"<li>{html_lib.escape(safe_text(x))}</li>" for x in left_col)
            r_html = "".join(f"<li>{html_lib.escape(safe_text(x))}</li>" for x in right_col)
            body_html_parts.append(f'<div class="cols"><div class="col"><ul>{l_html}</ul></div><div class="col"><ul>{r_html}</ul></div></div>')
        elif bullets:
            bw = 7.2 if has_image else 11.8
            add_bullets(sl, 0.7, content_top, bw, 4.7, bullets, font_size=20, color=c_ink)
            b_html = "".join(f"<li>{html_lib.escape(safe_text(x))}</li>" for x in bullets)
            body_html_parts.append(f'<ul class="bullets">{b_html}</ul>')

        if has_image:
            try:
                sl.shapes.add_picture(os.path.join(WORK_DIR, img_rel), Inches(8.2), Inches(content_top), width=Inches(4.4))
            except Exception:
                pass

        add_textbox(sl, 11.6, 6.95, 1.0, 0.35, f"{idx + 1}", font_size=12, color=c_muted, align=PP_ALIGN.RIGHT)
        if notes:
            sl.notes_slide.notes_text_frame.text = notes
            body_html_parts.append(f'<details class="notes"><summary>Notes</summary><p>{html_lib.escape(notes)}</p></details>')

        html_slides.append(f'<section class="slide">{"".join(body_html_parts)}</section>')

    out_path = os.path.join(WORK_DIR, "output.pptx")
    prs.save(out_path)
    total = len(prs.slides)

    preview_html = f'''<!DOCTYPE html>
<html lang="zh">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=2" />
<title>{html_lib.escape(title)}</title>
<style>
  :root {{ --bg:{theme["bg"]}; --card:{theme["card"]}; --ink:{theme["ink"]}; --muted:{theme["muted"]}; --accent:{theme["accent"]}; --accent2:{theme["accent2"]}; }}
  * {{ box-sizing: border-box; }}
  body {{ margin:0; font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Noto Sans CJK SC", sans-serif; background:var(--bg); color:var(--ink); min-height:100vh; display:flex; flex-direction:column; }}
  main {{ flex:1; padding:18px 16px 84px; display:flex; align-items:stretch; }}
  .slide {{ display:none; width:100%; max-width:960px; margin:0 auto; background:var(--card); border-radius:20px; padding:26px 22px; box-shadow:0 12px 32px rgba(0,0,0,0.08); position:relative; flex-direction:column; justify-content:flex-start; }}
  .slide.active {{ display:flex; }}
  .slide.cover {{ justify-content:center; padding-left:34px; border-left:8px solid var(--accent); }}
  h1 {{ font-size:28px; line-height:1.25; margin:0 0 12px; }}
  h2 {{ font-size:22px; line-height:1.3; margin:0 0 10px; border-left:4px solid var(--accent); padding-left:10px; }}
  .subtitle, .slide-sub {{ color:var(--muted); margin:0 0 14px; font-size:15px; }}
  .meta {{ color:var(--accent); font-size:13px; font-weight:600; margin-top:20px; }}
  .bullets, .col ul {{ margin:8px 0; padding-left:20px; line-height:1.65; font-size:15px; }}
  .bullets li, .col li {{ margin:8px 0; }}
  .cols {{ display:grid; grid-template-columns:1fr; gap:12px; margin-top:8px; }}
  @media (min-width:640px) {{ .cols {{ grid-template-columns:1fr 1fr; }} }}
  .col {{ background:rgba(128,128,128,0.07); border-radius:14px; padding:12px 14px; }}
  .kpis {{ display:grid; grid-template-columns:repeat(auto-fit,minmax(130px,1fr)); gap:10px; margin:10px 0 14px; }}
  .kpi {{ background:rgba(128,128,128,0.07); border:1px solid var(--accent2); border-radius:14px; padding:12px; }}
  .kpi-label {{ font-size:12px; color:var(--muted); }}
  .kpi-val {{ font-size:24px; font-weight:700; color:var(--accent); margin:4px 0; }}
  .kpi-note {{ font-size:11px; color:var(--muted); }}
  .tbl-wrap {{ overflow-x:auto; margin-top:8px; }}
  table {{ width:100%; border-collapse:collapse; font-size:13px; }}
  th {{ background:var(--accent); color:#fff; text-align:left; padding:8px 10px; }}
  td {{ padding:8px 10px; border-bottom:1px solid rgba(128,128,128,0.18); }}
  .notes {{ margin-top:auto; padding-top:14px; font-size:12px; color:var(--muted); }}
  nav {{ position:fixed; left:0; right:0; bottom:0; padding:12px 16px calc(12px + env(safe-area-inset-bottom)); background:var(--card); border-top:1px solid rgba(128,128,128,0.18); display:flex; align-items:center; justify-content:space-between; gap:12px; }}
  button {{ border:none; border-radius:999px; background:var(--accent); color:#fff; font-weight:600; padding:9px 18px; font-size:14px; }}
  button:disabled {{ opacity:0.35; }}
  .pager {{ font-size:13px; font-variant-numeric:tabular-nums; color:var(--muted); }}
</style>
</head>
<body>
<main>{"".join(html_slides)}</main>
<nav>
  <button id="prev">← Prev</button>
  <span class="pager" id="pager">1 / {total}</span>
  <button id="next">Next →</button>
</nav>
<script>
(function(){{
  var slides = Array.prototype.slice.call(document.querySelectorAll('.slide'));
  var idx = 0;
  var prev = document.getElementById('prev');
  var next = document.getElementById('next');
  var pager = document.getElementById('pager');
  function show(n) {{
    idx = Math.max(0, Math.min(slides.length - 1, n));
    slides.forEach(function(s, i){{ s.classList.toggle('active', i === idx); }});
    pager.textContent = (idx + 1) + ' / ' + slides.length;
    prev.disabled = idx === 0;
    next.disabled = idx === slides.length - 1;
  }}
  prev.onclick = function(){{ show(idx - 1); }};
  next.onclick = function(){{ show(idx + 1); }};
  var sx = 0;
  document.addEventListener('touchstart', function(e){{ sx = e.touches[0].clientX; }}, {{passive:true}});
  document.addEventListener('touchend', function(e){{
    var dx = e.changedTouches[0].clientX - sx;
    if (Math.abs(dx) > 50) show(idx + (dx < 0 ? 1 : -1));
  }}, {{passive:true}});
  show(0);
}})();
</script>
</body>
</html>'''
    return {
        "file_path": out_path,
        "file_name": "presentation.pptx",
        "mime_type": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
        "page_count": total,
        "preview_html": preview_html,
    }

def build_docx():
    from docx import Document
    from docx.shared import Pt

    doc = Document()
    subtitle = safe_text(spec.get("subtitle") or "")
    author = safe_text(spec.get("author") or "MouliMouli")
    doc.add_heading(title, level=0)
    if subtitle:
        p = doc.add_paragraph(subtitle)
        p.runs[0].font.size = Pt(12)
    doc.add_paragraph(author)

    html_parts = [f"<h1>{html_lib.escape(title)}</h1>"]
    if subtitle:
        html_parts.append(f'<p class="sub">{html_lib.escape(subtitle)}</p>')
    html_parts.append(f'<p class="meta">{html_lib.escape(author)}</p>')

    for sec in spec.get("sections") or []:
        heading = safe_text(sec.get("heading") or "")
        level = max(1, min(3, int(sec.get("level") or 1)))
        if heading:
            doc.add_heading(heading, level=level)
            html_parts.append(f"<h{level+1}>{html_lib.escape(heading)}</h{level+1}>")
        for para in sec.get("paragraphs") or []:
            t = safe_text(para)
            doc.add_paragraph(t)
            html_parts.append(f"<p>{html_lib.escape(t)}</p>")
        bullets = sec.get("bullets") or []
        if bullets:
            lis = []
            for b in bullets:
                t = safe_text(b)
                doc.add_paragraph(t, style="List Bullet")
                lis.append(f"<li>{html_lib.escape(t)}</li>")
            html_parts.append(f'<ul>{"".join(lis)}</ul>')
        table = sec.get("table") or {}
        if table.get("headers"):
            headers = [safe_text(h) for h in table.get("headers", [])]
            rows = table.get("rows") or []
            t = doc.add_table(rows=1 + len(rows), cols=len(headers))
            t.style = "Table Grid"
            for ci, h in enumerate(headers):
                t.cell(0, ci).text = h
            for ri, row in enumerate(rows, start=1):
                for ci in range(len(headers)):
                    t.cell(ri, ci).text = safe_text(row[ci]) if ci < len(row) else ""
            th = "".join(f"<th>{html_lib.escape(h)}</th>" for h in headers)
            tr = "".join("<tr>" + "".join(f"<td>{html_lib.escape(safe_text(r[ci]) if ci < len(r) else '')}</td>" for ci in range(len(headers))) + "</tr>" for r in rows)
            html_parts.append(f'<div class="tbl"><table><thead><tr>{th}</tr></thead><tbody>{tr}</tbody></table></div>')

    out_path = os.path.join(WORK_DIR, "output.docx")
    doc.save(out_path)
    preview_html = f'''<!DOCTYPE html><html lang="zh"><head><meta charset="utf-8" /><meta name="viewport" content="width=device-width,initial-scale=1" />
<title>{html_lib.escape(title)}</title>
<style>
  body {{ margin:0; padding:24px 18px; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Noto Sans CJK SC",sans-serif; line-height:1.7; color:#18181b; background:#fff; max-width:780px; margin-inline:auto; }}
  @media (prefers-color-scheme:dark) {{ body {{ color:#f4f4f5; background:#111113; }} th {{ background:#27272a; }} td {{ border-color:#27272a; }} }}
  h1 {{ font-size:24px; margin:0 0 8px; }} .sub {{ color:#71717a; margin:0 0 4px; }} .meta {{ color:#3b82f6; font-size:13px; margin-bottom:20px; }}
  .tbl {{ overflow-x:auto; margin:12px 0; }} table {{ width:100%; border-collapse:collapse; font-size:14px; }}
  th, td {{ border:1px solid #e4e4e7; padding:8px 10px; text-align:left; }} th {{ background:#f4f4f5; }}
</style></head><body>{"".join(html_parts)}</body></html>'''
    return {
        "file_path": out_path,
        "file_name": "document.docx",
        "mime_type": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
        "page_count": max(1, len(spec.get("sections") or [])),
        "preview_html": preview_html,
    }

def build_xlsx():
    from openpyxl import Workbook
    from openpyxl.styles import Font, PatternFill
    from openpyxl.utils import get_column_letter

    wb = Workbook()
    sheets = spec.get("sheets") or [{"name": "Sheet1", "headers": ["Item", "Value"], "rows": []}]
    header_fill = PatternFill(start_color="1D4ED8", end_color="1D4ED8", fill_type="solid")
    header_font = Font(color="FFFFFF", bold=True)

    tabs_html = []
    panes_html = []
    for idx, sh in enumerate(sheets):
        name = safe_text(sh.get("name") or f"Sheet{idx+1}")[:31]
        ws = wb.active if idx == 0 else wb.create_sheet(title=name)
        ws.title = name
        headers = [safe_text(h) for h in sh.get("headers") or []]
        rows = sh.get("rows") or []
        if headers:
            ws.append(headers)
            for ci in range(1, len(headers) + 1):
                c = ws.cell(row=1, column=ci)
                c.fill = header_fill
                c.font = header_font
            if sh.get("freeze_header", True):
                ws.freeze_panes = "A2"
        for row in rows:
            ws.append(list(row))
        summary_row = sh.get("summary_row")
        if summary_row:
            ws.append(list(summary_row))
        for ci in range(1, max(len(headers), 1) + 1):
            col_letter = get_column_letter(ci)
            max_len = len(headers[ci-1]) if ci-1 < len(headers) else 8
            for row in rows:
                if ci-1 < len(row):
                    max_len = max(max_len, len(safe_text(row[ci-1])))
            ws.column_dimensions[col_letter].width = min(42, max(12, max_len + 4))

        active_cls = " active" if idx == 0 else ""
        tabs_html.append(f'<button class="tab{active_cls}" onclick="show({idx})">{html_lib.escape(name)}</button>')
        th = "".join(f"<th>{html_lib.escape(h)}</th>" for h in headers)
        tr_list = []
        for r in rows:
            tr_list.append("<tr>" + "".join(f"<td>{html_lib.escape(safe_text(c))}</td>" for c in r) + "</tr>")
        if summary_row:
            tr_list.append('<tr class="sum">' + "".join(f"<td>{html_lib.escape(safe_text(c))}</td>" for c in summary_row) + "</tr>")
        panes_html.append(f'<div class="pane{active_cls}" id="p{idx}"><table><thead><tr>{th}</tr></thead><tbody>{"".join(tr_list)}</tbody></table></div>')

    out_path = os.path.join(WORK_DIR, "output.xlsx")
    wb.save(out_path)
    preview_html = f'''<!DOCTYPE html><html lang="zh"><head><meta charset="utf-8" /><meta name="viewport" content="width=device-width,initial-scale=1" />
<title>{html_lib.escape(title)}</title>
<style>
  body {{ margin:0; padding:16px; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC",sans-serif; background:#fff; color:#18181b; }}
  @media (prefers-color-scheme:dark) {{ body {{ background:#111113; color:#f4f4f5; }} td {{ border-color:#27272a; }} .tab {{ background:#27272a; color:#f4f4f5; }} }}
  h1 {{ font-size:18px; margin:0 0 12px; }}
  .tabs {{ display:flex; gap:8px; overflow-x:auto; margin-bottom:12px; }}
  .tab {{ border:none; border-radius:999px; padding:7px 14px; font-size:13px; background:#f4f4f5; }}
  .tab.active {{ background:#1d4ed8; color:#fff; }}
  .pane {{ display:none; overflow-x:auto; }} .pane.active {{ display:block; }}
  table {{ width:100%; border-collapse:collapse; font-size:13px; }}
  th {{ background:#1d4ed8; color:#fff; text-align:left; padding:8px 10px; white-space:nowrap; }}
  td {{ padding:8px 10px; border-bottom:1px solid #e4e4e7; white-space:nowrap; }}
  .sum td {{ font-weight:700; }}
</style></head><body><h1>{html_lib.escape(title)}</h1><div class="tabs">{"".join(tabs_html)}</div>{"".join(panes_html)}
<script>function show(i){{document.querySelectorAll('.tab,.pane').forEach(function(e){{e.classList.remove('active');}});document.querySelectorAll('.tab')[i].classList.add('active');document.getElementById('p'+i).classList.add('active');}}</script></body></html>'''
    return {
        "file_path": out_path,
        "file_name": "spreadsheet.xlsx",
        "mime_type": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        "page_count": len(sheets),
        "preview_html": preview_html,
    }

def build_pdf():
    from weasyprint import HTML
    raw_html = safe_text(spec.get("html") or "")
    if not raw_html.strip():
        parts = [f"<h1>{html_lib.escape(title)}</h1>"]
        if spec.get("subtitle"):
            parts.append(f'<p class="sub">{html_lib.escape(safe_text(spec.get("subtitle")))}</p>')
        for sec in spec.get("sections") or []:
            if sec.get("heading"):
                parts.append(f'<h2>{html_lib.escape(safe_text(sec.get("heading")))}</h2>')
            for p in sec.get("paragraphs") or []:
                parts.append(f"<p>{html_lib.escape(safe_text(p))}</p>")
            bullets = sec.get("bullets") or []
            if bullets:
                parts.append("<ul>" + "".join(f"<li>{html_lib.escape(safe_text(b))}</li>" for b in bullets) + "</ul>")
        raw_html = f'''<!DOCTYPE html><html lang="zh"><head><meta charset="utf-8" /><title>{html_lib.escape(title)}</title>
<style>
  @page {{ size: A4; margin: 20mm 16mm; @bottom-center {{ content: counter(page) " / " counter(pages); font-size: 9pt; color: #64748b; }} }}
  body {{ font-family: "PingFang SC", "Noto Sans CJK SC", "Microsoft YaHei", sans-serif; color: #0f172a; line-height: 1.65; font-size: 11pt; }}
  h1 {{ font-size: 22pt; color: #1d4ed8; margin-bottom: 4pt; }}
  h2 {{ font-size: 14pt; margin-top: 16pt; border-bottom: 1px solid #cbd5e1; padding-bottom: 4pt; }}
  .sub {{ color: #64748b; margin-top: 0; }}
</style></head><body>{"".join(parts)}</body></html>'''
    out_path = os.path.join(WORK_DIR, "output.pdf")
    doc = HTML(string=raw_html).render()
    doc.write_pdf(out_path)
    return {
        "file_path": out_path,
        "file_name": "document.pdf",
        "mime_type": "application/pdf",
        "page_count": len(doc.pages),
        "preview_html": raw_html,
    }

if kind == "pptx":
    result = build_pptx()
elif kind == "docx":
    result = build_docx()
elif kind == "xlsx":
    result = build_xlsx()
elif kind == "pdf":
    result = build_pdf()
else:
    raise ValueError(f"unsupported document kind: {kind}")

with open(os.path.join(WORK_DIR, "result.json"), "w", encoding="utf-8") as f:
    json.dump(result, f, ensure_ascii=False)
`

// ExecuteClientV1DocumentSandbox generates a real PPTX/DOCX/XLSX/PDF file and a matching HTML preview
// inside an isolated temporary directory (using Docker if CLIENT_V1_SANDBOX_DOCKER_IMAGE is set, else local python3).
func ExecuteClientV1DocumentSandbox(ctx context.Context, req ClientV1DocumentRequest) (*ClientV1DocumentOutput, error) {
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	switch kind {
	case "pptx", "docx", "xlsx", "pdf":
	default:
		return nil, fmt.Errorf("unsupported document kind: %s", req.Kind)
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = defaultSandboxTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	workDir, err := os.MkdirTemp("", "moulimouli-doc-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)

	for relName, data := range req.ImageFiles {
		safeName := filepath.Base(relName)
		if safeName == "" || safeName == "." || safeName == ".." || len(data) == 0 {
			continue
		}
		if err := os.WriteFile(filepath.Join(workDir, safeName), data, 0o600); err != nil {
			return nil, err
		}
	}

	specMap := req.Spec
	if specMap == nil {
		specMap = map[string]any{}
	}
	payload := map[string]any{
		"kind":  kind,
		"title": firstNonEmpty(req.Title, "Document"),
		"spec":  specMap,
	}
	specBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(workDir, "spec.json"), specBytes, 0o600); err != nil {
		return nil, err
	}
	scriptPath := filepath.Join(workDir, "builder.py")
	if err := os.WriteFile(scriptPath, []byte(sandboxPythonScript), 0o600); err != nil {
		return nil, err
	}

	var cmd *exec.Cmd
	if dockerImage := strings.TrimSpace(os.Getenv("CLIENT_V1_SANDBOX_DOCKER_IMAGE")); dockerImage != "" {
		cmd = exec.CommandContext(runCtx, "docker", "run", "--rm",
			"--network=none",
			"--cpus=1",
			"--memory=512m",
			"-v", workDir+":/work",
			dockerImage,
			"python3", "/work/builder.py", "/work",
		)
	} else {
		cmd = exec.CommandContext(runCtx, "python3", scriptPath, workDir)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New("document sandbox failed: " + msg)
	}

	metaRaw, err := os.ReadFile(filepath.Join(workDir, "result.json"))
	if err != nil {
		return nil, err
	}
	var meta struct {
		FilePath    string `json:"file_path"`
		FileName    string `json:"file_name"`
		MimeType    string `json:"mime_type"`
		PageCount   int    `json:"page_count"`
		PreviewHTML string `json:"preview_html"`
	}
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		return nil, err
	}
	// Resolve strictly inside workDir (handles Docker /work path mapping).
	dataPath := filepath.Join(workDir, filepath.Base(meta.FilePath))
	data, err := os.ReadFile(dataPath)
	if err != nil {
		return nil, err
	}
	return &ClientV1DocumentOutput{
		Kind:        kind,
		FileName:    meta.FileName,
		MimeType:    meta.MimeType,
		Data:        data,
		PreviewHTML: meta.PreviewHTML,
		PageCount:   meta.PageCount,
	}, nil
}

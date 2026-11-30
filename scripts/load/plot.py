#!/usr/bin/env python3
"""Render three SVG charts from docs/load/results.csv (no extra deps)."""
import csv
import sys
from pathlib import Path


def bars(path: Path, title: str, xs: list[str], ys: list[float], ylabel: str, color: str) -> None:
    w, h, pad = 720, 280, 48
    ymax = max(ys) if ys else 1
    if ymax <= 0:
        ymax = 1
    inner_w, inner_h = w - 2 * pad, h - 2 * pad
    bw = inner_w / max(len(xs), 1) * 0.6
    parts = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" font-family="sans-serif">',
        f'<rect width="100%" height="100%" fill="#0f1419"/>',
        f'<text x="{pad}" y="24" fill="#e7ecf3" font-size="16">{title}</text>',
        f'<text x="8" y="{pad}" fill="#9fb0c3" font-size="11">{ylabel}</text>',
    ]
    for i, (x, y) in enumerate(zip(xs, ys)):
        bh = (y / ymax) * inner_h
        bx = pad + i * (inner_w / len(xs)) + (inner_w / len(xs) - bw) / 2
        by = pad + inner_h - bh
        parts.append(f'<rect x="{bx:.1f}" y="{by:.1f}" width="{bw:.1f}" height="{bh:.1f}" fill="{color}"/>')
        parts.append(f'<text x="{bx + bw/2:.1f}" y="{h - 16}" fill="#9fb0c3" font-size="12" text-anchor="middle">{x}</text>')
        parts.append(f'<text x="{bx + bw/2:.1f}" y="{by - 6:.1f}" fill="#e7ecf3" font-size="11" text-anchor="middle">{y:g}</text>')
    parts.append("</svg>")
    path.write_text("\n".join(parts), encoding="utf-8")


def main() -> None:
    csv_path = Path(sys.argv[1])
    out = Path(sys.argv[2])
    rows = list(csv.DictReader(csv_path.open()))
    if not rows:
        raise SystemExit("empty csv")
    xs = [r["devices"] for r in rows]
    wr_key = "write_rps"
    bars(out / "write_rate.svg", "Ingest write rate (accepted POSTs / s)", xs,
         [float(r[wr_key]) for r in rows], "rps", "#5b9fd6")
    if "stored_rps" in rows[0] and rows[0]["stored_rps"] != "":
        bars(out / "stored_rate.svg", "ClickHouse stored rate (raw rows / s)", xs,
             [float(r["stored_rps"]) for r in rows], "rps", "#9b7dd4")
    bars(out / "query_latency.svg", "Chart query latency (median, s)", xs,
         [float(r["q1y_s"]) for r in rows], "1y s", "#e0a458")
    # overlay-ish second file for 5m vs 1y as two series approximated by 1y; also dump 5m
    bars(out / "query_latency_5m.svg", "5-minute chart query latency (median, s)", xs,
         [float(r["q5m_s"]) for r in rows], "5m s", "#7dce82")
    bars(out / "resources.svg", "Host CPU during sample (%)", xs,
         [float(r["cpu_pct"]) for r in rows], "%", "#d66b6b")
    if "disk_w_mbs" in rows[0] and rows[0].get("disk_w_mbs", "") != "":
        bars(out / "disk_write.svg", "Host disk write during step (MB/s)", xs,
             [float(r["disk_w_mbs"]) for r in rows], "MB/s", "#c47d4a")
        bars(out / "disk_read.svg", "Host disk read during step (MB/s)", xs,
             [float(r["disk_r_mbs"]) for r in rows], "MB/s", "#4aa3c4")
    print("wrote svgs in", out)


if __name__ == "__main__":
    main()

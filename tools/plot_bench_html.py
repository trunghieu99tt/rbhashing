#!/usr/bin/env python3
"""Parse go test -bench output and emit an HTML line-chart report (Chart.js)."""

from __future__ import annotations

import json
import re
import statistics
import sys
from collections import defaultdict
from pathlib import Path

LINE_RE = re.compile(
    r"^(Benchmark\S+)\s+\d+\s+([\d.]+)\s+ns/op"
)
ITEMS_RE = re.compile(r"([\d.]+)\s+items/op")


def parse_line(line: str) -> tuple[str, float, float | None] | None:
    line = line.strip()
    m = LINE_RE.match(line)
    if not m:
        return None
    name = m.group(1)
    ns = float(m.group(2))
    im = ITEMS_RE.search(line)
    items = float(im.group(1)) if im else None
    return name, ns, items


def parse_benchmark_name(name: str) -> tuple[str, str, str, int]:
    # BenchmarkInsert/rb/int64/4-11
    if not name.startswith("Benchmark"):
        raise ValueError(name)
    rest = name[len("Benchmark") :]
    parts = rest.split("/")
    bench, impl, kt, tail = parts[0], parts[1], parts[2], parts[3]
    size = int(tail.split("-")[0])
    return bench, impl, kt, size


def main() -> None:
    inp = Path(sys.argv[1]) if len(sys.argv) > 1 else Path("results.txt")
    out = Path(sys.argv[2]) if len(sys.argv) > 2 else Path("bench_charts.html")

    raw: dict[str, list[tuple[float, float | None]]] = defaultdict(list)
    with inp.open(encoding="utf-8") as f:
        for line in f:
            p = parse_line(line)
            if not p:
                continue
            name, ns, items = p
            raw[name].append((ns, items))

    # Mean over repeated runs; normalize Insert to ns/item
    series: dict[tuple[str, str, str], dict[int, dict[str, float]]] = defaultdict(
        lambda: defaultdict(dict)
    )

    for name, runs in raw.items():
        bench, impl, kt, size = parse_benchmark_name(name)
        if bench == "Insert":
            per_item = [r[0] / r[1] for r in runs if r[1]]
            if not per_item:
                continue
            y = statistics.fmean(per_item)
            metric = "ns/item (batch insert)"
        else:
            y = statistics.fmean(r[0] for r in runs)
            metric = "ns/op"

        key = (bench, kt, metric)
        series[key][size][impl] = y

    benches_order = ["Insert", "HitLookup", "MissLookup", "Delete", "CacheMiss"]
    keytypes = ["int64", "string"]

    charts_js = []
    chart_id = 0
    for bench in benches_order:
        for kt in keytypes:
            metric = "ns/item (batch insert)" if bench == "Insert" else "ns/op"
            key = (bench, kt, metric)
            if key not in series:
                continue
            by_size = series[key]
            sizes = sorted(by_size.keys())
            rb_y = [by_size[s].get("rb") for s in sizes]
            go_y = [by_size[s].get("gomap") for s in sizes]

            sizes_fmt = ", ".join(f"{s:,}" for s in sizes)
            # e.g. insert_int64_chart.png, hitlookup_string_chart.png
            export_filename = f"{bench.lower()}_{kt}_chart.png"
            charts_js.append(
                {
                    "id": f"c{chart_id}",
                    "exportFilename": export_filename,
                    "title": f"{bench} — keys: {kt}",
                    "subtitle": f"y: {metric}; y-axis log scale; x-axis = exact benchmark sizes (see note below); mean of 6 runs",
                    "sizesLabel": sizes_fmt,
                    "sizes": sizes,
                    "rb": rb_y,
                    "gomap": go_y,
                }
            )
            chart_id += 1

    html = HTML_TEMPLATE.replace("__CHARTS_JSON__", json.dumps(charts_js))
    out.write_text(html, encoding="utf-8")
    print(f"Wrote {out.resolve()} ({len(charts_js)} charts)")


HTML_TEMPLATE = r"""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>rbhashing benchmark charts</title>
  <script src="https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js"></script>
  <style>
    :root { font-family: system-ui, sans-serif; background: #0f1419; color: #e6edf3; }
    body { margin: 0; padding: 1rem 1.5rem 3rem; max-width: 1200px; margin-inline: auto; }
    h1 { font-weight: 600; font-size: 1.25rem; margin-bottom: 0.25rem; }
    p.meta { color: #8b949e; font-size: 0.875rem; margin-top: 0; margin-bottom: 1.5rem; }
    .grid { display: grid; gap: 1.5rem; grid-template-columns: 1fr; }
    @media (min-width: 900px) { .grid { grid-template-columns: 1fr 1fr; } }
    figure {
      margin: 0; padding: 1rem; background: #161b22; border-radius: 8px;
      border: 1px solid #30363d;
    }
    figure h2 { font-size: 0.95rem; margin: 0 0 0.25rem; font-weight: 600; }
    figure .sub { font-size: 0.75rem; color: #8b949e; margin-bottom: 0.5rem; line-height: 1.4; }
    figure .sizes { font-size: 0.8rem; color: #c9d1d9; margin-bottom: 0.75rem; line-height: 1.45; }
    figure .sizes strong { color: #58a6ff; font-weight: 600; }
    .fig-head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 0.5rem; margin-bottom: 0.25rem; }
    .fig-head h2 { flex: 1; min-width: 12rem; margin: 0; }
    button.export-png {
      font: inherit; font-size: 0.8rem; padding: 0.35rem 0.65rem; cursor: pointer;
      background: #21262d; color: #e6edf3; border: 1px solid #30363d; border-radius: 6px;
    }
    button.export-png:hover { background: #30363d; border-color: #58a6ff; }
    .toolbar {
      display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center;
      margin-bottom: 1.25rem;
    }
    button.export-all {
      font: inherit; font-size: 0.875rem; padding: 0.45rem 0.85rem; cursor: pointer;
      background: #238636; color: #fff; border: 1px solid #2ea043; border-radius: 6px; font-weight: 600;
    }
    button.export-all:hover { background: #2ea043; }
    button.export-all:disabled { opacity: 0.5; cursor: not-allowed; }
    .toolbar-hint { font-size: 0.8rem; color: #8b949e; }
    .chart-wrap { position: relative; height: 260px; }
    table.data {
      width: 100%; border-collapse: collapse; font-size: 0.75rem; margin-top: 0.75rem;
      color: #c9d1d9;
    }
    table.data th, table.data td { padding: 0.35rem 0.5rem; text-align: right; border-bottom: 1px solid #30363d; }
    table.data th:first-child, table.data td:first-child { text-align: left; }
    table.data th { color: #8b949e; font-weight: 600; }
  </style>
</head>
<body>
  <h1>Benchmark comparison (rb vs gomap)</h1>
  <p class="meta">
    Insert: y = mean ns per inserted key (per run: ns/op ÷ items/op, then mean of 6 runs). Other benchmarks: ns per operation.
    Y-axis is logarithmic. X-axis uses a <strong>category</strong> for each benchmark size so labels stay exact (log x-axes in Chart.js pick their own tick steps and often skip or mislabel your sizes). Regenerate with: <code>python3 tools/plot_bench_html.py results.txt bench_charts.html</code>
  </p>
  <div class="toolbar">
    <button type="button" class="export-all" id="export-all-zip" title="Single ZIP with every chart PNG">Download all charts (ZIP)</button>
    <span class="toolbar-hint">One file: <code>rbhashing_benchmark_charts.zip</code> — same PNG names as per-chart export.</span>
  </div>
  <div class="grid" id="grid"></div>
  <script src="https://cdn.jsdelivr.net/npm/jszip@3.10.1/dist/jszip.min.js"></script>
  <script>
    const charts = __CHARTS_JSON__;
    const grid = document.getElementById("grid");

    function datasetYs(ys) {
      return ys.map((y) => (y != null && y > 0 ? y : null));
    }

    function formatNs(v) {
      if (v == null) return "—";
      if (v >= 1000) return v.toFixed(1);
      if (v >= 100) return v.toFixed(2);
      return v.toPrecision(4);
    }

    function buildOptions(c) {
      const sizes = c.sizes;
      return {
        responsive: true,
        maintainAspectRatio: false,
        interaction: { mode: "index", intersect: false },
        plugins: {
          legend: { labels: { color: "#e6edf3" } },
          tooltip: {
            callbacks: {
              title: (items) => {
                const i = items[0].dataIndex;
                const n = sizes[i];
                return "Table size: " + n.toLocaleString() + " keys";
              },
              label: (ctx) => {
                const y = ctx.parsed.y;
                return ctx.dataset.label + ": " + formatNs(y) + " ns";
              },
            },
          },
        },
        scales: {
          x: {
            type: "category",
            title: {
              display: true,
              text: "Table size (keys) — one tick per benchmark",
              color: "#8b949e",
            },
            ticks: {
              color: "#8b949e",
              autoSkip: false,
              maxRotation: 45,
              minRotation: 0,
            },
            grid: { color: "#30363d" },
          },
          y: {
            type: "logarithmic",
            title: { display: true, text: "Time (ns)", color: "#8b949e" },
            ticks: {
              color: "#8b949e",
              callback: (v) => Number(v.toPrecision(2)),
            },
            grid: { color: "#30363d" },
          },
        },
      };
    }

    const chartInstances = [];

    for (const c of charts) {
      const fig = document.createElement("figure");
      const outName = c.exportFilename || "chart.png";

      let tableRows = "";
      for (let i = 0; i < c.sizes.length; i++) {
        const sz = c.sizes[i];
        tableRows +=
          "<tr><td>" + sz.toLocaleString() + "</td><td>" + formatNs(c.rb[i]) + "</td><td>" + formatNs(c.gomap[i]) + "</td></tr>";
      }

      fig.innerHTML =
        "<div class=\"fig-head\">" +
        "<h2>" + c.title + "</h2>" +
        "<button type=\"button\" class=\"export-png\" data-chart=\"" + c.id + "\" data-filename=\"" + outName + "\">Export PNG</button>" +
        "</div>" +
        "<div class=\"sub\">" + c.subtitle + "</div>" +
        "<div class=\"sizes\"><strong>Table sizes (keys) in this benchmark:</strong> " + c.sizesLabel + "</div>" +
        "<div class=\"chart-wrap\"><canvas id=\"" + c.id + "\"></canvas></div>" +
        "<table class=\"data\" aria-label=\"Mean ns by table size\">" +
        "<thead><tr><th>Table size (keys)</th><th>rb (mean ns)</th><th>gomap (mean ns)</th></tr></thead>" +
        "<tbody>" + tableRows + "</tbody></table>";

      grid.appendChild(fig);

      const xLabels = c.sizes.map((s) => s.toLocaleString());
      const ch = new Chart(document.getElementById(c.id), {
        type: "line",
        data: {
          labels: xLabels,
          datasets: [
            {
              label: "rb",
              data: datasetYs(c.rb),
              borderColor: "#58a6ff",
              backgroundColor: "rgba(88,166,255,0.1)",
              spanGaps: false,
              tension: 0.15,
            },
            {
              label: "gomap",
              data: datasetYs(c.gomap),
              borderColor: "#3fb950",
              backgroundColor: "rgba(63,185,80,0.1)",
              spanGaps: false,
              tension: 0.15,
            },
          ],
        },
        options: buildOptions(c),
      });
      chartInstances.push({
        id: c.id,
        chart: ch,
        exportFilename: outName,
      });
    }

    function chartToDataUrl(chart) {
      return typeof chart.toBase64Image === "function"
        ? chart.toBase64Image("image/png", 1)
        : chart.canvas.toDataURL("image/png");
    }

    function triggerPngDownload(chart, filename) {
      const a = document.createElement("a");
      a.href = chartToDataUrl(chart);
      a.download = filename;
      a.click();
    }

    document.getElementById("export-all-zip").addEventListener("click", async () => {
      const btn = document.getElementById("export-all-zip");
      if (typeof JSZip === "undefined") {
        alert("JSZip failed to load (check network). Use per-chart Export PNG buttons instead.");
        return;
      }
      btn.disabled = true;
      try {
        const zip = new JSZip();
        for (const item of chartInstances) {
          const dataUrl = chartToDataUrl(item.chart);
          const comma = dataUrl.indexOf(",");
          const b64 = comma >= 0 ? dataUrl.slice(comma + 1) : dataUrl;
          zip.file(item.exportFilename, b64, { base64: true });
        }
        const blob = await zip.generateAsync({ type: "blob" });
        const a = document.createElement("a");
        a.href = URL.createObjectURL(blob);
        a.download = "rbhashing_benchmark_charts.zip";
        a.click();
        URL.revokeObjectURL(a.href);
      } catch (e) {
        console.error(e);
        alert("Could not build ZIP: " + (e && e.message ? e.message : e));
      } finally {
        btn.disabled = false;
      }
    });

    grid.addEventListener("click", (ev) => {
      const btn = ev.target.closest("button.export-png");
      if (!btn) return;
      const id = btn.getAttribute("data-chart");
      const name = btn.getAttribute("data-filename") || "chart.png";
      const found = chartInstances.find((x) => x.id === id);
      if (!found) return;
      triggerPngDownload(found.chart, name);
    });
  </script>
</body>
</html>
"""


if __name__ == "__main__":
    main()

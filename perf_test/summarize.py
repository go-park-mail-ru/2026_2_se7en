#!/usr/bin/env python3

import json
import statistics
import sys
from pathlib import Path


def load(directory, name):
    return json.loads((directory / f"{name}.json").read_text())


def format_report(report):
    latency = report["latencies"]
    return (
        f"{report['requests']} запросов, "
        f"{(report['duration'] + report['wait']) / 1e9:.2f} с, "
        f"{report['throughput']:.2f} RPS, "
        f"p50 {latency['50th'] / 1e6:.2f} мс, "
        f"p95 {latency['95th'] / 1e6:.2f} мс, "
        f"ошибок {report['requests'] - int(report['requests'] * report['success'] + 0.5)}"
    )


def main(directory):
    print(f"- POST: {format_report(load(directory, 'create'))}.")
    for phase, label in (
        ("baseline", "Исходный запрос"),
        ("iteration1", "Ограничение до JOIN"),
        ("optimized", "Ограничение и точечный поиск цитат"),
    ):
        reports = [load(directory, f"{phase}-{i}") for i in range(1, 4)]
        print(f"- {label}:")
        for i, report in enumerate(reports, start=1):
            print(f"  - Прогон {i}: {format_report(report)}.")
        rps = statistics.median(report["throughput"] for report in reports)
        p95 = statistics.median(report["latencies"]["95th"] for report in reports) / 1e6
        print(f"  - Медианы трёх прогонов: {rps:.2f} RPS и p95 {p95:.2f} мс.")


if __name__ == "__main__":
    main(Path(sys.argv[1]))

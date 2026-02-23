#!/usr/bin/env python3
import argparse
import sys

import matplotlib.dates as mdates
import matplotlib.pyplot as plt
import pandas as pd


def parse_args():
    parser = argparse.ArgumentParser(
        description="Graph solar logger CSV data",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="Examples:\n"
               "  python make-graph.py data/2026-02-20.csv\n"
               "  python make-graph.py data/*.csv --from 2026-02-19 --to 2026-02-20T12:00",
    )
    parser.add_argument("csv_files", nargs="+", help="Path(s) to solar logger CSV file(s)")
    parser.add_argument("--from", dest="from_dt", metavar="DATETIME",
                        help="Start of date range (e.g. 2026-02-19 or 2026-02-19T08:00)")
    parser.add_argument("--to", dest="to_dt", metavar="DATETIME",
                        help="End of date range (e.g. 2026-02-20 or 2026-02-20T18:00)")
    return parser.parse_args()


def detect_sensors(df):
    """Return sensor names inferred from columns ending in _power_W."""
    return [col[: -len("_power_W")] for col in df.columns if col.endswith("_power_W")]


def main():
    args = parse_args()

    df = pd.concat([pd.read_csv(f) for f in args.csv_files], ignore_index=True)
    df["timestamp"] = pd.to_datetime(df["timestamp"])
    df = df.sort_values("timestamp").reset_index(drop=True)

    if args.from_dt:
        df = df[df["timestamp"] >= pd.to_datetime(args.from_dt)]
    if args.to_dt:
        df = df[df["timestamp"] <= pd.to_datetime(args.to_dt)]
    df = df.reset_index(drop=True)

    if df.empty:
        print("Error: no data in the specified date range", file=sys.stderr)
        sys.exit(1)

    sensors = detect_sensors(df)
    if not sensors:
        print("Error: no sensor columns found (expected columns like <name>_power_W)", file=sys.stderr)
        sys.exit(1)

    print(f"Sensors: {', '.join(sensors)}")

    # Moving average for power (window = ~40 readings, centred)
    window = 40
    for s in sensors:
        df[f"{s}_power_W_ma"] = (
            df[f"{s}_power_W"].rolling(window=window, center=True, min_periods=1).mean()
        )

    # Energy stats
    df["delta_t_s"] = df["timestamp"].diff().dt.total_seconds().fillna(0)
    duration_hours = (df["timestamp"].iloc[-1] - df["timestamp"].iloc[0]).total_seconds() / 3600
    print(f"Duration: {duration_hours:.2f} h  ({df['timestamp'].iloc[0]} to {df['timestamp'].iloc[-1]})")
    for s in sensors:
        total_wh = (df[f"{s}_power_W"] * df["delta_t_s"]).sum() / 3600
        avg_24h = total_wh / duration_hours * 24
        print(f"  {s}: total {total_wh:.2f} Wh, avg {avg_24h:.2f} Wh/day")

    # Daily total energy per sensor
    df["date"] = df["timestamp"].dt.date
    for s in sensors:
        df[f"{s}_energy_Wh"] = df[f"{s}_power_W"] * df["delta_t_s"] / 3600
    daily_wh = df.groupby("date")[[f"{s}_energy_Wh" for s in sensors]].sum()

    # ── Plots ────────────────────────────────────────────────────────────────
    fig, axes = plt.subplots(3, 1, figsize=(14, 12))

    # Subplot 1 – power over time (moving average)
    ax1 = axes[0]
    for s in sensors:
        total_wh = (df[f"{s}_power_W"] * df["delta_t_s"]).sum() / 3600
        avg_24h = total_wh / duration_hours * 24
        ax1.plot(
            df["timestamp"],
            df[f"{s}_power_W_ma"],
            label=f"{s}  (avg {avg_24h:.1f} Wh/day)",
            linewidth=1.5,
        )
    ax1.set_ylabel("Power (W)")
    ax1.set_title("Power Over Time (moving average)")
    ax1.grid(True)
    ax1.legend()
    ax1.xaxis.set_major_locator(mdates.AutoDateLocator())
    ax1.xaxis.set_major_formatter(mdates.DateFormatter("%m-%d %H:%M"))
    plt.setp(ax1.xaxis.get_majorticklabels(), rotation=45, ha="right")

    # Subplot 2 – voltage over time
    ax2 = axes[1]
    for s in sensors:
        vcol = f"{s}_voltage_V"
        if vcol in df.columns:
            ax2.plot(df["timestamp"], df[vcol], label=s, linewidth=1.0, alpha=0.8)
    ax2.axhline(9.0, color="red", linestyle="--", linewidth=1.0, alpha=0.7, label="9.0 V")
    ax2.axhline(11.1, color="orange", linestyle="--", linewidth=1.0, alpha=0.7, label="11.1 V")
    ax2.set_ylabel("Voltage (V)")
    ax2.set_title("Voltage Over Time")
    ax2.grid(True)
    ax2.legend()
    ax2.xaxis.set_major_locator(mdates.AutoDateLocator())
    ax2.xaxis.set_major_formatter(mdates.DateFormatter("%m-%d %H:%M"))
    plt.setp(ax2.xaxis.get_majorticklabels(), rotation=45, ha="right")

    # Subplot 3 – daily total energy (bar chart)
    ax3 = axes[2]
    n = len(sensors)
    width = 0.8 / n
    xs = range(len(daily_wh))
    for i, s in enumerate(sensors):
        offsets = [x + (i - (n - 1) / 2) * width for x in xs]
        ax3.bar(offsets, daily_wh[f"{s}_energy_Wh"], width=width, label=s)
    ax3.set_ylabel("Total Energy (Wh)")
    ax3.set_title("Daily Total Energy")
    ax3.set_xticks(list(xs))
    ax3.set_xticklabels([str(d) for d in daily_wh.index], rotation=45, ha="right")
    ax3.grid(True, axis="y")
    ax3.legend()

    plt.tight_layout()
    plt.show()


if __name__ == "__main__":
    main()

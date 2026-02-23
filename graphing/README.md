# Solar Logger Graphing

Generates power, voltage, and daily average power graphs from a solar-logger CSV file.

## Setup (one-time)

```bash
cd graphing
python3 -m venv .venv
source .venv/bin/activate
pip install -r requirements.txt
```

## Usage

1. Copy the CSV log file from the device into the `data/` folder.
2. Activate the virtual environment (if not already active):

   ```bash
   source .venv/bin/activate
   ```

3. Run the script:

   ```bash
   python make-graph.py data/your-log-file.csv
   ```

## Output

Three stacked graphs are displayed:

- **Power over time** — moving average of power per sensor, with average Wh/day in the legend
- **Voltage over time** — raw voltage readings per sensor
- **Daily average power** — bar chart of average power per sensor, grouped by day

Energy stats are also printed to the terminal.

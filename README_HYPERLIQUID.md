# Hyperliquid Token Price Tracker

This project provides tools to track token prices from Hyperliquid DEX and analyze price changes over time.

## Features

- Fetch token prices from Hyperliquid DEX
- Store historical price data
- Calculate price changes over different time intervals (1h, 4h, 12h, 1d, 7d)
- Identify top gainers and losers

## Scripts

### 1. Export Hyperliquid Tokens

Exports all tokens from Hyperliquid DEX to a JSON file.

```bash
go run scripts/export_hyperliquid.go [output_file]
```

- `output_file`: Optional. The output file name (default: hyperliquid_tokens.json)

### 2. Hyperliquid Daemon

Runs a daemon that periodically fetches token prices from Hyperliquid DEX and saves them to files.

```bash
go run scripts/hyperliquid_daemon.go [interval] [output_dir]
```

- `interval`: Optional. The interval between fetches (default: 1h)
- `output_dir`: Optional. The directory to save files to (default: data)

### 3. Analyze Price Changes

Analyzes price changes between the latest data and a previous snapshot.

```bash
go run scripts/analyze_price_changes.go <data_directory> [interval]
```

- `data_directory`: Required. The directory containing the token data files
- `interval`: Optional. The time interval to analyze (1h, 4h, 12h, 1d, 7d) (default: 1h)

## Usage Examples

### Setup

First, create a directory to store the token data:

```bash
mkdir -p data
```

### Fetch Initial Data

```bash
go run scripts/export_hyperliquid.go data/hyperliquid_tokens_latest.json
```

### Run the Daemon

```bash
# Fetch data every hour
go run scripts/hyperliquid_daemon.go 1h data
```

### Analyze Price Changes

After collecting data for some time, you can analyze price changes:

```bash
# Analyze 1-hour price changes
go run scripts/analyze_price_changes.go data 1h

# Analyze 1-day price changes
go run scripts/analyze_price_changes.go data 1d
```

## Setting Up as a Service

### Using systemd (Linux)

Create a systemd service file:

```bash
sudo nano /etc/systemd/system/hyperliquid-daemon.service
```

Add the following content:

```
[Unit]
Description=Hyperliquid Token Price Tracker
After=network.target

[Service]
Type=simple
User=your_username
WorkingDirectory=/path/to/project
ExecStart=/usr/local/go/bin/go run scripts/hyperliquid_daemon.go 1h data
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

Enable and start the service:

```bash
sudo systemctl daemon-reload
sudo systemctl enable hyperliquid-daemon
sudo systemctl start hyperliquid-daemon
```

### Using cron

Add a cron job to run the export script every hour:

```bash
crontab -e
```

Add the following line:

```
0 * * * * cd /path/to/project && /usr/local/go/bin/go run scripts/export_hyperliquid.go data/hyperliquid_tokens_$(date +\%Y\%m\%d_\%H\%M\%S).json
```

## Data Format

The token data is stored in JSON format:

```json
[
  {
    "blockchain": "hyperliquid_dex",
    "address": "BTC",
    "symbol": "BTC",
    "name": "BTC",
    "price_usd": 84555.5,
    "timestamp": "2025-04-13T19:22:42+07:00"
  },
  ...
]
```

## License

MIT

# Hyperliquid Token Price Tracker

This project provides tools to track token prices from Hyperliquid DEX and analyze price changes over time.

## Features

- Fetch token prices from Hyperliquid DEX
- Store historical price data
- Calculate price changes over different time intervals (1h, 4h, 12h, 1d, 7d)
- Identify top gainers and losers

## Scripts

### 1. Hyperliquid Importer

Imports token data from Hyperliquid DEX into the database.

```bash
go run scripts/hyperliquid_importer.go [command]
```

Commands:

- `import-tokens`: Import all tokens from Hyperliquid
- `import-prices`: Import latest prices from Hyperliquid
- `daemon`: Run as a daemon, periodically importing prices

### 2. Analyze Price Changes

Analyzes price changes between the latest data and a previous snapshot.

```bash
go run scripts/analyze_price_changes.go <data_directory> [interval]
```

- `data_directory`: Required. The directory containing the token data files
- `interval`: Optional. The time interval to analyze (1h, 4h, 12h, 1d, 7d) (default: 1h)

## Usage Examples

### Setup

No special setup is required as token data is stored in the database.

### Import Tokens

```bash
# Import all tokens from Hyperliquid
go run scripts/hyperliquid_importer.go import-tokens
```

### Import Prices

```bash
# Import latest prices from Hyperliquid
go run scripts/hyperliquid_importer.go import-prices
```

### Run as Daemon

```bash
# Run as daemon, periodically importing prices
go run scripts/hyperliquid_importer.go daemon
```

## Setting Up as a Service

### Using systemd (Linux)

Create a systemd service file:

```bash
sudo nano /etc/systemd/system/hyperliquid-daemon.service
```

Add the following content:

```ini
[Unit]
Description=Hyperliquid Token Price Tracker
After=network.target

[Service]
Type=simple
User=your_username
WorkingDirectory=/path/to/project
ExecStart=/usr/local/go/bin/go run scripts/hyperliquid_importer.go daemon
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

```cron
0 * * * * cd /path/to/project && /usr/local/go/bin/go run scripts/hyperliquid_importer.go import-prices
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

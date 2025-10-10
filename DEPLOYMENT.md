# Deployment Guide - Purro Core

Hướng dẫn deploy ứng dụng Purro Core lên on-premise server sử dụng Docker và GitHub Actions.

## 📋 Yêu cầu

### Trên Server
- Docker version 20.10+
- Docker Compose version 2.0+
- SSH access
- Port 8080 mở (hoặc port bạn config trong `.env`)

### Trên GitHub
- Repository có quyền package write
- GitHub Actions enabled

## 🚀 Setup Lần Đầu

### 1. Chuẩn bị Server

```bash
# SSH vào server
ssh user@your-server

# Cài Docker (nếu chưa có)
curl -fsSL https://get.docker.com -o get-docker.sh
sudo sh get-docker.sh
sudo usermod -aG docker $USER
newgrp docker

# Cài Docker Compose (nếu chưa có)
sudo curl -L "https://github.com/docker/compose/releases/latest/download/docker-compose-$(uname -s)-$(uname -m)" -o /usr/local/bin/docker-compose
sudo chmod +x /usr/local/bin/docker-compose

# Tạo thư mục deploy
sudo mkdir -p /opt/purro-core
sudo chown $USER:$USER /opt/purro-core
cd /opt/purro-core
```

### 2. Tạo file .env trên server

```bash
cd /opt/purro-core

# Copy template
cat > .env << 'ENVFILE'
# App Configuration
APP_NAME=Purro Token Price API
APP_VERSION=1.0
APP_PORT=8080
APP_DEBUG=false

# Database Configuration
DB_HOST=your-database-host
DB_PORT=5432
DB_USER=your-db-user
DB_PASSWORD=your-db-password
DB_DATABASE=purro_wallet
DB_SSLMODE=require
DB_MAX_IDLE_CONNS=10
DB_MAX_OPEN_CONNS=100
DB_CONN_MAX_LIFETIME=1h

# Blockchain Configuration
BLOCKCHAIN_RPC_URL=https://rpc.hyperliquid.xyz/evm
BLOCKCHAIN_CHAIN_ID=999
BLOCKCHAIN_GAS_PRICE_GWEI=20
BLOCKCHAIN_TX_RETRY=3
BLOCKCHAIN_RPC_TIMEOUT=30s

# External API Configuration
EXTERNAL_API_BASE_URL=https://api.hyperliquid.xyz
EXTERNAL_API_TIMEOUT=30s
EXTERNAL_API_KEY=

# Etherscan API Configuration
ETHERSCAN_API_KEYS=your-key1,your-key2

# Token Price Configuration
TOKEN_PRICE_CLEANUP_DAYS=90
TOKEN_PRICE_IMPORT_INTERVAL=1h

# Trading Bot
TRADING_BOT_ENCRYPTION_KEY=your-encryption-key
ENVFILE

# Edit file với giá trị thật
nano .env  # hoặc vim .env

# Bảo mật file .env
chmod 600 .env
```

### 3. Cấu hình GitHub Secrets

Vào **Settings → Secrets and variables → Actions** của repo, thêm các secrets sau:

| Secret Name | Description | Example |
|------------|-------------|---------|
| `SSH_PRIVATE_KEY` | Private SSH key để connect vào server | `-----BEGIN OPENSSH PRIVATE KEY-----...` |
| `SERVER_HOST` | IP hoặc domain của server | `192.168.1.100` hoặc `api.purro.com` |
| `SERVER_USER` | Username SSH | `ubuntu` |
| `DEPLOY_PATH` | Đường dẫn thư mục deploy | `/opt/purro-core` |

#### Tạo SSH Key (nếu chưa có)

```bash
# Trên máy local
ssh-keygen -t ed25519 -C "github-actions-deploy" -f ~/.ssh/purro_deploy

# Copy public key lên server
ssh-copy-id -i ~/.ssh/purro_deploy.pub user@your-server

# Test connection
ssh -i ~/.ssh/purro_deploy user@your-server

# Copy private key content và paste vào GitHub Secret SSH_PRIVATE_KEY
cat ~/.ssh/purro_deploy
```

## 📦 Deploy

### Cách 1: Deploy qua GitHub Actions (Recommended)

1. Vào tab **Actions** trên GitHub repo
2. Chọn workflow **"Deploy to On-Premise Server"**
3. Click **"Run workflow"**
4. Chọn branch muốn deploy: `main`, `dev`, hoặc `staging`
5. Nhập environment name (vd: `production`)
6. Click **"Run workflow"**

Workflow sẽ tự động:
- ✅ Build Docker image từ branch bạn chọn
- ✅ Push image lên GitHub Container Registry
- ✅ SSH vào server
- ✅ Pull image mới nhất
- ✅ Stop container cũ
- ✅ Start container mới với `.env` có sẵn trên server
- ✅ Health check
- ✅ Clean up old images

### Cách 2: Deploy Manual trên Server

```bash
# SSH vào server
ssh user@your-server
cd /opt/purro-core

# Login vào GitHub Container Registry
echo "YOUR_GITHUB_TOKEN" | docker login ghcr.io -u YOUR_GITHUB_USERNAME --password-stdin

# Pull image mới nhất
docker pull ghcr.io/your-org/purro-core:main-latest

# Restart services
docker-compose down
docker-compose up -d

# Xem logs
docker-compose logs -f

# Check health
curl http://localhost:8080/health
```

## 🔧 Quản lý

### Xem logs
```bash
ssh user@your-server
cd /opt/purro-core

# Real-time logs
docker-compose logs -f

# Last 100 lines
docker-compose logs --tail=100

# Specific service
docker-compose logs -f purro-core
```

### Restart service
```bash
docker-compose restart
```

### Stop service
```bash
docker-compose down
```

### Update .env
```bash
# SSH vào server
ssh user@your-server
cd /opt/purro-core

# Edit .env
nano .env

# Restart để apply changes
docker-compose restart
```

### Check container status
```bash
docker-compose ps
docker-compose top
```

### Clean up old images
```bash
docker image prune -a
```

## 🔒 Bảo mật

### File .env
```bash
# Đảm bảo .env chỉ readable bởi owner
chmod 600 /opt/purro-core/.env

# Backup .env thường xuyên (lưu ở nơi an toàn)
cp .env .env.backup.$(date +%Y%m%d)
```

### Firewall
```bash
# Chỉ mở port cần thiết
sudo ufw allow 22/tcp    # SSH
sudo ufw allow 8080/tcp  # Application (hoặc reverse proxy)
sudo ufw enable
```

### SSL/TLS
Nên dùng reverse proxy (Nginx/Caddy) để handle SSL:

```bash
# Nginx example
sudo apt install nginx certbot python3-certbot-nginx

# Configure nginx
sudo nano /etc/nginx/sites-available/purro-core

# Example config:
# server {
#     listen 80;
#     server_name api.purro.com;
#     location / {
#         proxy_pass http://localhost:8080;
#         proxy_set_header Host $host;
#         proxy_set_header X-Real-IP $remote_addr;
#     }
# }

# Enable site
sudo ln -s /etc/nginx/sites-available/purro-core /etc/nginx/sites-enabled/
sudo nginx -t
sudo systemctl reload nginx

# Get SSL certificate
sudo certbot --nginx -d api.purro.com
```

## 🐛 Troubleshooting

### Container không start
```bash
# Check logs
docker-compose logs

# Check .env file
cat .env | grep -v "PASSWORD\|KEY"

# Test database connection
docker-compose exec purro-core wget -O- http://localhost:8080/health
```

### Port conflict
```bash
# Check port usage
sudo netstat -tlnp | grep 8080

# Change port in .env
nano .env  # Edit APP_PORT=8081
docker-compose restart
```

### Out of disk space
```bash
# Check disk usage
df -h

# Clean up Docker
docker system prune -a --volumes
```

### Permission denied
```bash
# Fix ownership
sudo chown -R $USER:$USER /opt/purro-core

# Fix Docker socket
sudo chmod 666 /var/run/docker.sock
```

## 📊 Monitoring

### Health Check Endpoint
```bash
curl http://localhost:8080/health
# Response: OK (200)
```

### API Documentation
```
http://your-server:8080/swagger/
```

### Container Stats
```bash
docker stats purro-core-app
```

## 🔄 Rollback

Nếu deployment có vấn đề:

```bash
# Xem available images
docker images | grep purro-core

# Rollback về version cũ
docker tag ghcr.io/your-org/purro-core:main-123 ghcr.io/your-org/purro-core:main-latest
docker-compose up -d
```

## 📝 Notes

- File `.env` **CHỈ TỒN TẠI TRÊN SERVER**, không bao giờ commit vào Git
- Backup `.env` thường xuyên
- Monitor disk space (Docker images có thể chiếm nhiều dung lượng)
- Review logs định kỳ
- Update dependencies thường xuyên

## 🆘 Support

Nếu gặp vấn đề, check:
1. Container logs: `docker-compose logs`
2. Server resources: `htop`, `df -h`
3. Network connectivity: `curl http://localhost:8080/health`
4. Database connection: Check DB_HOST, DB_PASSWORD trong .env

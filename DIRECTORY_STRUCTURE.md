# Directory Structure - Purro Core Deployment

Hướng dẫn cấu trúc thư mục cho deployment với config và runtime tách biệt.

## 📁 Directory Layout

```
Server File System:

/etc/pi/webapps/purro/purro-core/          ← CONFIG_PATH (Cấu hình)
└── .env                                    ← Environment variables (sensitive data)

/srv/pi/webapps/purro/purro-core/          ← RUNTIME_PATH (Runtime)
├── docker-compose.yml                      ← Copied from GitHub during deploy
└── (container runs here)
```

## 🎯 Lý do tách biệt:

| Directory | Mục đích | Chứa gì | Quyền |
|-----------|----------|---------|-------|
| `/etc/pi/webapps/purro/purro-core/` | **Config** | `.env` (secrets, passwords) | `600` (chỉ owner đọc) |
| `/srv/pi/webapps/purro/purro-core/` | **Runtime** | `docker-compose.yml`, logs | `755` (có thể share) |

**Best practices:**
- `/etc/` = System config (Linux standard)
- `/srv/` = Service data (Linux standard)
- Config và runtime tách biệt → Dễ backup, bảo mật hơn

---

## 🚀 Setup lần đầu trên Server

### **Bước 1: Tạo directories**

```bash
# SSH vào server
ssh your-server

# Tạo config directory
sudo mkdir -p /etc/pi/webapps/purro/purro-core
sudo chown $USER:$USER /etc/pi/webapps/purro/purro-core

# Tạo runtime directory
sudo mkdir -p /srv/pi/webapps/purro/purro-core
sudo chown $USER:$USER /srv/pi/webapps/purro/purro-core
```

### **Bước 2: Tạo .env file (CHỈ LÀM 1 LẦN)**

```bash
# CD vào config directory
cd /etc/pi/webapps/purro/purro-core

# Tạo .env
nano .env
```

**Paste nội dung:**
```env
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
```

**Bảo mật file:**
```bash
# Chỉ owner có thể đọc/ghi
chmod 600 /etc/pi/webapps/purro/purro-core/.env

# Verify
ls -la /etc/pi/webapps/purro/purro-core/.env
# Output: -rw------- 1 user user ... .env
```

### **Bước 3: Verify directories**

```bash
# Check config directory
ls -la /etc/pi/webapps/purro/purro-core/
# Output: .env

# Check runtime directory (sẽ trống, docker-compose.yml được copy tự động)
ls -la /srv/pi/webapps/purro/purro-core/
# Output: (empty hoặc chỉ có files cũ)
```

---

## 🔐 GitHub Secrets cần thêm

Vào **GitHub → Settings → Secrets → Actions**, thêm:

| Secret Name | Giá trị | Mô tả |
|-------------|---------|-------|
| `SSH_PRIVATE_KEY` | `-----BEGIN OPENSSH...` | Private key SSH |
| `SERVER_HOST` | `192.168.1.100` | IP/domain server |
| `SERVER_USER` | `pi` hoặc `ubuntu` | Username SSH |
| `GH_PAT` | `ghp_xxxxxxxxxxxx` | GitHub Personal Access Token |
| `CONFIG_PATH` | `/etc/pi/webapps/purro/purro-core` | **Đường dẫn config** ⭐ |
| `RUNTIME_PATH` | `/srv/pi/webapps/purro/purro-core` | **Đường dẫn runtime** ⭐ |

**TỔNG CỘNG: 6 SECRETS**

---

## 🔄 Deploy Flow

### **Khi chạy GitHub Actions workflow:**

```
1. GitHub Actions build image
   ↓
2. Push to ghcr.io/purrowallet/purro-core:dev-latest
   ↓
3. SSH vào server
   ↓
4. Copy docker-compose.yml → /srv/pi/webapps/purro/purro-core/
   ↓
5. CD vào /srv/pi/webapps/purro/purro-core/
   ↓
6. Set ENV_FILE=/etc/pi/webapps/purro/purro-core/.env
   ↓
7. docker pull ghcr.io/.../purro-core:dev-latest
   ↓
8. docker-compose down
   ↓
9. docker-compose up -d
   (Đọc .env từ /etc/pi/webapps/purro/purro-core/)
   ↓
10. Container chạy! ✅
```

---

## 📊 File Structure sau khi deploy

### **Config Directory (Không thay đổi):**
```
/etc/pi/webapps/purro/purro-core/
└── .env  ← Không bị ghi đè, giữ nguyên mãi mãi
```

### **Runtime Directory (Được update mỗi lần deploy):**
```
/srv/pi/webapps/purro/purro-core/
└── docker-compose.yml  ← Được copy từ GitHub mỗi lần deploy
```

### **Docker Container:**
```
Container purro-core-app
├── Image: ghcr.io/purrowallet/purro-core:dev-latest
└── Env vars: Loaded từ /etc/pi/webapps/purro/purro-core/.env
```

---

## 🛠️ Quản lý

### **Update .env (Manual):**
```bash
ssh your-server
nano /etc/pi/webapps/purro/purro-core/.env
# Edit config...

# Restart để apply
cd /srv/pi/webapps/purro/purro-core
docker-compose restart
```

### **Update docker-compose.yml (Tự động):**
```bash
# Local machine
git pull origin dev
nano docker-compose.yml  # Edit
git commit -m "Update docker-compose"
git push origin dev

# GitHub Actions
# → Deploy workflow sẽ tự động copy file mới lên server
```

### **Xem logs:**
```bash
cd /srv/pi/webapps/purro/purro-core
docker-compose logs -f
```

### **Backup .env:**
```bash
# Backup định kỳ (RẤT QUAN TRỌNG!)
sudo cp /etc/pi/webapps/purro/purro-core/.env \
       /etc/pi/webapps/purro/purro-core/.env.backup.$(date +%Y%m%d)

# Hoặc backup ra khỏi server
scp your-server:/etc/pi/webapps/purro/purro-core/.env \
    ./backup/.env.production.$(date +%Y%m%d)
```

---

## 🔍 Troubleshooting

### **Lỗi: .env file not found**
```bash
# Check file tồn tại
ls -la /etc/pi/webapps/purro/purro-core/.env

# Check permissions
stat /etc/pi/webapps/purro/purro-core/.env
# Phải readable bởi user chạy docker-compose

# Fix permissions nếu cần
chmod 600 /etc/pi/webapps/purro/purro-core/.env
chown $USER:$USER /etc/pi/webapps/purro/purro-core/.env
```

### **Lỗi: docker-compose.yml not found**
```bash
# Check runtime directory
ls -la /srv/pi/webapps/purro/purro-core/

# Manual copy để test
cd /srv/pi/webapps/purro/purro-core/
scp your-local-machine:docker-compose.yml ./
```

### **Container không đọc được env vars**
```bash
# Verify ENV_FILE được set
cd /srv/pi/webapps/purro/purro-core
export ENV_FILE=/etc/pi/webapps/purro/purro-core/.env
docker-compose config  # Show resolved config

# Check container env vars
docker exec purro-core-app env | grep DB_HOST
```

---

## 📝 Checklist

### **Trên Server:**
- [ ] Tạo `/etc/pi/webapps/purro/purro-core/`
- [ ] Tạo `/srv/pi/webapps/purro/purro-core/`
- [ ] Tạo `.env` trong config directory
- [ ] Set permissions `chmod 600` cho `.env`
- [ ] Docker & Docker Compose đã cài
- [ ] SSH key setup xong

### **Trên GitHub:**
- [ ] Add secret: `SSH_PRIVATE_KEY`
- [ ] Add secret: `SERVER_HOST`
- [ ] Add secret: `SERVER_USER`
- [ ] Add secret: `GH_PAT`
- [ ] Add secret: `CONFIG_PATH` = `/etc/pi/webapps/purro/purro-core`
- [ ] Add secret: `RUNTIME_PATH` = `/srv/pi/webapps/purro/purro-core`

### **Deploy:**
- [ ] Run GitHub Actions workflow
- [ ] Check logs
- [ ] Verify container running: `docker ps`
- [ ] Test API: `curl http://localhost:8080/health`

---

## 🎯 Benefits

✅ **Security**: Secrets tách biệt khỏi runtime files
✅ **Backup**: Dễ backup chỉ config directory
✅ **Updates**: Update docker-compose.yml không ảnh hưởng .env
✅ **Standards**: Follow Linux FHS (Filesystem Hierarchy Standard)
✅ **Multi-environment**: Dễ setup dev/staging/prod với cùng runtime files


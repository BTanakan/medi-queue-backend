# Medi Queue Backend

Backend API สำหรับโปรเจกต์ Medi Queue พัฒนาด้วย Go และ Gin ปัจจุบันมี health-check endpoint สำหรับตรวจสอบว่าเซิร์ฟเวอร์ทำงานอยู่

## ความต้องการของระบบ

- Go 1.26.5 หรือใหม่กว่า

## เริ่มต้นใช้งาน

โคลนโปรเจกต์และเข้าไปยังโฟลเดอร์:

```bash
git clone <repository-url>
cd medi-queue-backend
```

ดาวน์โหลด dependencies และเริ่มเซิร์ฟเวอร์:

```bash
go mod download
go run ./cmd/api
```

เซิร์ฟเวอร์จะทำงานที่ `http://localhost:8080`

## API

### Health check

```http
GET /healthz
```

ตัวอย่างเรียกใช้งาน:

```bash
curl http://localhost:8080/healthz
```

ผลลัพธ์เมื่อเซิร์ฟเวอร์ทำงานปกติ:

```json
{
  "status": "ok"
}
```

## ทดสอบและ build

รันทดสอบทั้งหมด:

```bash
go test ./...
```

Build โปรแกรม:

```bash
go build -o medi-queue-backend.exe ./cmd/api
```

## โครงสร้างโปรเจกต์

```text
.
├── cmd/
│   └── api/
│       └── main.go   # จุดเริ่มต้นของ API server
├── api-tests.http    # ตัวอย่าง health-check request
├── go.mod
└── go.sum
```

## หมายเหตุ

- เซิร์ฟเวอร์ใช้พอร์ต `8080`
- `gin.Default()` เปิดใช้งาน Gin Logger และ Recovery middleware
- ขณะนี้ยังไม่มีการตั้งค่าผ่าน environment variables
